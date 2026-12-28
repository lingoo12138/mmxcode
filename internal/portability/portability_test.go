package portability

import (
	"strings"
	"testing"
	"time"
)

// 老清单还得认：现在库里那些号就是这么进来的。
func TestTheOldListIsStillRead(t *testing.T) {
	list := `
# 这是注释
a@example.com|password

b@example.com|pass|with|bar
`
	recs, bad := Parse(strings.NewReader(list))
	if len(recs) != 2 {
		t.Fatalf("got %d records: %+v", len(recs), recs)
	}
	if recs[0].Email != "a@example.com" || recs[0].Password != "password" {
		t.Fatalf("record = %+v", recs[0])
	}
	if recs[1].Password != "pass|with|bar" {
		t.Fatalf("the password kept only its first part: %q", recs[1].Password)
	}
	if len(bad) != 0 {
		t.Fatalf("got %d bad lines: %+v", len(bad), bad)
	}
}

func TestTheJSONLinesAreRead(t *testing.T) {
	list := `{"email":"a@example.com","password":"pw","cookie":"_sid=abc"}
{"email":"b@example.com","access_token":"eyJ","refresh_token":"rrr","expires_at":"2026-12-28T20:00:00Z","subject":"123"}`
	recs, bad := Parse(strings.NewReader(list))
	if len(recs) != 2 || len(bad) != 0 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if recs[0].Cookie != "_sid=abc" {
		t.Fatalf("cookie = %q", recs[0].Cookie)
	}
	if recs[1].Access != "eyJ" || recs[1].Refresh != "rrr" {
		t.Fatalf("record = %+v", recs[1])
	}
	if recs[1].Subject != "123" {
		t.Fatalf("subject = %q", recs[1].Subject)
	}
	want := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	if !recs[1].ExpiresAt.Equal(want) {
		t.Fatalf("expires = %v, want %v", recs[1].ExpiresAt, want)
	}
}

func TestTheTwoKindsOfLinesCanBeInOneFile(t *testing.T) {
	list := "a@example.com|pw\n" + `{"email":"b@example.com","cookie":"_sid=abc"}` + "\n"
	recs, bad := Parse(strings.NewReader(list))
	if len(recs) != 2 || len(bad) != 0 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if recs[0].Password != "pw" || recs[1].Cookie != "_sid=abc" {
		t.Fatalf("recs = %+v", recs)
	}
}

// 令牌那几个字段是从不同地方抄来的，名字不统一：都认。
func TestTheTokenFieldsHaveMoreThanOneName(t *testing.T) {
	line := `{"email":"a@example.com","access":"AAA","refresh":"RRR","expiry":"2026-12-28T20:00:00Z","sub":"42"}`
	recs, bad := Parse(strings.NewReader(line))
	if len(recs) != 1 || len(bad) != 0 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if recs[0].Access != "AAA" || recs[0].Refresh != "RRR" || recs[0].Subject != "42" {
		t.Fatalf("record = %+v", recs[0])
	}
}

func TestTheExpiryIsAlsoReadAsSeconds(t *testing.T) {
	line := `{"email":"a@example.com","access_token":"AAA","expires_at":1766961600}`
	recs, bad := Parse(strings.NewReader(line))
	if len(recs) != 1 || len(bad) != 0 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	want := time.Unix(1766961600, 0).UTC()
	if !recs[0].ExpiresAt.Equal(want) {
		t.Fatalf("expires = %v, want %v", recs[0].ExpiresAt, want)
	}
}

// 一行坏掉的 JSON 里可能有 cookie 和令牌：它的原文哪儿也不去。
func TestABadJSONLineDoesNotKeepItsSecrets(t *testing.T) {
	line := `{"email":"not-an-email","cookie":"_sid=secret","password":"pw"}`
	recs, bad := Parse(strings.NewReader(line))
	if len(recs) != 0 || len(bad) != 1 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if strings.Contains(bad[0].Text, "secret") || strings.Contains(bad[0].Text, "pw") {
		t.Fatalf("the bad line keeps a secret: %+v", bad[0])
	}
}

func TestALineWithNothingToSignInWith(t *testing.T) {
	recs, bad := Parse(strings.NewReader(`{"email":"a@example.com"}`))
	if len(recs) != 0 || len(bad) != 1 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
}

func TestTheSameEmailTwiceIsOnlyOneAccount(t *testing.T) {
	recs, bad := Parse(strings.NewReader("a@example.com|p\na@example.com|q\n"))
	if len(recs) != 1 || len(bad) != 1 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if bad[0].Line != 2 {
		t.Errorf("the line is %d, want 2", bad[0].Line)
	}
}

func TestTheLineNumberIsKept(t *testing.T) {
	recs, bad := Parse(strings.NewReader("# 注释\na@example.com|pw\n"))
	if len(recs) != 1 || len(bad) != 0 {
		t.Fatalf("recs = %+v, bad = %+v", recs, bad)
	}
	if recs[0].Line != 2 {
		t.Fatalf("the line is %d, want 2", recs[0].Line)
	}
}

// 写出去的这份文件丢回导入的框里，还是那些账号。
func TestTheRecordsAreWrittenAndReadBack(t *testing.T) {
	want := []Record{
		{Email: "a@example.com", Password: "pw", Cookie: "_sid=abc"},
		{Email: "b@example.com", Access: "AAA", Refresh: "RRR",
			ExpiresAt: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC), Subject: "42"},
	}
	var buf strings.Builder
	if err := Write(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, bad := Parse(strings.NewReader(buf.String()))
	if len(bad) != 0 {
		t.Fatalf("bad = %+v", bad)
	}
	if len(got) != 2 {
		t.Fatalf("got %d records", len(got))
	}
	if got[0].Password != "pw" || got[0].Cookie != "_sid=abc" {
		t.Fatalf("record = %+v", got[0])
	}
	if got[1].Access != "AAA" || got[1].Subject != "42" {
		t.Fatalf("record = %+v", got[1])
	}
	if !got[1].ExpiresAt.Equal(want[1].ExpiresAt) {
		t.Fatalf("expires = %v", got[1].ExpiresAt)
	}
}

// 没有的字段不写上去：写一个空串上去，读的人会以为那个账号真的没有
// 密码。
func TestTheEmptyFieldsAreNotWritten(t *testing.T) {
	var buf strings.Builder
	if err := Write(&buf, []Record{{Email: "a@example.com"}}); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(buf.String())
	for _, field := range []string{"password", "cookie", "access_token", "expires_at", "subject"} {
		if strings.Contains(line, field) {
			t.Fatalf("the line has %s: %s", field, line)
		}
	}
}
