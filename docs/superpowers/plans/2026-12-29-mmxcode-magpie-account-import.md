# mmxcode 认 magpie 的账号文件 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 mmxcode 的导入多认一种文件 —— magpie 的账号文件（`~/.config/magpie/plugin-auth.json`）传进来，mmxcode 自己读成账号，走「令牌已经在手」那条路入库。

**Architecture:** magpie 的凭据跟 mmxcode 的「令牌那条路」要的东西是同一套（同一个 OAuth 服务、同一个 client id `mcode-public`、同一套设备码 + PKCE），所以**那条路一个字不改**。要改的只有三处：`internal/portability` 多一个读 magpie 文件的读法（清单格式仍然只在这一处说了算）；`internal/provision` 补两个小坑（没有邮箱的账号叫什么名字、刷新之后 subject 怎么带过去）；命令行和网页两个入口都改调那个新的读法。

**Tech Stack:** Go 1.26、cobra、server-rendered WebUI（原生 JS）、SQLite（modernc.org/sqlite）。不碰网络协议，不碰数据库结构。

**设计文档：** `docs/superpowers/specs/2026-12-29-mmxcode-magpie-account-import-design.md`

---

## 文件结构

| 文件 | 职责 |
|---|---|
| `internal/portability/magpie.go` | **新文件**：认 magpie 的形状、挑 provider、变成记录 |
| `internal/portability/magpie_test.go` | **新文件**：假 magpie 文件的测试（令牌全是假的） |
| `internal/portability/portability.go` | 加 `Read`：先试 magpie 的形状，不对就按行读；`Parse` 拆出 `parseLines` |
| `internal/provision/chain.go` | 没有邮箱的时候，账号的名字用清单上写的名字 |
| `internal/provision/routes.go` | 刷新出来的新令牌把原来的 subject 带过去 |
| `cmd/mmxcode/import.go` | `Parse` → `Read`；第 0 行的坏行（整个文件的话）不带行号 |
| `internal/webui/webui.go` | `Parse` → `Read`；一个账号都没有的时候，把整个文件的那句话给出去 |
| `internal/webui/templates/import.html` | 导入页上写一句：magpie 的账号文件也认 |
| `README.md` | 导入那一节写一句 |

**规矩（跟上一份设计一样）：**

- 清单格式只写在 `internal/portability` 一处 —— magpie 的读法也放在那儿，因为 magpie 的文件也是一种「进清单的东西」。
- 测试里**不许出现** `account.minimax.io` / `agent.minimax.io`：那会真的用掉一个 refresh token、真的登一次号。用 `https://account.example.com` 这种假地址。
- 秘密不进日志、不进结果表、不进坏行：密码、cookie、access token、refresh token 一个都不许出现。
- 每个任务都是 TDD：先写会失败的测试，看着它失败，再写实现，看着它通过，然后提交（提交信息用中文）。

---

### Task 1: magpie 的读法

**Files:**
- Create: `internal/portability/magpie.go`
- Create: `internal/portability/magpie_test.go`
- Modify: `internal/portability/portability.go`

- [ ] **Step 1: 写会失败的测试**

新建 `internal/portability/magpie_test.go`：

```go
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
```

- [ ] **Step 2: 跑测试，看着它失败**

```
cd E:/lishihua_workspace/golang_coding/mmxcode-api
go test ./internal/portability/
```

Expected: 编译失败 —— `undefined: parseMagpie`、`undefined: Read`、`undefined: MagpieProvider`。

- [ ] **Step 3: 写 magpie.go**

新建 `internal/portability/magpie.go`：

```go
package portability

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
)

// MagpieProvider is the provider whose accounts are taken when the file
// is magpie's.
//
// magpie 把每个 provider 的凭据放在一个文件里，键名是「provider 的 id」
// 或者「provider 的 id 加 # 和一串后缀」。全球站那个 provider 的 id 就
// 是这个；中国站那个是 minimax-code，不读——那边的令牌在这儿用不了，
// 发了也是白发。
const MagpieProvider = "minimax-code-global"

// magpieEntry is one account in magpie's account file.
//
// 字段名是 magpie 自己写的那些。少一个字段不算错：读的时候只认自己
// 认识的那几个。
type magpieEntry struct {
	Type       string `json:"type"`
	Access     string `json:"access"`
	Refresh    string `json:"refresh"`
	Expires    int64  `json:"expires"`
	AccountID  string `json:"accountId"`
	UID        string `json:"uid"`
	RealUserID string `json:"realUserID"`
	Name       string `json:"name"`
	Email      string `json:"email"`
}

// parseMagpie reads magpie's account file.
//
// 它说的是这个文件是不是 magpie 的那种形状：整个文件是一个 JSON 对象，
// 对象里的值是对象，其中至少一个带着 access 或者 refresh。
//
// 不是那个形状就说不是，调用的人回去按行读清单。形状对了而那个
// provider 不在里头，就给一条坏行：第 0 行，那句话里列着文件里有的
// provider 的 id（只列 id，别的东西一个都不列）。
func parseMagpie(raw []byte, provider string) ([]Record, []BadLine, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, nil, false
	}
	var (
		recs   []Record
		bad    []BadLine
		ids    []string
		seen   = map[string]bool{}
		magpie bool
		n      int
	)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, false
		}
		key, _ := keyTok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, false
		}
		var e magpieEntry
		if err := json.Unmarshal(value, &e); err != nil {
			// 这个值不是一个账号（别的 provider 存的是别的东西）：
			// 跳过它，不因为一个不认识的值把整份文件判成不是 magpie 的。
			continue
		}
		if e.Access != "" || e.Refresh != "" {
			magpie = true
		}
		id := magpieProviderOf(key)
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
		if id != provider {
			continue
		}
		n++
		if e.Access == "" && e.Refresh == "" {
			bad = append(bad, BadLine{Line: n, Text: magpieText(e, key),
				Reason: "这个 provider 的这一条没有令牌"})
			continue
		}
		recs = append(recs, magpieRecord(e, n))
	}
	// 对象后面还有东西：那不是 magpie 的文件。回去按行读，让清单的读法
	// 去说它坏在哪一行。
	//
	// 那个收尾的括号还没被读走：More() 看见它就停，Token() 才把它读走。
	if _, err := dec.Token(); err != nil {
		return nil, nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, nil, false
	}
	if !magpie {
		return nil, nil, false
	}
	if len(recs) == 0 && len(bad) == 0 {
		bad = append(bad, BadLine{Line: 0, Reason: "这个 magpie 的账号文件里没有 " +
			provider + " 这个 provider 的账号（文件里有：" + strings.Join(ids, "、") + "）"})
	}
	return recs, bad, true
}

// magpieProviderOf gives the provider an account belongs to.
//
// 键名里 "#" 前面那段就是 provider 的 id。
func magpieProviderOf(key string) string {
	if at := strings.Index(key, "#"); at >= 0 {
		return key[:at]
	}
	return key
}

// magpieRecord turns one of magpie's accounts into a record.
//
// 过期时间是毫秒：magpie 写的是「现在」加上秒数乘一千。清单里的过期
// 时间是 RFC3339，秒和毫秒不能弄混——弄混了会看成 57979 年，令牌就成
// 了「早就过期了」。
//
// subject 是签名要用的那个用户 id。magpie 的令牌是不透明的（不是
// JWT），mmxcode 自己读不出来，只能靠 magpie 给的 realUserID。
func magpieRecord(e magpieEntry, line int) Record {
	subject := e.RealUserID
	if subject == "" {
		subject = e.UID
	}
	rec := Record{
		Email:   e.Email,
		Name:    e.Name,
		Access:  e.Access,
		Refresh: e.Refresh,
		Subject: subject,
		Line:    line,
	}
	if e.Expires > 0 {
		rec.ExpiresAt = time.UnixMilli(e.Expires).UTC()
	}
	return rec
}

// magpieText is what a bad magpie entry leaves in the message.
//
// 只有邮箱、名字和键名：令牌一个都不许留。
func magpieText(e magpieEntry, key string) string {
	if e.Email != "" {
		return e.Email
	}
	if e.Name != "" {
		return e.Name
	}
	return key
}
```

- [ ] **Step 4: 在 portability.go 里加 Read**

`internal/portability/portability.go` 里，把 `Parse` 的函数体拆成 `parseLines`，再加 `Read`：

把

```go
// Parse reads the file.
//
// 两种行，按行分辨：去掉行首空格后第一个字符是 "{" 的是 JSON 行，其
// 它的是老的 "邮箱|密码" 行。两种行可以混在一个文件里。
//
// 一个邮箱出现两次的时候只留第一条，第二条算坏行。
func Parse(r io.Reader) ([]Record, []BadLine) {
	raw, bad := readAll(r)
	if len(bad) > 0 {
		return nil, bad
	}
	return parseLines(raw)
}

```

改成

```go
// Parse reads the file.
//
// 两种行，按行分辨：去掉行首空格后第一个字符是 "{" 的是 JSON 行，其
// 它的是老的 "邮箱|密码" 行。两种行可以混在一个文件里。
//
// 一个邮箱出现两次的时候只留第一条，第二条算坏行。
func Parse(r io.Reader) ([]Record, []BadLine) {
	raw, bad := readAll(r)
	if len(bad) > 0 {
		return nil, bad
	}
	return parseLines(raw)
}

// Read reads an account file.
//
// 两种形状都认：mmxcode 自己写的那份清单，和 magpie 的账号文件。后者
// 是 magpie 自己写的形状，跟清单不一样：整个文件是一个 JSON 对象，
// 键是 provider 的 id，值是那个账号的凭据。认得出是 magpie 的就按它
// 读，认不出就按行读清单。
//
// 清单的格式只在这一处说了算：magpie 的读法也在这儿，因为 magpie 的
// 文件也是一种进清单的东西。
func Read(r io.Reader) ([]Record, []BadLine) {
	raw, bad := readAll(r)
	if len(bad) > 0 {
		return nil, bad
	}
	if recs, bad, ok := parseMagpie(raw, MagpieProvider); ok {
		return recs, bad
	}
	return parseLines(raw)
}

// readAll reads the whole file.
//
// 读不出来就是一条坏行：第 0 行。
func readAll(r io.Reader) ([]byte, []BadLine) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, []BadLine{{Line: 0, Reason: err.Error()}}
	}
	return raw, nil
}

// parseLines reads the list of accounts, line by line.
func parseLines(raw []byte) ([]Record, []BadLine) {
	var recs []Record
	var bad []BadLine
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

```

（`parseLines` 的函数体就是原来 `Parse` 的函数体，一字不改：`Parse` 现在
只管把文件读完，剩下的交给它。）

- [ ] **Step 5: 跑测试，看着它通过**

```
gofmt -l internal/portability/
go test ./internal/portability/
```

Expected: `gofmt -l` 没有输出；测试全过。

- [ ] **Step 6: 提交**

```bash
git add internal/portability/magpie.go internal/portability/magpie_test.go internal/portability/portability.go
git commit -m "feat(import): 认 magpie 的账号文件 —— 令牌那条路的入口

magpie 手里的凭据跟 mmxcode 令牌那条路要的是同一套：同一个 OAuth 服务、
同一个 client id、同一套设备码流程。所以要改的只是入口：多认一种文件。

magpie 的文件是整个一个 JSON 对象（键是 provider 的 id，值是那个账号
的凭据），跟清单的行式读法不一样。认得出是 magpie 的就按它读，认不出
就按行读清单——清单的格式仍然只写在 internal/portability 一处。

过期时间从毫秒换成时间：直接塞进清单会被当秒读成 57979 年。

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: 没有邮箱的账号叫什么名字

**Files:**
- Modify: `internal/provision/chain.go`
- Test: `internal/provision/chain_test.go`

- [ ] **Step 1: 写会失败的测试**

在 `internal/provision/chain_test.go` 末尾加：

```go
// 没有邮箱的账号：名字用清单上写着的那个，别留一个空名字。
//
// 站点那边有些账号就是没有邮箱的（手机号登的那种）。magpie 的账号文件
// 里就有一个：它在站点上没有邮箱，magpie 给的是名字。
func TestAnAccountWithoutAnEmailTakesTheNameOfTheList(t *testing.T) {
	st := &fakeStore{}
	c := aChain(st)
	c.Identity = func(ctx context.Context, access, subject string) (account.Identity, error) {
		return account.Identity{RealUserID: "u1"}, nil
	}
	res, err := c.Import(context.Background(), portability.Record{
		Name: "MiniMax000001", Access: "AAA", Refresh: "RRR", Subject: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
	if len(st.rows) != 1 {
		t.Fatalf("rows = %+v", st.rows)
	}
	if st.rows[0].Name != "MiniMax000001" {
		t.Fatalf("name = %q", st.rows[0].Name)
	}
}

```

- [ ] **Step 2: 跑测试，看着它失败**

```
go test ./internal/provision/ -run TestAnAccountWithoutAnEmailTakesTheNameOfTheList
```

Expected: FAIL —— `name = ""`。

- [ ] **Step 3: 写实现**

`internal/provision/chain.go` 里，把建行的那一句

```go
			acc := store.Account{
				ID:        c.newID(),
				Name:      mail,
```

改成

```go
			acc := store.Account{
				ID:        c.newID(),
				Name:      nameOf(mail, rec.Name),
```

并在文件末尾加：

```go
// nameOf gives the name a new account row gets.
//
// 名字先是邮箱：邮箱是人认得的那一样。站点那边有些账号是没有邮箱的
// （手机号登的那种），那样的账号要是连名字都没有，页面上就是一行空白
// ——清单上写了名字就用它。
func nameOf(mail, name string) string {
	if s := strings.TrimSpace(mail); s != "" {
		return s
	}
	return strings.TrimSpace(name)
}

```

- [ ] **Step 4: 跑测试，看着它通过**

```
gofmt -l internal/provision/
go test ./internal/provision/
```

Expected: 全过。

- [ ] **Step 5: 提交**

```bash
git add internal/provision/chain.go internal/provision/chain_test.go
git commit -m "feat(import): 没有邮箱的账号用清单上的名字 —— 别留一个空账号

站点那边有些账号是没有邮箱的（手机号登的那种）。建行的时候名字是拿
邮箱当的，没有邮箱就会建出一个没名字的账号，页面上是一行空白。

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: 刷新之后 subject 带着走

**Files:**
- Modify: `internal/provision/routes.go`
- Test: `internal/provision/routes_test.go`

- [ ] **Step 1: 写会失败的测试**

在 `internal/provision/routes_test.go` 末尾加：

```go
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

```

- [ ] **Step 2: 跑测试，看着它失败**

```
go test ./internal/provision/ -run TestTheSubjectGoesWithTheRefreshedToken
```

Expected: FAIL —— `subject = ""`。

- [ ] **Step 3: 写实现**

`internal/provision/routes.go` 的 `signInToken` 里，把

```go
	fresh, err := c.refreshToken(ctx, tok.Refresh)
	if err != nil {
		return nil, false, &Error{Stage: StageToken,
			Message: "令牌到期了，刷新也失败：" + errMessage(err)}
	}
	return fresh, true, nil
```

改成

```go
	fresh, err := c.refreshToken(ctx, tok.Refresh)
	if err != nil {
		return nil, false, &Error{Stage: StageToken,
			Message: "令牌到期了，刷新也失败：" + errMessage(err)}
	}
	if fresh.Subject == "" {
		// 站点给的是不透明的令牌（不是 JWT），读不出 subject。签名要
		// 用的那个用户 id 得带过去：换了个令牌不等于换了个人。
		fresh.Subject = tok.Subject
	}
	return fresh, true, nil
```

- [ ] **Step 4: 跑测试，看着它通过**

```
gofmt -l internal/provision/
go test ./internal/provision/
```

Expected: 全过。

- [ ] **Step 5: 提交**

```bash
git add internal/provision/routes.go internal/provision/routes_test.go
git commit -m "fix(import): 刷新出来的令牌把原来的 subject 带过去

站点给的是不透明的令牌（不是 JWT），refresh 读不出 claims，于是刷新一
次签名要用的那个用户 id 就没了。带过去：换了个令牌不等于换了个人。

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 4: 命令行走新的读法

**Files:**
- Modify: `cmd/mmxcode/import.go`
- Test: `cmd/mmxcode/import_test.go`

- [ ] **Step 1: 写会失败的测试**

在 `cmd/mmxcode/import_test.go` 末尾加：

```go
// magpie 的账号文件：命令行认得出来。
//
// magpie 的文件跟清单长得不一样（整个是一个 JSON 对象），但里面装的是
// 同一样东西：账号的令牌。
func TestTheImportTakesAMagpieFile(t *testing.T) {
	e := aFakeEnv(t)
	var got []portability.Record
	e.makeRunner = func(interval time.Duration, keeper func(string) (string, error)) *provision.Runner {
		return &provision.Runner{
			Importer: &provision.Importer{
				Import: func(ctx context.Context, rec portability.Record) (provision.Result, error) {
					got = append(got, rec)
					return provision.Result{Email: rec.Email, OK: true,
						AccountID: "acc_1", Stage: provision.StageToken}, nil
				},
			},
			Interval: interval,
			Sleep:    func(context.Context, time.Duration) error { return nil },
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin-auth.json")
	body := `{"minimax-code-global":{"type":"oauth","access":"mmoat_fake","refresh":"mmort_fake",
		"expires":1798413702279,"realUserID":"578078539524956167","name":"MiniMax000001"}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	if err := runImport(context.Background(), e, out, path, 0, true); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d records: %+v", len(got), got)
	}
	if got[0].Access != "mmoat_fake" || got[0].Subject != "578078539524956167" {
		t.Fatalf("record = %+v", got[0])
	}
	if !strings.Contains(out.String(), "令牌") {
		t.Fatalf("out = %q", out.String())
	}
}

```

- [ ] **Step 2: 跑测试，看着它失败**

```
go test ./cmd/mmxcode/ -run TestTheImportTakesAMagpieFile
```

Expected: FAIL —— `got 0 records`。

- [ ] **Step 3: 写实现**

`cmd/mmxcode/import.go` 里，把

```go
	entries, bad := portability.Parse(bytes.NewReader(raw))
```

改成

```go
	entries, bad := portability.Read(bytes.NewReader(raw))
```

再把坏行那一段

```go
	for _, b := range bad {
		// 坏行的那句话里没有密码：清单的解析器把密码摘掉了，
		// 这一行是要写进数据库的导入留痕里的。
		fmt.Fprintf(out, "第 %d 行：%s（%s）\n", b.Line, b.Reason, b.Text)
	}
```

改成

```go
	for _, b := range bad {
		// 坏行的那句话里没有密码：清单的解析器把密码摘掉了，
		// 这一行是要写进数据库的导入留痕里的。
		if b.Line > 0 {
			fmt.Fprintf(out, "第 %d 行：%s（%s）\n", b.Line, b.Reason, b.Text)
			continue
		}
		// 第 0 行是整个文件的话，不是某一行的话：magpie 的那个文件里
		// 没有要找的 provider 的时候就是这一条。
		fmt.Fprintf(out, "%s\n", b.Reason)
	}
```

- [ ] **Step 4: 跑测试，看着它通过**

```
gofmt -l cmd/mmxcode/
go test ./cmd/mmxcode/
```

Expected: 全过。

- [ ] **Step 5: 提交**

```bash
git add cmd/mmxcode/import.go cmd/mmxcode/import_test.go
git commit -m "feat(import): 命令行认 magpie 的账号文件

清单的读法多认一种形状：magpie 的那个 plugin-auth.json。整个文件传到
命令行就行，不用先在 magpie 那边导出一份。

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 5: 网页走新的读法

**Files:**
- Modify: `internal/webui/webui.go`
- Test: `internal/webui/webui_test.go`

- [ ] **Step 1: 写会失败的测试**

在 `internal/webui/webui_test.go` 末尾加：

```go
// magpie 的账号文件：命令行认得出来。
//
// magpie 的文件跟清单长得不一样（整个是一个 JSON 对象），但里面装的是
// 同一样东西：账号的令牌。
func TestTheImportTakesAMagpieFile(t *testing.T) {
	e := aFakeEnv(t)
	var got []portability.Record
	e.makeRunner = func(interval time.Duration, keeper func(string) (string, error)) *provision.Runner {
		return &provision.Runner{
			Importer: &provision.Importer{
				Import: func(ctx context.Context, rec portability.Record) (provision.Result, error) {
					got = append(got, rec)
					return provision.Result{Email: rec.Email, OK: true,
						AccountID: "acc_1", Stage: provision.StageToken}, nil
				},
			},
			Interval: interval,
			Sleep:    func(context.Context, time.Duration) error { return nil },
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin-auth.json")
	body := `{"minimax-code-global":{"type":"oauth","access":"mmoat_fake","refresh":"mmort_fake",
		"expires":1798413702279,"realUserID":"578078539524956167","name":"MiniMax000001"}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	if err := runImport(context.Background(), e, out, path, 0, true); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d records: %+v", len(got), got)
	}
	if got[0].Access != "mmoat_fake" || got[0].Subject != "578078539524956167" {
		t.Fatalf("record = %+v", got[0])
	}
	if !strings.Contains(out.String(), "令牌") {
		t.Fatalf("out = %q", out.String())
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

```

- [ ] **Step 2: 跑测试，看着它失败**

```
go test ./internal/webui/ -run TestTheImport
```

Expected: 第一个 FAIL（`run.Total != 1`），第二个 FAIL（400 的那句话里没有 `minimax-code-global`）。

- [ ] **Step 3: 写实现**

`internal/webui/webui.go` 里，三处：

把

```go
		entries, bad = portability.Parse(strings.NewReader(body.List))
```

改成

```go
		entries, bad = portability.Read(strings.NewReader(body.List))
```

把

```go
		entries, bad = portability.Parse(file)
```

改成

```go
		entries, bad = portability.Read(file)
```

把

```go
	for _, b := range bad {
		// 坏行的那句话里没有密码：清单的解析器把密码摘掉了。
		log.Printf("import: 第 %d 行：%s", b.Line, b.Reason)
	}
	if len(entries) == 0 {
		http.Error(rw, "清单里没有能用的账号", http.StatusBadRequest)
		return
	}
```

改成

```go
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
```

- [ ] **Step 4: 跑测试，看着它通过**

```
gofmt -l internal/webui/
go test ./internal/webui/
```

Expected: 全过。

- [ ] **Step 5: 提交**

```bash
git add internal/webui/webui.go internal/webui/webui_test.go
git commit -m "feat(webui): 网页上传也认 magpie 的账号文件

magpie 的那个 plugin-auth.json 直接传到导入页就行。那个 provider 不在
文件里的时候，页面说的是那句话，不是「清单里没有能用的账号」。

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 6: 文档

**Files:**
- Modify: `internal/webui/templates/import.html`
- Modify: `README.md`

- [ ] **Step 1: 导入页上写一句**

`internal/webui/templates/import.html` 的 `<p class="lead">` 改成：

```html
  <p class="lead">批量导入：清单每行一个账号。老写法是 <code>邮箱|密码</code>；新写法是每行一个 JSON，可以带 <code>cookie</code> 或者 <code>access_token</code>。<code>#</code> 开头的是注释。magpie 的账号文件（<code>plugin-auth.json</code>）也认：整个传上来就行。</p>
```

文件选择框的 `accept` 改成：

```html
        <input class="grow" type="file" name="file" accept=".txt,.json" required aria-label="上传文件">
```

- [ ] **Step 2: README 上写一句**

`README.md` 的「### 批量导入」那一节，在两种写法的列表后面加一段：

```markdown
**magpie 的账号文件也认。** magpie（`~/.config/magpie/plugin-auth.json`）里
已经登好的 MiniMax Code (Global) 账号，直接把那个文件传到导入页或者交给
`mmxcode import --file plugin-auth.json` 就行 —— mmxcode 自己认得那个形状，
拿里面的令牌直接入库，一个网页登录的请求都不发。

magpie 的 refresh token 是一次性的：mmxcode 刷新过之后，magpie 手里那个就
作废了，那个号要在 magpie 那边用就得重新登一次。
```

- [ ] **Step 3: 跑一遍全部的测试**

```
gofmt -l .
go vet ./...
go test ./...
```

Expected: `gofmt -l` 没有输出；`go vet` 没有话；测试全过。

- [ ] **Step 4: 提交**

```bash
git add internal/webui/templates/import.html README.md
git commit -m "docs(import): 写上 magpie 的账号文件也认

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## 做完了要验的

```
gofmt -l .
go vet ./...
go test ./...
```

三样都干净。

**不许做的事：**

- 不许在测试里出现 `account.minimax.io` / `agent.minimax.io` —— 那会真的用掉一个
  refresh token、真的登一次号。
- 不许拿真账号实测（用户明说不用）。真站上的事留给用户自己在页面上试。
- 不许把 magpie 的令牌、别的 provider 的 api key 写进任何日志、结果表、坏行、
  提交信息里。

**还要告诉用户的一件事（写在 README 的那段里，也说在回答里）：**

magpie 那两个 access token 在 2026-12-27 就过期了，所以导入的时候一定会刷新
一次 —— 也就是说，导进去的号，magpie 那边就登不回来了（refresh token 是一次性
的）。要两个都用，就在 magpie 那边重新登一次拿新的令牌，再导一遍。
