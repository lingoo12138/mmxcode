package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/egress"
	"github.com/lingoo12138/mmxcode/internal/manager"
	"github.com/lingoo12138/mmxcode/internal/provision"
	"github.com/lingoo12138/mmxcode/internal/store"
	"github.com/lingoo12138/mmxcode/internal/usage"
)

// The console's views.
//
// The console is a single-page app: it asks for these and draws them. Every
// field here is named in lower_snake_case, and nothing that is a secret
// (a password, a cookie, a token, the credentials in an outlet address)
// is in any of them.

// accountView is one account as the console shows it.
type accountView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// Status is the stored status: active, signed_out or error.
	Status string `json:"status"`
	// StatusRank orders the rows the way a person reads them: the
	// working ones first, then the signed-out ones, then the ones in
	// error.
	StatusRank int `json:"status_rank"`
	// State is the status in words a person reads. It is not always the
	// status: a dead refresh chain is an error, but saying so hides
	// that only a sign-in can mend it.
	State string `json:"state"`
	// NeedsLogin says whether this account has to be signed in again:
	// the action for it lives on the relogin page.
	NeedsLogin bool `json:"needs_login"`
	// LastError is why it failed the last time. An account in error or
	// signed out without this says nothing about what to do.
	LastError    string  `json:"last_error"`
	ProxyURL     string  `json:"proxy_url"`
	ProxyGroup   string  `json:"proxy_group"`
	HasAmounts   bool    `json:"has_amounts"`
	Granted      float64 `json:"granted"`
	Remaining    float64 `json:"remaining"`
	Pct          float64 `json:"pct"`
	Bar          string  `json:"bar"`
	Plan         string  `json:"plan"`
	WindowsError string  `json:"windows_error"`
	// WindowSummary is the plan's windows on one line.
	WindowSummary string `json:"window_summary"`
	// WindowModel and WindowUsed are the window closest to running out.
	WindowModel string  `json:"window_model"`
	WindowUsed  float64 `json:"window_used"`
	HasWindow   bool    `json:"has_window"`
	CheckedIn   bool    `json:"checked_in"`
	Streak      int     `json:"streak"`
}

// groupView is one outlet group as the account page's picker shows it.
type groupView struct {
	Name   string `json:"name"`
	Global bool   `json:"global"`
	Count  int    `json:"count"`
}

// accountsView is what the accounts page is drawn from.
type accountsView struct {
	Accounts       []accountView `json:"accounts"`
	Groups         []groupView   `json:"groups"`
	TotalCount     int           `json:"total_count"`
	ActiveCount    int           `json:"active_count"`
	SignedOutCount int           `json:"signed_out_count"`
	ErrorCount     int           `json:"error_count"`
}

// accountsView builds the accounts page's data.
//
// Everything is read once: the accounts, each account's newest reading
// (which carries the plan's windows too) and the day's check-ins. A
// thousand accounts used to be four thousand queries here; they are four.
func (w *WebUI) accountsView(ctx context.Context) (accountsView, error) {
	var out accountsView
	accounts, err := w.Store.ListAccounts(ctx)
	if err != nil {
		return out, err
	}
	groups, err := w.Store.ListProxyGroups(ctx)
	if err != nil {
		return out, err
	}
	snaps, err := w.Store.LatestUsageSnapshots(ctx)
	if err != nil {
		return out, err
	}
	streaks, err := w.Store.DayCheckinStreaks(ctx, w.Store.Today())
	if err != nil {
		return out, err
	}
	byAccount := make(map[string]store.UsageSnapshot, len(snaps))
	for _, s := range snaps {
		byAccount[s.AccountID] = s
	}
	out.Accounts = make([]accountView, 0, len(accounts))
	for _, a := range accounts {
		snap := byAccount[a.ID]
		switch a.Status {
		case store.StatusActive:
			out.ActiveCount++
		case store.StatusSignedOut:
			out.SignedOutCount++
		default:
			out.ErrorCount++
		}
		// 额度还剩多少，是那个账号还能用多久的意思。摆成一条量表，
		// 扫一眼就知道谁快见底了。
		pct, bar := meter(snap)
		summary, model, used, hasWindow := summarizeWindows(windowsOf(snap))
		streak, checkedIn := streaks[a.ID]
		out.Accounts = append(out.Accounts, accountView{
			ID: a.ID, Name: a.Name, Email: a.Email,
			Status: a.Status, StatusRank: statusRank(a.Status), State: stateWord(a),
			NeedsLogin: manager.NeedsLogin(a), LastError: a.LastError,
			// 出口的地址是去掉凭据的那一条：凭据是秘密，不上页面。
			ProxyURL: egress.Redacted(a.ProxyURL), ProxyGroup: a.ProxyGroup,
			HasAmounts: snap.HasAmounts, Granted: snap.Granted, Remaining: snap.Remaining,
			Pct: pct, Bar: bar, Plan: snap.Plan, WindowsError: snap.WindowsError,
			WindowSummary: summary, WindowModel: model, WindowUsed: used, HasWindow: hasWindow,
			CheckedIn: checkedIn, Streak: streak,
		})
	}
	out.Groups = make([]groupView, 0, len(groups))
	for _, g := range groups {
		out.Groups = append(out.Groups, groupView{
			Name: g.Name, Global: g.Name == store.GlobalGroup, Count: len(g.URLs),
		})
	}
	out.TotalCount = len(accounts)
	return out, nil
}

// meter says how much of what was granted is left, and how that reads.
//
// The bar is the word for it: "bad" when nothing is left, "warn" under a
// fifth. The page shows a number; the bar says whether the number is a
// good one.
func meter(snap store.UsageSnapshot) (float64, string) {
	if snap.Granted <= 0 {
		return 0, ""
	}
	pct := snap.Remaining / snap.Granted * 100
	switch {
	case pct <= 0:
		return pct, "bad"
	case pct < 20:
		return pct, "warn"
	}
	return pct, ""
}

// windowsOf gives the plan's windows as the newest reading has them.
//
// It is what manager.LatestWindows reads, taken from the reading this
// view already holds: an account whose plan could not be read has no
// windows, and that is not an error here.
func windowsOf(snap store.UsageSnapshot) []account.Window {
	if snap.WindowsError != "" || snap.WindowsJSON == "" {
		return nil
	}
	var ws []account.Window
	if err := json.Unmarshal([]byte(snap.WindowsJSON), &ws); err != nil {
		return nil
	}
	return ws
}

// summarizeWindows gives the one-line summary of the windows, and the
// window that is closest to running out.
//
// The table shows one window: the one used most. All of them would be
// three lines, and the rows would stop lining up.
func summarizeWindows(ws []account.Window) (summary, model string, used float64, ok bool) {
	if len(ws) == 0 {
		return "", "", 0, false
	}
	parts := make([]string, 0, len(ws))
	top := ws[0]
	for _, x := range ws {
		if x.Unlimited {
			parts = append(parts, x.ModelName+" 不限")
			continue
		}
		parts = append(parts, x.ModelName+" "+strconv.FormatFloat(x.Used, 'f', 0, 64)+"%")
		if x.Used > top.Used {
			top = x
		}
	}
	return strings.Join(parts, " · "), top.ModelName, top.Used, true
}

// attentionView is one account that needs a hand, on the front page.
type attentionView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	NeedsLogin bool   `json:"needs_login"`
	State      string `json:"state"`
}

// outletView is one outlet that is in use, with its health.
type outletView struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	OK   bool   `json:"ok"`
	// Checked says whether it was ever tested. An outlet nobody
	// tested is not a broken one.
	Checked bool   `json:"checked"`
	Error   string `json:"error"`
}

// importBriefView is one recent import on the front page.
type importBriefView struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	StartedAt time.Time `json:"started_at"`
	OK        int       `json:"ok"`
	Failed    int       `json:"failed"`
}

// overviewView is what the front page is drawn from.
//
// The front page is "how the gateway looks now": how many accounts are
// standing, how many credits are left, and what has gone wrong. Somebody
// reading it is looking for what needs a hand, so everything that needs
// one is on this page.
type overviewView struct {
	Total          int               `json:"total"`
	Active         int               `json:"active"`
	SignedOut      int               `json:"signed_out"`
	Errored        int               `json:"errored"`
	Attention      []attentionView   `json:"attention"`
	AttentionCount int               `json:"attention_count"`
	Remaining      float64           `json:"remaining"`
	Granted        float64           `json:"granted"`
	Consumed       float64           `json:"consumed"`
	Readings       int               `json:"readings"`
	Unread         int               `json:"unread"`
	Unavailable    int               `json:"unavailable"`
	Expired        int               `json:"expired"`
	UpdatedAt      time.Time         `json:"updated_at"`
	CheckedToday   int               `json:"checked_today"`
	Waiting        int               `json:"waiting"`
	UsedToday      float64           `json:"used_today"`
	TodayAccounts  int               `json:"today_accounts"`
	Egress         []outletView      `json:"egress"`
	EgressOK       int               `json:"egress_ok"`
	EgressUntested int               `json:"egress_untested"`
	KeysLive       int               `json:"keys_live"`
	KeysRevoked    int               `json:"keys_revoked"`
	Runs           []importBriefView `json:"runs"`
	// HasKeys says whether the gateway has a key configured: only then
	// is there a sign-in and a sign-out to do.
	HasKeys bool `json:"has_keys"`
}

// maxAttention is how many accounts needing a hand the front page lists.
// The count beside it says how many there are in all.
const maxAttention = 8

func (w *WebUI) overviewView(ctx context.Context) (overviewView, error) {
	var out overviewView
	accounts, err := w.Store.ListAccounts(ctx)
	if err != nil {
		return out, err
	}
	snaps, err := w.Store.LatestUsageSnapshots(ctx)
	if err != nil {
		return out, err
	}
	summary := usage.Aggregate(snaps, accounts, time.Now())

	// 账号按状态分。active 以外的都要人来管：签出的要重登，出错的要
	// 看它为什么错。
	out.Attention = make([]attentionView, 0, maxAttention)
	for _, a := range accounts {
		switch a.Status {
		case store.StatusActive:
			out.Active++
		case store.StatusSignedOut:
			out.SignedOut++
		default:
			out.Errored++
		}
		if a.Status == store.StatusActive {
			continue
		}
		out.AttentionCount++
		if len(out.Attention) >= maxAttention {
			continue
		}
		out.Attention = append(out.Attention, attentionView{
			ID: a.ID, Name: a.Name, Email: a.Email, Status: a.Status, Error: a.LastError,
			NeedsLogin: manager.NeedsLogin(a), State: stateWord(a),
		})
	}
	out.Total = len(accounts)

	// 今天签到的号。签到那一趟只签 active 的号，所以分母是 active。
	checkedToday, err := w.Store.CountDayCheckins(ctx, w.Store.Today())
	if err != nil {
		return out, err
	}
	out.CheckedToday = checkedToday
	out.Waiting = out.Active - checkedToday

	// 今天用掉多少积分：账本上的累计数跟昨天那次读数比出来的那一截。
	out.UsedToday, out.TodayAccounts, err = w.usedToday(ctx)
	if err != nil {
		return out, err
	}

	// 出口：在用的那些，健康的和没测过的分开数。
	out.Egress, err = w.outlets(ctx)
	if err != nil {
		return out, err
	}
	for _, o := range out.Egress {
		switch {
		case o.OK:
			out.EgressOK++
		case !o.Checked:
			out.EgressUntested++
		}
	}

	// 聊天用的 key：能用的和撤销了的分开数。
	keys, err := w.Store.ListAPIKeys(ctx)
	if err != nil {
		return out, err
	}
	for _, k := range keys {
		if k.Revoked() {
			out.KeysRevoked++
		} else {
			out.KeysLive++
		}
	}

	// 最近的导入：给人看「刚才那一趟成了几个」。
	runs, err := w.Store.ListImportRuns(ctx, 5)
	if err != nil {
		return out, err
	}
	out.Runs = make([]importBriefView, 0, len(runs))
	for _, r := range runs {
		out.Runs = append(out.Runs, importBriefView{
			ID: r.ID, Source: r.Source, StartedAt: r.StartedAt, OK: r.OK, Failed: r.Failed,
		})
	}

	out.Remaining = summary.TotalRemaining
	out.Granted = summary.TotalGranted
	out.Consumed = summary.TotalConsumed
	out.Readings = summary.Readings
	out.Unread = summary.AccountsUnread
	out.Unavailable = summary.AccountsUnavailable
	out.Expired = summary.AccountsExpired
	out.UpdatedAt = summary.UpdatedAt
	out.HasKeys = len(w.Cfg.Server.APIKeys) > 0
	return out, nil
}

// outlets gives the outlets that are in use, with their health.
//
// It lists the ones that are in use: the global default, and the
// addresses the accounts wrote for themselves. Listing an address nobody
// goes through says nothing — "available" would mean nothing.
func (w *WebUI) outlets(ctx context.Context) ([]outletView, error) {
	health, err := w.Store.EgressHealth(ctx)
	if err != nil {
		return nil, err
	}
	byURL := make(map[string]store.EgressHealth, len(health))
	for _, h := range health {
		byURL[h.URL] = h
	}
	accounts, err := w.Store.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := w.Store.ListProxyGroups(ctx)
	if err != nil {
		return nil, err
	}
	// 库里还没有全局组的时候，配置里那个全局默认就是全局组。
	gm := egress.GroupsWithDefault(egress.GroupMap(groups), w.Cfg.Proxy.Default)
	list := egress.Outlets(accounts, gm)
	out := make([]outletView, 0, len(list))
	for _, o := range list {
		h, checked := byURL[o.URL]
		out = append(out, outletView{
			Name: o.Name, URL: egress.Redacted(o.URL),
			OK: checked && h.OK, Checked: checked, Error: h.Error,
		})
	}
	return out, nil
}

// egressGroupView is one outlet group as the egress page shows it.
type egressGroupView struct {
	Name   string `json:"name"`
	Global bool   `json:"global"`
	Count  int    `json:"count"`
	// Addrs are the addresses without their credentials: what the group
	// goes through is on the page, so nobody has to open the editor to
	// find out.
	Addrs []string `json:"addrs"`
	// Accounts is how many accounts are pointed at the group.
	Accounts int `json:"accounts"`
}

// egressView is what the egress page is drawn from.
type egressView struct {
	Groups  []egressGroupView `json:"groups"`
	Outlets []outletView      `json:"outlets"`
}

func (w *WebUI) egressView(ctx context.Context) (egressView, error) {
	var out egressView
	groups, err := w.Store.ListProxyGroups(ctx)
	if err != nil {
		return out, err
	}
	counts, err := w.Store.AccountGroups(ctx)
	if err != nil {
		return out, err
	}
	out.Groups = make([]egressGroupView, 0, len(groups))
	for _, g := range groups {
		addrs := make([]string, 0, len(g.URLs))
		for _, u := range g.URLs {
			addrs = append(addrs, egress.Redacted(u))
		}
		out.Groups = append(out.Groups, egressGroupView{
			Name: g.Name, Global: g.Name == store.GlobalGroup, Count: len(g.URLs),
			Addrs: addrs, Accounts: counts[g.Name],
		})
	}
	out.Outlets, err = w.outlets(ctx)
	if err != nil {
		return out, err
	}
	return out, nil
}

// usageDayPoint is one day of the ledger.
type usageDayPoint struct {
	Day      string  `json:"day"`
	Used     float64 `json:"used"`
	Accounts int     `json:"accounts"`
}

// usageDaysView is what the usage page's chart is drawn from.
//
// It is the raw ledger: a point for every day in the range, zero where
// the day has nothing on it. The chart is drawn in the browser; what is
// on the axis is decided there.
type usageDaysView struct {
	Days          int             `json:"days"`
	From          string          `json:"from"`
	To            string          `json:"to"`
	UsedToday     float64         `json:"used_today"`
	TodayAccounts int             `json:"today_accounts"`
	Points        []usageDayPoint `json:"points"`
}

// defaultHistoryDays is how many days the chart shows when the
// configuration does not say.
const defaultHistoryDays = 30

// usageDays builds the days of the ledger.
//
// The range asked for is cut down to what is kept (the ledger keeps
// thirty days): days beyond that are empty and would only stretch the
// chart.
func (w *WebUI) usageDays(ctx context.Context, asked int) (usageDaysView, error) {
	var out usageDaysView
	days := w.Cfg.Usage.HistoryDays
	if days <= 0 {
		days = defaultHistoryDays
	}
	if asked > 0 && asked < days {
		days = asked
	}
	now := time.Now()
	to := store.DayKey(now)
	from := store.DayKey(now.AddDate(0, 0, -(days - 1)))
	totals, err := w.Store.UsageDailyTotals(ctx, from, to)
	if err != nil {
		return out, err
	}
	byDay := make(map[string]store.DayTotal, len(totals))
	for _, t := range totals {
		byDay[t.Day] = t
		if t.Day == to {
			out.UsedToday = t.Used
			out.TodayAccounts = t.Accounts
		}
	}
	list := daysBetween(from, to)
	out.Points = make([]usageDayPoint, 0, len(list))
	for _, day := range list {
		t := byDay[day]
		out.Points = append(out.Points, usageDayPoint{Day: day, Used: t.Used, Accounts: t.Accounts})
	}
	out.Days, out.From, out.To = len(list), from, to
	return out, nil
}

// daysBetween gives the days from one day to another, both included.
//
// The days are the site's days, so they are walked in the same zone.
func daysBetween(from, to string) []string {
	f, err := time.ParseInLocation("2006-01-02", from, store.CheckinZone())
	if err != nil {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02", to, store.CheckinZone())
	if err != nil {
		return nil
	}
	var out []string
	for d := f; !d.After(t); d = d.AddDate(0, 0, 1) {
		out = append(out, store.DayKey(d))
	}
	return out
}

// pendingView is a sign-in that is waiting for the user.
type pendingView struct {
	ID       string `json:"id"`
	UserCode string `json:"user_code"`
	URL      string `json:"url"`
}

// signinsView is what the login page is drawn from.
type signinsView struct {
	// Pending is the sign-in that is still going on, when there is one.
	// A sign-in that failed is not waiting for anybody any more: it
	// stays in memory a while so that the page can be told why, and it
	// is not shown as one that is still going on.
	Pending *pendingView `json:"pending"`
}

func (w *WebUI) signinsView() signinsView {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.pending {
		if p.Err != "" {
			continue
		}
		return signinsView{Pending: &pendingView{ID: p.ID, UserCode: p.UserCode, URL: p.URL}}
	}
	return signinsView{}
}

// importRunView is one import run as the import page shows it.
type importRunView struct {
	ID         string             `json:"id"`
	Source     string             `json:"source"`
	StartedAt  time.Time          `json:"started_at"`
	FinishedAt *time.Time         `json:"finished_at"`
	Total      int                `json:"total"`
	OK         int                `json:"ok"`
	Failed     int                `json:"failed"`
	Whole      string             `json:"whole"`
	Results    []provision.Result `json:"results"`
}

// importRunsView is what the import page is drawn from.
type importRunsView struct {
	Runs []importRunView `json:"runs"`
	// PasswordNote says what happens to the passwords of the accounts
	// that are brought in. It is empty when the passwords are kept.
	PasswordNote string `json:"password_note"`
	// TextLines is how many lines a pasted list may have.
	TextLines int `json:"text_lines"`
}

// importRuns builds the import page's data.
func (w *WebUI) importRuns(ctx context.Context) (importRunsView, error) {
	out := importRunsView{PasswordNote: w.PasswordNote, TextLines: maxImportTextLines}
	runs, err := w.Store.ListImportRuns(ctx, 10)
	if err != nil {
		return out, err
	}
	out.Runs = make([]importRunView, 0, len(runs))
	for _, r := range runs {
		v := importRunView{
			ID: r.ID, Source: r.Source, StartedAt: r.StartedAt,
			Total: r.Total, OK: r.OK, Failed: r.Failed, Whole: wholeReason(r.Results),
		}
		if !r.FinishedAt.IsZero() {
			finished := r.FinishedAt
			v.FinishedAt = &finished
		}
		// 结果是存下来的一串 JSON：读不出来就当它没有，页面上还有
		// 成功和失败的数。
		_ = json.Unmarshal([]byte(r.Results), &v.Results)
		out.Runs = append(out.Runs, v)
	}
	return out, nil
}

// reloginAccountView is one account that has to be signed in again.
type reloginAccountView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// Why is why it has to be signed in again, in words a person reads.
	Why string `json:"why"`
	// Error is the last thing that went wrong.
	Error string `json:"error"`
	// Can says whether it can sign itself back in: it has a password
	// or a cookie to do it with. The stored ones are encrypted and
	// never reach the page — only whether there is one.
	Can bool `json:"can"`
}

// reloginView is what the relogin page is drawn from.
type reloginView struct {
	Accounts []reloginAccountView `json:"accounts"`
	// Can is how many of them can sign themselves back in.
	Can int `json:"can"`
}

// reloginList builds the relogin page's data.
//
// Two kinds of account need a sign-in: the ones the site says it does
// not know (signed out), and the ones whose refresh chain is broken (the
// answer to the refresh was lost; the site may already have used the
// token). The second kind may still work for now, but nobody can renew
// it — so it is here too.
func (w *WebUI) reloginList(ctx context.Context) (reloginView, error) {
	var out reloginView
	accounts, err := w.Store.ListAccounts(ctx)
	if err != nil {
		return out, err
	}
	out.Accounts = make([]reloginAccountView, 0)
	for _, a := range accounts {
		if !manager.NeedsLogin(a) {
			continue
		}
		cipher, err := w.Store.Password(ctx, a.ID)
		if err != nil {
			return out, err
		}
		cookie, err := w.Store.Cookie(ctx, a.ID)
		if err != nil {
			return out, err
		}
		// 有 cookie 也算数：cookie 是会话，它跳过密码那一步。
		can := cipher != "" || cookie != ""
		if can {
			out.Can++
		}
		out.Accounts = append(out.Accounts, reloginAccountView{
			ID: a.ID, Name: a.Name, Email: a.Email,
			Why: loginWhy(a), Error: a.LastError, Can: can,
		})
	}
	return out, nil
}

// The handlers.

// apiOverview answers the front page.
func (w *WebUI) apiOverview(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	d, err := w.overviewView(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, d)
}

// apiUsageDays answers the ledger's days.
//
// ?days=7 看七天。问的范围比留的多的那些天（账只留三十天）会被削到
// 留着的那么多：多出来的那些天是空的。
func (w *WebUI) apiUsageDays(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	asked, _ := strconv.Atoi(r.URL.Query().Get("days"))
	d, err := w.usageDays(r.Context(), asked)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, d)
}

// apiSignins answers the sign-ins that are waiting for the user.
func (w *WebUI) apiSignins(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(rw, w.signinsView())
}

// apiImportRuns answers the import runs.
func (w *WebUI) apiImportRuns(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	d, err := w.importRuns(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, d)
}

// apiReloginList answers the accounts that have to be signed in again.
func (w *WebUI) apiReloginList(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	d, err := w.reloginList(r.Context())
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(rw, d)
}
