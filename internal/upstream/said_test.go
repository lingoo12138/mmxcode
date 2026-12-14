package upstream

import (
	"strings"
	"testing"
)

// TestSaidReadsTheErrorFields says what a JSON answer is read as.
//
// 只有状态码的时候，谁也看不出站点到底答了什么 —— 签到的那个 500（magpie
// 的 plugins#2326）就是这样。所以要把回答里的那几个字段读出来：报错的、
// 消息、码。
func TestSaidReadsTheErrorFields(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"the error is a string", `{"error":"invalid access token"}`, "error invalid access token"},
		{"the error is an object", `{"error":{"message":"bad token","code":42}}`, "error bad token; code 42"},
		{"the error object names a type", `{"error":{"msg":"nope","type":"auth"}}`, "error nope; code auth"},
		{"a message of its own", `{"message":"quota is out","code":1008}`, "quota is out; code 1008"},
		{"the base answer", `{"base_resp":{"status_code":1004,"status_msg":"nothing"}}`, "nothing; code 1004"},
		{"the status info", `{"statusInfo":{"code":1008,"message":"too fast"}}`, "too fast; code 1008"},
		{"a code of zero is no code", `{"code":0,"message":"all good"}`, "all good"},
		{"the same words twice are said once", `{"error":"invalid access token","message":"invalid access token"}`, "error invalid access token"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Said([]byte(c.body), ""); got != c.want {
				t.Errorf("Said(%s) = %q, want %q", c.body, got, c.want)
			}
		})
	}
}

// TestSaidFallsBackToTheFirstWords says an answer that is not JSON is
// read as its first words.
func TestSaidFallsBackToTheFirstWords(t *testing.T) {
	got := Said([]byte("  Internal\n  Server Error  "), "")
	if got != "Internal Server Error" {
		t.Errorf("Said = %q, want %q", got, "Internal Server Error")
	}
}

// TestSaidDropsTheTagsOfAPage says an HTML page is read as its words
// and not as its markup.
func TestSaidDropsTheTagsOfAPage(t *testing.T) {
	body := "<html><head><title>500</title></head><body><h1>Server Error</h1></body></html>"
	got := Said([]byte(body), "")
	if got != "500 Server Error" {
		t.Errorf("Said = %q, want %q", got, "500 Server Error")
	}
}

// TestSaidMasksTheTokens says a token in the answer is not shown.
//
// 回答里偶尔会带一段像令牌的东西（访问令牌本身、一个 JWT、一个 Bearer 的
// 值）。它在日志里、也在页面上，不能照抄。
func TestSaidMasksTheTokens(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		access string
		want   string
	}{
		{
			name:   "the access token itself",
			body:   `{"message":"token eyJhbGciOiJIUzI1NiJ9abcdefg rejected"}`,
			access: "eyJhbGciOiJIUzI1NiJ9abcdefg",
			want:   "token … rejected",
		},
		{
			name: "a jwt",
			body: `{"message":"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N was rejected"}`,
			want: "… was rejected",
		},
		{
			name: "a bearer value",
			body: `{"message":"Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N"}`,
			want: "Bearer …",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Said([]byte(c.body), c.access)
			if got != c.want {
				t.Errorf("Said = %q, want %q", got, c.want)
			}
		})
	}
}

// TestSaidKeepsTheAnswerShort says a long answer is cut short.
func TestSaidKeepsTheAnswerShort(t *testing.T) {
	got := Said([]byte(strings.Repeat("x", 500)), "")
	if len([]rune(got)) != 201 {
		t.Errorf("Said = %d runes, want 201", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("Said = %q, want it to end with an ellipsis", got)
	}
}

// TestSaidOfAnEmptyAnswer says an answer with nothing in it says so.
func TestSaidOfAnEmptyAnswer(t *testing.T) {
	if got := Said([]byte("   "), ""); got != "an empty reply" {
		t.Errorf("Said = %q, want %q", got, "an empty reply")
	}
}

// TestCodeReadsTheCode says the code the answer carried is read.
//
// 有些错只有码没有话（MiniMax 对签到答的那个 1406011050 就是这样）：码
// 就是全部的话，所以它也得读得出来。
func TestCodeReadsTheCode(t *testing.T) {
	cases := []struct {
		body string
		want int
		ok   bool
	}{
		{`{"code":1406011050}`, 1406011050, true},
		{`{"message":"boom","code":1406011050}`, 1406011050, true},
		{`{"error_code":42}`, 42, true},
		{`{"status_code":1004}`, 1004, true},
		{`{"base_resp":{"status_code":1004}}`, 1004, true},
		{`{"statusInfo":{"code":1008}}`, 1008, true},
		{`{"code":"1406011050"}`, 1406011050, true},
		{`{"code":0}`, 0, false},
		{`{"message":"no code here"}`, 0, false},
		{`not json at all`, 0, false},
	}
	for _, c := range cases {
		got, ok := Code([]byte(c.body))
		if got != c.want || ok != c.ok {
			t.Errorf("Code(%s) = %d, %v; want %d, %v", c.body, got, ok, c.want, c.ok)
		}
	}
}
