package webauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 用 cookie 批准设备码的时候，那个 cookie 得跟着请求走。
func TestTheSessionCookieGoesWithTheRequest(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Cookie"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"groups":[{"group_id":"g1","is_default":true}]}`))
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL})
	names, err := c.UseSession("_sid=abc123; other=xyz")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "_sid" || names[1] != "other" {
		t.Fatalf("names = %v", names)
	}
	if err := c.Approve(context.Background(), "ABCD"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("the server saw %d requests", len(seen))
	}
	for _, got := range seen {
		if !strings.Contains(got, "_sid=abc123") {
			t.Fatalf("the cookie did not go with the request: %q", got)
		}
	}
}

// 一串读不出东西的 cookie 不是 cookie：得说清楚。
func TestACookieWithoutAnythingInItIsRefused(t *testing.T) {
	c := New(Options{BaseURL: "https://account.example.com"})
	if _, err := c.UseSession("nothing here"); err == nil {
		t.Fatal("no error")
	}
}

func TestAnEmptyCookieIsRefused(t *testing.T) {
	c := New(Options{BaseURL: "https://account.example.com"})
	if _, err := c.UseSession(""); err == nil {
		t.Fatal("no error")
	}
}

// 值里可以有 "="：base64 的尾巴就是那么写的。
func TestTheValueKeepsItsEqualsSigns(t *testing.T) {
	c := New(Options{BaseURL: "https://account.example.com"})
	names, err := c.UseSession("_sid=B1|abc==")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "_sid" {
		t.Fatalf("names = %v", names)
	}
}
