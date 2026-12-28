package provision

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/oauth"
	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/site"
	"github.com/lingoo12138/mmxcode/internal/store"
	"github.com/lingoo12138/mmxcode/internal/webauth"
)

// Store is where an imported account goes.
//
// 找和建要在一个事务里：不然两个并发的导入会各自看见「还没有」这一
// 行，然后各建一行——同一个站点账号两行都是活的。
type Store interface {
	// Tx runs fn inside one write transaction.
	Tx(ctx context.Context, fn func(store.Tx) error) error
	// SetPassword writes an account's encrypted password.
	SetPassword(ctx context.Context, id, cipher string, updatedAt time.Time) error
	// SetCookie writes an account's encrypted session cookie.
	SetCookie(ctx context.Context, id, cipher string, updatedAt time.Time) error
	// UpdateAccountStatus writes the account's state and its last
	// error.
	UpdateAccountStatus(ctx context.Context, id, status, lastError string, updatedAt time.Time) error
	// SetAccountName writes the account's name.
	SetAccountName(ctx context.Context, id, name string, updatedAt time.Time) error
	// SetAccountOutlet writes the account's outlet.
	SetAccountOutlet(ctx context.Context, id, url, group string, updatedAt time.Time) error
}

// Web is the part of the account site the chain talks to.
//
// It is an interface so that a test can bring an account in without a
// network: the real one is a webauth.Client, and the session it keeps
// belongs to one account.
type Web interface {
	RegisterDevice(ctx context.Context) (string, error)
	Probe(ctx context.Context, email, deviceID, redirect string) error
	Password(ctx context.Context, email, password, deviceID, redirect string) error
	Approve(ctx context.Context, userCode string) error
	// UseSession puts a session cookie into the client.
	//
	// 会话那条路用它：cookie 是别的机器登出来的，站点认它。
	UseSession(cookie string) ([]string, error)
}

// The real ones fit the interfaces, so that a caller can put them in
// without an adapter.
var (
	_ Web   = (*webauth.Client)(nil)
	_ Store = (*store.Store)(nil)
)

// Chain is the importer that does the real work.
//
// It signs in to the account site with the email and the password,
// uses that session to approve a device code, and puts the account in
// the database.
type Chain struct {
	// Store is where the account goes.
	Store Store
	// Web signs in to the account site. It is one per account: the
	// site keeps the session in a cookie, and two accounts sharing one
	// session would be signing in as each other.
	Web Web
	// Start begins a device authorization.
	Start func(ctx context.Context) (*oauth.Device, error)
	// Poll waits for the sign-in to finish.
	Poll func(ctx context.Context, d *oauth.Device) (*oauth.Token, error)
	// Identity reads who the account is. A nil one means the account's
	// email is the one from the list and its user id is the token's
	// subject.
	Identity func(ctx context.Context, access, subject string) (account.Identity, error)
	// Keeper encrypts the password so that it can be kept. A nil one
	// means the password is not kept: it is used once and thrown away.
	Keeper func(password string) (string, error)
	// Refresh trades a refresh token for a new access token. A nil one
	// means the token cannot be refreshed.
	//
	// 令牌那条路用它：令牌过期了要换一个新的。
	Refresh func(ctx context.Context, refresh string) (*oauth.Token, error)
	// Now is the clock.
	Now func() time.Time
	// NewID makes an account id.
	NewID func() string
	// Sleep waits between two tries of the same step. A nil one waits
	// with the context.
	Sleep func(ctx context.Context, d time.Duration) error
}

// stepTries is how many times one step of the chain is tried at most.
//
// 一次网络抖动不该把整条链重跑一遍 —— 重跑一遍意味着重新登一次密码，站
// 点那边看得到（密码错了会算尝试次数，可能锁号）。所以抖的是哪一步，就
// 补哪一步。
const stepTries = 3

// step runs one step of the chain and tries it again when it is worth
// trying again.
//
// 只补失败的那一步。整条链重来是「重登」那个动作的事（mmxcode relogin、
// 调度器），不是导入链内部的兜底：唯一一处整链重来是设备码自己废了的时候
// （见 Error.Restart），那是换一张新码，不是重登。
func step[T any](ctx context.Context, c *Chain, fn func() (T, error)) (T, error) {
	var zero T
	var last error
	for attempt := 0; attempt < stepTries; attempt++ {
		v, err := fn()
		if err == nil {
			return v, nil
		}
		last = err
		var pe *Error
		if !errors.As(err, &pe) || !pe.Retry {
			return zero, err
		}
		if attempt == stepTries-1 {
			// 最后一趟了：再等下去只是让答案来得更晚。
			break
		}
		if pe.Tries > 0 && pe.Tries <= attempt+1 {
			// 有些错值不值得试三次：站点在限流的时候，试一次就够，再去问
			// 只是让它更烦。
			break
		}
		wait := pe.Wait
		if wait <= 0 {
			wait = backoffWait(attempt)
		}
		if werr := c.wait(ctx, wait); werr != nil {
			return zero, werr
		}
	}
	return zero, last
}

// stepErr is step for a step that has nothing to give back.
func stepErr(ctx context.Context, c *Chain, fn func() error) error {
	_, err := step(ctx, c, func() (struct{}, error) {
		return struct{}{}, fn()
	})
	return err
}

// wait waits, and gives up when the run is over.
func (c *Chain) wait(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// SignIn signs one account in and gives back the token.
//
// The cookie comes first when there is one: the session it carries is
// what the site will take, and it skips the password step, which is
// the step the site puts a bot check in front of. The password is the
// fallback: a cookie that has expired can still be signed in with.
//
// An account that is already in the database only needs the token; an
// account that is new also needs a row of its own. Import does both,
// SignIn only the first.
func (c *Chain) SignIn(ctx context.Context, email, password, cookie string) (*oauth.Token, error) {
	tok, _, err := c.signIn(ctx, email, password, cookie)
	return tok, err
}

// signInPassword signs one account in with its password.
//
// The steps are the ones the design document lists: a device code, a
// sign-in, an approval, and then the token.
//
// 函数体跟原来的 SignIn 一个字不差：只是改了名字，签名里少了一个
// cookie。
func (c *Chain) signInPassword(ctx context.Context, email, password string) (*oauth.Token, error) {
	if c.Web == nil {
		return nil, &Error{Stage: StageProbe, Message: "没有站点可说话"}
	}
	if c.Start == nil {
		return nil, &Error{Stage: StageToken, Message: "没有设备码可等"}
	}
	d, err := step(ctx, c, func() (*oauth.Device, error) {
		dev, err := c.Start(ctx)
		if err != nil {
			return nil, c.startError(ctx, err)
		}
		return dev, nil
	})
	if err != nil {
		return nil, err
	}
	deviceID, err := step(ctx, c, func() (string, error) {
		id, err := c.Web.RegisterDevice(ctx)
		if err != nil {
			return "", c.registerError(ctx, err)
		}
		return id, nil
	})
	if err != nil {
		return nil, err
	}
	// The page the sign-in sends the browser back to is the page that
	// shows the code. The site builds this path itself when it says a
	// login is needed.
	redirect := "/oauth-authorize?client_id=" + url.QueryEscape(site.ClientID) +
		"&user_code=" + url.QueryEscape(d.UserCode)

	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Probe(ctx, email, deviceID, redirect); err != nil {
			return c.webError(ctx, StageProbe, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Password(ctx, email, password, deviceID, redirect); err != nil {
			return c.webError(ctx, StagePassword, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Approve(ctx, d.UserCode); err != nil {
			if errors.Is(err, webauth.ErrNoDefaultGroup) {
				// 有好几个组、没有一个是默认的：重试多少次都一样，而且这
				// 一条得把站点答的原文带着 —— 人得看见站点到底答了什么，
				// 才知道是去站点上设默认组，还是我们没认出来。
				return &Error{Stage: StageApprove, Message: err.Error()}
			}
			return c.webError(ctx, StageApprove, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if c.Poll == nil {
		return nil, &Error{Stage: StageToken, Message: "没有地方等这个令牌"}
	}
	tok, err := step(ctx, c, func() (*oauth.Token, error) {
		t, err := c.Poll(ctx, d)
		if err != nil {
			return nil, c.pollError(ctx, err)
		}
		return t, nil
	})
	if err != nil {
		return nil, err
	}
	return tok, nil
}

// Import signs one account in and puts it in the database.
//
// 走哪条路，看记录里有什么：有 access_token 就是令牌那条路（一个网页登
// 录的请求都不发），有 cookie 就是会话那条路，都没有就是密码那条路。
//
// An account that is already in the database is signed in again and its
// row is updated: one site account must not have two live rows.
func (c *Chain) Import(ctx context.Context, rec portability.Record) (Result, error) {
	// 地址前后带的空格是要去掉的：地址是去重的键之一，同一个地址写成
	// 两种样子，库里就会看成两个账号。
	email := strings.TrimSpace(rec.Email)

	var (
		tok       *oauth.Token
		notes     []string
		route     Stage
		refreshed bool
	)

	switch {
	case rec.Access != "":
		// 令牌那条路：令牌在手，令牌就是登好的。
		route = StageToken
		t, done, err := c.signInToken(ctx, rec)
		if err != nil {
			return Result{Email: email, Stage: route}, err
		}
		tok = t
		refreshed = done
	default:
		// 凭据那条路：cookie 在前，密码在后。
		if rec.Cookie != "" {
			route = StageSession
		} else {
			route = StagePassword
		}
		t, names, err := c.signIn(ctx, email, rec.Password, rec.Cookie)
		if err != nil {
			return Result{Email: email, Stage: route}, err
		}
		tok = t
		if len(names) > 0 {
			notes = append(notes, "cookie: "+strings.Join(names, ", "))
		}
	}

	if c.Store == nil {
		return Result{Email: email}, &Error{Stage: StageStore, Message: "没有数据库可放"}
	}

	id := account.Identity{}
	if c.Identity != nil {
		got, err := c.Identity(ctx, tok.Access, tok.Subject)
		if err != nil && route == StageToken && !refreshed && tok.Refresh != "" {
			// 令牌那条路上，站点不认令牌：手里有刷新令牌就换一次再问一次。
			// 文件里写的过期时间可能是错的，也可能根本没写。
			fresh, rerr := c.refreshToken(ctx, tok.Refresh)
			if rerr != nil {
				return Result{Email: email, Stage: route}, &Error{Stage: route,
					Message: "令牌到期了，刷新也失败：" + rerr.Error()}
			}
			tok = fresh
			refreshed = true
			got, err = c.Identity(ctx, tok.Access, tok.Subject)
		}
		switch {
		case err == nil:
			got.Email = strings.TrimSpace(got.Email)
			id = got
		case route == StageToken:
			// 令牌那条路上，问不出身份就是这个号活不过今天：手里没有能换
			// 的东西了。
			msg := "令牌用不了了：" + err.Error()
			if tok.Refresh == "" {
				msg = "令牌到期了，没有刷新令牌，这个号活不过今天：" + err.Error()
			}
			return Result{Email: email, Stage: route}, &Error{Stage: route, Message: msg}
		default:
			// 身份没问出来，账号还是在的，只是不知道站点那边是不是就认
			// 这一份。这件事得说出来：不然人以为每一条都对，而邮箱要是
			// 也空了，这个号以后就再也登不回来了。
			notes = append(notes, "没能确认账号身份："+err.Error())
		}
	}
	now := c.now()
	// 邮箱从清单里兜底：站点那边一时问不出来身份，账号的邮箱也不能
	// 就这么空着。没有邮箱的账号落线以后是登不回来的——手里有密码
	// 也用不上，因为不知道该拿它去登谁。
	mail := id.Email
	if mail == "" {
		mail = email
	}

	// 这个账号是不是已经在库里了？重跑一次导入是常事：上一批有一部分
	// 失败了，重来一遍是补救的办法。库里已经有这一行的时候再建一行，
	// 同一个站点账号就有两个活着的行——两个都在轮转池里，页面把它列
	// 两遍，而且其中一个的令牌迟早被另一个的重登作废。
	//
	// 找和写在一个事务里：查了再做的事，两个并发的导入一起做就会做两
	// 遍（网页上传两趟，或者两个进程各跑一趟）。令牌跟这一行一起写：
	// 读者不会看见一行没有令牌的账号。
	var existed bool
	var row store.Account
	err := stepErr(ctx, c, func() error {
		// 写库这一步自己也是一步：库忙的时候（locked、busy）补这一趟就
		// 行，不用把登录重来一遍——重来一遍是重登那个动作的事。
		//
		// 这一趟的留言等写成功了才算数：写失败的时候下一趟重新来，留言
		// 也就不能留两份。
		var said []string
		if err := c.Store.Tx(ctx, func(tx store.Tx) error {
			existing, found, err := findIn(ctx, tx, mail, email, tok.Subject, id.RealUserID)
			if err != nil {
				return err
			}
			said = append(said, found...)
			// 这一行该有的地址和用户 id：站点那边报出来的最准，问不出来就
			// 拿手里有的那个顶上。已经在库里那一行原来就有的，比清单上的
			// 地址更靠得住：那个地址是站点自己认的。
			wantMail := id.Email
			if wantMail == "" {
				wantMail = email
				if existing.ID != "" {
					wantMail = existing.Email
				}
			}
			wantUserID := id.RealUserID
			if wantUserID == "" {
				wantUserID = tok.Subject
				if existing.ID != "" && existing.UserID != "" {
					wantUserID = existing.UserID
				}
			}
			if existing.ID != "" {
				existed = true
				row = existing
				// 站点那边报出来的真邮箱和真用户 id 知道了，就把这一行对齐：
				// 邮箱是去重的键之一，键停在旧的地方，下一次导入就会把这个
				// 账号当成新账号，再插一行。
				if wantMail != row.Email {
					// 别处已经有这个地址了就别拿：两个账号共用一个地址，掉线
					// 以后重登就分不清该登谁了——密码是对着其中一个的。
					other, err := tx.AccountByEmail(ctx, wantMail)
					switch {
					case err == nil && other.ID != row.ID:
						said = append(said, "另一个账号（"+other.ID+
							"）也在用这个地址，地址没有换过去："+wantMail)
						wantMail = row.Email
					case err != nil && !errors.Is(err, store.ErrNotFound):
						said = append(said, "没能查这个地址有没有别人在用，地址没有换过去："+
							wantMail+"（"+err.Error()+"）")
						wantMail = row.Email
					}
				}
				if wantMail != row.Email || wantUserID != row.UserID {
					if err := tx.SetAccountIdentity(ctx, row.ID, wantMail, wantUserID, now); err != nil {
						return err
					}
					if wantMail != row.Email {
						// 换了地址要说：那是从清单上写的那个，换成了站点自己
						// 认的那个。掉线以后重登用的是这一栏，地址换了人得
						// 知道。
						said = append(said, "这个账号的邮箱换成了站点那边的："+wantMail)
					}
					row.Email = wantMail
					row.UserID = wantUserID
				}
				return tx.SaveToken(ctx, store.Token{
					AccountID: row.ID,
					Access:    tok.Access,
					Refresh:   tok.Refresh,
					ExpiresAt: tok.Expires,
					Subject:   tok.Subject,
					UpdatedAt: now,
				})
			}
			acc := store.Account{
				ID:        c.newID(),
				Name:      nameOf(mail, rec.Name),
				UserID:    wantUserID,
				Email:     wantMail,
				Status:    store.StatusActive,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := tx.CreateAccount(ctx, acc); err != nil {
				return err
			}
			if err := tx.SaveToken(ctx, store.Token{
				AccountID: acc.ID,
				Access:    tok.Access,
				Refresh:   tok.Refresh,
				ExpiresAt: tok.Expires,
				Subject:   tok.Subject,
				UpdatedAt: now,
			}); err != nil {
				return err
			}
			row = acc
			return nil
		}); err != nil {
			return c.storeError(ctx, err)
		}
		notes = append(notes, said...)
		return nil
	})
	if err != nil {
		msg := err.Error()
		var pe *Error
		if errors.As(err, &pe) {
			msg = pe.Message
		}
		if existed {
			// 原来那一行没动过：它还带着一条能用的链，报错就是，不用
			// 把这一行删掉——删掉就是毁掉一个还能用的账号。
			msg = "令牌没能存下，库里原来那一行没动：" + msg
		}
		return Result{Email: email}, &Error{Stage: StageStore, Message: msg}
	}

	if existed {
		notes = c.refresh(ctx, row, id.Email, now, notes)
		notes = append(notes, "这个账号已经在库里了，更新了原来那一行")
	}
	notes = c.keep(ctx, row.ID, rec.Password, rec.Cookie, now, notes)
	// 记录里带了出口，就把这个账号的出口设上：那是这一份文件说的出口。
	// 没带就不动 —— 导入不该改它自己没说的东西。
	notes = c.setOutlet(ctx, row.ID, rec.ProxyURL, rec.ProxyGroup, now, notes)
	return Result{Email: email, OK: true, Stage: route, AccountID: row.ID,
		Message: strings.Join(notes, "；")}, nil
}

// refresh puts the new sign-in on the row that is already there.
//
// 状态、名字、出口组这三样在事务外写：它们各写各的列，写不进去不
// 影响别的——令牌已经是新的了，只是状态还没跟上，这种事要说出来，不
// 是导入失败。
//
// 名字只在真的问出身份的时候才改：问不出来的时候手里没有真名字，拿
// 清单上的邮箱把原来的名字盖掉，是把知道的东西换成不知道的。
func (c *Chain) refresh(ctx context.Context, acc store.Account,
	knownName string, now time.Time, notes []string) []string {
	// 它刚刚登进去了：状态回到 active。这笔写不进去不是导入失败——
	// 令牌已经是新的了，只是状态还没跟上，要说出来。
	if err := c.Store.UpdateAccountStatus(ctx, acc.ID, store.StatusActive, "", now); err != nil {
		notes = append(notes, "令牌换新了，但状态没能写成 active："+err.Error())
	}
	if knownName != "" && knownName != acc.Name {
		if err := c.Store.SetAccountName(ctx, acc.ID, knownName, now); err != nil {
			notes = append(notes, "名字没能更新："+err.Error())
		}
	}
	// 出口：导入不动账号自己那个地址 —— 那是人自己设的，不能因为一次导
	// 入就没了。账号没有地址的时候，它跟着全局默认走；全局默认改了，
	// 它也跟着改。
	return notes
}

// findIn gives the account row that belongs to this site account.
//
// 三样都问一遍，先问最靠得住的那一样：
//
//   - subject：令牌里带的那个用户 id。一个站点账号一个，重登多少次都是
//     它。清单上的邮箱可能是别名，站点那边报的邮箱又可能一时问不出来，
//     只有它是一直在的。
//   - 站点那边报的邮箱
//   - 清单上写的邮箱
//   - 站点那边报的那个真的 user id（realUserID）：有的账号站点那边报不
//     出邮箱，令牌里也没有 sub，只有它认得出是哪一个站点账号。
//
// 找到两样却指向两个不一样的行，说明库里本来就有同一个站点账号的两行：
// 那不是这次导入造成的，但要说出来——两行都在轮转池里，页面把它列两遍。
//
// 找不到不是错：那就是一个新账号。
func findIn(ctx context.Context, tx store.Tx, mail, email, subject, userID string) (store.Account, []string, error) {
	var notes []string
	var found store.Account
	have := false
	add := func(acc store.Account) {
		if !have {
			found, have = acc, true
			return
		}
		if acc.ID != found.ID {
			notes = append(notes, "库里已经有同一个站点账号的两行了（"+
				found.ID+" 和 "+acc.ID+"）")
		}
	}
	if subject != "" {
		acc, err := tx.AccountBySubject(ctx, subject)
		switch {
		case err == nil:
			add(acc)
		case errors.Is(err, store.ErrNotFound):
		default:
			return store.Account{}, nil, err
		}
	}
	asked := map[string]bool{}
	for _, key := range []string{mail, email} {
		if key == "" || asked[strings.ToLower(key)] {
			continue
		}
		asked[strings.ToLower(key)] = true
		acc, err := tx.AccountByEmail(ctx, key)
		switch {
		case err == nil:
			add(acc)
		case errors.Is(err, store.ErrNotFound):
		default:
			return store.Account{}, nil, err
		}
	}
	// 站点给的那个真的 user id：地址和令牌都认不出是哪一个站点账号的
	// 时候，它是最后那把钥匙。
	if userID != "" {
		acc, err := tx.AccountByUserID(ctx, userID)
		switch {
		case err == nil:
			add(acc)
		case errors.Is(err, store.ErrNotFound):
		default:
			return store.Account{}, nil, err
		}
	}
	return found, notes, nil
}

// keep encrypts the password and the cookie and writes them down.
//
// 密码和 cookie 是两样东西，一样都没有的账号是登不回来的：cookie 是会
// 话，密码是兜底，兜底也没有就只剩人手工登录了。
//
// It says in the notes when one of them did not make it.
func (c *Chain) keep(ctx context.Context, id, password, cookie string, now time.Time, notes []string) []string {
	if c.Keeper == nil {
		// 没有密钥：密码和 cookie 都用完就丢。这件事由跑这一趟的那个命
		// 令说，不一个账号说一句——一千个号就是一千句话。
		return notes
	}
	if password != "" {
		cipher, err := c.Keeper(password)
		if err != nil {
			notes = append(notes, "密码没能加密存下："+err.Error())
		} else if err := c.Store.SetPassword(ctx, id, cipher, now); err != nil {
			notes = append(notes, "密码没能存下："+err.Error())
		}
	}
	if cookie != "" {
		cipher, err := c.Keeper(cookie)
		if err != nil {
			notes = append(notes, "cookie 没能加密存下："+err.Error())
		} else if err := c.Store.SetCookie(ctx, id, cipher, now); err != nil {
			notes = append(notes, "cookie 没能存下："+err.Error())
		}
	}
	return notes
}

// setOutlet points the account at the outlet the record names.
//
// 只有记录里真的带了出口，才改这个账号的出口。没带就让它跟着全局默认
// 走——导入不该动人自己设的出口。
func (c *Chain) setOutlet(ctx context.Context, id, url, group string, now time.Time, notes []string) []string {
	if url == "" && group == "" {
		return notes
	}
	if err := c.Store.SetAccountOutlet(ctx, id, url, group, now); err != nil {
		return append(notes, "出口没能设上："+err.Error())
	}
	return notes
}

// startError turns what the device code request said into what the chain
// needs to know.
//
// 设备码开不出来，多半是连接那边的事：再问一次就好（补这一步，不是把整
// 条链重跑一遍）。
func (c *Chain) startError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return &Error{Stage: StageToken, Message: err.Error()}
	}
	return &Error{Stage: StageToken, Message: err.Error(), Retry: transient(err)}
}

// registerError turns what the device registration said into what the
// chain needs to know.
func (c *Chain) registerError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return &Error{Stage: StageProbe, Message: err.Error()}
	}
	return &Error{Stage: StageProbe, Message: err.Error(), Retry: transient(err)}
}

// storeError turns what the library said into what the chain needs to
// know.
//
// 库忙（locked、busy）是它自己的事：等一下再写就是了 —— 补写库那一步就
// 够，不用把登录重来一遍（重来一遍是重登那个动作的事）。
func (c *Chain) storeError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return &Error{Stage: StageStore, Message: err.Error()}
	}
	return &Error{Stage: StageStore, Message: err.Error(), Retry: store.Busy(err)}
}

// transient says whether a failure is worth another go at the same step.
//
// 站点明确拒绝的（密码错、账号要设密码、没绑手机）不值得：再来一次还是
// 这个答案。站点自己出了毛病（5xx、限流）和连接上的问题值得。
func transient(err error) bool {
	var se *webauth.SiteError
	if errors.As(err, &se) {
		return retryableCode(se.Code)
	}
	var oe *oauth.Error
	if errors.As(err, &oe) {
		switch oe.Code {
		case "expired_token", "access_denied", "invalid_grant":
			// 这个设备码废了：再问也是这个答案，而且换一张新码才有意
			// 思（那是整条链重来，见 Error.Restart）。
			return false
		}
		return oe.HTTPStatus == http.StatusTooManyRequests || oe.HTTPStatus >= 500
	}
	// 传输上的问题：连接断了、读超时了。
	return true
}

// webError turns what the site said into what the runner needs to
// know: the stage, the site's own code, and whether trying again could
// work.
//
// A wrong password is not worth trying again. A dropped connection is.
//
// ctx 是这一趟导入的上下文：它没了的时候这一趟就结束了，再试也是白试，
// 那一条不该再说「值得再试一次」。
func (c *Chain) webError(ctx context.Context, stage Stage, err error) error {
	dead := ctx.Err() != nil
	var se *webauth.SiteError
	if errors.As(err, &se) {
		pe := &Error{
			Stage: stage,
			Code:  se.Code,
			// ExplainText 是一句话的说法：有错误码就用错误码，没有
			// 就用站点自己那个词（login_required 那种）。
			Message: se.ExplainText(),
		}
		if retryableCode(se.Code) && !dead {
			pe.Retry = true
		}
		return pe
	}
	return &Error{Stage: stage, Message: err.Error(), Retry: !dead}
}

// pollError turns what the token endpoint said into what the runner
// needs to know.
//
// The refusal and the transport failure are told apart: a device code
// that is used up or refused will be refused again, and a dropped
// connection is worth another go. The same goes for a failure one step
// earlier in the chain, and the two are told apart the same way.
//
// 设计文档 §5.3：网络错误、5xx、超时退避重试 2 次（1s、4s）；429 退避
// 30s 重试 1 次；设备码过期不重试。
//
// ctx 是这一趟导入的上下文：只有它自己没了的时候，超时才算「不用再试
// 了」。客户端自己的超时（http.Client.Timeout）报出来的错也是
// context.DeadlineExceeded，但那时候这个上下文还好好的活着——那是连接
// 那边的事，跟前面几步的连接断了是一回事，值得再试一次。
func (c *Chain) pollError(ctx context.Context, err error) error {
	// 上下文没了：再试也是白试，等的那一下也是白等。
	if ctx.Err() != nil {
		return &Error{Stage: StageToken, Message: err.Error()}
	}
	var oe *oauth.Error
	if errors.As(err, &oe) {
		switch oe.Code {
		case "expired_token", "access_denied", "invalid_grant":
			// 这个设备码废了：再问也是这个答案。整条链重来一次（换一张新
			// 码）—— 这是唯一一处整条链重来的地方。
			return &Error{Stage: StageToken, Message: oe.Error(), Restart: true}
		case "missing_refresh_token":
			// 没有刷新令牌的账号活不过一小时：这是账号的事，不是连接
			// 的事，再来一次也是没有。
			return &Error{Stage: StageToken, Message: oe.Error()}
		}
		if oe.HTTPStatus == http.StatusTooManyRequests {
			// 站点在限流：等久一点再来一次。这样的错试三次没有意义，
			// 去了只是让它更烦。
			return &Error{Stage: StageToken, Message: oe.Error(), Retry: true,
				Wait: rateLimitWait, Tries: 2}
		}
		// 5xx 和别的站点自己的错：再来一次可能就成了。
		return &Error{Stage: StageToken, Message: oe.Error(), Retry: true}
	}
	// 传输上的问题：连接断了、读超时了。
	return &Error{Stage: StageToken, Message: err.Error(), Retry: true}
}

// rateLimitWait is how long to wait when the site says it is limiting
// how much it answers.
//
// 设计文档 §5.3：429、站点风控退避更久（30s）重试 1 次。
const rateLimitWait = 30 * time.Second

// retryableCode says whether the site's own code is worth trying again.
//
// Most of them are not: a password that is wrong will be wrong the
// next time as well. The one that is different is the login that has
// gone stale -- a new sign-in may well work.
func retryableCode(code int) bool {
	switch code {
	case 1200007:
		// UNAUTHENTICATED: 登录状态无效，重试一次。
		return true
	}
	return false
}

// now is the clock.
func (c *Chain) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

// newID makes an account id.
//
// The time alone is not enough: two accounts that are brought in in the
// same millisecond get the same id, and the second one is refused by
// the primary key. So the id has a random part too.
func (c *Chain) newID() string {
	if c.NewID != nil {
		return c.NewID()
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// 没有随机数的时候只能用时间：撞车的机会很小，撞上了也
		// 只是这一个账号白做。
		return fmt.Sprintf("acc_%d", c.now().UnixMilli())
	}
	return "acc_" + hex.EncodeToString(b)
}

// nameOf gives the name a new account row gets.
//
// 名字先是邮箱：邮箱是人认得的那一样。站点那边有些账号是没有邮箱的
// （手机号登的那种），那样的账号要是连名字都没有，页面上就是一行空白
// ——清单上写了名字就用它。
func nameOf(mail, name string) string {
	if s := strings.TrimSpace(mail); s != "" {
		return s
	}
	return strings.TrimSpace(name)
}
