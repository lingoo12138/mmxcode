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
