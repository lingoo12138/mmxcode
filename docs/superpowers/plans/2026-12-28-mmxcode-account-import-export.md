# 账号导入导出（cookie / 令牌 / 明文导出）实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 mmxcode 能读一份带 cookie 或者带令牌的账号文件，把它带进库里；也能把库里的账号连着凭据一起导出成一个文件。有了 cookie，重登就绕开了被站点挡住的密码登录那一步。

**Architecture:** 新增一个包 `internal/portability`（账号文件的格式：读、写、从库里导出），`internal/provision` 多两条路（会话那条、令牌那条），`internal/webauth` 多一个把 cookie 放进会话罐子的方法，`accounts` 表多一列存加密的 cookie，重登的时候 cookie 优先、密码兜底。账号文件的样子只写一遍：导入读它，导出写它。

**Tech Stack:** Go 1.26，`net/http/cookiejar`，`encoding/json`，`crypto/aes` + `crypto/cipher`（AES-256-GCM，跟密码同一把钥匙），`modernc.org/sqlite`，`cobra`。

**设计文档：** `docs/superpowers/specs/2026-12-28-mmxcode-account-import-export-design.md`

---

## 动手之前要知道的几件事

1. **测试绝不打真站点。** `account.minimax.io` / `agent.minimax.io` 不许出现在测试里——那会真的用掉一个 refresh token，或者真的登一次号。网页那一层用 `httptest` 起一台假的服务端。
2. **秘密不进日志、不进结果表。** 密码、密文、cookie（含 `_sid`）、access/refresh token 都不许出现。坏行最多留一个邮箱。
3. **新包只有一个：`internal/portability`。** 账号文件的样子只写一遍，别的地方不许再抄一份格式。
4. **每个任务都以「写失败的测试 → 看它失败 → 写实现 → 看它过 → 提交」走。** 提交信息用中文，说清楚做了什么和为什么。
5. **计划里的代码跟仓库里的代码逐字对齐。** 这个功能自己写的那些文件（`internal/portability`、`internal/provision/routes.go`、`cmd/mmxcode/export.go` 及其测试）在计划里是**整文件**带过来的；只是改过的那些（`provision`、`chain`、`store`、`webauth`、`manager`、`webui`、`cmd/mmxcode` 的老文件）在计划里是**改的那一部分**。改完代码用 `docs/superpowers/tools/` 里的四个脚本对一遍。
6. **存量代码里的机械改动用脚本改。** `chain_test.go` 里那二十来处 `c.Import(ctx, "a@b.c", "pw")` 用一个 Python 正则改掉，别一个一个手改——手改必漏。
7. **不碰 Akamai。** 站点拒了就说它拒了，原话带着。我们不给「这是人机验证」写判定规则，也不去实测它。

---

### Task 1: 账号文件读得进来（internal/portability）

**Files:**
- Create: `internal/portability/portability.go`
- Create: `internal/portability/portability_test.go`

- [ ] **Step 1: 写失败的测试**

新建 `internal/portability/portability_test.go`：

```go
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
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/portability/`
Expected: 失败——`internal/portability` 这个目录还不存在。

- [ ] **Step 3: 写实现**

新建 `internal/portability/portability.go`：

```go
// Package portability reads and writes the file that carries accounts
// in and out.
//
// The file is JSON Lines: one JSON object per line. The old
// "email|password" list is read too, so that the accounts that are
// already in the database can be exported and imported again without
// anyone having to write them out by hand.
//
// The format is written down here and only here: the import reads it
// and the export writes it, and two copies of the same format slowly
// drift apart.
package portability

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Record is one account's material.
//
// 一条记录就是账号文件里的一行。哪几样有值，决定了它走哪条路：有
// access_token 就是令牌那条路，有 cookie 就是会话那条路，都没有就是
// 密码那条路。
//
// 字段在文件里的名字是 recordJSON 写着的那些：这个类型是给人看的，那
// 个是给磁盘看的。
type Record struct {
	// Email is the account's email.
	Email string
	// Name is the account's label.
	Name string
	// Password is the web login's password.
	Password string
	// Cookie is the web session's cookie.
	Cookie string
	// Access is an access token that is already authorized.
	Access string
	// Refresh is the refresh token that goes with it.
	Refresh string
	// ExpiresAt is when the access token ends.
	ExpiresAt time.Time
	// Subject is the site's user id.
	Subject string
	// ProxyGroup is the outlet group the account is pointed at.
	ProxyGroup string
	// ProxyURL is the outlet address.
	ProxyURL string
	// AccountID is the id the account has in the database it came from.
	//
	// 导出的文件里才有，给人对账用：导入的时候不认它。
	AccountID string
	// Line is the line it was on, for the messages.
	Line int
}

// BadLine is a line of the file that is not an account.
type BadLine struct {
	// Line is the line it was on.
	Line int
	// Text is what is left of the line, with the secrets taken off it.
	Text string
	// Reason says what is wrong with it.
	Reason string
}

// recordJSON is the shape of one line on the disk.
//
// 这是文件里那一行的样子。字段多了不碍事：读的时候只认自己认识的那几
// 个。
type recordJSON struct {
	Email      string `json:"email,omitempty"`
	Name       string `json:"name,omitempty"`
	Password   string `json:"password,omitempty"`
	Cookie     string `json:"cookie,omitempty"`
	Access     string `json:"access_token,omitempty"`
	Refresh    string `json:"refresh_token,omitempty"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	Subject    string `json:"subject,omitempty"`
	ProxyGroup string `json:"proxy_group,omitempty"`
	ProxyURL   string `json:"proxy_url,omitempty"`
	AccountID  string `json:"account_id,omitempty"`
}

// Parse reads the file.
//
// 两种行，按行分辨：去掉行首空格后第一个字符是 "{" 的是 JSON 行，其
// 它的是老的 "邮箱|密码" 行。两种行可以混在一个文件里。
//
// 一个邮箱出现两次的时候只留第一条，第二条算坏行。
func Parse(r io.Reader) ([]Record, []BadLine) {
	var recs []Record
	var bad []BadLine
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, []BadLine{{Line: 0, Reason: err.Error()}}
	}
	seen := map[string]bool{}
	for i, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		n := i + 1
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		rec, reason := parseLine(text)
		if reason != "" {
			bad = append(bad, BadLine{Line: n, Text: badText(rec, text), Reason: reason})
			continue
		}
		key := strings.ToLower(rec.Email)
		if key != "" {
			if seen[key] {
				bad = append(bad, BadLine{Line: n, Text: rec.Email, Reason: "已有这个账号"})
				continue
			}
			seen[key] = true
		}
		rec.Line = n
		recs = append(recs, rec)
	}
	return recs, bad
}

// parseLine reads one line.
//
// It gives the record and, when the line is not an account, the reason
// why. The record is half filled even when the line is refused: the
// message wants to say which email it was.
func parseLine(text string) (Record, string) {
	if strings.HasPrefix(text, "{") {
		return parseJSON(text)
	}
	return parsePipe(text)
}

// parsePipe reads the old "email|password" line.
//
// Everything after the first "|" is the password, so a password may
// contain a "|".
func parsePipe(text string) (Record, string) {
	at := strings.Index(text, "|")
	if at < 0 {
		return Record{}, "没有密码"
	}
	email := strings.TrimSpace(text[:at])
	password := text[at+1:]
	if !looksLikeEmail(email) {
		return Record{}, "不像邮箱"
	}
	if password == "" {
		return Record{Email: email}, "没有密码"
	}
	return Record{Email: email, Password: password}, ""
}

// parseJSON reads one JSON line.
//
// The token fields are called different things in different places, so
// a few names are accepted for each of them: the accounts that come
// from elsewhere are copied from wherever they were.
func parseJSON(text string) (Record, string) {
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return Record{}, "这一行不是有效的 JSON"
	}
	rec := Record{
		Email:      pickString(m, "email"),
		Name:       pickString(m, "name"),
		Password:   pickString(m, "password"),
		Cookie:     pickString(m, "cookie"),
		Access:     pickString(m, "access_token", "access", "token"),
		Refresh:    pickString(m, "refresh_token", "refresh"),
		Subject:    pickString(m, "subject", "sub", "user_id"),
		ProxyGroup: pickString(m, "proxy_group"),
		ProxyURL:   pickString(m, "proxy_url"),
		AccountID:  pickString(m, "account_id"),
	}
	expires, reason := pickExpiry(m, "expires_at", "expires", "expiry")
	if reason != "" {
		return rec, reason
	}
	rec.ExpiresAt = expires
	if rec.Access == "" && rec.Cookie == "" && rec.Password == "" {
		return rec, "这一行没有能用的凭据：至少要有 cookie、密码或者 access_token 之一"
	}
	if rec.Access == "" && rec.Email == "" {
		return rec, "没有邮箱"
	}
	if rec.Email != "" && !looksLikeEmail(rec.Email) {
		return rec, "不像邮箱"
	}
	return rec, ""
}

// pickString gives the first of the fields that is there.
func pickString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// pickExpiry reads the access token's end time.
//
// It is written either as a date ("2026-12-28T20:00:00Z") or as a
// number of seconds since the epoch: both are things people have.
func pickExpiry(m map[string]any, keys ...string) (time.Time, string) {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			s := strings.TrimSpace(t)
			if s == "" {
				continue
			}
			when, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return time.Time{}, "expires_at 不是 RFC3339 的时间"
			}
			return when, ""
		case float64:
			return time.Unix(int64(t), 0).UTC(), ""
		}
		return time.Time{}, "expires_at 不是时间也不是秒数"
	}
	return time.Time{}, ""
}

// badText is what a bad line leaves in the message.
//
// 一行 JSON 里可能有 cookie 和令牌：它的原文哪儿也不去。这里只留邮箱
// （解得出来的话），解不出来就只说这一行坏了。
func badText(rec Record, raw string) string {
	if strings.HasPrefix(raw, "{") {
		if rec.Email != "" {
			return rec.Email
		}
		return "（这一行不是有效的 JSON）"
	}
	return mask(raw)
}

// mask hides the password of a line that could not be read.
//
// The text of a bad line goes into the database's import-run log and
// into the terminal, so a password must not be in it.
func mask(text string) string {
	at := strings.Index(text, "|")
	if at < 0 {
		return text
	}
	return text[:at] + "|***"
}

// looksLikeEmail says whether a string could be an email.
//
// It is not a full check: the site is the one that says whether the
// account is there.
func looksLikeEmail(s string) bool {
	at := strings.Index(s, "@")
	if at <= 0 || at == len(s)-1 {
		return false
	}
	if strings.ContainsAny(s, " \t") {
		return false
	}
	return strings.Contains(s[at+1:], ".")
}

// Write writes the records as the file the reader reads.
//
// 一行一个 JSON 对象，字段跟读的时候一样：写出去的这份文件丢回导入的
// 那个框里，还是那些账号。
func Write(w io.Writer, recs []Record) error {
	bw := bufio.NewWriter(w)
	for _, rec := range recs {
		line, err := json.Marshal(toWire(rec))
		if err != nil {
			return fmt.Errorf("write the account %s: %w", rec.Email, err)
		}
		if _, err := bw.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// toWire gives the shape of one line on the disk.
//
// 过期时间写成 RFC3339：那是人能看懂的写法，也是读的时候认的那一种。
// 没有过期时间就不写那个字段——写一个零时间上去，读的人会以为这个令
// 牌已经过期了。
func toWire(rec Record) recordJSON {
	out := recordJSON{
		Email:      rec.Email,
		Name:       rec.Name,
		Password:   rec.Password,
		Cookie:     rec.Cookie,
		Access:     rec.Access,
		Refresh:    rec.Refresh,
		Subject:    rec.Subject,
		ProxyGroup: rec.ProxyGroup,
		ProxyURL:   rec.ProxyURL,
		AccountID:  rec.AccountID,
	}
	if !rec.ExpiresAt.IsZero() {
		out.ExpiresAt = rec.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return out
}
```

- [ ] **Step 4: 跑测试，看它过**

Run: `go test ./internal/portability/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/portability
git commit -m "feat(import): 账号文件读得进来 —— 两种行，坏行不带秘密"
```

---

### Task 2: 账号文件写得出去（internal/portability 的 Write）

**Files:**
- Modify: `internal/portability/portability.go`
- Modify: `internal/portability/portability_test.go`

- [ ] **Step 1: 写失败的测试**

在 `internal/portability/portability_test.go` 末尾加：

```go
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

```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/portability/`
Expected: 失败——`undefined: Write`。

- [ ] **Step 3: 写实现**

在 `internal/portability/portability.go` 末尾加：

```go
// Write writes the records as the file the reader reads.
//
// 一行一个 JSON 对象，字段跟读的时候一样：写出去的这份文件丢回导入的
// 那个框里，还是那些账号。
func Write(w io.Writer, recs []Record) error {
	bw := bufio.NewWriter(w)
	for _, rec := range recs {
		line, err := json.Marshal(toWire(rec))
		if err != nil {
			return fmt.Errorf("write the account %s: %w", rec.Email, err)
		}
		if _, err := bw.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// toWire gives the shape of one line on the disk.
//
// 过期时间写成 RFC3339：那是人能看懂的写法，也是读的时候认的那一种。
// 没有过期时间就不写那个字段——写一个零时间上去，读的人会以为这个令
// 牌已经过期了。
func toWire(rec Record) recordJSON {
	out := recordJSON{
		Email:      rec.Email,
		Name:       rec.Name,
		Password:   rec.Password,
		Cookie:     rec.Cookie,
		Access:     rec.Access,
		Refresh:    rec.Refresh,
		Subject:    rec.Subject,
		ProxyGroup: rec.ProxyGroup,
		ProxyURL:   rec.ProxyURL,
		AccountID:  rec.AccountID,
	}
	if !rec.ExpiresAt.IsZero() {
		out.ExpiresAt = rec.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return out
}

```

- [ ] **Step 4: 跑测试，看它过**

Run: `go test ./internal/portability/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/portability
git commit -m "feat(export): 账号文件写得出去 —— 写出去的还能读回来"
```

---

### Task 3: 库里多一列 cookie（internal/store）

**Files:**
- Modify: `internal/store/schema.go`
- Modify: `internal/store/store.go`
- Create: `internal/store/credentials_test.go`

- [ ] **Step 1: 写失败的测试**

新建 `internal/store/credentials_test.go`：

```go
package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// 老库里没有 cookie 那一列：打开的时候要给它补上。
func TestTheCookieColumnIsGivenToAnOldFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")

	// 先做一个新库，再把那一列去掉、把版本写回九，就像上一个版本存下的那样。
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	makeAccount(t, s, "acc_01")
	if _, err := s.db.ExecContext(ctx, "ALTER TABLE accounts DROP COLUMN cookie"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA user_version = 9"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// 再打开就该被补上。
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if err := s2.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s2.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("the file is at version %d, want %d", version, schemaVersion)
	}
	cols, err := columnsOf(ctx, s2.db, "accounts")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cols["cookie"]; !ok {
		t.Fatal("the file did not get the cookie column")
	}
	// 原来那些账号的 cookie 是空的：一个不是批量导入进来的账号没有
	// cookie，说它有就等于说它有一个不存在的 cookie。
	cipher, err := s2.Cookie(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if cipher != "" {
		t.Fatalf("the cookie is %q, want it empty", cipher)
	}
}

func TestTheCookieIsWrittenAndReadBack(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	makeAccount(t, s, "acc_01")

	if err := s.SetCookie(ctx, "acc_01", "cipher", time.Now()); err != nil {
		t.Fatal(err)
	}
	cipher, err := s.Cookie(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if cipher != "cipher" {
		t.Fatalf("the cookie is %q", cipher)
	}
}

func TestAnAccountThatIsNotThereHasNoCookie(t *testing.T) {
	s := openTest(t)
	cipher, err := s.Cookie(context.Background(), "acc_nope")
	if err != nil {
		t.Fatal(err)
	}
	if cipher != "" {
		t.Fatalf("the cookie is %q, want it empty", cipher)
	}
}

// 导出要一次拿完所有账号的凭据：一个账号查一次是几千次数据库往返。
func TestTheCredentialsAreListedAtOnce(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	makeAccount(t, s, "acc_01")
	makeAccount(t, s, "acc_02")
	if err := s.SetPassword(ctx, "acc_01", "pw1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCookie(ctx, "acc_01", "ck1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCookie(ctx, "acc_02", "ck2", time.Now()); err != nil {
		t.Fatal(err)
	}

	creds, err := s.ListCredentials(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(creds) != 2 {
		t.Fatalf("creds = %+v", creds)
	}
	if creds[0].AccountID != "acc_01" || creds[0].Password != "pw1" || creds[0].Cookie != "ck1" {
		t.Fatalf("creds = %+v", creds[0])
	}
	if creds[1].AccountID != "acc_02" || creds[1].Password != "" || creds[1].Cookie != "ck2" {
		t.Fatalf("creds = %+v", creds[1])
	}
}

func TestTheTokensAreListedAtOnce(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	makeAccount(t, s, "acc_01")
	if err := s.SaveToken(ctx, Token{
		AccountID: "acc_01", Access: "AAA", Refresh: "RRR",
		ExpiresAt: time.Unix(1763000000, 0), Subject: "42", UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	tokens, err := s.ListTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != 1 {
		t.Fatalf("tokens = %+v", tokens)
	}
	if tokens[0].Access != "AAA" || tokens[0].Refresh != "RRR" || tokens[0].Subject != "42" {
		t.Fatalf("token = %+v", tokens[0])
	}
}
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/store/`
Expected: 失败——`undefined: s.SetCookie`、`undefined: s.ListCredentials`。

- [ ] **Step 3: 表里加一列**

在 `internal/store/schema.go` 里，`accounts` 那张表的表体末尾把 `password    TEXT` 改成：

```
  password    TEXT,
  cookie      TEXT
)`
```

同一张表的拷贝清单末尾，把

```go
			nullable("password"),
```

改成

```go
			nullable("password"),
			nullable("cookie"),
```

- [ ] **Step 4: 加一步迁移**

在 `internal/store/store.go` 里，把

```go
// schemaVersion is the version a file is at when the steps are done.
const schemaVersion = 10

```

改成

```go
// schemaVersion is the version a file is at when the steps are done.
const schemaVersion = 10

```

把迁移的那张表末尾的 `migrateUsageDaily,` 改成：

```go
	migrateUsageDaily,
	migrateAccountCookie,
```

在 `migrateUsageDaily` 后面加：

```go
// migrateAccountCookie gives the accounts their cookie column.
//
// The column was added after the table was first made, so a file that
// was made before it does not have it. The table is rebuilt when the
// column is not there, and left alone when it is.
//
// 原来那些账号的 cookie 是空的：一个不是批量导入进来的账号没有 cookie，
// 说它有就等于说它有一个不存在的 cookie。
func migrateAccountCookie(ctx context.Context, conn *sql.Conn) error {
	return runStep(ctx, conn, 10, func(tx *sql.Tx) error {
		cols, err := columnsOf(ctx, tx, "accounts")
		if err != nil {
			return err
		}
		if _, ok := cols["cookie"]; ok {
			return nil
		}
		for _, t := range tables {
			if t.name == "accounts" {
				return rebuildTable(ctx, tx, t)
			}
		}
		return nil
	})
}

```

- [ ] **Step 5: 存取那一列**

在 `internal/store/store.go` 里，`SetPassword` 后面加：

```go
// SetCookie writes an account's encrypted session cookie.
//
// The cipher text is written on its own, so that the other setters --
// which write one column each -- do not have to know about it.
//
// An account that is not there is ErrNotFound: the caller believes it
// wrote a cookie, and writing nothing is not writing one.
func (s *Store) SetCookie(ctx context.Context, id, cipher string, updatedAt time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE accounts SET cookie=?, updated_at=? WHERE id=?`,
		cipher, ms(s.stamp(updatedAt)), id)
	if err != nil {
		return fmt.Errorf("set the cookie of the account %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("set the cookie of the account %s: %w", id, ErrNotFound)
	}
	return nil
}

// Cookie gives an account's encrypted session cookie.
//
// An account that was not brought in with a cookie has none, and that
// is not an error: the text is empty.
//
// An account that is not there at all has no cookie either, and that
// is not an error either: the caller asked about a cookie, and there
// is none. A caller that cares whether the account is there asks for
// the account.
func (s *Store) Cookie(ctx context.Context, id string) (string, error) {
	var cipher sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT cookie FROM accounts WHERE id=?`, id).Scan(&cipher)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get the cookie of the account %s: %w", id, err)
	}
	return cipher.String, nil
}

```

在 `GetToken` 后面加：

```go
// ListTokens gives every token.
//
// 导出要一次拿完所有账号的令牌：一个账号查一次是几千次数据库往返
// （见《2026-11-19 请求-数据库往返设计》）。
func (s *Store) ListTokens(ctx context.Context) ([]Token, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT account_id, access, refresh, expires_at, subject, updated_at
		FROM tokens ORDER BY account_id`)
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	defer rows.Close()
	var out []Token
	for rows.Next() {
		var (
			t         Token
			expiresAt int64
			updatedAt int64
			subject   sql.NullString
		)
		if err := rows.Scan(&t.AccountID, &t.Access, &t.Refresh, &expiresAt, &subject, &updatedAt); err != nil {
			return nil, fmt.Errorf("list tokens: %w", err)
		}
		t.Subject = subject.String
		t.ExpiresAt = fromMS(expiresAt)
		t.UpdatedAt = fromMS(updatedAt)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	return out, nil
}

```

在 `ListAccounts` 后面加：

```go
// Credential is what an account can be signed in with, as it is
// stored.
//
// 两个都是密文：钥匙在环境变量里，不在库里。
type Credential struct {
	// AccountID is the account it belongs to.
	AccountID string
	// Password is the encrypted password.
	Password string
	// Cookie is the encrypted session cookie.
	Cookie string
}

// ListCredentials gives the credentials of every account.
//
// 密码和 cookie 是同一张表的两列：一次查完，别一个账号查一次。
func (s *Store) ListCredentials(ctx context.Context) ([]Credential, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, password, cookie FROM accounts ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	defer rows.Close()
	var out []Credential
	for rows.Next() {
		var (
			c        Credential
			password sql.NullString
			cookie   sql.NullString
		)
		if err := rows.Scan(&c.AccountID, &password, &cookie); err != nil {
			return nil, fmt.Errorf("list credentials: %w", err)
		}
		c.Password = password.String
		c.Cookie = cookie.String
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	return out, nil
}

```

- [ ] **Step 6: 跑测试，看它过**

Run: `go test ./internal/store/`
Expected: PASS

- [ ] **Step 7: 提交**

```bash
git add internal/store
git commit -m "feat(store): 账号多一列 cookie —— 存的是密文，跟密码一样"
```

---

### Task 4: 从库里导出（internal/portability 的 Export）

**Files:**
- Create: `internal/portability/export.go`
- Create: `internal/portability/export_test.go`

- [ ] **Step 1: 写失败的测试**

新建 `internal/portability/export_test.go`：

```go
package portability

import (
	"context"
	"testing"

	"github.com/lingoo12138/mmxcode/internal/secret"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// fakeSource is a database that is not one.
type fakeSource struct {
	accounts []store.Account
	tokens   []store.Token
	creds    []store.Credential
}

func (f *fakeSource) ListAccounts(ctx context.Context) ([]store.Account, error) {
	return f.accounts, nil
}

func (f *fakeSource) ListTokens(ctx context.Context) ([]store.Token, error) {
	return f.tokens, nil
}

func (f *fakeSource) ListCredentials(ctx context.Context) ([]store.Credential, error) {
	return f.creds, nil
}

// aKey is a key that works.
func aKey(t *testing.T) secret.Key {
	t.Helper()
	return secret.Key("0123456789abcdef0123456789abcdef")
}

func TestTheExportGivesTheWholeAccount(t *testing.T) {
	key := aKey(t)
	cipher, err := key.Seal("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	cookie, err := key.Seal("_sid=abc")
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeSource{
		accounts: []store.Account{{ID: "acc_1", Name: "甲号", Email: "a@example.com",
			ProxyGroup: "g1", ProxyURL: "http://127.0.0.1:7890"}},
		tokens: []store.Token{{AccountID: "acc_1", Access: "AAA", Refresh: "RRR",
			Subject: "42"}},
		creds: []store.Credential{{AccountID: "acc_1", Password: cipher, Cookie: cookie}},
	}
	out, err := Export(context.Background(), src, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("records = %+v", out)
	}
	rec := out[0]
	if rec.Email != "a@example.com" || rec.Password != "hunter2" || rec.Cookie != "_sid=abc" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.Access != "AAA" || rec.Refresh != "RRR" || rec.Subject != "42" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.ProxyGroup != "g1" || rec.ProxyURL != "http://127.0.0.1:7890" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.AccountID != "acc_1" {
		t.Fatalf("the account id is %q", rec.AccountID)
	}
}

// 没有密钥的时候密码和 cookie 开不了：那两个字段整条不写，而不是写成
// 空串——空串会被读成「这个账号没有密码」。
func TestWithoutAKeyThePasswordAndTheCookieAreNotWritten(t *testing.T) {
	src := &fakeSource{
		accounts: []store.Account{{ID: "acc_1", Email: "a@example.com"}},
		creds:    []store.Credential{{AccountID: "acc_1", Password: "cipher", Cookie: "cipher"}},
	}
	out, err := Export(context.Background(), src, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("records = %+v", out)
	}
	if out[0].Password != "" || out[0].Cookie != "" {
		t.Fatalf("record = %+v", out[0])
	}
}

// 搬家用：只导选中的那几个号。
func TestOnlyTheWantedAccountsAreExported(t *testing.T) {
	src := &fakeSource{
		accounts: []store.Account{{ID: "acc_1"}, {ID: "acc_2"}},
	}
	out, err := Export(context.Background(), src, nil, []string{"acc_2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].AccountID != "acc_2" {
		t.Fatalf("records = %+v", out)
	}
}
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/portability/`
Expected: 失败——`undefined: Export`。

- [ ] **Step 3: 写实现**

新建 `internal/portability/export.go`：

```go
package portability

import (
	"context"
	"fmt"

	"github.com/lingoo12138/mmxcode/internal/secret"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// Source is where the accounts come from.
//
// It is an interface so that the export can be tested without a
// database.
type Source interface {
	// ListAccounts gives every account.
	ListAccounts(ctx context.Context) ([]store.Account, error)
	// ListTokens gives every token.
	ListTokens(ctx context.Context) ([]store.Token, error)
	// ListCredentials gives every account's password and cookie.
	ListCredentials(ctx context.Context) ([]store.Credential, error)
}

// Export gives the accounts of the source as records.
//
// The ids pick which accounts: none means all of them.
//
// 密码和 cookie 是明文：用密钥把密文解开。这一份文件就是这个账号的全
// 部身家——它要放在只有自己能读的地方。
//
// 解不开的那两个字段整条不写：写一个空串上去，读的人会以为这个账号真
// 的没有密码。
func Export(ctx context.Context, src Source, key secret.Key, ids []string) ([]Record, error) {
	accounts, err := src.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := src.ListTokens(ctx)
	if err != nil {
		return nil, err
	}
	creds, err := src.ListCredentials(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		if id != "" {
			want[id] = true
		}
	}
	tokBy := map[string]store.Token{}
	for _, t := range tokens {
		tokBy[t.AccountID] = t
	}
	credBy := map[string]store.Credential{}
	for _, c := range creds {
		credBy[c.AccountID] = c
	}
	var out []Record
	for _, acc := range accounts {
		if len(want) > 0 && !want[acc.ID] {
			continue
		}
		rec := Record{
			AccountID:  acc.ID,
			Email:      acc.Email,
			Name:       acc.Name,
			ProxyGroup: acc.ProxyGroup,
			ProxyURL:   acc.ProxyURL,
		}
		if tok, ok := tokBy[acc.ID]; ok {
			rec.Access = tok.Access
			rec.Refresh = tok.Refresh
			rec.ExpiresAt = tok.ExpiresAt
			rec.Subject = tok.Subject
		}
		cred := credBy[acc.ID]
		password, err := openText(key, cred.Password)
		if err != nil {
			return nil, fmt.Errorf("the password of the account %s cannot be opened: %w", acc.ID, err)
		}
		cookie, err := openText(key, cred.Cookie)
		if err != nil {
			return nil, fmt.Errorf("the cookie of the account %s cannot be opened: %w", acc.ID, err)
		}
		rec.Password = password
		rec.Cookie = cookie
		out = append(out, rec)
	}
	return out, nil
}

// openText gives the plain text of a cipher.
//
// 没有密钥的时候给的是空的：存着的密文开不了。开着空密文只会得到一个
// 错，那错说的是「密文坏了」，而真相是「没有密钥」。
func openText(key secret.Key, cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	if len(key) == 0 {
		return "", nil
	}
	return key.Open(cipher)
}
```

- [ ] **Step 4: 跑测试，看它过**

Run: `go test ./internal/portability/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/portability
git commit -m "feat(export): 从库里导出账号 —— 密码和 cookie 是明文"
```

---

### Task 5: cookie 塞进网页客户端（internal/webauth）

**Files:**
- Modify: `internal/webauth/webauth.go`
- Create: `internal/webauth/session_test.go`

- [ ] **Step 1: 写失败的测试**

新建 `internal/webauth/session_test.go`：

```go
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
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/webauth/`
Expected: 失败——`c.UseSession undefined`。

- [ ] **Step 3: 写实现**

在 `internal/webauth/webauth.go` 里，`Approve` 前面加：

```go
// UseSession puts the site's session cookie into the client.
//
// The cookie is the session the browser got when somebody signed in
// there. With it, the calls that approve a device code are made as
// that signed-in browser: the site does not ask for a password again.
//
// The names of the cookies are given back, so that the caller can say
// what came in: the site puts a few of its own in there, and they
// belong to the machine they were made on.
//
// The cookie is kept as it was given. Picking the names out of it is
// the caller's business, not ours.
func (c *Client) UseSession(cookie string) ([]string, error) {
	names, cookies := parseCookie(cookie)
	if len(cookies) == 0 {
		return nil, errors.New("cookie: 这串里没有一个能用的 名=值")
	}
	if c.http.Jar == nil {
		return nil, errors.New("cookie: 没有地方放这个会话")
	}
	u, err := url.Parse(c.base + "/")
	if err != nil {
		return nil, err
	}
	c.http.Jar.SetCookies(u, cookies)
	return names, nil
}

// parseCookie reads a "Cookie:" header into the cookies it holds.
//
// It is the header the browser sends: a few "name=value" pairs, with
// ";" between them. A piece that is not "name=value" is left out: a
// cookie that cannot be read is not a cookie.
//
// The names come back too: the caller says what came in, so that a
// person can see which of the site's own cookies are in there.
func parseCookie(text string) ([]string, []*http.Cookie) {
	var names []string
	var out []*http.Cookie
	for _, piece := range strings.Split(text, ";") {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			continue
		}
		name, value, ok := strings.Cut(piece, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		names = append(names, name)
		out = append(out, &http.Cookie{Name: name, Value: strings.TrimSpace(value)})
	}
	return names, out
}

```

还要改一处：`Approve` 里站点答 401 的那一行，让那个错能认出来。

```go
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("approve: %w", ErrSessionExpired)
	}
```

并在 `internal/webauth/webauth.go` 里加上这个错：

```go
// ErrSessionExpired is the answer when the site says the session is not
// good any more.
//
// 站点答 401 就是会话没了：cookie 过期了，或者它根本不是这个站的。这个
// 错要能认出来：它跟「密码错了」是两件事——人该知道该去换一份 cookie，
// 而不是去改密码。
//
// 这不是猜站点为什么拒：401 是站点自己说的。
var ErrSessionExpired = errors.New("the session is not good any more")

```

- [ ] **Step 4: 跑测试，看它过**

Run: `go test ./internal/webauth/`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/webauth
git commit -m "feat(webauth): 会话 cookie 塞进客户端 —— 批准设备码不用再问密码"
```

---

### Task 6: 记录类型搬家（internal/provision 的形状）

**Files:**
- Modify: `internal/provision/provision.go`
- Modify: `internal/provision/provision_test.go`
- Modify: `cmd/mmxcode/import.go`
- Modify: `internal/webui/webui.go`

账号文件的格式搬到 `internal/portability` 去了（Task 1）。这一趟把 `internal/provision` 里剩下的那几样跟着搬：清单不再是一行一个 `邮箱|密码`，是一行一个记录，记录里有邮箱、密码、cookie、令牌。

- [ ] **Step 1: 写失败的测试**

`internal/provision/provision_test.go` 整个换成这样（读清单的那几个测试已经搬到 `internal/portability` 那边去了，这里剩下的是跑批次的那些）：

```go
package provision

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/portability"
)

func TestTheRunnerTakesThemOneByOne(t *testing.T) {
	var seen []string
	r := &Runner{
		Importer: &Importer{
			Import: func(ctx context.Context, rec portability.Record) (Result, error) {
				seen = append(seen, rec.Email)
				return Result{Email: rec.Email, OK: true, AccountID: "acc_" + rec.Email}, nil
			},
		},
		Interval: time.Millisecond,
		Sleep:    func(context.Context, time.Duration) error { return nil },
	}
	out, err := r.Run(context.Background(), []portability.Record{
		{Email: "a@example.com", Password: "p"},
		{Email: "b@example.com", Password: "p"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || !out[0].OK || !out[1].OK {
		t.Fatalf("out = %+v", out)
	}
	if len(seen) != 2 || seen[0] != "a@example.com" || seen[1] != "b@example.com" {
		t.Fatalf("seen = %v", seen)
	}
}

func TestOneBadAccountDoesNotStopTheRest(t *testing.T) {
	r := &Runner{
		Importer: &Importer{
			Import: func(ctx context.Context, rec portability.Record) (Result, error) {
				if rec.Email == "bad@example.com" {
					return Result{Email: rec.Email}, &Error{Stage: StagePassword, Code: 1200046, Message: "wrong password"}
				}
				return Result{Email: rec.Email, OK: true}, nil
			},
		},
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	out, err := r.Run(context.Background(), []portability.Record{
		{Email: "bad@example.com", Password: "p"},
		{Email: "good@example.com", Password: "p"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("out = %+v", out)
	}
	if out[0].OK || out[0].Stage != StagePassword || out[0].Code != 1200046 {
		t.Fatalf("the first one = %+v", out[0])
	}
	if !out[1].OK {
		t.Fatalf("the second one = %+v", out[1])
	}
}

// TestTheRunnerDoesNotRunTheChainAgain says the runner runs the chain
// once and lets the chain deal with the flakiness.
//
// 抖的是哪一步就补哪一步（internal/provision/chain.go 的 step）：整条链
// 重来是「重登」那个动作的事，不是导入链内部的兜底。唯一一处整链重来是
// 设备码自己废了的时候（Error.Restart）。
func TestTheRunnerDoesNotRunTheChainAgain(t *testing.T) {
	var runs int
	r := &Runner{
		Importer: &Importer{
			Import: func(ctx context.Context, rec portability.Record) (Result, error) {
				runs++
				return Result{Email: rec.Email}, &Error{Stage: StageToken, Message: "connection reset", Retry: true}
			},
		},
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	out, err := r.Run(context.Background(), []portability.Record{{Email: "a@example.com", Password: "p"}})
	if err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("ran the chain %d times, want 1", runs)
	}
	if out[0].OK {
		t.Fatalf("out = %+v", out[0])
	}
}

func TestAWrongPasswordIsNotTriedAgain(t *testing.T) {
	var runs int
	r := &Runner{
		Importer: &Importer{
			Import: func(ctx context.Context, rec portability.Record) (Result, error) {
				runs++
				return Result{Email: rec.Email}, &Error{Stage: StagePassword, Code: 1200046}
			},
		},
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	if _, err := r.Run(context.Background(), []portability.Record{{Email: "a@example.com", Password: "p"}}); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("ran the chain %d times, want 1", runs)
	}
}

func TestTheRunStopsWhenTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := &Runner{
		Importer: &Importer{
			Import: func(ctx context.Context, rec portability.Record) (Result, error) {
				return Result{}, errors.New("should not be called")
			},
		},
	}
	if _, err := r.Run(ctx, []portability.Record{{Email: "a@example.com"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
}

func TestTheRunStopsInTheMiddleOfAnAccount(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Runner{
		Importer: &Importer{
			Import: func(ctx context.Context, rec portability.Record) (Result, error) {
				cancel()
				return Result{Email: rec.Email}, &Error{Stage: StageToken, Message: "connection reset", Retry: true, Wait: time.Millisecond}
			},
		},
		Sleep: func(context.Context, time.Duration) error { return ctx.Err() },
	}
	if _, err := r.Run(ctx, []portability.Record{{Email: "a@example.com"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
}

func TestTheResultsAreTheTextTheDatabaseKeeps(t *testing.T) {
	raw := ResultsJSON([]Result{{
		Email:   "a@example.com",
		OK:      false,
		Stage:   StagePassword,
		Code:    1200046,
		Message: "wrong password",
	}})
	for _, want := range []string{`"email":"a@example.com"`, `"ok":false`, `"stage":"password"`, `"code":1200046`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("%s is not in %s", want, raw)
		}
	}
}

func TestTheResultsAreAnArrayEvenWhenThereAreNone(t *testing.T) {
	// 一整趟导入失败的时候没有结果。存下来的那一串得是 "[]"：页面上
	// 那个脚本 JSON.parse('null') 解析出来是 null，遍历它就炸了。
	if got := ResultsJSON(nil); got != "[]" {
		t.Fatalf("results = %q, want an empty array", got)
	}
	if got := ResultsJSON([]Result{}); got != "[]" {
		t.Fatalf("results = %q, want an empty array", got)
	}
}

// 走的是哪条路，页面上和命令行都要看得见。
func TestTheRouteIsNamed(t *testing.T) {
	cases := map[Stage]string{
		StageSession:  "会话",
		StagePassword: "密码",
		StageToken:    "令牌",
		StageStore:    "",
	}
	for stage, want := range cases {
		if got := (Result{Stage: stage}).RouteName(); got != want {
			t.Fatalf("stage %q is %q, want %q", stage, got, want)
		}
	}
}
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/provision/`
Expected: 失败——`cannot use rec (type portability.Record) as type string`。

- [ ] **Step 3: 改 internal/provision/provision.go**

- 包注释改成：

```go
// Package provision brings accounts in.
//
// It reads a list of accounts -- a file of "email|password" lines, or
// the newer JSON lines that carry a cookie or a token -- and, for
// each of them, runs the chain: sign in to the account site, approve a
// device code with that session, and put the account in the database.
//
// One account at a time. The site is watching, and a hundred logins
// in a second is how a person gets noticed.
package provision
```

- import 改成这样（`io` 和 `strings` 跟着 `Parse` 一起搬走了）：

```go
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lingoo12138/mmxcode/internal/portability"
)
```

- 删掉 `Entry`、`BadLine`、`Parse`、`mask`、`looksLikeEmail` 这几个声明（清单的读法搬到 `internal/portability` 那边了）。

- 阶段那组常量改成：

```go
// The stages an import goes through.
const (
	// StageRead is reading the list.
	StageRead Stage = "read"
	// StageProbe is asking the site which way the account signs in.
	StageProbe Stage = "probe"
	// StagePassword is signing in with the password.
	StagePassword Stage = "password"
	// StageSession is signing in with a session cookie.
	//
	// 这一条路绕开了密码那一步：cookie 是别的机器登出来的，它带着会话，
	// 站点认它。
	StageSession Stage = "session"
	// StageApprove is approving the device code.
	StageApprove Stage = "approve"
	// StageToken is turning the code into a token.
	StageToken Stage = "token"
	// StageStore is putting the account in the database.
	StageStore Stage = "store"
)
```

- `Importer` 改成：

```go
// Importer brings one account in.
//
// The chain is in Import; the Runner drives it. Import is a field so
// that a test can bring an account in without a network.
type Importer struct {
	// Import signs the account in and puts it in the database.
	Import func(ctx context.Context, rec portability.Record) (Result, error)
}

```

- `Run` 改成：

```go
// Run brings in every record and gives back what happened to each.
//
// One account does not stop the rest: a wrong password says nothing
// about the next one.
//
// The error is only for the run itself stopping -- the context was
// cancelled. An account that failed is a result, not an error.
func (r *Runner) Run(ctx context.Context, recs []portability.Record) ([]Result, error) {
	if r.Importer == nil || r.Importer.Import == nil {
		return nil, errors.New("provision: 没有导入器")
	}
	var out []Result
	for i, rec := range recs {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if i > 0 && r.Interval > 0 {
			if err := r.wait(ctx, r.Interval); err != nil {
				return out, err
			}
		}
		out = append(out, r.one(ctx, rec))
		// The account may have been cut short half way through, and
		// the context is checked once more here: a run that was cut
		// short must say so, even when the account it was cut short
		// on was the last one.
		if err := ctx.Err(); err != nil {
			return out, err
		}
	}
	return out, nil
}

```

- `one` 和 `resultOf` 改成：

```go
// one brings one account in.
//
// 链里那一步自己扛住网络抖动（internal/provision/chain.go 的 step）：所以
// 这里不重试整条链。唯一一处整条链重来，是设备码自己废了的时候——换一
// 张新码才有可能成。
//
// 整条链重来是「重登」那个动作的事（mmxcode relogin、调度器）：账号已经
// 在池子里、令牌掉了，才轮到它。导入的时候账号还没进池子，没有「重登」
// 可言。
func (r *Runner) one(ctx context.Context, rec portability.Record) Result {
	res, err := r.Importer.Import(ctx, rec)
	if err == nil {
		if res.Email == "" {
			res.Email = rec.Email
		}
		return res
	}
	var pe *Error
	if !errors.As(err, &pe) || !pe.Restart {
		return resultOf(rec, err)
	}
	// 设备码废了：换一张新码，整条链再来一次。就这一次。
	res, err = r.Importer.Import(ctx, rec)
	if err == nil {
		if res.Email == "" {
			res.Email = rec.Email
		}
		return res
	}
	out := resultOf(rec, err)
	out.Message = "换了设备码再来一次还是不成：" + out.Message
	return out
}

// resultOf turns an error into a result.
func resultOf(rec portability.Record, err error) Result {
	res := Result{Email: rec.Email}
	var pe *Error
	if errors.As(err, &pe) {
		res.Stage = pe.Stage
		res.Code = pe.Code
		res.Message = pe.Message
	} else {
		res.Stage = StageToken
		res.Message = err.Error()
	}
	return res
}

```

- 在 `Result` 那个结构体后面加：

```go
// RouteName says which way the account came in, in words.
//
// 结果里的阶段就是走的那条路：会话（cookie）、密码、令牌（令牌已经在
// 手）。别的阶段是失败停在某一步上：那一步是 read、probe、approve 那些。
func (r Result) RouteName() string {
	switch r.Stage {
	case StageSession:
		return "会话"
	case StagePassword:
		return "密码"
	case StageToken:
		return "令牌"
	}
	return ""
}

```

- [ ] **Step 4: 改两个调用点**

`cmd/mmxcode/import.go`：

- import 里加上 `"github.com/lingoo12138/mmxcode/internal/portability"`。
- `entries, bad := provision.Parse(bytes.NewReader(raw))` 改成 `entries, bad := portability.Parse(bytes.NewReader(raw))`。
- `runner` 里的导入器改成：

```go
		Importer: &provision.Importer{
			Import: func(ctx context.Context, rec portability.Record) (provision.Result, error) {
				chain := e.chain(e.egr.Resolve(store.Account{}), keeper)
				return chain.Import(ctx, rec.Email, rec.Password)
			},
		},
```

`internal/webui/webui.go`：

- import 里加上 `"github.com/lingoo12138/mmxcode/internal/portability"`。
- `WebUI` 结构体里那个字段改成：

```go
	// Import brings a batch of accounts in. It is a field so that the
	// caller can decide how, and so that a test can do it without a
	// network.
	Import func(ctx context.Context, recs []portability.Record) ([]provision.Result, error)
```

`cmd/mmxcode/serve.go`：

- import 里加上 `"github.com/lingoo12138/mmxcode/internal/portability"`。
- `wireImport` 里那个 `ui.Import` 改成：

```go
	ui.Import = func(ctx context.Context, recs []portability.Record) ([]provision.Result, error) {
		if keeperErr != nil {
			return nil, keeperErr
		}
		runner, err := e.runner(e.cfg.Batch.Interval.Duration(), keeper)
		if err != nil {
			return nil, err
		}
		return runner.Run(ctx, recs)
	}
```

- `apiImport` 里的两处 `provision.Parse(...)` 改成 `portability.Parse(...)`，那两处的 `[]provision.Entry` 和 `[]provision.BadLine` 改成 `[]portability.Record` 和 `[]portability.BadLine`。
- `runImport(runID string, entries []provision.Entry)` 改成 `runImport(runID string, entries []portability.Record)`。

- [ ] **Step 5: 跑测试，看它过**

Run: `go test ./internal/provision/ ./internal/webui/ ./cmd/mmxcode/`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
git add internal/provision cmd/mmxcode/import.go internal/webui/webui.go
git commit -m "refactor(import): 清单的格式搬到 internal/portability —— 一行一个记录"
```

---

### Task 7: 会话那条路和令牌那条路（internal/provision/routes.go）

**Files:**
- Create: `internal/provision/routes.go`
- Create: `internal/provision/routes_test.go`
- Modify: `internal/provision/chain.go`
- Modify: `internal/provision/chain_test.go`
- Modify: `internal/oauth/device.go`
- Modify: `cmd/mmxcode/import.go`

- [ ] **Step 1: 写失败的测试**

新建 `internal/provision/routes_test.go`：

```go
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
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/provision/`
Expected: 失败——`c.signIn undefined`、`c.signInToken undefined`。

- [ ] **Step 3: 写 internal/provision/routes.go**

新建 `internal/provision/routes.go`：

```go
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
```

- [ ] **Step 4: 改 internal/provision/chain.go**

- `Web` 接口改成：

```go
// Web is the part of the account site the chain talks to.
//
// It is an interface so that a test can bring an account in without a
// network: the real one is a webauth.Client, and the session it keeps
// belongs to one account.
type Web interface {
	RegisterDevice(ctx context.Context) (string, error)
	Probe(ctx context.Context, email, deviceID, redirect string) error
	Password(ctx context.Context, email, password, deviceID, redirect string) error
	Approve(ctx context.Context, userCode string) error
	// UseSession puts a session cookie into the client.
	//
	// 会话那条路用它：cookie 是别的机器登出来的，站点认它。
	UseSession(cookie string) ([]string, error)
}

// The real ones fit the interfaces, so that a caller can put them in
// without an adapter.
var (
	_ Web   = (*webauth.Client)(nil)
	_ Store = (*store.Store)(nil)
)

```

- `Chain` 结构体里，`Keeper` 那一项后面加上：

```go
	// Refresh trades a refresh token for a new access token. A nil one
	// means the token cannot be refreshed.
	//
	// 令牌那条路用它：令牌过期了要换一个新的。
	Refresh func(ctx context.Context, refresh string) (*oauth.Token, error)
```

- 原来那个 `SignIn` 改名叫 `signInPassword`，签名里去掉 cookie 那一项，**函数体一个字不改**：

```go
// signInPassword signs one account in with its password.
//
// The steps are the ones the design document lists: a device code, a
// sign-in, an approval, and then the token.
//
// 函数体跟原来的 SignIn 一个字不差：只是改了名字，签名里少了一个
// cookie。
func (c *Chain) signInPassword(ctx context.Context, email, password string) (*oauth.Token, error) {
	if c.Web == nil {
		return nil, &Error{Stage: StageProbe, Message: "没有站点可说话"}
	}
	if c.Start == nil {
		return nil, &Error{Stage: StageToken, Message: "没有设备码可等"}
	}
	d, err := step(ctx, c, func() (*oauth.Device, error) {
		dev, err := c.Start(ctx)
		if err != nil {
			return nil, c.startError(ctx, err)
		}
		return dev, nil
	})
	if err != nil {
		return nil, err
	}
	deviceID, err := step(ctx, c, func() (string, error) {
		id, err := c.Web.RegisterDevice(ctx)
		if err != nil {
			return "", c.registerError(ctx, err)
		}
		return id, nil
	})
	if err != nil {
		return nil, err
	}
	// The page the sign-in sends the browser back to is the page that
	// shows the code. The site builds this path itself when it says a
	// login is needed.
	redirect := "/oauth-authorize?client_id=" + url.QueryEscape(site.ClientID) +
		"&user_code=" + url.QueryEscape(d.UserCode)

	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Probe(ctx, email, deviceID, redirect); err != nil {
			return c.webError(ctx, StageProbe, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Password(ctx, email, password, deviceID, redirect); err != nil {
			return c.webError(ctx, StagePassword, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := stepErr(ctx, c, func() error {
		if err := c.Web.Approve(ctx, d.UserCode); err != nil {
			if errors.Is(err, webauth.ErrNoDefaultGroup) {
				// 有好几个组、没有一个是默认的：重试多少次都一样，而且这
				// 一条得把站点答的原文带着 —— 人得看见站点到底答了什么，
				// 才知道是去站点上设默认组，还是我们没认出来。
				return &Error{Stage: StageApprove, Message: err.Error()}
			}
			return c.webError(ctx, StageApprove, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if c.Poll == nil {
		return nil, &Error{Stage: StageToken, Message: "没有地方等这个令牌"}
	}
	tok, err := step(ctx, c, func() (*oauth.Token, error) {
		t, err := c.Poll(ctx, d)
		if err != nil {
			return nil, c.pollError(ctx, err)
		}
		return t, nil
	})
	if err != nil {
		return nil, err
	}
	return tok, nil
}

```

- 在它前面加上新的 `SignIn`：

```go
// SignIn signs one account in and gives back the token.
//
// The cookie comes first when there is one: the session it carries is
// what the site will take, and it skips the password step, which is
// the step the site puts a bot check in front of. The password is the
// fallback: a cookie that has expired can still be signed in with.
//
// An account that is already in the database only needs the token; an
// account that is new also needs a row of its own. Import does both,
// SignIn only the first.
func (c *Chain) SignIn(ctx context.Context, email, password, cookie string) (*oauth.Token, error) {
	tok, _, err := c.signIn(ctx, email, password, cookie)
	return tok, err
}

```

- [ ] **Step 5: 假站点也得会塞 cookie**

`internal/provision/chain_test.go` 里，`fakeWeb` 的结构体加上三栏：

```go
	// sessions are the cookies that were put in.
	sessions []string
	// sessionErr is what the session step gives.
	sessionErr error
	// approveErr is what the approve step gives.
	approveErr error
```

并在 `fakeWeb` 的方法里加上：

```go
// UseSession puts a cookie in, the way the real client does.
func (w *fakeWeb) UseSession(cookie string) ([]string, error) {
	w.sessions = append(w.sessions, cookie)
	if w.sessionErr != nil {
		return nil, w.sessionErr
	}
	return []string{"_sid"}, nil
}

```

`fakeWeb` 的 `Approve` 改成先答 `approveErr`：

```go
func (w *fakeWeb) Approve(ctx context.Context, userCode string) error {
	w.approved = append(w.approved, userCode)
	return w.approveErr
}

```

- [ ] **Step 6: 给令牌一个能读出 subject 的口子**

在 `internal/oauth/device.go` 里，`claims` 后面加：

```go
// Subject gives the user id an access token carries, when it can be
// read.
//
// 令牌里的 subject 是站点那边的用户 id：它跟账号是一一对应的，重登多少
// 次都是它。账号文件里没写 subject 的时候，就从令牌里读。
//
// The claim names are guesses: nobody has shown what MiniMax puts in
// its access tokens, so "sub" may be the wrong name, and the claim may
// be missing from a token that is a JWT all the same. The answer says
// whether the payload could be read at all.
func Subject(access string) (subject string, ok bool) {
	subject, _, ok = claims(access)
	return subject, ok
}

```

- [ ] **Step 7: 把链接到命令行的重登上**

`cmd/mmxcode/import.go` 里的 `reloginFn` 改成：

```go
// reloginFn makes the function that signs an account in again.
//
// The account is already in the database: only the token is new. The
// way out is the account's own: the address it carries, or the global
// default when it carries none. The sign-in comes from where the
// account usually comes from.
func (e *env) reloginFn() manager.ReloginFunc {
	return func(ctx context.Context, acc store.Account, creds manager.Credentials) error {
		chain := e.chain(e.egr.Resolve(acc), nil)
		tok, err := chain.SignIn(ctx, acc.Email, creds.Password, creds.Cookie)
		if err != nil {
			return err
		}
		return e.store.SaveToken(ctx, store.Token{
			AccountID: acc.ID,
			Access:    tok.Access,
			Refresh:   tok.Refresh,
			ExpiresAt: tok.Expires,
			Subject:   tok.Subject,
			UpdatedAt: time.Now(),
		})
	}
}

```

- [ ] **Step 8: 跑测试，看它过**

Run: `go test ./internal/provision/ ./internal/oauth/ ./cmd/mmxcode/`
Expected: PASS

- [ ] **Step 9: 提交**

```bash
git add internal/provision internal/oauth cmd/mmxcode/import.go
git commit -m "feat(login): 会话那条路和令牌那条路 —— cookie 优先，密码兜底"
```

---

### Task 8: Import 吃记录，三条路都通（internal/provision/chain.go）

**Files:**
- Modify: `internal/provision/chain.go`
- Modify: `internal/provision/chain_test.go`
- Modify: `internal/provision/routes_test.go`
- Modify: `cmd/mmxcode/import.go`

- [ ] **Step 1: 写失败的测试**

在 `internal/provision/routes_test.go` 末尾加：

```go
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

```

`routes_test.go` 的 import 那一段加上 `account`（其余的照旧，Task 7 已经写好了）：

```go
	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/oauth"
	"github.com/lingoo12138/mmxcode/internal/portability"
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/provision/`
Expected: 失败——`c.Import` 的第二个参数要 `portability.Record`。

- [ ] **Step 3: 改 internal/provision/chain.go**

- import 加上 `"github.com/lingoo12138/mmxcode/internal/portability"`。

- `Store` 接口加上 `SetCookie`：

```go
// Store is where an imported account goes.
//
// 找和建要在一个事务里：不然两个并发的导入会各自看见「还没有」这一
// 行，然后各建一行——同一个站点账号两行都是活的。
type Store interface {
	// Tx runs fn inside one write transaction.
	Tx(ctx context.Context, fn func(store.Tx) error) error
	// SetPassword writes an account's encrypted password.
	SetPassword(ctx context.Context, id, cipher string, updatedAt time.Time) error
	// SetCookie writes an account's encrypted session cookie.
	SetCookie(ctx context.Context, id, cipher string, updatedAt time.Time) error
	// UpdateAccountStatus writes the account's state and its last
	// error.
	UpdateAccountStatus(ctx context.Context, id, status, lastError string, updatedAt time.Time) error
	// SetAccountName writes the account's name.
	SetAccountName(ctx context.Context, id, name string, updatedAt time.Time) error
	// SetAccountOutlet writes the account's outlet.
	SetAccountOutlet(ctx context.Context, id, url, group string, updatedAt time.Time) error
}

```

- `Import` 整个换成这样（中间找和建那一段跟原来一个��不差）：

```go
// Import signs one account in and puts it in the database.
//
// 走哪条路，看记录里有什么：有 access_token 就是令牌那条路（一个网页登
// 录的请求都不发），有 cookie 就是会话那条路，都没有就是密码那条路。
//
// An account that is already in the database is signed in again and its
// row is updated: one site account must not have two live rows.
func (c *Chain) Import(ctx context.Context, rec portability.Record) (Result, error) {
	// 地址前后带的空格是要去掉的：地址是去重的键之一，同一个地址写成
	// 两种样子，库里就会看成两个账号。
	email := strings.TrimSpace(rec.Email)

	var (
		tok       *oauth.Token
		notes     []string
		route     Stage
		refreshed bool
	)

	switch {
	case rec.Access != "":
		// 令牌那条路：令牌在手，令牌就是登好的。
		route = StageToken
		t, done, err := c.signInToken(ctx, rec)
		if err != nil {
			return Result{Email: email, Stage: route}, err
		}
		tok = t
		refreshed = done
	default:
		// 凭据那条路：cookie 在前，密码在后。
		if rec.Cookie != "" {
			route = StageSession
		} else {
			route = StagePassword
		}
		t, names, err := c.signIn(ctx, email, rec.Password, rec.Cookie)
		if err != nil {
			return Result{Email: email, Stage: route}, err
		}
		tok = t
		if len(names) > 0 {
			notes = append(notes, "cookie: "+strings.Join(names, ", "))
		}
	}

	if c.Store == nil {
		return Result{Email: email}, &Error{Stage: StageStore, Message: "没有数据库可放"}
	}

	id := account.Identity{}
	if c.Identity != nil {
		got, err := c.Identity(ctx, tok.Access, tok.Subject)
		if err != nil && route == StageToken && !refreshed && tok.Refresh != "" {
			// 令牌那条路上，站点不认令牌：手里有刷新令牌就换一次再问一次。
			// 文件里写的过期时间可能是错的，也可能根本没写。
			fresh, rerr := c.refreshToken(ctx, tok.Refresh)
			if rerr != nil {
				return Result{Email: email, Stage: route}, &Error{Stage: route,
					Message: "令牌到期了，刷新也失败：" + rerr.Error()}
			}
			tok = fresh
			refreshed = true
			got, err = c.Identity(ctx, tok.Access, tok.Subject)
		}
		switch {
		case err == nil:
			got.Email = strings.TrimSpace(got.Email)
			id = got
		case route == StageToken:
			// 令牌那条路上，问不出身份就是这个号活不过今天：手里没有能换
			// 的东西了。
			msg := "令牌用不了了：" + err.Error()
			if tok.Refresh == "" {
				msg = "令牌到期了，没有刷新令牌，这个号活不过今天：" + err.Error()
			}
			return Result{Email: email, Stage: route}, &Error{Stage: route, Message: msg}
		default:
			// 身份没问出来，账号还是在的，只是不知道站点那边是不是就认
			// 这一份。这件事得说出来：不然人以为每一条都对，而邮箱要是
			// 也空了，这个号以后就再也登不回来了。
			notes = append(notes, "没能确认账号身份："+err.Error())
		}
	}
	now := c.now()
	// 邮箱从清单里兜底：站点那边一时问不出来身份，账号的邮箱也不能
	// 就这么空着。没有邮箱的账号落线以后是登不回来的——手里有密码
	// 也用不上，因为不知道该拿它去登谁。
	mail := id.Email
	if mail == "" {
		mail = email
	}

	// 这个账号是不是已经在库里了？重跑一次导入是常事：上一批有一部分
	// 失败了，重来一遍是补救的办法。库里已经有这一行的时候再建一行，
	// 同一个站点账号就有两个活着的行——两个都在轮转池里，页面把它列
	// 两遍，而且其中一个的令牌迟早被另一个的重登作废。
	//
	// 找和写在一个事务里：查了再做的事，两个并发的导入一起做就会做两
	// 遍（网页上传两趟，或者两个进程各跑一趟）。令牌跟这一行一起写：
	// 读者不会看见一行没有令牌的账号。
	var existed bool
	var row store.Account
	err := stepErr(ctx, c, func() error {
		// 写库这一步自己也是一步：库忙的时候（locked、busy）补这一趟就
		// 行，不用把登录重来一遍——重来一遍是重登那个动作的事。
		//
		// 这一趟的留言等写成功了才算数：写失败的时候下一趟重新来，留言
		// 也就不能留两份。
		var said []string
		if err := c.Store.Tx(ctx, func(tx store.Tx) error {
			existing, found, err := findIn(ctx, tx, mail, email, tok.Subject, id.RealUserID)
			if err != nil {
				return err
			}
			said = append(said, found...)
			// 这一行该有的地址和用户 id：站点那边报出来的最准，问不出来就
			// 拿手里有的那个顶上。已经在库里那一行原来就有的，比清单上的
			// 地址更靠得住：那个地址是站点自己认的。
			wantMail := id.Email
			if wantMail == "" {
				wantMail = email
				if existing.ID != "" {
					wantMail = existing.Email
				}
			}
			wantUserID := id.RealUserID
			if wantUserID == "" {
				wantUserID = tok.Subject
				if existing.ID != "" && existing.UserID != "" {
					wantUserID = existing.UserID
				}
			}
			if existing.ID != "" {
				existed = true
				row = existing
				// 站点那边报出来的真邮箱和真用户 id 知道了，就把这一行对齐：
				// 邮箱是去重的键之一，键停在旧的地方，下一次导入就会把这个
				// 账号当成新账号，再插一行。
				if wantMail != row.Email {
					// 别处已经有这个地址了就别拿：两个账号共用一个地址，掉线
					// 以后重登就分不清该登谁了——密码是对着其中一个的。
					other, err := tx.AccountByEmail(ctx, wantMail)
					switch {
					case err == nil && other.ID != row.ID:
						said = append(said, "另一个账号（"+other.ID+
							"）也在用这个地址，地址没有换过去："+wantMail)
						wantMail = row.Email
					case err != nil && !errors.Is(err, store.ErrNotFound):
						said = append(said, "没能查这个地址有没有别人在用，地址没有换过去："+
							wantMail+"（"+err.Error()+"）")
						wantMail = row.Email
					}
				}
				if wantMail != row.Email || wantUserID != row.UserID {
					if err := tx.SetAccountIdentity(ctx, row.ID, wantMail, wantUserID, now); err != nil {
						return err
					}
					if wantMail != row.Email {
						// 换了地址要说：那是从清单上写的那个，换成了站点自己
						// 认的那个。掉线以后重登用的是这一栏，地址换了人得
						// 知道。
						said = append(said, "这个账号的邮箱换成了站点那边的："+wantMail)
					}
					row.Email = wantMail
					row.UserID = wantUserID
				}
				return tx.SaveToken(ctx, store.Token{
					AccountID: row.ID,
					Access:    tok.Access,
					Refresh:   tok.Refresh,
					ExpiresAt: tok.Expires,
					Subject:   tok.Subject,
					UpdatedAt: now,
				})
			}
			acc := store.Account{
				ID:        c.newID(),
				Name:      mail,
				UserID:    wantUserID,
				Email:     wantMail,
				Status:    store.StatusActive,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := tx.CreateAccount(ctx, acc); err != nil {
				return err
			}
			if err := tx.SaveToken(ctx, store.Token{
				AccountID: acc.ID,
				Access:    tok.Access,
				Refresh:   tok.Refresh,
				ExpiresAt: tok.Expires,
				Subject:   tok.Subject,
				UpdatedAt: now,
			}); err != nil {
				return err
			}
			row = acc
			return nil
		}); err != nil {
			return c.storeError(ctx, err)
		}
		notes = append(notes, said...)
		return nil
	})
	if err != nil {
		msg := err.Error()
		var pe *Error
		if errors.As(err, &pe) {
			msg = pe.Message
		}
		if existed {
			// 原来那一行没动过：它还带着一条能用的链，报错就是，不用
			// 把这一行删掉——删掉就是毁掉一个还能用的账号。
			msg = "令牌没能存下，库里原来那一行没动：" + msg
		}
		return Result{Email: email}, &Error{Stage: StageStore, Message: msg}
	}

	if existed {
		notes = c.refresh(ctx, row, id.Email, now, notes)
		notes = append(notes, "这个账号已经在库里了，更新了原来那一行")
	}
	notes = c.keep(ctx, row.ID, rec.Password, rec.Cookie, now, notes)
	// 记录里带了出口，就把这个账号的出口设上：那是这一份文件说的出口。
	// 没带就不动 —— 导入不该改它自己没说的东西。
	notes = c.setOutlet(ctx, row.ID, rec.ProxyURL, rec.ProxyGroup, now, notes)
	return Result{Email: email, OK: true, Stage: route, AccountID: row.ID,
		Message: strings.Join(notes, "；")}, nil
}

```

- `keep` 换成这样：

```go
// keep encrypts the password and the cookie and writes them down.
//
// 密码和 cookie 是两样东西，一样都没有的账号是登不回来的：cookie 是会
// 话，密码是兜底，兜底也没有就只剩人手工登录了。
//
// It says in the notes when one of them did not make it.
func (c *Chain) keep(ctx context.Context, id, password, cookie string, now time.Time, notes []string) []string {
	if c.Keeper == nil {
		// 没有密钥：密码和 cookie 都用完就丢。这件事由跑这一趟的那个命
		// 令说，不一个账号说一句——一千个号就是一千句话。
		return notes
	}
	if password != "" {
		cipher, err := c.Keeper(password)
		if err != nil {
			notes = append(notes, "密码没能加密存下："+err.Error())
		} else if err := c.Store.SetPassword(ctx, id, cipher, now); err != nil {
			notes = append(notes, "密码没能存下："+err.Error())
		}
	}
	if cookie != "" {
		cipher, err := c.Keeper(cookie)
		if err != nil {
			notes = append(notes, "cookie 没能加密存下："+err.Error())
		} else if err := c.Store.SetCookie(ctx, id, cipher, now); err != nil {
			notes = append(notes, "cookie 没能存下："+err.Error())
		}
	}
	return notes
}

// setOutlet points the account at the outlet the record names.
//
// 只有记录里真的带了出口，才改这个账号的出口。没带就让它跟着全局默认
// 走——导入不该动人自己设的出口。
func (c *Chain) setOutlet(ctx context.Context, id, url, group string, now time.Time, notes []string) []string {
	if url == "" && group == "" {
		return notes
	}
	if err := c.Store.SetAccountOutlet(ctx, id, url, group, now); err != nil {
		return append(notes, "出口没能设上："+err.Error())
	}
	return notes
}

```

- [ ] **Step 4: 改那三十五处调用（用脚本，别手改）**

`internal/provision/chain_test.go` 里三十五处 `c.Import(ctx, "邮箱", "密码")` 全都要换成记录。跑这个脚本：

```bash
python - <<'PYEOF'
import io, re

p = "internal/provision/chain_test.go"
s = io.open(p, encoding="utf-8").read()
s = s.replace(
    "Import: func(ctx context.Context, email, password string) (Result, error) {",
    "Import: func(ctx context.Context, rec portability.Record) (Result, error) {")
s = s.replace("return c.Import(ctx, email, password)", "return c.Import(ctx, rec)")
s = re.sub(r'c\.Import\(([^,]+), ("[^"]*"), ("[^"]*")\)',
           r'c.Import(\1, portability.Record{Email: \2, Password: \3})', s)
s = s.replace("[]Entry{", "[]portability.Record{")
s = s.replace('c.SignIn(context.Background(), "a@example.com", "hunter2")',
              'c.SignIn(context.Background(), "a@example.com", "hunter2", "")')
s = s.replace('"github.com/lingoo12138/mmxcode/internal/oauth"',
              '"github.com/lingoo12138/mmxcode/internal/oauth"\n\t"github.com/lingoo12138/mmxcode/internal/portability"')
io.open(p, "w", encoding="utf-8", newline="\n").write(s)
print("done")
PYEOF
```

改完还要补两样：

- 假库要会存 cookie：`fakeStore` 的结构体加上 `cookie []string`，`snapshot` 结构体加上 `cookie []string`，`snapshot()` 里加上 `cookie: append([]string(nil), s.cookie...),`，`restore()` 里加上 `s.cookie = before.cookie`，再加上这个方法：

```go
// SetCookie writes the account's session cookie.
func (s *fakeStore) SetCookie(ctx context.Context, id, cipher string, updatedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cookie = append(s.cookie, id+":"+cipher)
	return nil
}

```

- `TestAnImportKeepsTheAddressThatIsThere` 上面那段注释改成：

```go
// 导入不动账号自己那个地址 —— 那是人自己设的。
//
// 老的清单不带出口，所以导入从来不碰它。新的清单带了出口的时候，导入
// 按清单说的设：那是这份文件里写的出口。
```

- [ ] **Step 5: 把命令行的接线跟上**

`cmd/mmxcode/import.go` 里的导入器改成：

```go
		Importer: &provision.Importer{
			Import: func(ctx context.Context, rec portability.Record) (provision.Result, error) {
				chain := e.chain(e.egr.Resolve(store.Account{}), keeper)
				return chain.Import(ctx, rec)
			},
		},
```

`e.chain` 里加上刷新令牌的那一条：

```go
		Refresh: func(ctx context.Context, refresh string) (*oauth.Token, error) {
			if trErr != nil {
				return nil, trErr
			}
			return oauth.Refresh(ctx, up, site.AccountURL(site.TokenPath), refresh)
		},
```

- [ ] **Step 6: 跑测试，看它过**

Run: `go test ./internal/provision/ ./cmd/mmxcode/`
Expected: PASS

- [ ] **Step 7: 提交**

```bash
git add internal/provision cmd/mmxcode/import.go
git commit -m "feat(import): 三条路都通 —— cookie、令牌、密码，cookie 存进库里"
```

---

### Task 9: 重登带 cookie（internal/manager）

**Files:**
- Modify: `internal/manager/manager.go`
- Modify: `internal/manager/manager_test.go`
- Modify: `cmd/mmxcode/import.go`

- [ ] **Step 1: 写失败的测试**

在 `internal/manager/manager_test.go` 末尾加：

```go
// 有 cookie 没有密码的号也能自己登回去：cookie 是会话，它跳过密码那
// 一步。
func TestAnAccountWithOnlyACookieCanSignInAgain(t *testing.T) {
	m := newTestManager(t, nil)
	ctx := context.Background()
	now := time.Now()
	key := secret.Key(bytes.Repeat([]byte{7}, secret.KeySize))
	m.Key = key
	if err := m.Store.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "a", Email: "a@example.com",
		Status: store.StatusSignedOut, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	cipher, err := key.Seal("_sid=abc")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Store.SetCookie(ctx, "acc_1", cipher, now); err != nil {
		t.Fatal(err)
	}
	var got Credentials
	m.ReloginFn = func(ctx context.Context, acc store.Account, creds Credentials) error {
		got = creds
		return nil
	}
	if err := m.Relogin(ctx, "acc_1"); err != nil {
		t.Fatal(err)
	}
	if got.Cookie != "_sid=abc" {
		t.Fatalf("the cookie is %q", got.Cookie)
	}
	if got.Password != "" {
		t.Fatalf("the password is %q", got.Password)
	}
}

// 两样都没有的号登不回去：那句话要说清楚。
func TestAnAccountWithNothingToSignInWithSaysSo(t *testing.T) {
	m := newTestManager(t, nil)
	ctx := context.Background()
	now := time.Now()
	if err := m.Store.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "a", Status: store.StatusSignedOut,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	err := m.Relogin(ctx, "acc_1")
	if err == nil {
		t.Fatal("no error for an account with nothing to sign in with")
	}
	if !errors.Is(err, ErrNoCredentials) {
		t.Fatalf("error = %v, want the no-credentials one", err)
	}
}

```

（`newTestManager(t, nil)` 这个包里已经有了：它开好一个库，什么都不连。`bytes`、`secret`、`errors` 这几个 import 那个文件里已经有了。）

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/manager/`
Expected: 失败——`manager.Credentials undefined`。

- [ ] **Step 3: 改 internal/manager/manager.go**

- `ReloginFunc` 那个类型改成：

```go
// Credentials are what an account can be signed in with.
//
// The password is the fallback; the cookie is the session that skips
// the password step. One of them is enough.
type Credentials struct {
	// Password is the account's password, in the clear.
	Password string
	// Cookie is the account's session cookie, in the clear.
	Cookie string
}

// ReloginFunc signs an account in again with what it was brought in
// with.
type ReloginFunc func(ctx context.Context, acc store.Account, creds Credentials) error

```

- 在 `ErrNoLoginNeeded` 后面加：

```go
// ErrNoCredentials says the account has nothing to sign in with.
//
// 既没有密码也没有 cookie 的账号登不回去：手里没有能用的凭据。这不是这
// 一趟的错，是这个号从进来那天起就这样。
var ErrNoCredentials = errors.New("这个账号没有存密码，也没有存 cookie，没法自己登回去")

```

- `Relogin` 里读密码的那一段换成：

```go
	cipher, err := m.Store.Password(ctx, accountID)
	if err != nil {
		return err
	}
	cookieCipher, err := m.Store.Cookie(ctx, accountID)
	if err != nil {
		return err
	}
	if cipher == "" && cookieCipher == "" {
		return ErrNoCredentials
	}
	if len(m.Key) == 0 {
		// 没有密钥，密文就开不了。密文在，说明当初是存过的，是密钥
		// 现在没了——说清楚，别让人以为是账号的问题。
		return errors.New("没有密钥，存着的密文开不了")
	}
	var password, cookie string
	if cipher != "" {
		password, err = m.Key.Open(cipher)
		if err != nil {
			return err
		}
	}
	if cookieCipher != "" {
		cookie, err = m.Key.Open(cookieCipher)
		if err != nil {
			return err
		}
	}
	if m.ReloginFn == nil {
		return errors.New("没有地方能重新登录")
	}
	if err := m.ReloginFn(ctx, acc, Credentials{Password: password, Cookie: cookie}); err != nil {
```

- `ReloginAll` 里跳过没有密码的那些，换成：

```go
		if err := m.Relogin(ctx, acc.ID); err != nil {
			if errors.Is(err, ErrNoLoginNeeded) {
				// 别人刚把它登回去了：这不算失败。
				continue
			}
			if errors.Is(err, ErrNoCredentials) {
				// 既没有密码也没有 cookie：这个号从进来那天起就登不回来，
				// 不是这一趟的错。
				continue
			}
			out.Failed++
			out.Reasons = append(out.Reasons, accountReason(acc, err))
			continue
		}
```

（`ReloginAll` 里原来那句「查密码、密码是空的就跳过」删掉：跳过这件事交给 `Relogin` 自己说。）

- [ ] **Step 4: 把那几个测试的签名改过来（用脚本）**

`ReloginFunc` 换了签名，`internal/manager/manager_test.go` 里六处假的重登都得跟着改。跑这个脚本：

```bash
python - <<'PYEOF'
import io

p = "internal/manager/manager_test.go"
s = io.open(p, encoding="utf-8").read()
s = s.replace(
    "m.ReloginFn = func(ctx context.Context, acc store.Account, password string) error {",
    "m.ReloginFn = func(ctx context.Context, acc store.Account, creds Credentials) error {")
s = s.replace('if password != "hunter2" {', 'if creds.Password != "hunter2" {')
io.open(p, "w", encoding="utf-8", newline="\n").write(s)
print("done")
PYEOF
```

改完还要动两处：

- `TestReloginWithoutAPasswordSaysSo` 改成 `TestReloginWithoutAPasswordOrCookieSaysSo`，并把最后那两行换成：

```go
	err := m.Relogin(ctx, "acc_1")
	if err == nil {
		t.Fatal("no error for an account without a password or a cookie")
	}
	if !errors.Is(err, ErrNoCredentials) {
		t.Fatalf("error = %v, want the no-credentials one", err)
	}
```

- `TestReloginAllOnlyTouchesTheAccountsThatHaveAPassword` 的名字改成 `TestReloginAllOnlyTouchesTheAccountsThatHaveSomethingToSignInWith`（`acc_2` 现在是既没有密码也没有 cookie，它照样被跳过）。

- [ ] **Step 5: 把命令行的接线跟上**

`cmd/mmxcode/import.go` 里的 `reloginFn` 改成：

```go
// reloginFn makes the function that signs an account in again.
//
// The account is already in the database: only the token is new. The
// way out is the account's own: the address it carries, or the global
// default when it carries none. The sign-in comes from where the
// account usually comes from.
func (e *env) reloginFn() manager.ReloginFunc {
	return func(ctx context.Context, acc store.Account, creds manager.Credentials) error {
		chain := e.chain(e.egr.Resolve(acc), nil)
		tok, err := chain.SignIn(ctx, acc.Email, creds.Password, creds.Cookie)
		if err != nil {
			return err
		}
		return e.store.SaveToken(ctx, store.Token{
			AccountID: acc.ID,
			Access:    tok.Access,
			Refresh:   tok.Refresh,
			ExpiresAt: tok.Expires,
			Subject:   tok.Subject,
			UpdatedAt: time.Now(),
		})
	}
}

```

- [ ] **Step 6: 跑测试，看它过**

Run: `go test ./internal/manager/ ./cmd/mmxcode/`
Expected: PASS

- [ ] **Step 7: 提交**

```bash
git add internal/manager cmd/mmxcode/import.go
git commit -m "feat(relogin): 重登带 cookie —— 没有密码也能自己登回去"
```

---

### Task 10: 命令行 —— 读新格式，导出账号

**Files:**
- Create: `cmd/mmxcode/export.go`
- Create: `cmd/mmxcode/export_test.go`
- Modify: `cmd/mmxcode/accounts.go`
- Modify: `cmd/mmxcode/import.go`

- [ ] **Step 1: 写失败的测试**

新建 `cmd/mmxcode/export_test.go`：

```go
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/secret"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// aTestKey gives a key for the test.
func aTestKey(t *testing.T) secret.Key {
	t.Helper()
	key, err := secret.FromEnv(PasswordKeyEnv)
	if err != nil {
		t.Fatalf("the key: %v", err)
	}
	return key
}

// seedExportAccount gives one account with everything on it.
func seedExportAccount(t *testing.T, e *env, key secret.Key) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	if err := e.store.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "一号", Email: "one@example.com",
		Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create account: %v", err)
	}
	if err := e.store.SaveToken(ctx, store.Token{
		AccountID: "acc_1", Access: "the-access", Refresh: "the-refresh",
		Subject: "42", ExpiresAt: now.Add(time.Hour), UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save token: %v", err)
	}
	cipher, err := key.Seal("hunter2")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := e.store.SetPassword(ctx, "acc_1", cipher, now); err != nil {
		t.Fatalf("set password: %v", err)
	}
	cookie, err := key.Seal("_sid=abc")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := e.store.SetCookie(ctx, "acc_1", cookie, now); err != nil {
		t.Fatalf("set cookie: %v", err)
	}
}

// 导出的那份文件丢回导入的框里，还是那些账号。
func TestTheExportWritesTheWholeAccount(t *testing.T) {
	t.Setenv(PasswordKeyEnv, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	e := testEnv(t)
	seedExportAccount(t, e, aTestKey(t))

	path := filepath.Join(t.TempDir(), "out.jsonl")
	cmd := newAccountsExportCmd(e)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--file", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts export: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recs, bad := portability.Parse(strings.NewReader(string(raw)))
	if len(bad) != 0 {
		t.Fatalf("bad = %+v", bad)
	}
	if len(recs) != 1 {
		t.Fatalf("got %d records", len(recs))
	}
	if recs[0].Email != "one@example.com" {
		t.Fatalf("email = %q", recs[0].Email)
	}
	if recs[0].Password != "hunter2" {
		t.Fatalf("password = %q", recs[0].Password)
	}
	if recs[0].Cookie != "_sid=abc" {
		t.Fatalf("cookie = %q", recs[0].Cookie)
	}
	if recs[0].Access != "the-access" || recs[0].Refresh != "the-refresh" {
		t.Fatalf("record = %+v", recs[0])
	}
}

// 没有密钥的时候密码和 cookie 不写进去：写一份看着齐全、其实登不进去的
// 文件，比不写更坏。
func TestTheExportWithoutAKeyKeepsTheSecretsOut(t *testing.T) {
	// 先有密钥：账号是拿它加密存进去的。
	t.Setenv(PasswordKeyEnv, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	e := testEnv(t)
	seedExportAccount(t, e, aTestKey(t))
	// 密钥没了：库里的密文开不了，导出的一份就不该有那两样。
	t.Setenv(PasswordKeyEnv, "")

	path := filepath.Join(t.TempDir(), "out.jsonl")
	cmd := newAccountsExportCmd(e)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--file", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts export: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "hunter2") || strings.Contains(string(raw), "_sid=abc") {
		t.Fatalf("the file has the secrets in it: %s", raw)
	}
	if !strings.Contains(string(raw), "one@example.com") {
		t.Fatalf("the file has no account in it: %s", raw)
	}
}

// 只导选中的那几个。
func TestTheExportOnlyTakesTheWantedAccounts(t *testing.T) {
	t.Setenv(PasswordKeyEnv, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	e := testEnv(t)
	seedExportAccount(t, e, aTestKey(t))
	ctx := context.Background()
	now := time.Now()
	if err := e.store.CreateAccount(ctx, store.Account{
		ID: "acc_2", Name: "二号", Email: "two@example.com",
		Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create account: %v", err)
	}

	path := filepath.Join(t.TempDir(), "out.jsonl")
	cmd := newAccountsExportCmd(e)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--file", path, "--ids", "acc_2"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts export: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "one@example.com") {
		t.Fatalf("the file has the other account in it: %s", raw)
	}
	if !strings.Contains(string(raw), "two@example.com") {
		t.Fatalf("the file has not the wanted account in it: %s", raw)
	}
}
```

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./cmd/mmxcode/`
Expected: 失败——`undefined: newAccountsExportCmd`。

- [ ] **Step 3: 写实现**

新建 `cmd/mmxcode/export.go`：

```go
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/secret"
)

// newAccountsExportCmd makes the command that writes the accounts out.
//
// 导出的那一份是明文：邮箱、密码、cookie、令牌都在里面。它就是一把能登
// 进去的钥匙，得放在只有自己能读的地方。
func newAccountsExportCmd(e *env) *cobra.Command {
	var (
		file string
		ids  string
	)
	cmd := &cobra.Command{
		Use:   "export",
		Short: "导出账号",
		Long: "把账号导出成一份 JSON Lines 文件（每行一个账号）。\n\n" +
			"文件里是明文的邮箱、密码、cookie 和令牌：它就是一份能登进去的东西，\n" +
			"跟钥匙放在一起，别往上传。\n\n" +
			"没有 " + PasswordKeyEnv + " 的话，密码和 cookie 不会写进去：库里存\n" +
			"的是密文，没有密钥就开不了。",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			key, err := exportKey()
			if err != nil {
				return err
			}
			recs, err := portability.Export(ctx, e.store, key, exportIDs(ids))
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if file != "" {
				f, err := os.Create(file)
				if err != nil {
					return err
				}
				defer f.Close()
				w = f
			}
			if err := portability.Write(w, recs); err != nil {
				return err
			}
			// 那几句话写在错的地方：导出的内容是往标准输出或者文件里去的，
			// 说明写在错的地方才不弄脏文件。
			fmt.Fprintf(cmd.ErrOrStderr(), "导出了 %d 个账号。\n", len(recs))
			// 提醒也跟着走 stderr：导出到标准输出的时候，那句话要是混在
			// 管道里，下一个命令会把它当成账号。
			fmt.Fprintln(cmd.ErrOrStderr(),
				"这个文件里有密码、cookie 和令牌，等一串钥匙。收好它。")
			if n := countWithoutSecrets(recs); n > 0 {
				if strings.TrimSpace(os.Getenv(PasswordKeyEnv)) == "" {
					fmt.Fprintf(cmd.ErrOrStderr(),
						"%d 个账号没有密码和 cookie（没有密钥，库里的密文开不了）。\n", n)
				} else {
					fmt.Fprintf(cmd.ErrOrStderr(),
						"%d 个账号没有密码和 cookie。\n", n)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "写到哪个文件（不给就写到标准输出）")
	cmd.Flags().StringVar(&ids, "ids", "", "只导这些账号（ID 用逗号隔开）")
	return cmd
}

// exportKey gives the key the stored secrets are encrypted with.
//
// 没有密钥不是错：账号还在，只是密码和 cookie 开不了。这种时候导出会说
// 清楚哪几个账号少了那两样，而不是导出一份看着齐全、其实登不进去的文件。
func exportKey() (secret.Key, error) {
	if strings.TrimSpace(os.Getenv(PasswordKeyEnv)) == "" {
		return nil, nil
	}
	return secret.FromEnv(PasswordKeyEnv)
}

// exportIDs splits the ids of the accounts to export.
func exportIDs(text string) []string {
	var out []string
	for _, part := range strings.Split(text, ",") {
		if id := strings.TrimSpace(part); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// countWithoutSecrets counts the accounts that have no password and no
// cookie in the export.
//
// 这两个字段整条不写的时候（没有密钥，密文开不了），导出的一份看着齐
// 全、其实登不进去。这件事得说出来。
func countWithoutSecrets(recs []portability.Record) int {
	n := 0
	for _, rec := range recs {
		if rec.Password == "" && rec.Cookie == "" {
			n++
		}
	}
	return n
}
```

`cmd/mmxcode/accounts.go` 里把这个子命令挂上：

```go
	cmd.AddCommand(newAccountsExportCmd(e))
```

- [ ] **Step 4: 把导入命令的话改成新的格式**

`cmd/mmxcode/import.go`：

- `Long` 换成：

```go
		Long: "读一份账号清单，把这些账号自动登录进来。\n\n" +
			"两种写法都行，混在一个文件里也行：\n" +
			"  邮箱|密码            （老的那种）\n" +
			"  {\"email\":\"…\",\"cookie\":\"…\"}   （新的那种，能带 cookie 和令牌）\n\n" +
			"密码和 cookie 默认加密存进库里（密钥在 " + PasswordKeyEnv + "），\n" +
			"没有这个环境变量就用完就丢。",
```

- `--file` 那行 flag 的说明换成：

```go
	cmd.Flags().StringVar(&file, "file", "", "账号清单（每行 邮箱|密码，或者每行一个 JSON）")
```

- `--no-store-password` 那行 flag 的说明换成（它现在管着两样东西了）：

```go
	cmd.Flags().BoolVar(&noStore, "no-store-password", false, "登录成功就丢密码和 cookie，不入库")
```

- 成功那一行把走的是哪条路也说出来：

```go
			fmt.Fprintf(out, "  ✔ %s\t入库成功", r.Email)
			// 走的是哪条路也要说：会话（cookie）、密码、令牌（令牌已经在
			// 手）。后面再跟这条记录自己的话：有话才写。
			parts := []string{}
			if route := r.RouteName(); route != "" {
				parts = append(parts, route)
			}
			if r.Message != "" {
				parts = append(parts, r.Message)
			}
			if len(parts) > 0 {
				fmt.Fprintf(out, "（%s）", strings.Join(parts, "；"))
			}
```

- 收尾那句话改成：

```go
	switch {
	case keeper != nil:
		fmt.Fprintf(out, "密码和 cookie 已加密入库（%s）。\n", PasswordKeyEnv)
	case noStore:
		fmt.Fprintln(out, "密码和 cookie 用完就丢（不入库）。")
	default:
		// 只有「没设密钥」才要说这件事：--no-store-password 是人自己
		// 说的，说他「没有密钥」是冤枉他。
		fmt.Fprintf(out, "没有 %s，密码和 cookie 用完就丢（不入库）。\n", PasswordKeyEnv)
	}
```

- [ ] **Step 5: 跑测试，看它过**

Run: `go test ./cmd/mmxcode/`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
git add cmd/mmxcode/export.go cmd/mmxcode/export_test.go cmd/mmxcode/accounts.go cmd/mmxcode/import.go
git commit -m "feat(export): 命令行导出账号 —— 明文文件，坏行不带秘密"
```

---

### Task 11: 后台页面 —— 导出按钮，导入页的路线

**Files:**
- Modify: `internal/webui/webui.go`
- Modify: `internal/webui/templates/accounts.html`
- Modify: `internal/webui/templates/import.html`
- Modify: `internal/webui/static/app.js`
- Create: `internal/webui/export_test.go`
- Modify: `cmd/mmxcode/serve.go`

- [ ] **Step 1: 写失败的测试**

新建 `internal/webui/export_test.go`：

```go
package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/provision"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// 导出的那份是一个文件，浏览器会把它存下来。
func TestTheAccountsExportGivesAFile(t *testing.T) {
	w, _ := newTestWebUI(t)
	w.Export = func(ctx context.Context, ids []string) ([]portability.Record, error) {
		return []portability.Record{
			{Email: "one@example.com", Password: "hunter2", Cookie: "_sid=abc"},
		}, nil
	}
	req := httptest.NewRequest(http.MethodGet, "/api/accounts/export", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "ndjson") {
		t.Fatalf("content type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "mmxcode-accounts.jsonl") {
		t.Fatalf("content disposition = %q", cd)
	}
	recs, bad := portability.Parse(strings.NewReader(rec.Body.String()))
	if len(bad) != 0 {
		t.Fatalf("bad = %+v", bad)
	}
	if len(recs) != 1 || recs[0].Password != "hunter2" {
		t.Fatalf("records = %+v", recs)
	}
}

// 选中的那几个账号：问的时候得把 ID 带过去。
func TestTheAccountsExportTakesTheWantedIDs(t *testing.T) {
	w, _ := newTestWebUI(t)
	var got []string
	w.Export = func(ctx context.Context, ids []string) ([]portability.Record, error) {
		got = ids
		return nil, nil
	}
	req := httptest.NewRequest(http.MethodGet, "/api/accounts/export?ids=acc_1,acc_2", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if len(got) != 2 || got[0] != "acc_1" || got[1] != "acc_2" {
		t.Fatalf("ids = %v", got)
	}
}

// 重登页上「能不能自己登回去」：有 cookie 也算数。
func TestTheReloginPageCountsTheAccountsWithACookie(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	if err := s.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "一号", Email: "one@example.com",
		Status: store.StatusSignedOut, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCookie(ctx, "acc_1", "cipher", now); err != nil {
		t.Fatal(err)
	}
	data, err := w.reloginData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if data["Can"] != 1 {
		t.Fatalf("can = %v", data["Can"])
	}
}

// 坏行里的秘密不进数据库的导入留痕。
func TestABadLineDoesNotLeakItsSecret(t *testing.T) {
	w, s := newTestWebUI(t)
	w.Import = func(ctx context.Context, recs []portability.Record) ([]provision.Result, error) {
		return []provision.Result{{Email: "one@example.com", OK: true}}, nil
	}
	list := "one@example.com|pw\n" + `{"email":"not-an-email","cookie":"_sid=secret"}` + "\n"
	body, err := json.Marshal(map[string]string{"list": list})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	runs, err := s.ListImportRuns(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		if strings.Contains(run.Results, "secret") {
			t.Fatalf("the run keeps the secret: %s", run.Results)
		}
	}
}
```

（`newTestWebUI`、`time`、`store` 这几个名字照着这个包里别的测试写，import 那一段照着补齐：`bytes`、`encoding/json`、`internal/provision`。）

- [ ] **Step 2: 跑测试，看它失败**

Run: `go test ./internal/webui/`
Expected: 失败——`w.Export undefined`。

- [ ] **Step 3: 改 internal/webui/webui.go**

- import 里加上 `"github.com/lingoo12138/mmxcode/internal/portability"`。

- `WebUI` 结构体里加上这个字段：

```go
	// Export writes the accounts out as a file. It is a field so that
	// the caller decides how, and so that a test can do it without a
	// database.
	Export func(ctx context.Context, ids []string) ([]portability.Record, error)
```

- 路由里加上这一条（放在 `switch r.URL.Path` 里面，`/api/accounts/` 那个前缀判断前面）：

```go
	case "/api/accounts/export":
		w.apiAccountsExport(rw, r)
		return
```

- 加这个方法：

```go
// apiAccountsExport writes the accounts out as a JSON Lines file.
//
// 导出的那一份是明文：邮箱、密码、cookie、令牌都在里面。它就是一把能登
// 进去的钥匙，得放在只有自己能读的地方。
//
// 给 ids 就只导那几个，不给就全导。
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

```

- `apiImport` 里那两处类型改成：

```go
	var (
		entries []portability.Record
		bad     []portability.BadLine
	)
```

`provision.Parse` 那两处改成 `portability.Parse`。

- `reloginData` 里「能不能自己登回去」改成有密码**或者**有 cookie 就算：

```go
		cipher, err := w.Store.Password(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		cookie, err := w.Store.Cookie(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		// 存着的密码和 cookie 是加密的，可它们也不该到页面上：这里只说
		// 这个账号还能不能自己登回去。有 cookie 也算数：cookie 是会话，
		// 它跳过密码那一步。
		if cipher != "" || cookie != "" {
			can++
		}
		out = append(out, map[string]any{
			"ID": a.ID, "Name": a.Name, "Email": a.Email,
			"Why": loginWhy(a), "Error": a.LastError, "Can": cipher != "" || cookie != "",
		})
```

- [ ] **Step 4: 改页面**

`internal/webui/templates/accounts.html`：在 `page-actions` 那一段里，导入那个按钮前面加上：

```html
    <button type="button" class="btn" id="export-all"
      title="把账号导成一个文件。文件里是明文的邮箱、密码、cookie 和令牌 —— 它就是一把能登进去的钥匙">
      <svg class="ic ic-sm" aria-hidden="true"><use href="/static/icons.svg#download"/></svg><span>导出全部</span>
    </button>
```

`internal/webui/templates/accounts.html` 的 `bulkbar` 里，「批量删除」前面加上：

```html
  <button type="button" class="small" id="bulk-export">导出选中</button>
```

（`icons.svg` 里没有 `#download` 这个图标的话，就用 `#upload` 那个，或者在 `icons.svg` 里照着别的图标加一个 `download`。）

`internal/webui/templates/import.html`：开头那句话换成：

```html
  <p class="lead">批量导入：清单每行一个账号。老写法是 <code>邮箱|密码</code>；新写法是每行一个 JSON，可以带 <code>cookie</code> 或者 <code>access_token</code>。<code>#</code> 开头的是注释。</p>
```

结果那张表的头改成一栏「路线」：

```html
<thead><tr><th scope="col">账号</th><th scope="col">路线</th><th scope="col">结果</th><th scope="col">说明</th></tr></thead>
```

- [ ] **Step 5: 改 app.js**

`internal/webui/static/app.js`：

- `showImportResults` 里那一句改成：

```js
    const cells = [r.email, routeName(r.stage), label, r.message || ''];
```

- 加上这个函数：

```js
// routeName 说这一行是哪条路进来的。
//
// 会话是拿 cookie 登的，密码是拿密码登的，令牌是令牌已经在手。别的阶段
// 是失败停在某一步上：那一栏空着。
function routeName(stage) {
  if (stage === 'session') return '会话';
  if (stage === 'password') return '密码';
  if (stage === 'token') return '令牌';
  return '';
}
```

- 加上导出的两个按钮。在那个「挑账号」的 IIFE 里，「批量删除」那段的前面加上：

```js
  const exportPicked = document.getElementById('bulk-export');
  if (exportPicked) {
    exportPicked.addEventListener('click', () => {
      const ids = pickedIDs();
      if (!ids.length) return;
      askExport(ids.length, '/api/accounts/export?ids=' + encodeURIComponent(ids.join(',')));
    });
  }
```

- 再加一个「导出全部」的（放在文件里其它 click 监听器旁边）：

```js
// 导出：把账号导成一个文件。
//
// 导出的那一份是明文的邮箱、密码、cookie 和令牌：它就是一把能登进去的钥
// 匙。得让人知道自己在做什么，所以先问一句。
document.addEventListener('click', (ev) => {
  const all = ev.target.closest('#export-all');
  if (!all) return;
  ev.preventDefault();
  askExport(0, '/api/accounts/export');
});

// askExport asks before it exports, and then goes to the file.
//
// 问的是「导出去的是明文凭据」：这句话不说，人以为导出的只是账号名。
function askExport(howMany, href) {
  const lead = howMany
    ? '选中的 ' + howMany + ' 个账号。文件里是明文的邮箱、密码、cookie 和令牌 —— 它就是一把能登进去的钥匙。'
    : '所有账号。文件里是明文的邮箱、密码、cookie 和令牌 —— 它就是一把能登进去的钥匙。';
  confirmCard('导出账号？', lead, '导出', async () => {
    window.location.href = href;
  });
}
```

- [ ] **Step 6: 把接线跟上（cmd/mmxcode/serve.go）**

`cmd/mmxcode/serve.go` 的 `wireImport` 里，`ui.Import` 改成：

```go
	ui.Import = func(ctx context.Context, recs []portability.Record) ([]provision.Result, error) {
		if keeperErr != nil {
			return nil, keeperErr
		}
		runner, err := e.runner(e.cfg.Batch.Interval.Duration(), keeper)
		if err != nil {
			return nil, err
		}
		return runner.Run(ctx, recs)
	}
	ui.Export = func(ctx context.Context, ids []string) ([]portability.Record, error) {
		key, err := exportKey()
		if err != nil {
			return nil, err
		}
		return portability.Export(ctx, e.store, key, ids)
	}
```

import 那一段加上 `"github.com/lingoo12138/mmxcode/internal/portability"`。

- [ ] **Step 7: 跑测试，看它过**

Run: `go test ./internal/webui/ ./cmd/mmxcode/`
Expected: PASS

- [ ] **Step 8: 在页面上按一遍**

改了静态文件和模板以后，预览服务要重启（它把模板读进内存了）。起预览服务：

```bash
go run ./cmd/previewtmp
```

然后用 headless Chrome 打开管理页，按「导出全部」和「导出选中」两个按钮：

- 「导出全部」：浏览器下载一个 `mmxcode-accounts.jsonl`，里面是那些账号。
- 「导出选中」：勾两个号，导出的文件里只有那两个。

两个按钮都得真的按得动、真的下载到文件（`el.click()` 验不出按不动的按钮，要用真的鼠标事件）。

- [ ] **Step 9: 提交**

```bash
git add internal/webui cmd/mmxcode/serve.go
git commit -m "feat(webui): 页面上能导出账号 —— 明文文件，先问一句"
```

---

### Task 12: 文档、工具、收尾

**Files:**
- Modify: `README.md`
- Modify: `docs/superpowers/tools/check_plan_files.py`
- Create: `docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.whole.txt`

- [ ] **Step 1: README 写上新格式和导出**

`README.md` 的「批量导入」那一段，头一句改成这样（`邮箱|密码` 那种老写法也还认）：

```markdown
一份清单就能把一堆账号登进来。每行一个账号，两种写法都行，混在一个文件里
也行：

- `邮箱|密码` —— 老的那种，`#` 开头是注释，空行跳过
- `{"email":"a@example.com","cookie":"_sid=…"}` —— 新的那种，能带 cookie
  或者已经授权好的令牌
```

后面加一句（命令的写法没变，两种清单都吃）：`mmxcode import --file accounts.jsonl` 读的就是新那种清单。

再往后面加一小节（这一段里有一行 shell 命令，写成 `mmxcode import --file accounts-with-cookie.jsonl`，别放进代码块里，免得计划里的围栏套在一起）：

```markdown
### 带 cookie 的账号

站点的网页登录现在有人机验证，本项目登不进去。绕过去的办法是：在别的机器
上把账号登好，把那个会话的 cookie 拿过来，导进这个项目。

mmxcode import --file accounts-with-cookie.jsonl

清单里带 `cookie` 的账号走的是会话那条路：它跳过密码登录那一步，直接拿
这个会话去批准设备码。cookie 会加密存进库里，跟密码一个待遇。

**导出。** 账号连着凭据一起能导出成一个文件（`mmxcode accounts export
--file accounts.jsonl`，页面上也有「导出全部」和「导出选中」）。**那个文件
里是明文的邮箱、密码、cookie 和令牌** —— 它就是一把能登进去的钥匙，跟
钥匙放在一起，别往上传。打到标准输出的时候，那句提醒写在 stderr 上，不
弄脏管道。

**搬机器的顺序**：先在老机器上导出，停下老机器，再在新机器上导入。
```

「命令」那一段的命令清单里加一行：

```
mmxcode accounts export --file accounts.jsonl  # 导出账号（明文）
```

`docker-compose.yml` 里那句注释改成（它现在管着两样东西了）：

```yaml
      # 导入用的密码和 cookie 要加密存库，密钥在这里。不设 = 登录一次就丢。
      MMXCODE_PASSWORD_KEY: ${MMXCODE_PASSWORD_KEY:-}
```

README 里那张环境变量的表，那一行改成：

```
| `MMXCODE_PASSWORD_KEY` | 导入用的密码和 cookie 的加密密钥（base64 的 32 字节）。不设就不存。 |
```

- [ ] **Step 2: 让「整文件」那张表能一个计划一张**

`docs/superpowers/tools/check_plan_files.py` 里那个 `WHOLE` 表是写死的：上一
个计划写出来的文件在那张表里，这个计划写出来的那几个就不在。把它改成
「计划自己带一张表」：

```python
def whole_list(plan_path):
    """The files this plan is supposed to carry, whole.

    每个计划带一张自己的表：<计划名>.whole.txt，写在那张表里的文件必须
    在计划里原样出现。没有这张表就用上面那张。
    """
    side = os.path.splitext(plan_path)[0] + ".whole.txt"
    if not os.path.exists(side):
        return WHOLE
    out = []
    for line in io.open(side, encoding="utf-8"):
        line = line.strip()
        if line and not line.startswith("#"):
            out.append(line)
    return out
```

`main()` 里那一句：

```python
    for w in WHOLE:
```

改成：

```python
    for w in whole_list(plan_path):
```

新建 `docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.whole.txt`：

```
# 这个计划从头写的文件：它们在计划里是整文件带过来的。
internal/portability/portability.go
internal/portability/portability_test.go
internal/portability/export.go
internal/store/credentials_test.go
internal/webauth/session_test.go
internal/provision/provision_test.go
internal/provision/routes.go
internal/provision/routes_test.go
internal/webui/export_test.go
cmd/mmxcode/export.go
cmd/mmxcode/export_test.go
```

- [ ] **Step 3: 把计划跟代码对一遍**

代码写完以后，计划里的 Go 块要跟仓库里的逐字一样。四个脚本按顺序跑：

```bash
python -I docs/superpowers/tools/sync_plan.py \
  docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.md \
  internal/portability/portability.go \
  internal/portability/portability_test.go \
  internal/portability/export.go \
  internal/store/credentials_test.go \
  internal/webauth/session_test.go \
  internal/provision/provision_test.go \
  internal/provision/routes.go \
  internal/provision/routes_test.go \
  internal/webui/export_test.go \
  cmd/mmxcode/export.go \
  cmd/mmxcode/export_test.go

python -I docs/superpowers/tools/refresh_plan_blocks.py \
  docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.md .

python -I docs/superpowers/tools/check_plan_files.py \
  docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.md .

python -I docs/superpowers/tools/check_plan_fences.py \
  docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.md
```

Expected:

- `sync_plan.py`：`synced 11 file(s)`
- `refresh_plan_blocks.py`：`0 declaration(s) not found`（有 not found 的，就是计划里写了、仓库里还没有的声明 —— 那些要么补进仓库，要么从计划里删掉）
- `check_plan_files.py`：`unparseable: 0, stale declarations: 0`，而且没有 `plan does not carry …`
- `check_plan_fences.py`：`0 problem(s)`

- [ ] **Step 4: 全套测试**

```bash
go build ./...
go vet ./...
go test ./...
```

Expected: 全部通过。

- [ ] **Step 5: 提交**

```bash
git add README.md docs/superpowers/tools/check_plan_files.py \
  docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.md \
  docs/superpowers/plans/2026-12-28-mmxcode-account-import-export.whole.txt
git commit -m "docs(import): 写上新格式和导出 —— 导出的那份是明文凭据"
```

---

## 做完了是什么样

1. `mmxcode import --file accounts.jsonl` 读一份带 cookie 或者带令牌的清单，
   账号进库，cookie 和密码加密存着。
2. `mmxcode accounts export --file out.jsonl` 把账号连着凭据导出成一份明文
   文件；页面上的「导出全部」和「导出选中」下的是同一个文件。
3. 掉线的账号重登的时候，有 cookie 的走会话那条路，没有 cookie 的走密码那条
   路；两样都没有的那个，页面和命令行都把话说清楚。
4. 老的 `邮箱|密码` 清单照旧能读，库里那些号不用动。

**没做的：** 人机验证的识别和实测（不做，也不测）；中国站（只做国际站）。
