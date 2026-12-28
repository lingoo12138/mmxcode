package provision

import (
	"context"
	"errors"

	"github.com/lingoo12138/mmxcode/internal/oauth"
	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/webauth"
)

// SignInSession signs one account in with a session cookie.
//
// 这一条路是给「网页登录被人机验证挡住了」准备的：cookie 是别的机器登
// 出来的，它带着会话，站点认它。这一条路不发那两次 /oauth2/login，也不
// 注册设备——那个设备号是那台浏览器的，不是我们的。
//
// The steps are the ones the design document lists: a device code, an
// approval with the session, and then the token.
//
// It gives back the names of the cookies that were given, so that the
// caller can say what came in.
func (c *Chain) SignInSession(ctx context.Context, cookie string) (*oauth.Token, []string, error) {
	if c.Web == nil {
		return nil, nil, &Error{Stage: StageSession, Message: "没有站点可说话"}
	}
	if c.Start == nil {
		return nil, nil, &Error{Stage: StageToken, Message: "没有设备码可等"}
	}
	names, err := c.Web.UseSession(cookie)
	if err != nil {
		return nil, nil, &Error{Stage: StageSession, Message: err.Error()}
	}
	d, err := step(ctx, c, func() (*oauth.Device, error) {
		dev, err := c.Start(ctx)
		if err != nil {
			return nil, c.startError(ctx, err)
		}
		return dev, nil
	})
	if err != nil {
		return nil, names, err
	}
	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Approve(ctx, d.UserCode); err != nil {
			if errors.Is(err, webauth.ErrNoDefaultGroup) {
				// 有好几个组、没有一个是默认的：重试多少次都一样，而且这一
				// 条得把站点答的原文带着 —— 人得看见站点到底答了什么，
				// 才知道是去站点上设默认组，还是我们没认出来。
				return &Error{Stage: StageApprove, Message: err.Error()}
			}
			if errors.Is(err, webauth.ErrSessionExpired) {
				// 站点答 401：会话没了。这一句得跟人说得清楚 —— 不是这个
				// 账号坏了，是那份 cookie 不能用了。401 是站点自己说的，
				// 这里不猜它为什么拒。
				return &Error{Stage: StageSession,
					Message: "会话不对了：这个 cookie 过期了或者不是这个站的。" +
						"重新从外部电脑登一次，导一份新的 cookie 进来"}
			}
			return c.webError(ctx, StageApprove, err)
		}
		return nil
	}); err != nil {
		return nil, names, err
	}
	if c.Poll == nil {
		return nil, names, &Error{Stage: StageToken, Message: "没有地方等这个令牌"}
	}
	tok, err := step(ctx, c, func() (*oauth.Token, error) {
		t, err := c.Poll(ctx, d)
		if err != nil {
			return nil, c.pollError(ctx, err)
		}
		return t, nil
	})
	if err != nil {
		return nil, names, err
	}
	return tok, names, nil
}

// signIn signs one account in, whichever way it can, and says which
// cookies were used.
//
// cookie 在前，密码在后：cookie 是会话，它跳过密码那一步——站点在那
// 一步前面摆着人机验证。密码是兜底：cookie 过期了还能试。
//
// 两条都试了还都不成，两段话分开说：cookie 坏了和密码坏了是两件事。
func (c *Chain) signIn(ctx context.Context, email, password, cookie string) (*oauth.Token, []string, error) {
	if cookie == "" {
		tok, err := c.signInPassword(ctx, email, password)
		if err != nil {
			return nil, nil, err
		}
		return tok, nil, nil
	}
	tok, names, err := c.SignInSession(ctx, cookie)
	if err == nil {
		return tok, names, nil
	}
	if password == "" {
		return nil, names, &Error{Stage: StageSession,
			Message: "用 cookie 登录失败：" + errMessage(err)}
	}
	tok, perr := c.signInPassword(ctx, email, password)
	if perr == nil {
		return tok, names, nil
	}
	return nil, names, &Error{Stage: StageSession,
		Message: "用 cookie 登录失败：" + errMessage(err) + "；用密码登录失败：" + errMessage(perr)}
}

// signInToken gives the token of an account that is already
// authorized.
//
// 这一条路不发一个网页登录的请求：令牌在手，令牌就是登好的。
//
// 令牌过期了就先换一次。文件里写的过期时间可能是错的，也可能根本没写
// ——那种时候身份那一步会问出来，再换一次。
func (c *Chain) signInToken(ctx context.Context, rec portability.Record) (*oauth.Token, bool, error) {
	tok := &oauth.Token{
		Access:  rec.Access,
		Refresh: rec.Refresh,
		Expires: rec.ExpiresAt,
		Subject: rec.Subject,
	}
	if tok.Subject == "" {
		tok.Subject, _ = oauth.Subject(tok.Access)
	}
	if rec.ExpiresAt.IsZero() || rec.ExpiresAt.After(c.now()) {
		return tok, false, nil
	}
	if tok.Refresh == "" {
		return nil, false, &Error{Stage: StageToken,
			Message: "令牌到期了，没有刷新令牌，这个号活不过今天"}
	}
	fresh, err := c.refreshToken(ctx, tok.Refresh)
	if err != nil {
		return nil, false, &Error{Stage: StageToken,
			Message: "令牌到期了，刷新也失败：" + errMessage(err)}
	}
	if fresh.Subject == "" {
		// 站点给的是不透明的令牌（不是 JWT），读不出 subject。签名要
		// 用的那个用户 id 得带过去：换了个令牌不等于换了个人。
		fresh.Subject = tok.Subject
	}
	return fresh, true, nil
}

// refreshToken trades a refresh token for a new one.
//
// The refresh goes out the same way the sign-in does: the site sees
// one account from one address.
func (c *Chain) refreshToken(ctx context.Context, refresh string) (*oauth.Token, error) {
	if c.Refresh == nil {
		return nil, errors.New("没有地方换令牌")
	}
	return c.Refresh(ctx, refresh)
}

// errMessage gives the message of an error, without the stage.
//
// 两段错揉在一起的时候，阶段只留一个：阶段说的是「停在哪一步」，两段
// 错说的是「两条路都不通」。
func errMessage(err error) string {
	var pe *Error
	if errors.As(err, &pe) {
		return pe.Message
	}
	return err.Error()
}
