package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/config"
	"github.com/lingoo12138/mmxcode/internal/egress"
	"github.com/lingoo12138/mmxcode/internal/manager"
	"github.com/lingoo12138/mmxcode/internal/oauth"
	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/provision"
	"github.com/lingoo12138/mmxcode/internal/store"
	"github.com/lingoo12138/mmxcode/internal/upstream"
)

// newTestWebUIWithConfig makes a WebUI with a given configuration.
//
// The import page is only there when no API key is set, so a test that
// wants to see it there needs a configuration of its own.
func newTestWebUIWithConfig(t *testing.T, cfg config.Config) (*WebUI, *store.Store) {
	t.Helper()
	s, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Now()
	s.CreateAccount(context.Background(), store.Account{
		ID: "acc_01", Name: "主号", Email: "a@example.com", Status: store.StatusActive,
		CreatedAt: now, UpdatedAt: now,
	})
	s.SaveToken(context.Background(), store.Token{
		AccountID: "acc_01", Access: "tok", Refresh: "ref",
		ExpiresAt: now.Add(time.Hour), UpdatedAt: now,
	})
	up := upstream.New(upstream.Options{Timeout: 5 * time.Second})
	// The account API is pointed at a stand-in server: the check-in
	// route reaches the account API, and a test must never talk to
	// MiniMax itself.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no upstream in the test", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	acc := account.New(up)
	acc.SetBase(srv.URL, srv.URL)
	mgr := manager.New(s, up, acc, egress.New(cfg.Proxy.Default), oauth.NewRenewer())
	w := New(mgr, cfg, s)
	// The import and the relogin talk to the site, and a test must
	// never talk to MiniMax itself: they are fields so that the test
	// can stand in for the network.
	w.Import = func(ctx context.Context, entries []portability.Record) ([]provision.Result, error) {
		out := make([]provision.Result, 0, len(entries))
		for _, e := range entries {
			out = append(out, provision.Result{Email: e.Email, OK: true, AccountID: "acc_02"})
		}
		return out, nil
	}
	w.Relogin = func(ctx context.Context) (manager.ReloginResult, error) {
		return manager.ReloginResult{Fixed: 1}, nil
	}
	return w, s
}

func newTestWebUI(t *testing.T) (*WebUI, *store.Store) {
	t.Helper()
	return newTestWebUIWithConfig(t, config.Default())
}

// TestAccountsPage says the accounts data carries the accounts and their
// names. The page itself is drawn by the console (web/); this is the data
// it draws from.
func TestAccountsPage(t *testing.T) {
	w, _ := newTestWebUI(t)
	rec := w.do(t, http.MethodGet, "/api/accounts", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "主号") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// TestTheOverviewPageSaysHowTheGatewayLooks says the overview data says
// how many accounts are there and which of them need a hand.
//
// 一进来就要看见「现在怎么样」：账号多少、剩多少积分、哪里出了事。别的
// 页面是去做事的，这一页是看情况的。
func TestTheOverviewPageSaysHowTheGatewayLooks(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	// 一个签出去的号：它要人来管，所以得摆在概览上。
	s.CreateAccount(ctx, store.Account{
		ID: "acc_02", Name: "签出的号", Status: store.StatusSignedOut,
		LastError: "the refresh token can no longer be used",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})
	rec := w.do(t, http.MethodGet, "/api/overview", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Total          int `json:"total"`
		SignedOut      int `json:"signed_out"`
		AttentionCount int `json:"attention_count"`
		Attention      []struct {
			Name  string `json:"name"`
			State string `json:"state"`
			Error string `json:"error"`
		} `json:"attention"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 2 {
		t.Fatalf("total = %d, body = %s", out.Total, rec.Body.String())
	}
	if out.SignedOut != 1 || out.AttentionCount != 1 {
		t.Fatalf("signed_out = %d, attention = %d, body = %s", out.SignedOut, out.AttentionCount, rec.Body.String())
	}
	if len(out.Attention) != 1 || out.Attention[0].Name != "签出的号" {
		t.Fatalf("attention = %+v, body = %s", out.Attention, rec.Body.String())
	}
	if out.Attention[0].State != "已登出" || out.Attention[0].Error == "" {
		t.Fatalf("attention = %+v, want the state and why", out.Attention[0])
	}
}

// TestTheAccountsPageHasTheTools says the accounts data has the things
// that make a hundred accounts manageable.
//
// 一百个账号：筛状态、排一下、勾几个一起办。这些在页面上做，数据得先
// 给全：每个号的状态和排序用的名次，按状态分的计数，还有出口组。
func TestTheAccountsPageHasTheTools(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	s.CreateAccount(ctx, store.Account{
		ID: "acc_02", Name: "掉的", Status: store.StatusSignedOut,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	rec := w.do(t, http.MethodGet, "/api/accounts", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		TotalCount     int `json:"total_count"`
		ActiveCount    int `json:"active_count"`
		SignedOutCount int `json:"signed_out_count"`
		ErrorCount     int `json:"error_count"`
		Accounts       []struct {
			ID         string `json:"id"`
			Status     string `json:"status"`
			StatusRank int    `json:"status_rank"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.TotalCount != 2 || out.ActiveCount != 1 || out.SignedOutCount != 1 || out.ErrorCount != 0 {
		t.Fatalf("counts = total %d active %d signed_out %d error %d",
			out.TotalCount, out.ActiveCount, out.SignedOutCount, out.ErrorCount)
	}
	ranks := map[string]int{}
	for _, a := range out.Accounts {
		ranks[a.ID] = a.StatusRank
	}
	if ranks["acc_01"] != 0 || ranks["acc_02"] != 1 {
		t.Fatalf("ranks = %v, want the working one before the signed-out one", ranks)
	}
}

// TestTheConsoleIsServed says the console's own routes get the app page.
//
// 前端是一个单页应用：页面路由在它自己那边，Go 对任何不是 /api/ 的
// 路径都回 index.html —— 刷新一下、或者点开别人发来的链接，落到的是
// 同一页，不是一个 404。
func TestTheConsoleIsServed(t *testing.T) {
	if _, err := distFS.ReadFile("dist/index.html"); err != nil {
		t.Skip("前台还没构建：在 web/ 里跑 npm run build")
	}
	w, _ := newTestWebUI(t)
	for _, path := range []string{"/", "/accounts", "/usage", "/signin", "/some/deep/link"} {
		rec := w.do(t, http.MethodGet, path, "")
		if rec.Code != 200 {
			t.Fatalf("%s: code = %d, body = %s", path, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("%s: content type = %q", path, ct)
		}
		if !strings.Contains(rec.Body.String(), "<div id=\"root\">") {
			t.Fatalf("%s: the app page is missing: %s", path, rec.Body.String())
		}
	}
	// 没人认的接口还是 404，而且是 JSON：API 客户端读得懂 JSON，读不懂
	// 一个页面。
	rec := w.do(t, http.MethodGet, "/api/no-such-thing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "json") {
		t.Fatalf("content type = %q, want json", ct)
	}
}

func TestAPIAccounts(t *testing.T) {
	w, _ := newTestWebUI(t)
	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Accounts []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].ID != "acc_01" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestAPIUsage(t *testing.T) {
	w, s := newTestWebUI(t)
	s.SaveUsageSnapshot(context.Background(), store.UsageSnapshot{
		AccountID: "acc_01", HasAmounts: true,
		Granted: 600, Consumed: 100, Remaining: 500,
		ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	})
	req := httptest.NewRequest(http.MethodGet, "/api/usage", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["total_granted"] != float64(600) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// TestAPIUsageCarriesTheState says the usage API says what state every
// account is in, and how many have run out.
//
// 新的 state 和 accounts_expired 要到客户端那里：页面才知道哪个账号的
// 读数过期了，短掉的总数才有话说。
func TestAPIUsageCarriesTheState(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	s.CreateAccount(ctx, store.Account{
		ID: "acc_02", Name: "b", Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	})
	s.SaveUsageSnapshot(ctx, store.UsageSnapshot{
		AccountID: "acc_01", HasAmounts: true, Granted: 600, Consumed: 100, Remaining: 500,
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	})
	s.SaveUsageSnapshot(ctx, store.UsageSnapshot{
		AccountID: "acc_02", HasAmounts: true, Granted: 600, Consumed: 100, Remaining: 500,
		ExpiresAt: now.Add(-time.Hour), CreatedAt: now,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/usage", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		AccountsExpired int `json:"accounts_expired"`
		Accounts        []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.AccountsExpired != 1 {
		t.Fatalf("accounts_expired = %d, body = %s", out.AccountsExpired, rec.Body.String())
	}
	states := map[string]string{}
	for _, a := range out.Accounts {
		states[a.ID] = a.State
	}
	if states["acc_01"] != "read" || states["acc_02"] != "expired" {
		t.Fatalf("states = %v, body = %s", states, rec.Body.String())
	}
}

// TestTheUsagePageSaysAnAccountThatWasNeverRead says the usage data says
// an account whose credits were never read.
//
// 没读过跟读不到是两回事。页面上写「读不到」，人会以为是出了什么
// 事，要去查站点；其实只是还没轮到读它。
func TestTheUsagePageSaysAnAccountThatWasNeverRead(t *testing.T) {
	w, _ := newTestWebUI(t)
	rec := w.do(t, http.MethodGet, "/api/usage", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Accounts []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].State != "unread" {
		t.Fatalf("accounts = %+v, want the one that was never read told apart", out.Accounts)
	}
}

// TestTheUsagePageDrawsTheDailyConsumption says the usage data has the
// days of the daily consumption and says how much was used today.
//
// 图是这件事的正面：每天用掉多少，看得见；今天用掉多少，一眼就看见。
func TestTheUsagePageDrawsTheDailyConsumption(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	// 三天的账。账本是累计的，所以从早到晚一天一天写：今天比昨天长出来
	// 的那一截，就是今天用掉的。
	start := time.Now().AddDate(0, 0, -2)
	for i := 0; i < 3; i++ {
		day := start.AddDate(0, 0, i)
		s.Clock = func() time.Time { return day }
		if err := s.SaveUsageDaily(ctx, "acc_01", float64(100*(i+1)), true); err != nil {
			t.Fatal(err)
		}
	}
	s.Clock = time.Now

	rec := w.do(t, http.MethodGet, "/api/usage/days?days=30", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Days          int     `json:"days"`
		UsedToday     float64 `json:"used_today"`
		TodayAccounts int     `json:"today_accounts"`
		Points        []struct {
			Day      string  `json:"day"`
			Used     float64 `json:"used"`
			Accounts int     `json:"accounts"`
		} `json:"points"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// 三十天：每一天一个点，没有账的那天是零，不是没有那一天。
	if len(out.Points) != 30 || out.Days != 30 {
		t.Fatalf("points = %d, days = %d, want 30", len(out.Points), out.Days)
	}
	if out.UsedToday != 100 {
		t.Fatalf("used_today = %v, want 100", out.UsedToday)
	}
	if out.TodayAccounts != 1 {
		t.Fatalf("today_accounts = %d, want 1", out.TodayAccounts)
	}
	last := out.Points[len(out.Points)-1]
	if last.Used != 100 || last.Accounts != 1 {
		t.Fatalf("today's point = %+v, body = %s", last, rec.Body.String())
	}
}

// TestTheDayOnTheChartCanBeAsked says one day's consumption can be asked
// for, account by account.
//
// 图上看得见那天用掉了多少，看不见是哪些号用的。这个门补上那一半。
func TestTheDayOnTheChartCanBeAsked(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	s.Clock = func() time.Time { return now }
	// 读两次：头一次是底数，第二次比底数长出来的那一截才是用掉的。
	if err := s.SaveUsageDaily(ctx, "acc_01", 100, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveUsageDaily(ctx, "acc_01", 120, true); err != nil {
		t.Fatal(err)
	}
	s.Clock = time.Now

	req := httptest.NewRequest(http.MethodGet, "/api/usage/day?day="+store.DayKey(now), nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Day      string `json:"day"`
		Used     float64
		Accounts []struct {
			ID   string  `json:"id"`
			Name string  `json:"name"`
			Used float64 `json:"used"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Day != store.DayKey(now) {
		t.Fatalf("day = %q", out.Day)
	}
	if out.Used != 20 {
		t.Fatalf("used = %v, want 20", out.Used)
	}
	if len(out.Accounts) != 1 {
		t.Fatalf("accounts = %d, want 1", len(out.Accounts))
	}
	if out.Accounts[0].ID != "acc_01" {
		t.Fatalf("account = %q", out.Accounts[0].ID)
	}
}

// TestTheUsageCanBeRefreshedNow says a reading can be asked for now.
//
// 页面上那些数是上一次读数时的数。要看现在的数，就得能说一声「现在
// 读一遍」——不等调度器那一趟。
func TestTheUsageCanBeRefreshedNow(t *testing.T) {
	w, _ := newTestWebUI(t)
	req := httptest.NewRequest(http.MethodPost, "/api/usage/refresh", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Refreshed int      `json:"refreshed"`
		Failed    int      `json:"failed"`
		Reasons   []string `json:"reasons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// 测试里的站点是个 404 的替身：这个账号的账本读不到。但这一趟
	// 跑了，失败的也要说出来。
	if out.Failed != 1 {
		t.Fatalf("failed = %d, body = %s", out.Failed, rec.Body.String())
	}
	if len(out.Reasons) != 1 {
		t.Fatalf("reasons = %v, want one", out.Reasons)
	}
}

// TestTheUsageRefreshSaysHowManyWereSkipped says the answer says how
// many accounts were skipped because another round was reading them.
//
// 跳过的不是读失败：那个账号没有坏，它正在被读。但人要看得见这一趟
// 少读了几个。
func TestTheUsageRefreshSaysHowManyWereSkipped(t *testing.T) {
	w, _ := newTestWebUI(t)
	// 别的这一趟正在读这个账号。
	if !w.Mgr.BeginReading("acc_01") {
		t.Fatal("the account could not be claimed")
	}
	req := httptest.NewRequest(http.MethodPost, "/api/usage/refresh", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Refreshed int `json:"refreshed"`
		Failed    int `json:"failed"`
		Skipped   int `json:"skipped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Skipped != 1 {
		t.Errorf("skipped = %d, body = %s", out.Skipped, rec.Body.String())
	}
	if out.Failed != 0 {
		t.Errorf("failed = %d, want 0: it is being read, not broken", out.Failed)
	}
}

// TestTheUsagePageHasARefreshButton says the usage data tells whether
// there is anything to refresh; the button itself is on the page, and the
// refresh it asks for is POST /api/usage/refresh (see
// TestTheUsageCanBeRefreshedNow).
func TestTheUsagePageHasARefreshButton(t *testing.T) {
	w, _ := newTestWebUI(t)
	rec := w.do(t, http.MethodPost, "/api/usage/refresh", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
}

// TestThePageHasAWayOut says the overview says the gateway has a key to
// sign in with — only then is there a sign-out to offer.
//
// 浏览器里那张票得能删掉，不然退出不了。
func TestThePageHasAWayOut(t *testing.T) {
	w, _ := newTestWebUI(t)
	w.Cfg.Server.APIKeys = []string{"sk-1"}
	rec := w.do(t, http.MethodGet, "/api/overview", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"has_keys":true`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// TestThePageHasNoWayOutWithoutAKey says a gateway without a key does
// not offer a sign-out it cannot do.
//
// 没配 key 的网关不用登录，也就没有那张票可删。
func TestThePageHasNoWayOutWithoutAKey(t *testing.T) {
	w, _ := newTestWebUI(t)
	rec := w.do(t, http.MethodGet, "/api/overview", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"has_keys":true`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestAPICheckin(t *testing.T) {
	w, _ := newTestWebUI(t)
	// 签到会打上游；这里只看路由认不认这个路径
	req := httptest.NewRequest(http.MethodPost, "/api/accounts/acc_01/checkin", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatalf("the route is missing")
	}
}

// TestTheEgressPageKeepsEveryAddressOfAGroup says the addresses of a group
// reach the browser one by one, as they are.
//
// 组里的地址要一条一条地送出去：少了谁，存回去就少了谁。socks5 那种
// 地址以前被 Go 的模板当成网址换成 #ZgotmplZ，两条都坏掉；现在是 JSON，
// 地址原样在数组里。
func TestTheEgressPageKeepsEveryAddressOfAGroup(t *testing.T) {
	w, _ := newTestWebUI(t)
	rec := w.do(t, http.MethodPost, "/api/proxy-groups",
		`{"name":"clash","urls":["http://127.0.0.1:7890","socks5h://127.0.0.1:7891"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	rec = w.do(t, http.MethodGet, "/api/egress", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Groups []struct {
			Name  string   `json:"name"`
			Addrs []string `json:"addrs"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, g := range out.Groups {
		if g.Name == "clash" {
			got = g.Addrs
		}
	}
	// 这两条都得原样在：少了谁，存回去就少了谁。
	if len(got) != 2 || got[0] != "http://127.0.0.1:7890" || got[1] != "socks5h://127.0.0.1:7891" {
		t.Fatalf("the group's addresses = %v, body = %s", got, rec.Body.String())
	}
}

// TestTheAccountsPageKeepsItsOwnAddress says the address of an account
// reaches the browser as it is.
//
// 账号自己那条地址也是原样送出去的：换成 #ZgotmplZ 那种乱码，人看着
// 就是串乱码，存回去就把真的地址弄没了。
func TestTheAccountsPageKeepsItsOwnAddress(t *testing.T) {
	w, s := newTestWebUI(t)
	if err := s.SetAccountOutlet(context.Background(), "acc_01",
		"socks5h://10.0.0.6:1080", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/accounts", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "socks5h://10.0.0.6:1080") {
		t.Errorf("the address is not in the answer: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "ZgotmplZ") {
		t.Errorf("the address was refused: %s", rec.Body.String())
	}
}

// 出口页列的是在用的那些：全局默认，加上账号自己写的地址。
func TestAPIEgress(t *testing.T) {
	w, s := newTestWebUI(t)
	if err := s.SetAccountOutlet(context.Background(), "acc_01",
		"http://10.0.0.5:1080", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/egress", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "http://10.0.0.5:1080") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestAPIPatchAccount(t *testing.T) {
	w, s := newTestWebUI(t)
	body := strings.NewReader(`{"proxy_url":"http://10.0.0.5:1080","name":"新名字"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/accounts/acc_01", body)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	a, err := s.GetAccount(context.Background(), "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if a.ProxyURL != "http://10.0.0.5:1080" || a.Name != "新名字" {
		t.Fatalf("account = %+v", a)
	}
}

func TestAPIDeleteAccount(t *testing.T) {
	w, s := newTestWebUI(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/accounts/acc_01", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if _, err := s.GetAccount(context.Background(), "acc_01"); err == nil {
		t.Fatal("the account is still there")
	}
}

// TestAPIAccountsHideTheProxyCredentials says the account list does not
// carry the proxy's credentials.
//
// 账号列表是要给人看的，代理的账号密码不能跟着出去。
func TestAPIAccountsHideTheProxyCredentials(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	a, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	a.ProxyURL = "http://user:secret@127.0.0.1:7890"
	if err := s.UpdateAccount(ctx, a); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret") {
		t.Fatalf("the credentials are in the answer: %s", body)
	}
	if !strings.Contains(body, "127.0.0.1:7890") {
		t.Fatalf("the address is not there either: %s", body)
	}
}

// TestAccountsPageHideTheProxyCredentials says the egress data — the
// other place an outlet's address goes out — does not carry the proxy's
// credentials either.
//
// 地址去掉凭据再送出去，是每条路都要守的：少了任何一条，凭据就从那
// 条路上漏出去了。
func TestAccountsPageHideTheProxyCredentials(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	if err := s.SetAccountOutlet(ctx, "acc_01", "http://user:secret@127.0.0.1:7890", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/egress", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "user:") {
		t.Fatalf("the credentials are in the answer: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "127.0.0.1:7890") {
		t.Fatalf("the address is not there either: %s", rec.Body.String())
	}
}

// TestPatchKeepsTheProxyBehindTheShownAddress says the address the page
// shows is not written over the one that is stored.
//
// 页面上看到的是没有凭据的地址，它原样回去的时候不能把存着的凭据抹掉。
func TestPatchKeepsTheProxyBehindTheShownAddress(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	a, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	a.ProxyURL = "http://user:secret@127.0.0.1:7890"
	if err := s.UpdateAccount(ctx, a); err != nil {
		t.Fatal(err)
	}

	body := strings.NewReader(`{"proxy_url":"http://***@127.0.0.1:7890"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/accounts/acc_01", body)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	got, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if got.ProxyURL != "http://user:secret@127.0.0.1:7890" {
		t.Fatalf("proxy_url = %q, want the one that is stored", got.ProxyURL)
	}
}

// TestTheAccountListCarriesTheLastError says the accounts API says why
// an account is in trouble.
//
// 账号在 error 或者 signed_out 的时候，光有状态是没用的：人要知道
// 该做什么。
func TestTheAccountListCarriesTheLastError(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	a, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	a.Status = store.StatusError
	a.LastError = "the refresh chain is broken: the account has to be signed in again"
	if err := s.UpdateAccount(ctx, a); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Accounts []struct {
			ID        string `json:"id"`
			LastError string `json:"last_error"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if out.Accounts[0].LastError != a.LastError {
		t.Fatalf("last error = %q, want %q", out.Accounts[0].LastError, a.LastError)
	}
}

// TestTheAccountPageShowsTheLastError says the overview says it too: the
// account in trouble is on the front page with the reason.
//
// 概览上那一行「需要处理」也得带着「为什么」：光有状态，人不知道该做
// 什么。
func TestTheAccountPageShowsTheLastError(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	a, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	a.Status = store.StatusError
	a.LastError = "the outcome of the last refresh is not known: the account has to be signed in again"
	if err := s.UpdateAccount(ctx, a); err != nil {
		t.Fatal(err)
	}

	rec := w.do(t, http.MethodGet, "/api/overview", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Attention []struct {
			ID    string `json:"id"`
			Error string `json:"error"`
		} `json:"attention"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Attention) != 1 || out.Attention[0].ID != "acc_01" {
		t.Fatalf("attention = %+v, body = %s", out.Attention, rec.Body.String())
	}
	if out.Attention[0].Error != a.LastError {
		t.Fatalf("the last error = %q, want %q", out.Attention[0].Error, a.LastError)
	}
}

// TestTheAccountPageSaysNothingWhenThereIsNoError says a healthy account
// comes with no error text at all.
//
// 没有错就别给出一句错：一页账号，一半是空的说明，就成了一堵墙。
func TestTheAccountPageSaysNothingWhenThereIsNoError(t *testing.T) {
	w, _ := newTestWebUI(t)
	rec := w.do(t, http.MethodGet, "/api/accounts", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Accounts []struct {
			ID        string `json:"id"`
			LastError string `json:"last_error"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].LastError != "" {
		t.Fatalf("accounts = %+v, want no error text on a healthy account", out.Accounts)
	}
}

// TestTheLastErrorIsNotMarkup says the last error reaches the console as
// data, never as markup.
//
// 那句话是上游答上来的，里面可能有 <、& 和引号。它是给人看的，不是
// 给人执行的：送出去的是 JSON 里的一个字符串，页面按文字摆出来。
func TestTheLastErrorIsNotMarkup(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	a, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	a.Status = store.StatusError
	a.LastError = `<script>alert("x")</script>`
	if err := s.UpdateAccount(ctx, a); err != nil {
		t.Fatal(err)
	}

	rec := w.do(t, http.MethodGet, "/api/accounts", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `<script>alert`) {
		t.Fatalf("the last error was written as raw markup in the answer: %s", body)
	}
	var out struct {
		Accounts []struct {
			LastError string `json:"last_error"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].LastError != a.LastError {
		t.Fatalf("the last error came out as %q, want it as plain text", out.Accounts[0].LastError)
	}
}

// TestAPIPatchDoesNotUndoASignOut says changing an account through
// the API does not put a signed-out account back to active.
//
// 改账号不能把登出的账号改回 active。
func TestAPIPatchDoesNotUndoASignOut(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	if err := s.UpdateAccountStatus(ctx, "acc_01", store.StatusSignedOut,
		"the site refused the token", time.Now()); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/api/accounts/acc_01",
		strings.NewReader(`{"name":"新名字","proxy_url":"http://10.0.0.5:1080"}`))
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}

	a, err := s.GetAccount(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != store.StatusSignedOut {
		t.Errorf("the status is %q, want %q", a.Status, store.StatusSignedOut)
	}
	if a.LastError != "the site refused the token" {
		t.Errorf("the last error is %q", a.LastError)
	}
	// 改的还是要改。
	if a.Name != "新名字" || a.ProxyURL != "http://10.0.0.5:1080" {
		t.Errorf("account = %+v", a)
	}
}

// TestAPIDeleteOfAnAccountThatIsNotThere says deleting an account that
// is not there is a 404, not a 500.
//
// 删一个没有的账号是 404。
func TestAPIDeleteOfAnAccountThatIsNotThere(t *testing.T) {
	w, _ := newTestWebUI(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/accounts/acc_nope", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
}

// TestAPIPatchOfAnAccountThatIsNotThere says the same for a change.
//
// 改一个没有的账号也是 404。
func TestAPIPatchOfAnAccountThatIsNotThere(t *testing.T) {
	w, _ := newTestWebUI(t)
	req := httptest.NewRequest(http.MethodPatch, "/api/accounts/acc_nope",
		strings.NewReader(`{"name":"x"}`))
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
}

// TestTheImportPageIsThereWhenNoAPIKeysAreSet says the import data is
// served when the gateway has no key.
//
// 没有 key 的网关只听本机，明文密码不出这台机器，所以上传是开的。
func TestTheImportPageIsThereWhenNoAPIKeysAreSet(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		TextLines int `json:"text_lines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.TextLines != maxImportTextLines {
		t.Fatalf("text_lines = %d, want %d", out.TextLines, maxImportTextLines)
	}
}

// TestTheImportPageIsThereWhenAPIKeysAreSet says the import data is
// served even when the gateway has a key.
//
// 配了 key 就把上传关掉，是从前的规矩，现在不关了：那把 key 就是后台
// 登录的那把，能登录的人就是管这个网关的人。明文密码走不走内网，是他
// 自己的选择。
func TestTheImportPageIsThereWhenAPIKeysAreSet(t *testing.T) {
	cfg := config.Default()
	cfg.Server.APIKeys = []string{"sk-x"}
	w, _ := newTestWebUIWithConfig(t, cfg)
	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Runs      []any `json:"runs"`
		TextLines int   `json:"text_lines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.TextLines != maxImportTextLines {
		t.Fatalf("text_lines = %d, want the upload to be open", out.TextLines)
	}
	// 上传的口子也得在：数据说得出来，接口就得接着。这里是同一个口子
	// 的另一半 —— POST /api/import 有没有开，见
	// TestTheImportIsTakenWithAPIKeysAreSet。
}

// TestTheImportLinkIsInTheNavWhenAPIKeysAreSet says the overview still
// says the gateway has a key, so the console still offers the import and
// the sign-out.
//
// 有 key 的时候导航里照样有导入：页面上的入口在，数据这一半也得在。
func TestTheImportLinkIsInTheNavWhenAPIKeysAreSet(t *testing.T) {
	cfg := config.Default()
	cfg.Server.APIKeys = []string{"sk-x"}
	w, _ := newTestWebUIWithConfig(t, cfg)
	rec := w.do(t, http.MethodGet, "/api/overview", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"has_keys":true`) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

// TestTheImportIsTakenWithAPIKeysAreSet says the upload itself is
// taken even when the gateway has a key.
//
// 页面开着而接口关着，那个功能等于没有。
func TestTheImportIsTakenWithAPIKeysAreSet(t *testing.T) {
	cfg := config.Default()
	cfg.Server.APIKeys = []string{"sk-x"}
	w, _ := newTestWebUIWithConfig(t, cfg)
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
}

// TestUploadingAFileAnswersWithAJobID says an upload gets an answer
// that says which run to watch.
//
// 导入在后台跑，回答里给的是那一次的编号。
func TestUploadingAFileAnswersWithAJobID(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "\"id\"") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

// TestTheImportIsWrittenDown says the run is written down, so that the
// page can say how it went.
//
// 跑完了要有痕迹：不然人只能盯着一个转圈的页面等。
func TestTheImportIsWrittenDown(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// The import goes on in the background, so the run is waited for.
	var run store.ImportRun
	for i := 0; i < 100; i++ {
		run, err = s.GetImportRun(context.Background(), out.ID)
		if err == nil && !run.FinishedAt.IsZero() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run.FinishedAt.IsZero() {
		t.Fatalf("the run did not finish: %+v", run)
	}
	if run.OK != 1 || run.Failed != 0 {
		t.Fatalf("run = %+v", run)
	}
}

// TestTheAnswerToTheUploadHasNoPassword says the password of the list
// does not go back out in the answer.
//
// 清单里有明文密码，回答里不能有。
func TestTheAnswerToTheUploadHasNoPassword(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|secretpassword\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secretpassword") {
		t.Fatalf("the password is in the answer: %s", rec.Body.String())
	}
}

// TestTheBadLinesAreLoggedWithoutTheirPasswords says the log of a
// list that cannot be read has no password in it.
//
// 清单里的密码是明文，日志是会被人看见的东西。
func TestTheBadLinesAreLoggedWithoutTheirPasswords(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	var logged bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(old) })

	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("notanemail|secretpassword\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if strings.Contains(logged.String(), "secretpassword") {
		t.Fatalf("the password is in the log: %s", logged.String())
	}
}

// TestTheImportTakesAPastedList says a list that is pasted in is
// taken as well as one that is uploaded.
//
// 页面上有两种交法：上传一个文件，或者贴一段清单。交的是同一件事：
// 每行 邮箱|密码。
func TestTheImportTakesAPastedList(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	body := strings.NewReader(`{"list":"a@example.com|pw\nb@example.com|pw\n"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// The import goes on in the background, so the run is waited for.
	var run store.ImportRun
	var err error
	for i := 0; i < 100; i++ {
		run, err = s.GetImportRun(context.Background(), out.ID)
		if err == nil && !run.FinishedAt.IsZero() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run.FinishedAt.IsZero() {
		t.Fatalf("the run did not finish: %+v", run)
	}
	if run.Total != 2 || run.OK != 2 {
		t.Fatalf("run = %+v", run)
	}
}

// TestTheImportTakesAHundredPastedLines says a list of exactly a
// hundred lines is taken.
//
// 上限是「最多 100 行」，100 行本身得收。
func TestTheImportTakesAHundredPastedLines(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	list := strings.Repeat("a@example.com|pw\n", 100)
	body := strings.NewReader(`{"list":` + strconv.Quote(list) + `}`)
	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
}

// TestTheImportRefusesALongerPastedList says a pasted list that is
// longer than a hundred lines is refused.
//
// 贴的那段是给人手写的那一份：超过 100 行就说不清了，宁可拒掉。
func TestTheImportRefusesALongerPastedList(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	list := strings.Repeat("a@example.com|pw\n", 101)
	body := strings.NewReader(`{"list":` + strconv.Quote(list) + `}`)
	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "100") {
		t.Fatalf("the body does not say the limit: %q", rec.Body.String())
	}
}

// TestTheImportPageHasAPlaceToPasteTheList says the import data says how
// many lines a pasted list may have, so the page can show the limit.
//
// 两种交法都要在页面上看得见：上传文件那一个口子，和贴清单那一个。
func TestTheImportPageHasAPlaceToPasteTheList(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"text_lines":100`) {
		t.Fatalf("the answer does not say the limit: %q", rec.Body.String())
	}
}

// TestTheImportPageShowsTheRunsBefore says the import data says what
// the last imports came to.
//
// 跑过的导入要在页面上看得见：人得知道刚才那趟成了几个。
func TestTheImportPageShowsTheRunsBefore(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateImportRun(context.Background(), store.ImportRun{
		ID: "run_1", Source: "web", StartedAt: now, Total: 3, OK: 2, Failed: 1,
	}); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Runs []struct {
			ID     string `json:"id"`
			Source string `json:"source"`
			OK     int    `json:"ok"`
			Failed int    `json:"failed"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Runs) != 1 || out.Runs[0].ID != "run_1" || out.Runs[0].Source != "web" {
		t.Fatalf("runs = %+v, body = %s", out.Runs, rec.Body.String())
	}
}

// TestAListThatIsTooBigIsRefused says a list that is too big is turned
// away.
//
// 清单是有上限的：请求的大小是有限的，而清单进内存的地方比这个上限
// 大，所以它不会落到磁盘上的临时文件里去。
func TestAListThatIsTooBigIsRefused(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("a@example.com|pw\n", 700000)
	fw.Write([]byte(big))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
}

// TestAnUploadWithoutAFileIsRefused says an upload that has no file in
// it is turned away.
func TestAnUploadWithoutAFileIsRefused(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("other", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
}

// TestTheUploadedListNeverLandsOnTheDisk says the uploaded list is not
// written to a temporary file.
//
// 清单里有明文密码：它只该在内存里走一趟，不该落到磁盘上。
// 清单比解析器的内存上限还大的时候，它本来会写进临时文件。
func TestTheUploadedListNeverLandsOnTheDisk(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	// 临时目录换成一个空的：请求之后它里面不该多出东西来。
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)

	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	// 五兆字节：比解析器给的内存还多，比请求的上限还少。
	fw.Write([]byte(strings.Repeat("a@example.com|pw\n", 300000)))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		names := make([]string, 0, len(left))
		for _, e := range left {
			names = append(names, e.Name())
		}
		t.Fatalf("the list is on the disk: %v", names)
	}
}

// TestTheReloginIsAskedFor says the relogin can be asked for.
//
// 重登是页面上一个按钮点出来的。
// 重登是页面上一个按钮点出来的。
func TestTheReloginIsAskedFor(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	req := httptest.NewRequest(http.MethodPost, "/api/relogin", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "fixed") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

// TestTheReloginPageListsTheSignedOutAccounts says the relogin data
// says which accounts are signed out.
//
// 签出了的账号要看得见，才知道该重登谁。
func TestTheReloginPageListsTheSignedOutAccounts(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateAccount(context.Background(), store.Account{
		ID: "acc_09", Name: "掉了的", Email: "b@example.com",
		Status: store.StatusSignedOut, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	// 有密码就能自己登回去：这样的账号才拿得出手。
	if err := s.SetPassword(context.Background(), "acc_09", "cipher", now); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/relogin", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "b@example.com") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

// TestTheReloginPageListsTheDeadChainAccounts says the relogin data
// says which accounts have a dead chain.
//
// 刷新令牌的答案丢了以后，那个号就再也没有人能续它了 —— 它跟签出的号
// 一样要人登回去。不把它摆到重登那一页去，它就一直在那儿等着。
func TestTheReloginPageListsTheDeadChainAccounts(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateAccount(context.Background(), store.Account{
		ID: "acc_11", Name: "链断了的", Email: "dead@example.com",
		Status: store.StatusError, LastError: manager.UnknownOutcomeReason,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(context.Background(), "acc_11", "cipher", now); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/relogin", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Accounts []struct {
			Email string `json:"email"`
			Why   string `json:"why"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range out.Accounts {
		if a.Email == "dead@example.com" {
			found = true
			if a.Why != "链断了" {
				t.Fatalf("why = %q, want the chain to be said broken", a.Why)
			}
		}
	}
	if !found {
		t.Fatalf("the account with the dead chain is not in the answer: %q", rec.Body.String())
	}
}

// TestTheReloginPageHasNoAccountWithAnotherError says an account that
// is in error for another reason is not in the relogin list.
//
// 「出错」是宽泛的状态：读不到额度那样的错也是它。那种错不用登回去
// —— 它自己会好。摆到重登那一页去，人就白按一次。
func TestTheReloginPageHasNoAccountWithAnotherError(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateAccount(context.Background(), store.Account{
		ID: "acc_12", Name: "读不到额度的", Email: "other@example.com",
		Status: store.StatusError, LastError: "the plan could not be read: the membership service said 502",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(context.Background(), "acc_12", "cipher", now); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/relogin", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "other@example.com") {
		t.Fatalf("an account with another error is in the list: %q", rec.Body.String())
	}
}

// TestOneAccountCanBeSignedInAgain says one account can be signed in
// again on its own.
//
// 一趟登二十个：人要是只想登一个，就得能点那一个。
func TestOneAccountCanBeSignedInAgain(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	var got string
	w.ReloginOne = func(ctx context.Context, accountID string) error {
		got = accountID
		return nil
	}
	req := httptest.NewRequest(http.MethodPost, "/api/relogin/acc_09", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if got != "acc_09" {
		t.Fatalf("account = %q, want acc_09", got)
	}
}

// TestTheReloginPageHasNoPasswordAccountHasNoButton says an account
// that has no password is listed, but as one that cannot sign itself
// back in.
//
// 没有密码就没有能登回去的东西：它还是得摆在这儿（它确实断了），
// 但那个按钮不能有 —— 摆一个按不动的按钮，不如摆一句「去登一次」。
// 数据这一半说清楚：Can 是 false。
func TestTheReloginPageHasNoPasswordAccountHasNoButton(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateAccount(context.Background(), store.Account{
		ID: "acc_10", Name: "没有密码的", Email: "c@example.com",
		Status: store.StatusSignedOut, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/relogin", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Can      int `json:"can"`
		Accounts []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Can   bool   `json:"can"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Can != 0 {
		t.Fatalf("can = %d, want none that can sign itself back in", out.Can)
	}
	found := false
	for _, a := range out.Accounts {
		if a.ID == "acc_10" {
			found = true
			if a.Can {
				t.Fatalf("the answer offers to sign in an account it has no password for: %s", rec.Body.String())
			}
		}
	}
	if !found {
		t.Fatalf("an account without a password is not in the list: %q", rec.Body.String())
	}
}

// TestTheReloginPageHasNoCipherText says the relogin data does not carry
// the password that is stored.
//
// 存的密码是加密的，可它也不该到页面上。
func TestTheReloginPageHasNoCipherText(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateAccount(context.Background(), store.Account{
		ID: "acc_11", Name: "掉了的", Email: "d@example.com",
		Status: store.StatusSignedOut, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(context.Background(), "acc_11", "ciphertext", now); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/relogin", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "ciphertext") {
		t.Fatalf("the stored password is in the answer: %q", rec.Body.String())
	}
}

// TestTheImportPageSaysThePasswordsAreNotKept says the import data says
// so when the passwords are not kept.
//
// 没有密钥的时候密码不入库。页面上一个字都不说，人就以为每个账号以
// 后都能自己登回去——账号掉线的时候才知道，那时已经晚了。
func TestTheImportPageSaysThePasswordsAreNotKept(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	w.PasswordNote = "密码没有存进库里（没有 MMXCODE_PASSWORD_KEY）。"
	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		PasswordNote string `json:"password_note"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.PasswordNote != w.PasswordNote {
		t.Fatalf("password_note = %q, want %q", out.PasswordNote, w.PasswordNote)
	}
}

// TestTheUploadAnswerIsJSONOnTheWire says the upload's answer reaches
// the browser as JSON.
//
// 这个测试要用真的服务器，不能用 httptest.NewRecorder：Recorder 的
// 头不会像真的服务器那样在 WriteHeader 的时候被定下来，所以头丢了
// 它也看不见。真的服务器上丢了这个头，浏览器拿到的就是
// text/plain，页面上的脚本读不出那个 id，上传明明成功了，页面上却是
// 「失败」。
func TestTheUploadAnswerIsJSONOnTheWire(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)

	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	resp, err := http.Post(srv.URL+"/api/import", part.FormDataContentType(), body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "json") {
		t.Fatalf("content type = %q, want json", ct)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.ID == "" {
		t.Fatal("the answer has no run id")
	}
}

// TestTheWebImportReadsTheCreditsOfTheNewAccount says an account that
// just came in through the page has its credits read.
//
// 导入完了要等上一趟扫描（usage.refresh.scan_every，默认 30 秒）才看
// 得到积分，是不让人话的：刚进来的账号马上就读一次账本。
func TestTheWebImportReadsTheCreditsOfTheNewAccount(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	w.Import = func(ctx context.Context, entries []portability.Record) ([]provision.Result, error) {
		return []provision.Result{{Email: "a@example.com", OK: true, AccountID: "acc_01"}}, nil
	}
	w.runImport("run_1", []portability.Record{{Email: "a@example.com", Password: "pw"}})
	snaps, err := s.LatestUsageSnapshots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 {
		t.Fatalf("the credits of the new account were not read: %d readings", len(snaps))
	}
}

// TestARunThatFailedAsAWholeStillHasAnArrayOfResults says a run that
// failed as a whole keeps a results that the page can read.
//
// 一整趟导入失败的时候（比如密钥配错了），没有一条结果。存下来的那
// 一串以前是 "null"：页面上那个脚本 JSON.parse('null') 解析出来是
// null，接着遍历就炸了，页面上写着「失败」，结果表也不出来。
func TestARunThatFailedAsAWholeStillHasAnArrayOfResults(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	w.Import = func(ctx context.Context, entries []portability.Record) ([]provision.Result, error) {
		return nil, errors.New("the key is not right")
	}
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// The import goes on in the background, so the run is waited for.
	var run store.ImportRun
	for i := 0; i < 100; i++ {
		run, err = s.GetImportRun(context.Background(), out.ID)
		if err == nil && !run.FinishedAt.IsZero() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run.FinishedAt.IsZero() {
		t.Fatalf("the run did not finish: %+v", run)
	}
	if run.Results == "" || !strings.HasPrefix(run.Results, "[") {
		t.Fatalf("results = %q, want an array", run.Results)
	}
	// The stored text has to be an array the page can walk through.
	var results []map[string]any
	if err := json.Unmarshal([]byte(run.Results), &results); err != nil {
		t.Fatal(err)
	}
	// "null" parses all right and then comes out as nothing: the page
	// walks through it and falls over.
	if results == nil {
		t.Fatalf("results = %q, want an array, not a null", run.Results)
	}
}

// TestTheReasonARunFailedAsAWholeIsNotLost says the reason a whole
// run failed does not disappear.
//
// 整趟失败的时候，原因原来既没进日志，也没进结果表：页面上只有「失
// 败 1」，人永远不知道是钥匙写错了还是站点在限流。钥匙写错这一件
// 事，页面上得说得出来。
func TestTheReasonARunFailedAsAWholeIsNotLost(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	w.Import = func(ctx context.Context, entries []portability.Record) ([]provision.Result, error) {
		return nil, errors.New("the key is not right")
	}
	var logged bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(old) })

	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "accounts.txt")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte("a@example.com|pw\n"))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// The import goes on in the background, so the run is waited for.
	var run store.ImportRun
	for i := 0; i < 100; i++ {
		run, err = s.GetImportRun(context.Background(), out.ID)
		if err == nil && !run.FinishedAt.IsZero() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run.FinishedAt.IsZero() {
		t.Fatalf("the run did not finish: %+v", run)
	}
	// The reason has to be in the results: that is what the page shows.
	if !strings.Contains(run.Results, "the key is not right") {
		t.Fatalf("results = %q, want the reason in them", run.Results)
	}
	// 那一行不是账号：这一趟一个账号都没处理成，失败的账号数是零。
	// 把整趟的失败算成账号的失败，页面上就会说「失败 1」，而清单上有
	// 一个账号——那一个其实不是失败在这一趟上的。
	if run.Failed != 0 {
		t.Fatalf("run = %+v, want no account counted as failed", run)
	}
	if run.OK != 0 {
		t.Fatalf("run = %+v, want no account counted as done", run)
	}
	// And in the log: the run has no column of its own for the reason.
	if !strings.Contains(logged.String(), "the key is not right") {
		t.Fatalf("the log does not say why the run failed: %q", logged.String())
	}
}

// TestTheHistorySaysWhyARunFailedAsAWhole says the import data says why a
// run failed as a whole, after a reload.
//
// 整趟没成的导入，成功和失败都是零。刷新一次页面，光看那两个数，看不
// 出这一趟出了什么事——像是这一趟什么都没干。理由得摆在眼前：那一行
// 不是账号，可这一趟确实没成。
func TestTheHistorySaysWhyARunFailedAsAWhole(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateImportRun(context.Background(), store.ImportRun{
		ID: "run_1", Source: "web", StartedAt: now, Total: 1,
	}); err != nil {
		t.Fatal(err)
	}
	results := `[{"email":"（整趟）","ok":false,"whole":true,"message":"整趟导入没能完成：the key is not right"}]`
	if err := s.FinishImportRun(context.Background(), "run_1", now, 0, 0, results); err != nil {
		t.Fatal(err)
	}

	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Runs []struct {
			Whole string `json:"whole"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Runs) != 1 || !strings.Contains(out.Runs[0].Whole, "the key is not right") {
		t.Fatalf("runs = %+v, want the reason the run failed as a whole", out.Runs)
	}
}

// TestTheImportRunSurvivesAResultsThatIsNotAnArray says a run whose
// stored results are not an array still comes out of the endpoint.
//
// 存下来的结果是一串 JSON。那一串以前可能是 "null"，读的时候直接拿走
// 就是 nil 切片 —— 这里守着：不是数组的那一串不该让整个答案掉下去，
// 结果当它没有，台账还在。
func TestTheImportRunSurvivesAResultsThatIsNotAnArray(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	now := time.Now()
	if err := s.CreateImportRun(context.Background(), store.ImportRun{
		ID: "run_1", Source: "web", StartedAt: now, Total: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishImportRun(context.Background(), "run_1", now, 0, 1, "null"); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/import/runs", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Runs []struct {
			ID      string  `json:"id"`
			Results []any   `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Runs) != 1 || out.Runs[0].ID != "run_1" {
		t.Fatalf("runs = %+v, body = %s", out.Runs, rec.Body.String())
	}
}

// do asks the web UI a question and gives back the answer.
//
// 组的那几个接口要问的种类多：一个请求走一遍 recorder，比抄一遍四行强。
func (w *WebUI) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, r)
	return rec
}

// TestTheGroupIsMadeAndChanged says a group can be made and changed
// through the API.
//
// 组在库里，页面上能改 —— 这是这一版跟上一版最不一样的地方。
func TestTheGroupIsMadeAndChanged(t *testing.T) {
	w, _ := newTestWebUI(t)
	body := `{"name":"clash","urls":["http://a:8080","http://b:8080"]}`
	rec := w.do(t, http.MethodPost, "/api/proxy-groups", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	g, err := w.Store.GetProxyGroup(context.Background(), "clash")
	if err != nil {
		t.Fatalf("get the group: %v", err)
	}
	if len(g.URLs) != 2 {
		t.Errorf("the group's addresses are %v", g.URLs)
	}
	// 改组：地址换掉。
	rec = w.do(t, http.MethodPost, "/api/proxy-groups", `{"name":"clash","urls":["http://c:8080"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	g, err = w.Store.GetProxyGroup(context.Background(), "clash")
	if err != nil {
		t.Fatalf("get the group: %v", err)
	}
	if len(g.URLs) != 1 || g.URLs[0] != "http://c:8080" {
		t.Errorf("the group's addresses are %v", g.URLs)
	}
}

// TestTheGroupIsTakenAway says a group can be taken away, and that the
// accounts that pointed at it go back to the global group.
func TestTheGroupIsTakenAway(t *testing.T) {
	w, _ := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	if err := w.Store.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "one", Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create the account: %v", err)
	}
	if err := w.Store.SetAccountOutlet(ctx, "acc_1", "", "clash", now); err != nil {
		t.Fatalf("set the outlet: %v", err)
	}
	rec := w.do(t, http.MethodPost, "/api/proxy-groups", `{"name":"clash","urls":["http://a:8080"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	rec = w.do(t, http.MethodDelete, "/api/proxy-groups?name=clash", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	a, err := w.Store.GetAccount(ctx, "acc_1")
	if err != nil {
		t.Fatalf("get the account: %v", err)
	}
	if a.ProxyGroup != "" {
		t.Errorf("the account still points at the group %q", a.ProxyGroup)
	}
}

// TestTheAccountPointsAtAGroup says an account can be pointed at a group
// through the API, and that the address and the group are one thing.
func TestTheAccountPointsAtAGroup(t *testing.T) {
	w, _ := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	if err := w.Store.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "one", Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create the account: %v", err)
	}
	rec := w.do(t, http.MethodPatch, "/api/accounts/acc_1", `{"proxy_group":"clash"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	a, err := w.Store.GetAccount(ctx, "acc_1")
	if err != nil {
		t.Fatalf("get the account: %v", err)
	}
	if a.ProxyGroup != "clash" {
		t.Errorf("the account's group is %q", a.ProxyGroup)
	}
	// 两个一起给是不行的：账号只有一条出口。
	rec = w.do(t, http.MethodPatch, "/api/accounts/acc_1",
		`{"proxy_group":"clash","proxy_url":"http://a:8080"}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
}

// TestTheCheckinButtonIsThereForEveryAccount says every account's data
// says whether it checked in today and how many days in a row — the
// button is on the page for every account either way.
//
// 自动签到每天 00:00 把大家都签了，按钮于是都没了：人想手动签一个号，
// 按键却不在那儿，看着像坏了。数据这边一个号不少，签过了的也在列表
// 里，带着「今天签了、连着几天」。
func TestTheCheckinButtonIsThereForEveryAccount(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	if err := s.SaveCheckin(ctx, store.Checkin{
		AccountID: "acc_01", Day: s.Today(), Outcome: "claimed", Credit: 25,
		Streak: 3, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	rec := w.do(t, http.MethodGet, "/api/accounts", "")
	if rec.Code != 200 {
		t.Fatalf("code = %d", rec.Code)
	}
	var out struct {
		Accounts []struct {
			ID        string `json:"id"`
			CheckedIn bool   `json:"checked_in"`
			Streak    int    `json:"streak"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].ID != "acc_01" {
		t.Fatalf("accounts = %+v, body = %s", out.Accounts, rec.Body.String())
	}
	if !out.Accounts[0].CheckedIn || out.Accounts[0].Streak != 3 {
		t.Fatalf("account = %+v, want it checked in with a streak of 3", out.Accounts[0])
	}
}

// TestTheCatchupPassRunsAndSaysHowItIsDoing says the catch-up pass
// signs the accounts in and the page can watch it.
//
// 补签是后台的活儿：跑一分多钟。页面上得看着它走到哪儿，完了以后得
// 说得清签上了几个、失败了几个。
func TestTheCatchupPassRunsAndSaysHowItIsDoing(t *testing.T) {
	w, _ := newTestWebUI(t)
	w.CheckinAll = func(ctx context.Context, onStep func(CheckinStep)) {
		onStep(CheckinStep{AccountID: "acc_01", Outcome: "claimed"})
		onStep(CheckinStep{AccountID: "acc_02", Outcome: "done"})
		onStep(CheckinStep{AccountID: "acc_03", Error: "the site said no"})
	}
	rec := w.do(t, http.MethodPost, "/api/checkin", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	// 那一趟是后台跑的：等它跑完，再问它到哪儿了。
	state := w.checkinState(t)
	for state["running"] == true {
		time.Sleep(10 * time.Millisecond)
		state = w.checkinState(t)
	}
	if state["fixed"] != float64(2) {
		t.Errorf("fixed = %v, want 2", state["fixed"])
	}
	if state["failed"] != float64(1) {
		t.Errorf("failed = %v, want 1", state["failed"])
	}
	msg, _ := state["message"].(string)
	if !strings.Contains(msg, "签上 2") || !strings.Contains(msg, "失败 1") {
		t.Errorf("message = %q", msg)
	}
}

// TestTwoCatchupPassesDoNotRunAtOnce says a second catch-up is refused
// while one is running.
//
// 同一个号签两次，站点拒一次是白花一次调用。
func TestTwoCatchupPassesDoNotRunAtOnce(t *testing.T) {
	w, _ := newTestWebUI(t)
	release := make(chan struct{})
	w.CheckinAll = func(ctx context.Context, onStep func(CheckinStep)) {
		<-release
	}
	rec := w.do(t, http.MethodPost, "/api/checkin", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the answer is %d: %s", rec.Code, rec.Body.String())
	}
	rec = w.do(t, http.MethodPost, "/api/checkin", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("the second answer is %d: %s", rec.Code, rec.Body.String())
	}
	close(release)
}

// checkinState asks the page what the catch-up pass is doing.
func (w *WebUI) checkinState(t *testing.T) map[string]any {
	t.Helper()
	rec := w.do(t, http.MethodGet, "/api/checkin", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestACheckinThatSignedTheAccountOutSaysSo says the answer says the
// account was signed out.
//
// 签到把账号签出去了以后，页面得知道：表格里那一格的状态要改，那个号
// 从此在重登那一页上。页面不知道，就只显示一句「签到失败」，人还是
// 不知道这个号已经废了 —— 跟签到之前一模一样。
func TestACheckinThatSignedTheAccountOutSaysSo(t *testing.T) {
	w, _ := newTestWebUI(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/token":
			json.NewEncoder(w).Encode(map[string]any{
				"access_token": "new-access", "refresh_token": "new-refresh", "expires_in": 3600,
			})
		case "/v1/api/user/info":
			w.Write([]byte(`{"data":{"userInfo":{"realUserID":"u1"}}}`))
		case "/minimax-cloud/api/v1/signin/status":
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"base_resp":{"status_code":1000048}}`))
		default:
			http.Error(w, "no upstream in the test", http.StatusNotFound)
		}
	}))
	defer srv.Close()
	w.Mgr.Acc.SetBase(srv.URL, srv.URL)
	w.Mgr.TokenURL = srv.URL + "/oauth2/token"

	req := httptest.NewRequest(http.MethodPost, "/api/accounts/acc_01/checkin", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["signed_out"] != true {
		t.Fatalf("the answer = %s, want the account to be signed out", rec.Body.String())
	}
	if out["refused"] != true {
		t.Fatalf("the answer = %s, want a refusal", rec.Body.String())
	}
}

// magpie 的账号文件：网页上传也认。
func TestTheImportTakesAMagpieFile(t *testing.T) {
	w, s := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "plugin-auth.json")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte(`{"minimax-code-global":{"type":"oauth","access":"mmoat_fake","refresh":"mmort_fake","expires":1798413702279,"realUserID":"578078539524956167","name":"MiniMax000001"}}`))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var run store.ImportRun
	for i := 0; i < 100; i++ {
		run, err = s.GetImportRun(context.Background(), out.ID)
		if err == nil && !run.FinishedAt.IsZero() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run.Total != 1 || run.OK != 1 {
		t.Fatalf("run = %+v", run)
	}
}

// 那个 provider 不在文件里：说的是那句话，不是「没有能用的账号」。
func TestTheImportSaysTheProviderIsNotThere(t *testing.T) {
	w, _ := newTestWebUIWithConfig(t, config.Default())
	body := &bytes.Buffer{}
	part := multipart.NewWriter(body)
	fw, err := part.CreateFormFile("file", "plugin-auth.json")
	if err != nil {
		t.Fatal(err)
	}
	fw.Write([]byte(`{"minimax-code":{"type":"oauth","access":"mmoat_fake","refresh":"mmort_fake"}}`))
	part.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/import", body)
	req.Header.Set("Content-Type", part.FormDataContentType())
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "minimax-code-global") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}
