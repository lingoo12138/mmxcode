package portability

import (
	"strings"
	"testing"
)

// magpieFile is a fake magpie account file.
//
// 真文件里有真令牌，这里全是假的：测试里不许出现真的 access/refresh。
const magpieFile = `{
  "minimax-code-global": {
    "type": "oauth",
    "access": "mmoat_fake_one",
    "refresh": "mmort_fake_one",
    "expires": 1798413702279,
    "accountId": "MiniMax000001",
    "uid": "578078539524956167",
    "realUserID": "578078539524956167",
    "name": "MiniMax000001"
  },
  "minimax-code-global#ouv85s": {
    "type": "oauth",
    "access": "mmoat_fake_two",
    "refresh": "mmort_fake_two",
    "expires": 1798413679753,
    "accountId": "someone@example.com",
    "uid": "578078539524956168",
    "realUserID": "578078539524956168",
    "name": "MiniMax000002",
    "email": "someone@example.com"
  },
  "minimax-code-global#empty": {
    "type": "oauth"
  },
  "minimax-code": {
    "type": "oauth",
    "access": "mmoat_fake_cn",
    "refresh": "mmort_fake_cn",
    "expires": 1798413679753
  },
  "mmxcode": {
    "type": "api-key",
    "key": "sk-fake"
  }
}`

// magpie 的文件：拿的是那个 provider 的账号，别的 provider 一个都不拿。
func TestTheMagpieFileGivesTheAccountsOfOneProvider(t *testing.T) {
	recs, bad, ok := parseMagpie([]byte(magpieFile), MagpieProvider)
	if !ok {
		t.Fatal("the file was not told apart as magpie's")
	}
	if len(bad) != 1 {
		t.Fatalf("bad = %+v", bad)
	}
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2: %+v", len(recs), recs)
	}
	first := recs[0]
	if first.Access != "mmoat_fake_one" || first.Refresh != "mmort_fake_one" {
		t.Fatalf("first = %+v", first)
	}
	if first.Email != "" || first.Name != "MiniMax000001" {
		t.Fatalf("first = %+v", first)
	}
	// subject 是签名用的那个用户 id：magpie 的令牌是不透明的，读不出来，
	// 只能靠 magpie 给的 realUserID。
	if first.Subject != "578078539524956167" {
		t.Fatalf("subject = %q", first.Subject)
	}
	// 过期时间是毫秒：1798413702279 是 2026-12-27 23:21:42。
	if got := first.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z"); got != "2026-12-27T23:21:42Z" {
		t.Fatalf("expires = %q", got)
	}
	second := recs[1]
	if second.Email != "someone@example.com" {
		t.Fatalf("second = %+v", second)
	}
	// 中国站那个 provider 的令牌不在这儿拿：那边的令牌在这儿用不了。
	for _, rec := range recs {
		if rec.Access == "mmoat_fake_cn" {
			t.Fatalf("the other provider's account was taken: %+v", rec)
		}
	}
}

// magpie 的文件里没有令牌的那一条，是一条坏行。
func TestTheMagpieEntryWithoutATokenIsABadLine(t *testing.T) {
	_, bad, _ := parseMagpie([]byte(magpieFile), MagpieProvider)
	if len(bad) != 1 {
		t.Fatalf("bad = %+v", bad)
	}
	if !strings.Contains(bad[0].Reason, "没有令牌") {
		t.Fatalf("reason = %q", bad[0].Reason)
	}
	if bad[0].Text != "minimax-code-global#empty" {
		t.Fatalf("text = %q", bad[0].Text)
	}
}

// 消息里不许有令牌。
func TestTheMagpieMessagesCarryNoToken(t *testing.T) {
	_, bad, _ := parseMagpie([]byte(magpieFile), MagpieProvider)
	for _, b := range bad {
		if strings.Contains(b.Reason+b.Text, "mmoat_") || strings.Contains(b.Reason+b.Text, "mmort_") {
			t.Fatalf("the message carries a token: %+v", b)
		}
	}
}

// 清单不是 magpie 的文件：清单每一行的值都是字符串，没有一个是对象。
func TestTheListIsNotMagpiesFile(t *testing.T) {
	_, _, ok := parseMagpie([]byte(`{"email":"a@example.com","access_token":"AAA"}`), MagpieProvider)
	if ok {
		t.Fatal("the list was taken for magpie's file")
	}
}

// 文件后面还有东西：不是 magpie 的文件。
func TestTheFileWithSomethingAfterItIsNotMagpies(t *testing.T) {
	_, _, ok := parseMagpie([]byte(magpieFile+" and more"), MagpieProvider)
	if ok {
		t.Fatal("the file was taken for magpie's file")
	}
}

// 那个 provider 不在文件里：这句话得说清楚是哪个 provider 不在。
func TestTheProviderThatIsNotThereIsSaid(t *testing.T) {
	recs, bad, ok := parseMagpie([]byte(magpieFile), "other-provider")
	if !ok {
		t.Fatal("the file was not told apart as magpie's")
	}
	if len(recs) != 0 {
		t.Fatalf("recs = %+v", recs)
	}
	if len(bad) != 1 || bad[0].Line != 0 {
		t.Fatalf("bad = %+v", bad)
	}
	if !strings.Contains(bad[0].Reason, "other-provider") {
		t.Fatalf("reason = %q", bad[0].Reason)
	}
	// 文件里有的 provider 得列出来：只列 id，别的东西一个都不列。
	if !strings.Contains(bad[0].Reason, "mmxcode") {
		t.Fatalf("reason = %q", bad[0].Reason)
	}
}

// Read 两种形状都认。
func TestReadTakesTheListAndTheMagpieFile(t *testing.T) {
	recs, bad := Read(strings.NewReader("a@example.com|pw\n"))
	if len(bad) != 0 || len(recs) != 1 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if recs[0].Email != "a@example.com" || recs[0].Password != "pw" {
		t.Fatalf("recs = %+v", recs)
	}
	mag, _ := Read(strings.NewReader(magpieFile))
	if len(mag) != 2 {
		t.Fatalf("mag = %+v", mag)
	}
}
