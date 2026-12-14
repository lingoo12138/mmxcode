package checkin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/upstream"
)

// panel makes a seven-day panel, with the given day's status.
func panel(todayStatus int, todayIsToday bool) string {
	days := make([]map[string]any, 7)
	for i := 0; i < 7; i++ {
		status := 1
		switch {
		case i == 3:
			status = todayStatus
		case i < 3:
			status = 3
		}
		days[i] = map[string]any{
			"day_no":   i + 1,
			"status":   status,
			"is_today": i == 3 && todayIsToday,
			"points":   25,
		}
	}
	return `{"data":{"days":[` + join(days) + `]}}`
}

func join(days []map[string]any) string {
	out := ""
	for i, d := range days {
		if i > 0 {
			out += ","
		}
		out += `{"day_no":` + itoa(d["day_no"].(int)) +
			`,"status":` + itoa(d["status"].(int)) +
			`,"is_today":` + boolstr(d["is_today"].(bool)) +
			`,"points":25}`
	}
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	s := ""
	for i > 0 {
		s = string(rune('0'+i%10)) + s
		i /= 10
	}
	return s
}

func boolstr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func testAccountClient(t *testing.T, srv *httptest.Server) *account.Client {
	t.Helper()
	up := upstream.New(upstream.Options{Timeout: 5 * time.Second})
	c := account.New(up)
	c.SetBase(srv.URL, srv.URL)
	return c
}

func TestAlreadyCheckedIn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/minimax-cloud/api/v1/signin/status" {
			w.Write([]byte(panel(3, true)))
			return
		}
		t.Errorf("unexpected path %s", r.URL.Path)
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != "done" {
		t.Fatalf("outcome = %q", out.Outcome)
	}
	if out.Streak != 4 {
		t.Fatalf("streak = %d, want 4", out.Streak)
	}
}

func TestClaim(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/minimax-cloud/api/v1/signin/status":
			w.Write([]byte(panel(2, true)))
		case "/minimax-cloud/api/v1/signin/claim":
			w.Write([]byte(`{"data":{"claim_result":1,"points":25}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != "claimed" {
		t.Fatalf("outcome = %q", out.Outcome)
	}
	if out.Credit != 25 {
		t.Fatalf("credit = %v", out.Credit)
	}
	if out.Streak != 4 {
		t.Fatalf("streak = %d, want 4", out.Streak)
	}
}

func TestClaimAlreadyDoneToday(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/minimax-cloud/api/v1/signin/status":
			w.Write([]byte(panel(2, true)))
		case "/minimax-cloud/api/v1/signin/claim":
			w.Write([]byte(`{"data":{"claim_result":2,"points":25}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != "done" {
		t.Fatalf("outcome = %q", out.Outcome)
	}
}

func TestIneligible(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(panel(4, true)))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != "ineligible" {
		t.Fatalf("outcome = %q", out.Outcome)
	}
}

func TestInactive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(panel(1, true)))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != "inactive" {
		t.Fatalf("outcome = %q", out.Outcome)
	}
}

func TestMalformedPanel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"days":[{"day_no":1,"status":3}]}}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	if _, err := c.Run(context.Background(), "tok", "1234567890"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestNoPanel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{}}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	if _, err := c.Run(context.Background(), "tok", "1234567890"); err == nil {
		t.Fatal("expected an error")
	}
}

// TestRefusedByHTTP says a 401 is a failed check-in, not an error.
//
// 401 是“签到被拒”，是一个结果，不是一个意外。
func TestRefusedByHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"invalid access token"}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeFailed {
		t.Fatalf("outcome = %q, want %q", out.Outcome, OutcomeFailed)
	}
}

// TestRefusedByBusinessCode says MiniMax's own refusal is the same event.
//
// 200 的回答里带 1000048，和 401 是一件事：签到被拒。
func TestRefusedByBusinessCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"statusInfo":{"code":1000048,"message":"the sign-in was refused"}}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeFailed {
		t.Fatalf("outcome = %q, want %q", out.Outcome, OutcomeFailed)
	}
}

// TestUnknownClaimResult says a claim that says nothing is not a claim.
//
// 回答里没有 claim_result 时，不能当成“已经签到过了”——那会把一次
// 没有发生的签到记成完成了。
func TestUnknownClaimResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/minimax-cloud/api/v1/signin/status":
			w.Write([]byte(panel(2, true)))
		case "/minimax-cloud/api/v1/signin/claim":
			w.Write([]byte(`{"data":{}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err == nil {
		t.Fatalf("outcome = %+v, want an error", out)
	}
	if !strings.Contains(err.Error(), "claim_result") {
		t.Fatalf("error = %q", err.Error())
	}
}

// TestARefusedSignInIsMarkedAsRefused says the refusal is kept apart
// from the other failures.
//
// 「签到没成」有两种：站点不认这个号，和站点自己出了毛病（网络断了，
// 面板坏了）。第一种要续签一次再问一次 —— 令牌可能只是过期了。第二种
// 不用：把它推进重登是冤枉一个好号。所以这个区别得留在结果里。
func TestARefusedSignInIsMarkedAsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"invalid access token"}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if !out.Refused {
		t.Fatalf("the outcome = %+v, want a refusal", out)
	}
}

// TestAFailureThatIsNotARefusalIsNotARefusal says the other kind of
// failure is not mistaken for a refusal.
//
// 面板坏了不是站点不认这个号。把坏的当被拒，那个号就白被签出去了。
func TestAFailureThatIsNotARefusalIsNotARefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"the site is having a bad moment"}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err == nil {
		t.Fatalf("the outcome = %+v, want an error", out)
	}
	if out.Refused {
		t.Fatalf("the outcome = %+v, want no refusal", out)
	}
}

// TestAServerErrorIsAskedAgain says a site having a bad moment is asked
// once more.
//
// 站点自己出了毛病（500）跟这个号没关系：号是好的，站点抽风。网关在聊天
// 那一路也是这么做的 —— 5xx 等一等，再问它一次。签到这一路以前一次就
// 放弃了，今天的积分就这么没了。
func TestAServerErrorIsAskedAgain(t *testing.T) {
	var panels atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/minimax-cloud/api/v1/signin/status" {
			t.Errorf("unexpected path %s", r.URL.Path)
			return
		}
		if panels.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":"the site is having a bad moment"}`))
			return
		}
		w.Write([]byte(panel(3, true)))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeDone {
		t.Fatalf("outcome = %q", out.Outcome)
	}
	if panels.Load() != 2 {
		t.Fatalf("the panel was read %d times, want 2", panels.Load())
	}
}

// TestAServerErrorThatKeepsComingIsToldWhichCallFailed says the error
// says where it came from.
//
// 一句「HTTP 500」看不出是什么坏了：面板读不到，还是领积分领不到？两
// 件事的治法不一样。
func TestAServerErrorThatKeepsComingIsToldWhichCallFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"the site is having a bad moment"}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	_, err := c.Run(context.Background(), "tok", "1234567890")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "the panel could not be read") {
		t.Fatalf("error = %q", err.Error())
	}
	// 站点自己说的话也要在错里：只有状态码，谁也看不出站点答了什么。
	if !strings.Contains(err.Error(), "the site is having a bad moment") {
		t.Fatalf("error = %q, want it to say what the site said", err.Error())
	}
}

// TestAFailingClaimSaysSo says a claim that could not be done says so.
func TestAFailingClaimSaysSo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/minimax-cloud/api/v1/signin/status":
			w.Write([]byte(panel(2, true)))
		case "/minimax-cloud/api/v1/signin/claim":
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":"the site is having a bad moment"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	_, err := c.Run(context.Background(), "tok", "1234567890")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "the claim could not be read") {
		t.Fatalf("error = %q", err.Error())
	}
}

// TestACheckinThatMiniMaxRefusesBecauseThereIsNoSubscription says the
// account is told it cannot check in.
//
// 国际站的每日签到现在是订阅用户的福利（MiniMax 的公告，2026-12；magpie
// 的 issue plugins#2450 里有四个真号验过）：没订阅的号签不了，站点用
// 1406011050 这么答。CN 站还是人人能签。
//
// 这跟「站点抽风」是两回事：抽风要等一等再问，这个等也没用 —— 这个号就
// 是没有套餐。所以不等，也不去问领积分那一趟。
func TestACheckinThatMiniMaxRefusesBecauseThereIsNoSubscription(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"message":"Something went wrong. Please try again later.","code":1406011050}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeNotSubscribed {
		t.Fatalf("outcome = %q, want %q", out.Outcome, OutcomeNotSubscribed)
	}
	if !strings.Contains(out.Message, "subscriber") {
		t.Errorf("message = %q, want it to say the check-in is for subscribers", out.Message)
	}
	if calls.Load() != 1 {
		t.Fatalf("the site was asked %d times, want 1 (no retry, no claim)", calls.Load())
	}
}

// TestACheckinWhosePanelIsBrokenStillClaims says the credits are still
// claimed when the panel cannot be read.
//
// 面板是「这一周七天的日历」，领积分是「今天领没领」：两件事。站点坏一
// 件的时候另一件还好，是见过的 —— MiniMax 对 Global 站的签到答 500
// （magpie 的 plugins#2326）的时候，炸的正是面板那一趟。
//
// 面板读不到就放弃，等于今天的积分白扔。所以面板读不到的时候，直接去问
// 领积分那一趟：它自己会说成没领（2）还是领到了（1）。
func TestACheckinWhosePanelIsBrokenStillClaims(t *testing.T) {
	var claims atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/minimax-cloud/api/v1/signin/status":
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"message":"Something went wrong. Please try again later.","code":1406011999}`))
		case "/minimax-cloud/api/v1/signin/claim":
			claims.Add(1)
			w.Write([]byte(`{"data":{"claim_result":1,"points":25}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeClaimed {
		t.Fatalf("outcome = %q, want %q", out.Outcome, OutcomeClaimed)
	}
	if out.Credit != 25 {
		t.Fatalf("credit = %v, want 25", out.Credit)
	}
	if claims.Load() != 1 {
		t.Fatalf("the claim was asked %d times, want 1", claims.Load())
	}
}

// TestACheckinWhosePanelIsBrokenAndTodayIsClaimed says a day that was
// already claimed is said as such.
func TestACheckinWhosePanelIsBrokenAndTodayIsClaimed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/minimax-cloud/api/v1/signin/status":
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"message":"Something went wrong. Please try again later.","code":1406011999}`))
		case "/minimax-cloud/api/v1/signin/claim":
			w.Write([]byte(`{"data":{"claim_result":2,"points":25}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	out, err := c.Run(context.Background(), "tok", "1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeDone {
		t.Fatalf("outcome = %q, want %q", out.Outcome, OutcomeDone)
	}
}

// TestACheckinWhosePanelAndClaimAreBothBroken says both trips are named.
//
// 只说面板的话，看不出是面板坏了还是整个签到都没了 —— 这是两回事：前者
// 还有救，后者只能等 MiniMax。
func TestACheckinWhosePanelAndClaimAreBothBroken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"message":"Something went wrong. Please try again later.","code":1406011999}`))
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	_, err := c.Run(context.Background(), "tok", "1234567890")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "the panel could not be read") {
		t.Errorf("error = %q, want it to say the panel could not be read", err.Error())
	}
	if !strings.Contains(err.Error(), "the claim could not be read either") {
		t.Errorf("error = %q, want it to say the claim could not be read either", err.Error())
	}
}

// TestACheckinWhosePanelIsGoneDoesNotClaim says a panel that is not
// there is not asked for the credits.
//
// 面板答 404 是那一趟没有了，不是站点抽风 —— 这时候去问领积分是白问。
func TestACheckinWhosePanelIsGoneDoesNotClaim(t *testing.T) {
	var claims atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/minimax-cloud/api/v1/signin/claim" {
			claims.Add(1)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := New(testAccountClient(t, srv))
	_, err := c.Run(context.Background(), "tok", "1234567890")
	if err == nil {
		t.Fatal("expected an error")
	}
	if claims.Load() != 0 {
		t.Fatalf("the claim was asked %d times, want none", claims.Load())
	}
}
