package upstream

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Said is what a reply's body says, short and safe to show and to log.
//
// 回答是 JSON 时，取它自己的那几个字段（error、message、msg、
// error_description、code、base_resp 的、statusInfo 的）；不是 JSON 时，
// 取它开头的一百多个字（空白压平，HTML 页面的标签去掉）。
//
// 只有状态码的时候，谁也看不出站点到底答了什么 —— MiniMax 对签到答的那个
// 500（magpie 的 plugins#2326）就是这样。所以这个函数的存在是为了让错里
// 有站点自己的话。
//
// 这只有回答本身：请求的头、cookie、令牌一个都不进去；回答里像令牌的一段
// （访问令牌本身、JWT、Bearer 的值）要遮掉。
//
// 说的话跟参考插件说的一样（index.mjs 的 saidIn）：一样的字段，一样的次序，
// 一样的去重，一样的遮法。
func Said(body []byte, access string) string {
	raw := strings.TrimSpace(string(body))
	if raw == "" {
		return "an empty reply"
	}
	var j map[string]any
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.UseNumber()
	if err := dec.Decode(&j); err != nil {
		j = nil
	}
	var words []string
	if j != nil {
		add := func(label string, v any) { words = addWord(words, label, v) }
		if err, ok := j["error"]; ok {
			if s, ok := asText(err); ok {
				add("error", s)
			} else if obj, ok := err.(map[string]any); ok {
				if v, ok := firstAt(obj, "message", "msg"); ok {
					add("error", v)
				}
				if v, ok := firstAt(obj, "code", "type"); ok {
					add("code", v)
				}
			}
		}
		if v, ok := firstAt(j, "message", "msg", "error_description", "error_msg"); ok {
			add("", v)
		}
		if v, ok := firstAt(j, "code", "error_code", "status_code"); ok {
			add("code", v)
		}
		if br, ok := j["base_resp"].(map[string]any); ok {
			if v, ok := br["status_msg"]; ok {
				add("", v)
			}
			if v, ok := br["status_code"]; ok {
				add("code", v)
			}
		}
		if si, ok := j["statusInfo"].(map[string]any); ok {
			if v, ok := firstAt(si, "message", "msg"); ok {
				add("", v)
			}
			if v, ok := si["code"]; ok {
				add("code", v)
			}
		}
	}
	out := strings.Join(words, "; ")
	if out == "" {
		// 一页的开头就够说清它是什么了。
		head := raw
		if len(head) > 16384 {
			head = head[:16384]
		}
		if strings.HasPrefix(strings.TrimSpace(head), "<") {
			head = scriptBlock.ReplaceAllString(head, " ")
			head = styleBlock.ReplaceAllString(head, " ")
			head = htmlTag.ReplaceAllString(head, " ")
		}
		out = spaceRun.ReplaceAllString(head, " ")
		out = strings.TrimSpace(out)
	}
	if access != "" && len(access) >= 8 {
		out = strings.ReplaceAll(out, access, "…")
	}
	out = jwtRun.ReplaceAllString(out, "…")
	out = bearerRun.ReplaceAllString(out, "$1 …")
	out = strings.TrimSpace(out)
	if out == "" {
		return "an empty reply"
	}
	if len([]rune(out)) > saidMax {
		out = strings.TrimRight(string([]rune(out)[:saidMax]), " ") + "…"
	}
	return out
}

// Code reads the business code the answer carried.
//
// 有些错只有码没有话（MiniMax 对签到答的那个 1406011050 就是这样）：码
// 就是全部的话，所以它也得读得出来。跟 Said 读的是同样的那几个地方，次序
// 也一样：一个码是 0 的时候不是码（那是「没出错」）。
func Code(body []byte) (int, bool) {
	var env struct {
		Code       codeNumber `json:"code"`
		ErrorCode  codeNumber `json:"error_code"`
		StatusCode codeNumber `json:"status_code"`
		BaseResp   *struct {
			StatusCode codeNumber `json:"status_code"`
		} `json:"base_resp"`
		StatusInfo *struct {
			Code codeNumber `json:"code"`
		} `json:"statusInfo"`
	}
	if json.Unmarshal(body, &env) != nil {
		return 0, false
	}
	for _, n := range []codeNumber{env.Code, env.ErrorCode, env.StatusCode} {
		if n.set {
			return n.value, n.value != 0
		}
	}
	if env.BaseResp != nil && env.BaseResp.StatusCode.set {
		return env.BaseResp.StatusCode.value, env.BaseResp.StatusCode.value != 0
	}
	if env.StatusInfo != nil && env.StatusInfo.Code.set {
		return env.StatusInfo.Code.value, env.StatusInfo.Code.value != 0
	}
	return 0, false
}

// codeNumber is a code the answer carried, as a number or as its text.
//
// 站点有时候把码写成字符串 —— 「1406011050」和 1406011050 是同一个码。
type codeNumber struct {
	value int
	set   bool
}

// UnmarshalJSON reads the code, or notes that there is none.
func (n *codeNumber) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var text string
		if json.Unmarshal(b, &text) != nil {
			return nil
		}
		s = strings.TrimSpace(text)
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	n.value, n.set = v, true
	return nil
}

// saidMax is how long the words of a reply may be.
const saidMax = 200

var (
	// spaceRun is a run of whitespace.
	spaceRun = regexp.MustCompile(`\s+`)
	// scriptBlock is a script element and what is in it.
	scriptBlock = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	// styleBlock is a style element and what is in it.
	styleBlock = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	// htmlTag is any tag.
	htmlTag = regexp.MustCompile(`(?s)<[^>]*>`)
	// jwtRun is a JWT.
	jwtRun = regexp.MustCompile(`\beyJ[\w-]{6,}\.[\w-]{6,}\.[\w-]*`)
	// bearerRun is a bearer value.
	bearerRun = regexp.MustCompile(`(?i)\b(bearer)\s+[^\s"',;]+`)
)

// addWord says one thing the answer carries, and says it only once.
//
// 一个码是 0 的时候不是码（那是「没出错」）；一句话说过两遍就只说一遍。
func addWord(words []string, label string, v any) []string {
	s, ok := asText(v)
	if !ok {
		return words
	}
	if label == "code" && strings.TrimSpace(s) == "0" {
		return words
	}
	s = strings.TrimSpace(spaceRun.ReplaceAllString(s, " "))
	if s == "" {
		return words
	}
	for _, w := range words {
		if strings.HasSuffix(w, s) {
			return words
		}
	}
	if label == "" {
		return append(words, s)
	}
	return append(words, label+" "+s)
}

// asText reads a value as words, when it is words or a number.
//
// 一个布尔值不是话 —— 站点说「成」不说明出了什么事。
func asText(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case json.Number:
		return t.String(), true
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), true
	}
	return "", false
}

// firstAt gives the value of the first of these keys the answer has.
//
// 第一个键的值是空/null 时找下一个 —— 「有这个键」和「这个键有话」不是一
// 件事。
func firstAt(obj map[string]any, keys ...string) (any, bool) {
	for _, k := range keys {
		if v, ok := obj[k]; ok && v != nil {
			return v, true
		}
	}
	return nil, false
}
