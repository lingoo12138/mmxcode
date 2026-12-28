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
