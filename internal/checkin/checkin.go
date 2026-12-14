// Package checkin claims the account's daily credits.
//
// The check-in comes from the desktop client, so it says so: the
// device_platform is "web", the desktop version is MiniMax Code's, and
// the account's own user id is in the query. The call is signed the
// same way the rest of the account API is.
package checkin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/site"
	"github.com/lingoo12138/mmxcode/internal/upstream"
)

// The outcomes.
const (
	OutcomeClaimed    = "claimed"
	OutcomeDone       = "done"
	OutcomeIneligible = "ineligible"
	OutcomeInactive   = "inactive"
	OutcomeFailed     = "failed"
	// OutcomeNotSubscribed says the site will not check this account in
	// because it has no subscription.
	//
	// 国际站的每日签到是订阅用户的福利（MiniMax 的公告，2026-12）：没
	// 订阅的号签不了，站点用 1406011050 这么答。CN 站还是人人能签。
	//
	// 这不是「签到没成」，是「这个号签不了」：等也没用，再问也没用。除
	// 非它去订了套餐 —— 所以今天就不问它了，明天那趟再问。
	OutcomeNotSubscribed = "not_subscribed"
)

// notSubscribedCode is the code MiniMax answers with when an account
// may not check in.
//
// 国际站的每日签到是订阅用户的福利（MiniMax 的公告，2026-12）：没订阅的
// 号签不了，站点这么答 —— 消息是那句没头没尾的「Something went wrong.
// Please try again later.」，配的就是这个码。
//
// magpie 的 issue plugins#2450 里有四个真号验过：Free 账号在 CN 站签得
// 成（200），在 Global 站答 500 配这个码。
const notSubscribedCode = 1406011050

// Outcome is what a check-in gave.
type Outcome struct {
	// Outcome is one of the constants above.
	Outcome string
	// Credit is what it paid.
	Credit float64
	// Streak is the days in a row.
	Streak int
	// Message is what to show.
	Message string
	// Refused says the site does not take this sign-in.
	//
	// 「签到没成」有两种：一种是站点不认这个号（401、403，或者 200 的
	// 回答里带 MiniMax 的拒绝码），一种是站点自己出了毛病（网络断了，
	// 面板坏了）。第一种要续签一次再问一次 —— 令牌可能只是过期了。第
	// 二种不用：续签跟它没关系，把它推进重登是冤枉一个好号。
	//
	// 所以这个区别得留在结果里，不能压成同一句话。
	Refused bool
}

// Client claims check-ins.
type Client struct {
	acc *account.Client
}

// New makes a client.
func New(acc *account.Client) *Client { return &Client{acc: acc} }

// Run reads the panel and claims today's credits.
//
// The sign-in is the caller's business: the caller renews the token
// before it calls, and Run neither renews nor tries again. What Run
// does with a refused sign-in — an HTTP 401 or 403, or MiniMax's own
// refusal code in the body of a 200 — is to answer OutcomeFailed
// instead of an error: a refused sign-in is one event, however it
// arrives. The refusal is said out loud in Refused, so that the
// caller can tell it apart from a site that is merely having a bad
// moment.
//
// 一件事 Run 自己管：站点自己出了毛病（5xx）。那跟这个号没关系 —— 号
// 是好的，站点抽风 —— 所以过一会儿再问它一次。网关在聊天那一路也是这
// 么做的（5xx 等一等，再问它一次）。签到是串行的，一千个号就是一千次
// 等待，所以只等一次、只等一秒。
func (c *Client) Run(ctx context.Context, access, userID string) (Outcome, error) {
	if userID == "" {
		id, err := c.acc.Identity(ctx, access, "")
		if err != nil {
			return Outcome{}, fmt.Errorf("check-in: the account could not be read: %w", err)
		}
		userID = id.RealUserID
	}
	out, err := c.attempt(ctx, access, userID)
	if err == nil {
		return out, nil
	}
	if status, ok := account.StatusOf(err); ok && status >= 500 {
		if !waitCtx(ctx, retryWait) {
			return Outcome{}, err
		}
		out, err = c.attempt(ctx, access, userID)
		if err == nil {
			return out, nil
		}
	}
	// 面板读不到，站点却是活的 —— 领积分那一趟可能还好。
	//
	// 面板是「这一周七天的日历」，领积分是「今天领没领」：两件事。站点
	// 坏一件的时候另一件还好，是见过的 —— MiniMax 对 Global 站的签到答
	// 500（magpie 的 plugins#2326）的时候，炸的正是面板那一趟。
	//
	// 所以面板读不到就直接放弃，等于今天的积分白扔。这里直接去问领积分
	// 那一趟：它自己会说成没领（2）还是领到了（1）。
	if status, ok := account.StatusOf(err); ok && status >= 500 {
		out, claimErr := c.claimWithoutThePanel(ctx, access, userID)
		if claimErr == nil {
			return out, nil
		}
		// 两趟都坏了：两句话都说清楚。只说面板的话，看不出是面板坏了还
		// 是整个签到都没了 —— 前者还有救，后者只能等 MiniMax。
		return Outcome{}, fmt.Errorf("%w; the claim could not be read either: %w", err, claimErr)
	}
	var refused *account.RefusedError
	if errors.As(err, &refused) || errors.Is(err, upstream.ErrSignInRefused) {
		return Outcome{Outcome: OutcomeFailed, Refused: true, Message: err.Error()}, nil
	}
	return Outcome{}, err
}

// notSubscribed says the site refused this account's check-in because
// it has no subscription.
//
// 这个跟「站点抽风」是两回事：抽风等一等再问，这个等也没用 —— 这个号就
// 是没有套餐。所以这一趟不等，也不去问领积分那一趟。
func notSubscribed(err error) (Outcome, bool) {
	code, ok := account.CodeOf(err)
	if !ok || code != notSubscribedCode {
		return Outcome{}, false
	}
	return Outcome{
		Outcome: OutcomeNotSubscribed,
		Message: "the Global site's daily check-in is for subscribers; this account cannot check in (MiniMax said code 1406011050)",
	}, true
}

// attempt reads the panel and claims today's credits.
//
// 读面板、领积分，一趟里哪一步坏了，错里就说的是哪一步。
func (c *Client) attempt(ctx context.Context, access, userID string) (Outcome, error) {
	raw, err := c.acc.Call(ctx, access, userID, http.MethodGet, site.SigninStatusPath, nil, account.CheckinQuery())
	if err != nil {
		if out, ok := notSubscribed(err); ok {
			return out, nil
		}
		// 说清楚是哪一趟坏了：面板读不到，跟领积分领不到，是两件事。
		return Outcome{}, fmt.Errorf("check-in: the panel could not be read: %w", err)
	}
	days, err := parsePanel(raw)
	if err != nil {
		return Outcome{}, err
	}
	today := findToday(days)
	if today == nil {
		return Outcome{Outcome: OutcomeInactive}, nil
	}
	switch today.Status {
	case 3:
		return Outcome{
			Outcome: OutcomeDone,
			Credit:  today.Points,
			Streak:  streakFrom(days, indexOf(days, today)),
		}, nil
	case 4:
		return Outcome{Outcome: OutcomeIneligible}, nil
	case 2:
		out, err := c.claim(ctx, access, userID)
		if err != nil {
			if o, ok := notSubscribed(err); ok {
				return o, nil
			}
			return Outcome{}, fmt.Errorf("check-in: the claim could not be read: %w", err)
		}
		out.Streak = streakFrom(days, indexOf(days, today)-1) + 1
		return out, nil
	default:
		return Outcome{Outcome: OutcomeInactive}, nil
	}
}

// claim asks for today's credits and says what the answer was.
//
// 领积分那一趟自己会说成没领（2）还是领到了（1），还有领了多少。所以面
// 板读不到的时候，它也能够回答「今天签了没有」。
func (c *Client) claim(ctx context.Context, access, userID string) (Outcome, error) {
	raw, err := c.acc.Call(ctx, access, userID, http.MethodPost, site.SigninClaimPath, []byte("{}"), account.CheckinQuery())
	if err != nil {
		return Outcome{}, err
	}
	var env struct {
		Data struct {
			ClaimResult json.RawMessage `json:"claim_result"`
			Points      *float64        `json:"points"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Outcome{}, fmt.Errorf("not JSON: %w", err)
	}
	out := Outcome{Outcome: OutcomeDone}
	if env.Data.Points != nil && *env.Data.Points > 0 {
		out.Credit = *env.Data.Points
	}
	// The claim answers 1 when it claimed now and 2 when the day
	// was already claimed. Anything else is not a claim: the
	// reference throws for it, and so does this. A check-in that
	// is not known is not a check-in that was done.
	result, ok := claimResult(env.Data.ClaimResult)
	if !ok {
		return Outcome{}, fmt.Errorf("unknown claim_result %s", claimText(env.Data.ClaimResult))
	}
	switch result {
	case 1:
		out.Outcome = OutcomeClaimed
	case 2:
		out.Outcome = OutcomeDone
	default:
		return Outcome{}, fmt.Errorf("unknown claim_result %v", result)
	}
	return out, nil
}

// claimWithoutThePanel asks for today's credits without the panel.
//
// 面板答 5xx 是站点自己抽风，领积分那一趟可能还是好的。成了就是今天的
// 积分到手，代价只是不知道连签几天 —— 面板本来就是给这个数的。
//
// 面板答 404（那一趟没有了）不来这里：不是站点抽风，是功能没了。
func (c *Client) claimWithoutThePanel(ctx context.Context, access, userID string) (Outcome, error) {
	out, err := c.claim(ctx, access, userID)
	if err != nil {
		return Outcome{}, err
	}
	// 今天签上了 —— 连签几天不知道，但至少一天。
	out.Streak = 1
	if out.Outcome == OutcomeClaimed {
		out.Message = fmt.Sprintf("the panel could not be read, but %v credits were claimed", out.Credit)
	} else {
		out.Message = "the panel could not be read, but today was already claimed"
	}
	return out, nil
}

// retryWait is how long to wait before asking the site again after it
// had a bad moment.
//
// 一秒上下：站点抽风多半是几秒钟的事，等太久不值当 —— 签到是串行的。
var retryWait = time.Second

// waitCtx waits, unless the request is over.
//
// 客户端走了就不必再等：等着只是白占着站点的一次机会。
func waitCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// claimResult reads the claim's answer as the reference reads it: a
// number above zero, and nothing else.
func claimResult(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var f float64
	if json.Unmarshal(raw, &f) != nil {
		return 0, false
	}
	if f <= 0 {
		return 0, false
	}
	return f, true
}

// claimText is what the answer said, for the error's text.
func claimText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "undefined"
	}
	return string(raw)
}

// day is one day of the panel.
type day struct {
	DayNo   int     `json:"day_no"`
	Status  int     `json:"status"`
	IsToday bool    `json:"is_today"`
	Points  float64 `json:"points"`
}

// parsePanel reads the seven-day panel.
func parsePanel(raw []byte) ([]day, error) {
	var env struct {
		Data struct {
			Days []day `json:"days"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("check-in: not JSON: %w", err)
	}
	days := env.Data.Days
	if len(days) == 0 {
		return nil, fmt.Errorf("check-in: no panel in the reply")
	}
	sort.Slice(days, func(i, j int) bool { return days[i].DayNo < days[j].DayNo })
	if len(days) != 7 {
		return nil, fmt.Errorf("check-in: malformed panel")
	}
	for i, d := range days {
		if d.DayNo != i+1 {
			return nil, fmt.Errorf("check-in: malformed panel")
		}
	}
	return days, nil
}

func findToday(days []day) *day {
	for i := range days {
		if days[i].IsToday {
			return &days[i]
		}
	}
	return nil
}

func indexOf(days []day, d *day) int {
	for i := range days {
		if &days[i] == d {
			return i
		}
	}
	return -1
}

// streakFrom counts the claimed days from an index back.
func streakFrom(days []day, i int) int {
	n := 0
	for j := i; j >= 0 && days[j].Status == 3; j-- {
		n++
	}
	return n
}
