package provision

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/oauth"
	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/webauth"
)

// 会话那条路：不问密码，也不注册设备。
func TestTheSessionRouteDoesNotAskForThePassword(t *testing.T) {
	c := aChain(&fakeStore{})
	web := c.Web.(*fakeWeb)

	tok, names, err := c.signIn(context.Background(), "a@example.com", "hunter2", "_sid=abc")
	if err != nil {
		t.Fatal(err)
	}
	if tok == nil {
		t.Fatal("no token")
	}
	if len(web.probed) != 0 || len(web.signed) != 0 {
		t.Fatalf("probed = %v, signed = %v", web.probed, web.signed)
	}
	if len(web.approved) != 1 {
		t.Fatalf("approved = %v", web.approved)
	}
	if len(web.sessions) != 1 || web.sessions[0] != "_sid=abc" {
		t.Fatalf("sessions = %v", web.sessions)
	}
	if len(names) != 1 || names[0] != "_sid" {
		t.Fatalf("names = %v", names)
	}
}

// cookie 坏了就试密码。
func TestThePasswordIsTriedWhenTheCookieFails(t *testing.T) {
	c := aChain(&fakeStore{})
	web := c.Web.(*fakeWeb)
	web.sessionErr = errors.New("the session is not good any more")

	tok, _, err := c.signIn(context.Background(), "a@example.com", "hunter2", "_sid=abc")
	if err != nil {
		t.Fatal(err)
	}
	if tok == nil {
		t.Fatal("no token")
	}
	if len(web.signed) != 1 {
		t.Fatalf("signed = %v", web.signed)
	}
}

// 两条路都不通的时候，两段话分开说。
func TestBothWaysFailingAreBothSaid(t *testing.T) {
	c := aChain(&fakeStore{})
	web := c.Web.(*fakeWeb)
	web.sessionErr = errors.New("the session is not good any more")
	web.passwordErrs = []error{&webauth.SiteError{Code: 1200046}}

	_, _, err := c.signIn(context.Background(), "a@example.com", "hunter2", "_sid=abc")
	if err == nil {
		t.Fatal("no error")
	}
	var pe *Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(pe.Message, "cookie") || !strings.Contains(pe.Message, "密码") {
		t.Fatalf("message = %q", pe.Message)
	}
}

// 站点答 401：说的是这份 cookie 不能用了，不是这个账号坏了。
func TestTheExpiredCookieIsSaidSo(t *testing.T) {
	c := aChain(&fakeStore{})
	web := c.Web.(*fakeWeb)
	web.approveErr = fmt.Errorf("approve: %w", webauth.ErrSessionExpired)

	_, _, err := c.signIn(context.Background(), "a@example.com", "", "_sid=abc")
	if err == nil {
		t.Fatal("no error")
	}
	var pe *Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(pe.Message, "cookie 过期了") {
		t.Fatalf("message = %q", pe.Message)
	}
}

// 令牌那条路：一个网页登录的请求都不发。
func TestTheTokenRouteDoesNotTalkToTheWeb(t *testing.T) {
	c := aChain(&fakeStore{})
	web := c.Web.(*fakeWeb)

	tok, _, err := c.signInToken(context.Background(), portability.Record{
		Email: "a@example.com", Access: "AAA", Refresh: "RRR", Subject: "42",
	})
	if err != nil {
		t.Fatal(err)
	}
	if tok.Access != "AAA" {
		t.Fatalf("token = %+v", tok)
	}
	if len(web.probed) != 0 || len(web.signed) != 0 {
		t.Fatalf("the web was talked to: %+v", web)
	}
}

// 令牌过期了就先换一次。
func TestAnExpiredTokenIsRefreshedFirst(t *testing.T) {
	c := aChain(&fakeStore{})
	var refreshed []string
	c.Refresh = func(ctx context.Context, refresh string) (*oauth.Token, error) {
		refreshed = append(refreshed, refresh)
		return &oauth.Token{Access: "NEW", Refresh: "NEWREF", Subject: "42"}, nil
	}

	tok, done, err := c.signInToken(context.Background(), portability.Record{
		Email: "a@example.com", Access: "OLD", Refresh: "RRR",
		ExpiresAt: time.Unix(1700000000, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !done {
		t.Fatal("it was not refreshed")
	}
	if tok.Access != "NEW" {
		t.Fatalf("token = %+v", tok)
	}
	if len(refreshed) != 1 || refreshed[0] != "RRR" {
		t.Fatalf("refreshed = %v", refreshed)
	}
}

// 令牌过期了又没有刷新令牌：这个号活不过今天。
func TestAnExpiredTokenWithNoRefreshIsSaid(t *testing.T) {
	c := aChain(&fakeStore{})
	_, _, err := c.signInToken(context.Background(), portability.Record{
		Email: "a@example.com", Access: "OLD",
		ExpiresAt: time.Unix(1700000000, 0),
	})
	if err == nil {
		t.Fatal("no error")
	}
	var pe *Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(pe.Message, "刷新令牌") {
		t.Fatalf("message = %q", pe.Message)
	}
}

// 导进来的 cookie 要存进库里：以后掉线了还得用它。
func TestTheImportStoresTheCookie(t *testing.T) {
	st := &fakeStore{}
	c := aChain(st)
	c.Keeper = func(text string) (string, error) { return "cipher:" + text, nil }

	res, err := c.Import(context.Background(), portability.Record{
		Email: "a@example.com", Password: "hunter2", Cookie: "_sid=abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
	if len(st.cookie) != 1 || st.cookie[0] != "acc_1:cipher:_sid=abc" {
		t.Fatalf("cookies = %v", st.cookie)
	}
	if len(st.password) != 1 || st.password[0] != "acc_1:cipher:hunter2" {
		t.Fatalf("passwords = %v", st.password)
	}
	if res.Stage != StageSession {
		t.Fatalf("stage = %q", res.Stage)
	}
}

// cookie 里有什么名字，要说出来：人得知道站点那几样是不是在里面。
func TestTheImportSaysWhatCookiesCameIn(t *testing.T) {
	st := &fakeStore{}
	c := aChain(st)
	res, err := c.Import(context.Background(), portability.Record{
		Email: "a@example.com", Cookie: "_sid=abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Message, "cookie:") {
		t.Fatalf("message = %q", res.Message)
	}
}

// 令牌那条路：一个网页登录的请求都不发。
func TestTheImportWithATokenDoesNotTouchTheWeb(t *testing.T) {
	st := &fakeStore{}
	c := aChain(st)
	web := c.Web.(*fakeWeb)

	res, err := c.Import(context.Background(), portability.Record{
		Email: "a@example.com", Access: "AAA", Refresh: "RRR", Subject: "42",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
	if len(web.probed) != 0 || len(web.signed) != 0 || len(web.approved) != 0 {
		t.Fatalf("the web was talked to: %+v", web)
	}
	if res.Stage != StageToken {
		t.Fatalf("stage = %q", res.Stage)
	}
	if len(st.tokens) != 1 || st.tokens[0] != "acc_1:RRR" {
		t.Fatalf("tokens = %v", st.tokens)
	}
}

// 令牌废了又没有刷新令牌：这个号活不过今天。
func TestTheImportWithARefusedTokenSaysSo(t *testing.T) {
	c := aChain(&fakeStore{})
	c.Identity = func(ctx context.Context, access, subject string) (account.Identity, error) {
		return account.Identity{}, errors.New("the token is refused")
	}
	_, err := c.Import(context.Background(), portability.Record{
		Email: "a@example.com", Access: "OLD",
	})
	if err == nil {
		t.Fatal("no error")
	}
	var pe *Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(pe.Message, "刷新令牌") {
		t.Fatalf("message = %q", pe.Message)
	}
}

// 记录里带了出口，就把这个新账号的出口设上。
func TestTheImportSetsTheOutletTheRecordNames(t *testing.T) {
	st := &fakeStore{}
	c := aChain(st)
	_, err := c.Import(context.Background(), portability.Record{
		Email: "a@example.com", Password: "hunter2",
		ProxyGroup: "g1", ProxyURL: "http://127.0.0.1:7890",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.groups) != 1 || st.groups[0] != "acc_1:http://127.0.0.1:7890" {
		t.Fatalf("groups = %v", st.groups)
	}
}

// 刷新出来的令牌读不出 subject：原来的那个要带过去。
//
// 站点给的是不透明的令牌（不是 JWT），读不出 claims。签名要用的那个
// 用户 id 得带着走：换了个令牌不等于换了个人。
func TestTheSubjectGoesWithTheRefreshedToken(t *testing.T) {
	c := aChain(&fakeStore{})
	c.Refresh = func(ctx context.Context, refresh string) (*oauth.Token, error) {
		return &oauth.Token{Access: "NEW", Refresh: "NEWREF"}, nil
	}
	tok, done, err := c.signInToken(context.Background(), portability.Record{
		Email: "a@example.com", Access: "OLD", Refresh: "RRR", Subject: "42",
		ExpiresAt: time.Unix(1700000000, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !done {
		t.Fatal("it was not refreshed")
	}
	if tok.Subject != "42" {
		t.Fatalf("subject = %q", tok.Subject)
	}
}
