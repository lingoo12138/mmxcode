// Package webui serves the management API and the management console.
//
// The console is a single-page app (web/, React + TypeScript + shadcn/ui):
// it is built into dist/ and embedded in the binary, so the gateway is
// still one file. This package answers the calls the app makes with JSON;
// the pages are the app's own routes.
package webui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/config"
	"github.com/lingoo12138/mmxcode/internal/egress"
	"github.com/lingoo12138/mmxcode/internal/manager"
	"github.com/lingoo12138/mmxcode/internal/oauth"
	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/provision"
	"github.com/lingoo12138/mmxcode/internal/site"
	"github.com/lingoo12138/mmxcode/internal/store"
	"github.com/lingoo12138/mmxcode/internal/usage"
)

// pendingLogin is a sign-in that is waiting for the user.
type pendingLogin struct {
	ID        string
	UserCode  string
	URL       string
	Device    *oauth.Device
	CreatedAt time.Time
	// Err says why the sign-in did not work. It is empty while the
	// sign-in is still going on.
	//
	// It is written and read under the WebUI's lock. A string is two
	// words, and reading one of them while the other one is being
	// written gives a string that is half of one thing and half of
	// another: a pointer to nowhere with a length that is not there.
	Err string
	// FailedAt is when the sign-in failed. It is zero while the sign-in
	// is still going on.
	FailedAt time.Time
}

// defaultPendingTTL is how long a sign-in that has ended is kept.
//
// A sign-in that failed has to be kept long enough for the browser to
// be told why: the page asks about it every few seconds. After that it
// goes, so that a server that is up for a long time does not keep every
// sign-in it ever had.
const defaultPendingTTL = 10 * time.Minute

// WebUI serves the pages and the API.
type WebUI struct {
	// Mgr holds the accounts.
	Mgr *manager.Manager
	// Cfg is the configuration.
	Cfg config.Config
	// Store is the database.
	Store *store.Store
	// Import brings a batch of accounts in. It is a field so that the
	// page and the command share one task, and so that a test can
	// stand in for the network.
	Import func(ctx context.Context, recs []portability.Record) ([]provision.Result, error)
	// Export writes the accounts out as a file. It is a field so that
	// the caller decides how, and so that a test can do it without a
	// database.
	Export func(ctx context.Context, ids []string) ([]portability.Record, error)
	// Relogin signs the accounts that need a sign-in in again.
	Relogin func(ctx context.Context) (manager.ReloginResult, error)
	// ReloginOne signs one account in again.
	//
	// 一趟里登二十个，人要是只想登一个，就得能点那一个。所以它跟
	// Relogin 分开：一个要的是「这些」，一个要的是「这个」。
	ReloginOne func(ctx context.Context, accountID string) error
	// CheckinAll checks in the accounts that have not checked in today.
	//
	// 它是每天那趟签到的手动版本：服务器 00:00 没开着的那一天、那趟
	// 跑到一半崩了、号是后来加的 —— 这些号今天还没签到，补上。
	//
	// 一趟要签的号可能有几百个，跑一分多钟，所以它是后台的活儿：页面
	// 上看着它走到哪儿，不等着它。onStep 是每一个号的结果。
	CheckinAll func(ctx context.Context, onStep func(CheckinStep))
	// Context is the context the background work runs under.
	//
	// 补签那一趟是后台的活儿：请求的上下文在回答发出去的时候就死了，
	// 那一趟得活到它签完。它跟着网关一起活到网关关掉。
	Context context.Context
	// PasswordNote says what happens to the passwords of the accounts
	// that are brought in.
	//
	// It is empty when the passwords are kept. When they are not, the
	// page has to say so: an account whose password was thrown away
	// cannot sign itself back in, and the person has to know that
	// before the account drops out.
	PasswordNote string
	mu           sync.Mutex
	pending      map[string]*pendingLogin
	// pendingTTL is how long a sign-in that has ended is kept. It is a
	// field so that a test can make it short.
	pendingTTL time.Duration
	// checkin is the catch-up pass that is running, or ran.
	checkin checkinRun
}

// CheckinStep is one account's check-in in a catch-up pass.
//
// 它说的是一个号签到了没有：签到了给多少积分，连着几天，签不上是
// 为什么。人看着这一趟走到哪儿，靠的就是它。
type CheckinStep struct {
	// AccountID is the account.
	AccountID string
	// Outcome is what happened: claimed, done, ineligible, inactive,
	// failed, not_subscribed.
	Outcome string
	// Error is what went wrong, when something did.
	Error string
}

// checkinRun is the state of the catch-up pass.
//
// 一趟补签是后台的活儿，跑一分多钟。页面上得看着它走到哪儿，所以这
// 一份状态得有人看着 —— 一把锁，够了。
type checkinRun struct {
	mu sync.Mutex
	// running says a pass is going on.
	running bool
	// total is how many accounts the pass has to do.
	total int
	// done is how many it has done.
	done int
	// failed is how many of those failed.
	failed int
	// fixed is how many it signed in.
	fixed int
	// message is what to say about it.
	message string
}

// begin starts a pass, and says whether it started.
//
// 已经有一趟在跑的时候不再起一趟：两个号被签两次，站点拒一次是白花
// 一次调用。
func (r *checkinRun) begin(total int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return false
	}
	r.running = true
	r.total = total
	r.done = 0
	r.failed = 0
	r.fixed = 0
	r.message = ""
	return true
}

// step records one account of the pass.
func (r *checkinRun) step(s CheckinStep) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done++
	if s.Error != "" {
		r.failed++
		return
	}
	if s.Outcome == "claimed" || s.Outcome == "done" {
		r.fixed++
	}
}

// end says the pass is over.
func (r *checkinRun) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
	if r.failed > 0 {
		r.message = fmt.Sprintf("补签完了：签上 %d，失败 %d", r.fixed, r.failed)
		return
	}
	r.message = fmt.Sprintf("补签完了：签上 %d", r.fixed)
}

// state is what the page asks about.
func (r *checkinRun) state() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return map[string]any{
		"running": r.running, "total": r.total, "done": r.done,
		"failed": r.failed, "fixed": r.fixed, "message": r.message,
	}
}

// New makes the WebUI.
func New(mgr *manager.Manager, cfg config.Config, s *store.Store) *WebUI {
	return &WebUI{
		Mgr:        mgr,
		Cfg:        cfg,
		Store:      s,
		pending:    map[string]*pendingLogin{},
		pendingTTL: defaultPendingTTL,
		// 补签那一趟是后台的活儿：它得活到签完。默认是背景的，网关
		// 起来以后会把它换成网关自己的那个。
		Context: context.Background(),
	}
}

// ServeHTTP routes a request.
//
// Anything that is not an API call is the console itself (see spa.go).
// The API calls are the app's; the answers are JSON, and a path nobody
// knows is a 404.
func (w *WebUI) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
		w.serveSPA(rw, r)
		return
	}
	switch r.URL.Path {
	case "/api/overview":
		w.apiOverview(rw, r)
	case "/api/accounts":
		w.apiAccounts(rw, r)
	case "/api/accounts/export":
		w.apiAccountsExport(rw, r)
	case "/api/accounts/poll":
		w.apiPoll(rw, r)
	case "/api/usage":
		w.apiUsage(rw, r)
	case "/api/usage/refresh":
		w.apiUsageRefresh(rw, r)
	case "/api/usage/day":
		w.apiUsageDay(rw, r)
	case "/api/usage/days":
		w.apiUsageDays(rw, r)
	case "/api/egress":
		w.apiEgress(rw, r)
	case "/api/proxy-groups":
		w.apiProxyGroups(rw, r)
	case "/api/egress/test":
		w.apiEgressTest(rw, r)
	case "/api/sessions":
		w.apiSessions(rw, r)
	case "/api/events":
		w.apiEvents(rw, r)
	case "/api/import":
		w.apiImport(rw, r)
	case "/api/import/runs":
		w.apiImportRuns(rw, r)
	case "/api/relogin":
		w.apiRelogin(rw, r)
	case "/api/checkin":
		w.apiCheckinAll(rw, r)
	case "/api/keys":
		w.apiKeys(rw, r)
	case "/api/signins":
		w.apiSignins(rw, r)
	default:
		if strings.HasPrefix(r.URL.Path, "/api/keys/") {
			w.apiKey(rw, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/accounts/") {
			w.apiAccount(rw, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/import/") {
			w.apiImportRun(rw, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/relogin/") {
			w.apiReloginOne(rw, r)
			return
		}
		writeJSONStatus(rw, http.StatusNotFound, map[string]any{"error": "no such endpoint"})
	}
}

// stateWord is the state of an account in words a person reads.
//
// 「出错」是宽泛的状态：读不到额度那样的错也是它，那样的错自己会好。
// 链断了不一样 —— 刷新令牌的答案丢了，那条链再也续不上，只有人登回去
// 才能接上。摆出来的字得说出这个分别。
func stateWord(a store.Account) string {
	switch {
	case a.Status == store.StatusActive:
		return "正常"
	case a.Status == store.StatusSignedOut:
		return "已登出"
	case manager.ChainIsDead(a.LastError):
		return "链断了"
	}
	return "出错"
}

// statusRank says how bad a status is, for sorting.
//
// 排的时候要按人的看法来：正常的在前面，然后是签出去的，最后是出错
// 的。排反了（点第二下）就是坏的在前。
func statusRank(status string) int {
	switch status {
	case store.StatusActive:
		return 0
	case store.StatusSignedOut:
		return 1
	default:
		return 2
	}
}

// usedToday gives how much was used today, and how many accounts had a
// row today.
//
// 今天的数是账本上的累计数跟昨天那次读数比出来的：夜里用掉的算今天。
func (w *WebUI) usedToday(ctx context.Context) (float64, int, error) {
	today := store.DayKey(time.Now())
	totals, err := w.Store.UsageDailyTotals(ctx, today, today)
	if err != nil {
		return 0, 0, err
	}
	if len(totals) == 0 {
		return 0, 0, nil
	}
	return totals[0].Used, totals[0].Accounts, nil
}

// apiAccounts starts a sign-in, or lists the accounts.
func (w *WebUI) apiAccounts(rw http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		d, err := w.accountsView(r.Context())
		if err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(rw, d)
	case http.MethodPost:
		d, err := w.startLogin(r.Context())
		if err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(rw, d)
	default:
		rw.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (w *WebUI) apiAccountsExport(rw http.ResponseWriter, r *http.Request) {
	if w.Export == nil {
		http.Error(rw, "这个网关没有导出", http.StatusNotImplemented)
		return
	}
	var ids []string
	for _, part := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids = append(ids, id)
		}
	}
	out, err := w.Export(r.Context(), ids)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	rw.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	rw.Header().Set("Content-Disposition", `attachment; filename="mmxcode-accounts.jsonl"`)
	rw.WriteHeader(http.StatusOK)
	if err := portability.Write(rw, out); err != nil {
		// 文件已经开始了，写到哪儿算哪儿：头已经发出去了，说不了别的。
		log.Printf("export: %v", err)
	}
}

// startLogin asks the site for a sign-in code.
func (w *WebUI) startLogin(ctx context.Context) (map[string]any, error) {
	d, err := oauth.StartDevice(ctx, w.Mgr.Up, site.AccountURL(site.DeviceCodePath))
	if err != nil {
		return nil, err
	}
	id := fmt.Sprintf("pending_%d", time.Now().UnixNano())
	w.mu.Lock()
	w.pending[id] = &pendingLogin{
		ID: id, UserCode: d.UserCode, URL: d.URL, Device: d, CreatedAt: time.Now(),
	}
	w.mu.Unlock()
	go w.waitLogin(id, d)
	return map[string]any{
		"id": id, "user_code": d.UserCode, "verification_url": d.URL,
	}, nil
}

// waitLogin waits for the sign-in to finish.
func (w *WebUI) waitLogin(id string, d *oauth.Device) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	tok, err := d.Poll(ctx, w.Mgr.Up, site.AccountURL(site.TokenPath))
	if err != nil {
		w.failLogin(id, err.Error())
		return
	}
	now := time.Now()
	acc := store.Account{
		ID:        newAccountID(),
		Status:    store.StatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	// 账户是谁，要问站点本人：令牌里的那个 sub 是猜的，签到和积分
	// 明细要的是真的那个 user id。命令行就是这么做的，这里也一样。
	who, ierr := w.identity(ctx, tok)
	if ierr != nil {
		// 登录成功了，只是读不到账户信息：账号还是建起来，用令牌
		// 自己带着的东西填。
		fmt.Fprintf(os.Stderr, "webui: signed in, but the account's identity could not be read: %v\n", ierr)
	}
	// 名字不给：库里已经有这一行的时候，名字是上次那人自己写的标签，
	// 一次登录不该把它换掉。新账号的名字由库来起（地址、用户 id、令牌
	// 里带的那个 id）。
	acc.UserID = firstNonEmpty(who.RealUserID, tok.Subject)
	acc.Email = who.Email
	// 库里已经有这个站点账号了（多半是批量导入进来的）：改那一行，不再
	// 另起一行——同一个站点账号两行都是活的，轮转会挑到两次。
	acc, err = w.Store.SignIn(ctx, acc, store.Token{
		Access: tok.Access, Refresh: tok.Refresh,
		ExpiresAt: tok.Expires, Subject: tok.Subject,
	})
	if err != nil {
		// 建账号失败要说出来：不然这一次登录就悄悄没了，人只看到
		// 页面在转圈。
		w.failLogin(id, "the account could not be written down: "+err.Error())
		return
	}
	// 刚登进来的账号马上读一次账本：不等调度器那一趟
	// （usage.refresh.scan_every，默认 30 秒），人才看得到它有多少
	// 积分。读不到不算登录失败——账号是进来了的。
	w.refreshUsage(ctx, acc.ID)
	w.mu.Lock()
	delete(w.pending, id)
	w.mu.Unlock()
}

// identity reads who the account is.
//
// The token's own claims are guesses, so the site is asked. A failure
// is not fatal: the sign-in worked, and the caller falls back to what
// the token carries.
func (w *WebUI) identity(ctx context.Context, tok *oauth.Token) (account.Identity, error) {
	if w.Mgr == nil || w.Mgr.Acc == nil {
		return account.Identity{}, errors.New("no account client")
	}
	return w.Mgr.Acc.Identity(ctx, tok.Access, tok.Subject)
}

// failLogin says the sign-in did not work.
//
// The reason is kept on the entry, so that the page can be told why.
// The entry itself goes away after a while: a server that is up for a
// long time must not keep every sign-in it ever had.
//
// The entry is not taken away at once, because the browser has to be
// able to read the reason. The page asks every few seconds, and it
// stops asking once it has the answer.
func (w *WebUI) failLogin(id string, reason string) {
	w.mu.Lock()
	p := w.pending[id]
	if p != nil {
		p.Err = reason
		p.FailedAt = time.Now()
	}
	ttl := w.pendingTTL
	w.mu.Unlock()
	if p == nil {
		return
	}
	time.AfterFunc(ttl, func() {
		w.mu.Lock()
		delete(w.pending, id)
		w.mu.Unlock()
	})
}

// newAccountID makes an id for a new account.
//
// The time alone is not enough: two sign-ins that end in the same
// millisecond get the same id, and the second one is refused by the
// primary key. So the id has a random part too.
func newAccountID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// 没有随机数的时候只能用时间：撞车的机会很小，撞上了也
		// 只是这一次登录白做。
		return fmt.Sprintf("acc_%d", time.Now().UnixMilli())
	}
	return "acc_" + hex.EncodeToString(b)
}

// firstNonEmpty gives the first value that is not empty.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// apiPoll says how a sign-in is going.
func (w *WebUI) apiPoll(rw http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	// The reason is read under the lock and copied out of it. It is
	// written under the same lock, and reading it outside would read
	// half of one string and half of another.
	w.mu.Lock()
	p := w.pending[body.ID]
	reason := ""
	if p != nil {
		reason = p.Err
	}
	w.mu.Unlock()
	if reason != "" {
		writeJSON(rw, map[string]any{"error": reason})
		return
	}
	if p == nil {
		writeJSON(rw, map[string]any{"done": true})
		return
	}
	writeJSON(rw, map[string]any{"done": false})
}

// apiUsageRefresh reads every account's credits now.
//
// 页面上那些数是上一次读数时的数。这一趟是现读的：不等调度器，也不
// 等下一次。读不到的账号要说得出来，人才知道去看哪一个。正在被别的
// 那一趟读着的账号被跳过了 —— 跳过的也要说得出来。
func (w *WebUI) apiUsageRefresh(rw http.ResponseWriter, r *http.Request) {
	res, err := w.Mgr.RefreshAllUsage(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	for _, reason := range res.Reasons {
		log.Printf("usage: %s", reason)
	}
	if res.Skipped > 0 {
		log.Printf("usage: %d account(s) are being read by another round and were skipped", res.Skipped)
	}
	writeJSON(rw, map[string]any{
		"refreshed": res.Refreshed,
		"failed":    res.Failed,
		"skipped":   res.Skipped,
		"reasons":   res.Reasons,
	})
}

// apiUsage gives the credits summary.
func (w *WebUI) apiUsage(rw http.ResponseWriter, r *http.Request) {
	snaps, err := w.Store.LatestUsageSnapshots(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	accounts, err := w.Store.ListAccounts(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	s := usage.Aggregate(snaps, accounts, time.Now())
	writeJSON(rw, s)
}

// apiUsageDay gives one day's consumption, account by account.
//
// 它是折线图上点一天的那一下：图上看得见那天用掉了多少，看不见是哪些号
// 用的。这个门就是补上那一半的。
func (w *WebUI) apiUsageDay(rw http.ResponseWriter, r *http.Request) {
	day := strings.TrimSpace(r.URL.Query().Get("day"))
	if day == "" {
		http.Error(rw, "the day is missing", http.StatusBadRequest)
		return
	}
	rows, err := w.Store.UsageDailyAccounts(r.Context(), day)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	accounts, err := w.Store.ListAccounts(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	names := map[string]string{}
	for _, a := range accounts {
		name := a.Email
		if name == "" {
			name = a.Name
		}
		names[a.ID] = name
	}
	out := make([]map[string]any, 0, len(rows))
	total := 0.0
	for _, row := range rows {
		total += row.Used
		out = append(out, map[string]any{
			"id": row.AccountID, "name": names[row.AccountID], "used": row.Used,
		})
	}
	writeJSON(rw, map[string]any{"day": day, "used": total, "accounts": out})
}

// apiEgress gives the outlets and their health.
func (w *WebUI) apiEgress(rw http.ResponseWriter, r *http.Request) {
	d, err := w.egressView(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, d)
}

// apiProxyGroups reads and writes the outlet groups.
//
// 组在库里，页面上能改：建一个、改一个、删一个。删掉的组，指着它的账号
// 回到全局组去。
func (w *WebUI) apiProxyGroups(rw http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.apiProxyGroupsList(rw, r)
	case http.MethodPost:
		w.apiProxyGroupsSave(rw, r)
	case http.MethodDelete:
		w.apiProxyGroupsDelete(rw, r)
	default:
		rw.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// apiProxyGroupsList gives the groups.
//
// The addresses go out without their credentials: the credentials are a
// secret, and the page has no use for them (it sends an address back
// unchanged and the store keeps the one with the credentials in it).
func (w *WebUI) apiProxyGroupsList(rw http.ResponseWriter, r *http.Request) {
	groups, err := w.Store.ListProxyGroups(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	counts, err := w.Store.AccountGroups(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	out := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		shown := make([]string, 0, len(g.URLs))
		for _, u := range g.URLs {
			shown = append(shown, egress.Redacted(u))
		}
		out = append(out, map[string]any{
			"name":     g.Name,
			"global":   g.Name == store.GlobalGroup,
			"urls":     shown,
			"accounts": counts[g.Name],
		})
	}
	writeJSON(rw, map[string]any{"groups": out})
}

// apiProxyGroupsSave makes a group or changes it.
//
// 名字是组的身份：这个名字已经有了，就是改它的地址。
func (w *WebUI) apiProxyGroupsSave(rw http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string   `json:"name"`
		URLs []string `json:"urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(rw, err.Error(), http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		http.Error(rw, "the group has no name", http.StatusBadRequest)
		return
	}
	// 页面显示的是去掉凭据的地址，送回来的也是去了凭据的：没改过的那
	// 几条，存回去的是带凭据的那一个。
	var stored []string
	if old, err := w.Store.GetProxyGroup(r.Context(), name); err == nil {
		stored = old.URLs
	}
	urls := mergeAddresses(body.URLs, stored)
	now := time.Now()
	if err := w.Store.SaveProxyGroup(r.Context(), store.ProxyGroup{
		Name: name, URLs: urls, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	// 解析器得马上知道：网关下一次挑地址就该按新的来。
	if err := w.Mgr.RefreshOutlets(r.Context()); err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, map[string]any{"ok": true})
}

// apiProxyGroupsDelete takes a group away.
func (w *WebUI) apiProxyGroupsDelete(rw http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		http.Error(rw, "the group has no name", http.StatusBadRequest)
		return
	}
	back, err := w.Store.DeleteProxyGroup(r.Context(), name)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(rw, "no such group: "+name, http.StatusNotFound)
			return
		}
		http.Error(rw, err.Error(), http.StatusBadRequest)
		return
	}
	_ = w.Mgr.RefreshOutlets(r.Context())
	writeJSON(rw, map[string]any{"ok": true, "back": back})
}

// mergeAddresses puts the credentials back into the addresses that were
// not really changed.
//
// 页面显示的是去掉凭据的地址（凭据是秘密），送回来的也是去了凭据的。
// 没改过的那几条，存回去的是带凭据的那一个 —— 否则改一下别的地址就把凭
// 据抹了。
func mergeAddresses(shown, stored []string) []string {
	used := make([]bool, len(stored))
	out := make([]string, 0, len(shown))
	for _, s := range shown {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		matched := false
		for i, old := range stored {
			if used[i] {
				continue
			}
			if s == egress.Redacted(old) {
				out = append(out, old)
				used[i] = true
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, s)
		}
	}
	return out
}

// apiEgressTest tests one outlet now.
func (w *WebUI) apiEgressTest(rw http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	url, ok := w.outletURL(r.Context(), body.URL)
	if !ok {
		http.Error(rw, "no such outlet", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	err := w.Mgr.Egress.Check(ctx, url, "https://agent.minimax.io/")
	ok2 := err == nil
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	_ = w.Store.SetEgressHealth(r.Context(), url, ok2, msg)
	writeJSON(rw, map[string]any{"ok": ok2, "error": msg})
}

// outletURL finds the address behind the one the page shows.
//
// 页面显示的是去掉凭据的地址（凭据是秘密，不能露在页面上），那个地址发
// 回来的时候也是去了凭据的。它得对上真的那个地址才测得动。
func (w *WebUI) outletURL(ctx context.Context, shown string) (string, bool) {
	accounts, err := w.Store.ListAccounts(ctx)
	if err != nil {
		return "", false
	}
	groups, err := w.Store.ListProxyGroups(ctx)
	if err != nil {
		return "", false
	}
	gm := egress.GroupsWithDefault(egress.GroupMap(groups), w.Cfg.Proxy.Default)
	for _, o := range egress.Outlets(accounts, gm) {
		if egress.Redacted(o.URL) == shown {
			return o.URL, true
		}
	}
	return "", false
}

// apiAccount handles one account: patch, delete, usage, check-in.
func (w *WebUI) apiAccount(rw http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/accounts/")
	parts := strings.Split(rest, "/")
	id := parts[0]
	if id == "" {
		http.NotFound(rw, r)
		return
	}
	if len(parts) == 2 {
		switch parts[1] {
		case "checkin":
			w.apiCheckin(rw, r, id)
			return
		case "usage":
			w.apiAccountUsage(rw, r, id)
			return
		}
		http.NotFound(rw, r)
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var body struct {
			Name       *string `json:"name"`
			ProxyURL   *string `json:"proxy_url"`
			ProxyGroup *string `json:"proxy_group"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		a, err := w.Store.GetAccount(r.Context(), id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				http.Error(rw, "no such account: "+id, http.StatusNotFound)
				return
			}
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		if body.ProxyURL != nil && body.ProxyGroup != nil {
			// 地址和组是二选一：账号只有一条出口。
			http.Error(rw, "the outlet is an address or a group, not both", http.StatusBadRequest)
			return
		}
		if body.ProxyURL != nil {
			// The page shows the address without its credentials, so
			// the address that comes back unchanged is the one that
			// is stored, and not the redacted one. An address the
			// user really changed is written as it is.
			shown := egress.Redacted(a.ProxyURL)
			if *body.ProxyURL != shown || shown == a.ProxyURL {
				a.ProxyURL = *body.ProxyURL
			}
			// 给了地址，组就清掉：账号只有一条出口。
			a.ProxyGroup = ""
		}
		if body.ProxyGroup != nil {
			a.ProxyGroup = strings.TrimSpace(*body.ProxyGroup)
			a.ProxyURL = ""
		}
		// 名字和出口分开写。整行写回去会把别的写者在这中间改的东西抹掉：
		// 管理器刚写下的登出，会被这一次改名字抹回 active。
		if body.Name != nil && *body.Name != a.Name {
			if err := w.Store.SetAccountName(r.Context(), a.ID, *body.Name, time.Now()); err != nil {
				http.Error(rw, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if body.ProxyURL != nil || body.ProxyGroup != nil {
			if err := w.Store.SetAccountOutlet(r.Context(), a.ID, a.ProxyURL, a.ProxyGroup, time.Now()); err != nil {
				http.Error(rw, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		writeJSON(rw, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := w.Store.DeleteAccount(r.Context(), id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				http.Error(rw, "no such account: "+id, http.StatusNotFound)
				return
			}
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	default:
		rw.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// apiCheckin claims one account's credits.
func (w *WebUI) apiCheckin(rw http.ResponseWriter, r *http.Request, id string) {
	out, err := w.Mgr.Checkin(r.Context(), id)
	if err != nil {
		// 502 的意思只是「这一趟没走通」。为什么没走通要留下：只看那个
		// 502 是什么也看不出来，日志里有一句才查得动。
		fmt.Printf("checkin %s: %v\n", id, err)
		http.Error(rw, err.Error(), http.StatusBadGateway)
		return
	}
	// 签到给的积分是账本池里的：读完这一账号的额度，卡上的余额才是
	// 签到之后的数。人在等，所以只读这一个。
	round := usage.NewRound(w.Store, w.Mgr, w.Mgr.HotAccounts, w.Cfg)
	if _, err := round.Settle(r.Context(), id); err != nil {
		fmt.Printf("checkin %s: the credits could not be read: %v\n", id, err)
	}
	// 站点不认这个号，签到就没成；这个号多半也已经签出去了（重登那一页
	// 收的就是这种号）。页面得知道这两件事：表格里那一格的状态要改，
	// 人也要知道要去重登页把这个号登回去。
	signedOut := false
	if a, err := w.Store.GetAccount(r.Context(), id); err == nil {
		signedOut = a.Status == store.StatusSignedOut
	}
	writeJSON(rw, map[string]any{
		"outcome": out.Outcome, "credit": out.Credit,
		"streak": out.Streak, "message": out.Message,
		"refused": out.Refused, "signed_out": signedOut,
	})
}

// apiCheckinAll starts a catch-up pass, or says how the one that is
// going on is doing.
//
// POST 起一趟，GET 问一问现在到哪儿了。
//
// 一趟要签的号可能有几百个，跑一分多钟 —— 它是后台的活儿，回答不等它。
// 已经有一趟在跑的时候不再起一趟：同一个号签两次，站点拒一次是白花一
// 次调用。
func (w *WebUI) apiCheckinAll(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(rw, w.checkin.state())
		return
	}
	if w.CheckinAll == nil {
		http.Error(rw, "这个网关没有补签", http.StatusNotImplemented)
		return
	}
	// 一趟要签几个号：名单是现读的（今天还没签的那些）。它跟那一趟
	// 读的是同一份，所以数字是对得上的。
	total := 0
	if accounts, err := w.Store.AccountsWithoutCheckin(r.Context(), w.Store.Today()); err == nil {
		total = len(accounts)
	}
	if !w.checkin.begin(total) {
		http.Error(rw, "已经有一趟补签在跑了", http.StatusConflict)
		return
	}
	ctx := w.Context
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		defer w.checkin.end()
		w.CheckinAll(ctx, func(s CheckinStep) { w.checkin.step(s) })
	}()
	writeJSON(rw, w.checkin.state())
}

// apiAccountUsage gives one account's credits.
func (w *WebUI) apiAccountUsage(rw http.ResponseWriter, r *http.Request, id string) {
	snap, err := w.Mgr.RefreshUsage(r.Context(), id)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(rw, snap)
}

// apiSessions gives the session bindings.
func (w *WebUI) apiSessions(rw http.ResponseWriter, r *http.Request) {
	writeJSON(rw, map[string]any{"sessions": []any{}})
}

// apiEvents pushes the state changes as they happen.
func (w *WebUI) apiEvents(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "text/event-stream")
	rw.Header().Set("Cache-Control", "no-cache")
	rw.WriteHeader(http.StatusOK)
	f, ok := rw.(http.Flusher)
	if !ok {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			fmt.Fprint(rw, ": ping\n\n")
			f.Flush()
		}
	}
}

// writeJSON writes a JSON answer.
func writeJSON(rw http.ResponseWriter, v any) {
	writeJSONStatus(rw, http.StatusOK, v)
}

// writeJSONStatus writes a JSON answer with a status code.
//
// The header is set before the status is written: after WriteHeader the
// header map is frozen, and a Content-Type set afterwards never reaches
// the client. Go sniffs the body instead and says text/plain, and the
// page's script then cannot read the answer — it reads nothing, and the
// upload looks like it failed even though it went through.
func writeJSONStatus(rw http.ResponseWriter, status int, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(status)
	json.NewEncoder(rw).Encode(v)
}

// maxImportBytes is how big an uploaded list may be.
//
// 一行一个账号，八兆字节已经是很长的一份清单了。
const maxImportBytes = 8 << 20

// wholeReason gives the reason a run failed as a whole.
//
// 整趟没成的时候，结果里有一行是整趟的（whole），它说的就是这一趟为什
// 么没成。那一行不是账号：失败的账号数是零，可这一趟确实没成，得说。
func wholeReason(results string) string {
	if strings.TrimSpace(results) == "" {
		return ""
	}
	var list []provision.Result
	if err := json.Unmarshal([]byte(results), &list); err != nil {
		return ""
	}
	for _, r := range list {
		if r.Whole {
			return r.Message
		}
	}
	return ""
}

// apiImport takes a list of accounts and brings them in.
//
// 两种交法，交的是同一份清单（每行 邮箱|密码）：
//
//   - 上传一个文件（multipart 的 file 那一栏）
//   - 贴一段清单（JSON 的 {"list": "…"}）
//
// The work goes on in the background, and the answer says which run to
// watch.
//
// The list is read into memory and thrown away afterwards: it holds
// passwords in the clear, and it must not land on the disk.
//
// 配了 key 也不关这个口子了：那把 key 就是后台登录的那把，能进来的人
// 就是管这个网关的人。明文密码走不走内网，是他自己的选择。
func (w *WebUI) apiImport(rw http.ResponseWriter, r *http.Request) {
	if w.Import == nil {
		http.Error(rw, "这个网关没有批量导入", http.StatusNotImplemented)
		return
	}
	var (
		entries []portability.Record
		bad     []portability.BadLine
	)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		// 贴过来的一段清单。
		var body struct {
			List string `json:"list"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(rw, "这个请求不是一段清单", http.StatusBadRequest)
			return
		}
		if n := countLines(body.List); n > maxImportTextLines {
			http.Error(rw, fmt.Sprintf("这段清单有 %d 行，最多 %d 行", n, maxImportTextLines),
				http.StatusBadRequest)
			return
		}
		entries, bad = portability.Read(strings.NewReader(body.List))
	} else {
		// 上传的一个文件。
		//
		// The request has a size limit, and the memory that
		// ParseMultipartForm is given is bigger than it: the list
		// therefore never reaches a temporary file, it stays in
		// memory.
		r.Body = http.MaxBytesReader(rw, r.Body, maxImportBytes)
		if err := r.ParseMultipartForm(maxImportBytes * 2); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(rw, "这个清单太大了", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(rw, "这个请求不是文件上传", http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(rw, "没有文件", http.StatusBadRequest)
			return
		}
		defer file.Close()
		entries, bad = portability.Read(file)
	}
	for _, b := range bad {
		// 坏行的那句话里没有密码：清单的解析器把密码摘掉了。
		if b.Line > 0 {
			log.Printf("import: 第 %d 行：%s", b.Line, b.Reason)
			continue
		}
		// 第 0 行是整个文件的话：magpie 的那个文件里没有要找的
		// provider 的时候就是这一条。
		log.Printf("import: %s", b.Reason)
	}
	if len(entries) == 0 {
		msg := "清单里没有能用的账号"
		for _, b := range bad {
			if b.Line == 0 && b.Reason != "" {
				// 整个文件的话得给出去：不然人只看见「没有能用的
				// 账号」，不知道是文件不对还是里面真的没有。
				msg = b.Reason
				break
			}
		}
		http.Error(rw, msg, http.StatusBadRequest)
		return
	}
	runID := newImportRunID()
	now := time.Now()
	if err := w.Store.CreateImportRun(r.Context(), store.ImportRun{
		ID: runID, Source: "web", StartedAt: now, Total: len(entries),
	}); err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	go w.runImport(runID, entries)
	// 202：导入在后台跑着，这个回答只说这一次导入的号。
	writeJSONStatus(rw, http.StatusAccepted, map[string]any{"id": runID})
}

// maxImportTextLines is how many lines a pasted list may have.
//
// 贴的那一段是给人手写的那一份：一百行够写一百个账号，再多就该上传一
// 个文件了。上传的那一份是批量那一份，它自己的大小上限是
// maxImportBytes，行数不管。
const maxImportTextLines = 100

// countLines counts the lines of a pasted list.
//
// 末尾那几个空行不算：粘贴的时候多带一个换行是常事，那不该把一行算
// 成两行。
func countLines(text string) int {
	text = strings.TrimRight(text, "\r\n")
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// newImportRunID makes the name of one import run.
//
// 时间还不够：两次上传可能落在同一毫秒里，那样的第二个会被主键挡下。
func newImportRunID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("run_%d", time.Now().UnixMilli())
	}
	return fmt.Sprintf("run_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(b))
}

// runImport brings a batch in and writes down what came of it.
//
// A run that fails as a whole says why, in two places: in the log, and
// in the results the page shows. The run has no column of its own for
// it, so the reason goes in as a row of its own — otherwise the page
// says only "failed 1" and the operator never learns that the key was
// wrong.
//
// 那一行不是账号，所以它不算进失败的账号数里：一个账号都没处理的这一趟，
// 失败的账号数是零。整趟为什么没成，由那一行自己说。
func (w *WebUI) runImport(runID string, entries []portability.Record) {
	ctx := context.Background()
	results, err := w.Import(ctx, entries)
	if err != nil {
		log.Printf("import %s: %v", runID, err)
		results = append(results, provision.Result{
			Email:   "（整趟）",
			OK:      false,
			Whole:   true,
			Stage:   stageOf(err),
			Message: "整趟导入没能完成：" + err.Error(),
		})
	}
	ok := 0
	failed := 0
	for _, r := range results {
		switch {
		case r.OK:
			ok++
			// 刚进来的账号马上读一次账本：不等调度器那一趟（15 分
			// 钟），人才看得到它有多少积分。
			w.refreshUsage(ctx, r.AccountID)
		case !r.Whole:
			// 整趟没成的那一行不是账号：它不算进失败的账号数里。
			failed++
		}
	}
	if err := w.Store.FinishImportRun(ctx, runID, time.Now(), ok, failed, provision.ResultsJSON(results)); err != nil {
		log.Printf("import %s: %v", runID, err)
	}
}

// refreshUsage reads one account's credits now.
//
// 读不到不算导入失败：账号是进来了的，账本读不到是另一件事。它要
// 记下来，别让它悄悄没掉。
func (w *WebUI) refreshUsage(ctx context.Context, accountID string) {
	if w.Mgr == nil || accountID == "" {
		return
	}
	if _, err := w.Mgr.RefreshUsage(ctx, accountID); err != nil {
		log.Printf("import: %s 的积分读不到：%v", accountID, err)
	}
}

// stageOf says where an import failed, when it says.
//
// 整趟失败的时候，失败在哪儿也是话的一部分：错在哪一步，人要看得见。
func stageOf(err error) provision.Stage {
	var pe *provision.Error
	if errors.As(err, &pe) {
		return pe.Stage
	}
	return ""
}

// apiRelogin signs the accounts that are signed out in again.
//
// GET lists the accounts that have to be signed in again; POST does the
// signing in.
//
// 理由要带回去：只说「失败 2」，人得自己去一个一个看是哪个账号、为什么。
// 这一趟根本没跑的时候也要说，不能让它看着像「没什么要登的」。
func (w *WebUI) apiRelogin(rw http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.apiReloginList(rw, r)
		return
	}
	if w.Relogin == nil {
		http.Error(rw, "这个网关没有重登", http.StatusNotImplemented)
		return
	}
	res, err := w.Relogin(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, map[string]any{
		"fixed":   res.Fixed,
		"failed":  res.Failed,
		"reasons": res.Reasons,
	})
}

// apiReloginOne signs one account in again.
//
// 登回去的是哪一个，页面上要说得出来：账号的名字和它为什么断了，都
// 一起带回去。登不回去也是同一件事 —— 说的是哪一个、为什么。
func (w *WebUI) apiReloginOne(rw http.ResponseWriter, r *http.Request) {
	if w.ReloginOne == nil {
		http.Error(rw, "这个网关没有重登", http.StatusNotImplemented)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/relogin/")
	if id == "" {
		http.Error(rw, "没有说清楚是哪一个账号", http.StatusBadRequest)
		return
	}
	if err := w.ReloginOne(r.Context(), id); err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, map[string]any{"id": id, "ok": true})
}

// apiImportRun says how one batch import is going.
func (w *WebUI) apiImportRun(rw http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/import/")
	run, err := w.Store.GetImportRun(r.Context(), id)
	if err != nil {
		http.Error(rw, "没有这一次导入", http.StatusNotFound)
		return
	}
	writeJSON(rw, map[string]any{
		"id":          run.ID,
		"source":      run.Source,
		"total":       run.Total,
		"ok":          run.OK,
		"failed":      run.Failed,
		"results":     run.Results,
		"finished_at": !run.FinishedAt.IsZero(),
	})
}

// loginWhy says why the account has to be signed in again, in words a
// person reads.
//
// 「签出」和「链断了」是两回事：前者是站点明说的，后者是我们猜的
// （答案丢了，站点可能已经用掉了那个令牌）。两件事的治法一样，都是
// 登回去，所以它们站在同一张表上 —— 但人得知道是哪一种。
func loginWhy(a store.Account) string {
	if a.Status == store.StatusSignedOut {
		return "已登出"
	}
	return "链断了"
}
