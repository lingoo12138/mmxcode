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
