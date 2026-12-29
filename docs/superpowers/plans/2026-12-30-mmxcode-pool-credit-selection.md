# 热池按额度挑号 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** magpie 能路由到 mmxcode：卡上不再有「用完了」的账号窗口把整个网关说成用完；池里装的是有额度的号；站点不摆的 M2.7 照样摆出来。

**Architecture:** 三道闸加一处补名单 —— 卡片把账号的那些行标成 `aside`（`internal/card`）、候选按额度挑（`internal/store`）、池最后挡一下（`internal/pool`）；模型名单补上站点不摆但还答得的（`internal/gateway`）。

**Tech Stack:** Go 1.26、纯 Go 的 SQLite（`modernc.org/sqlite`）、magpie 的插件协议（`mmxcode-auth/index.mjs`）

**规格：** `docs/superpowers/specs/2026-12-30-mmxcode-pool-credit-selection-design.md`

---

## 四条必须守住的不变量

1. **卡上摆的每一行都能改路由。** magpie 拿所有窗口里最大的那个 `used` 当整个网关的份额（`provider.Allowance.For`），`aside` 的不算（`allowanceOf`）—— 所以只有全池那一行可以不标 `aside`。
2. **没读到的不是零。** 读不到的号不算进余额，也不被当成用完的号。
3. **池里装的是能答的号。** 池有上界：一个答不了的号占着位置，池就少了它那么多并发。
4. **签到的积分只算一次。** 比读数新的才算（读数是签到之前读的话，签到给的还没算进去）；已经算在读数里的不再加。

### Task 1: 卡片 —— 账号的那些行摆到旁边去

**Files:**
- Modify: `internal/card/card.go`
- Test: `internal/card/card_test.go`

- [ ] **Step 1: 写失败的测试**

在 `internal/card/card_test.go` 里加这五个测试（`magpieShare` 是 magpie 算份额的那一段：跳过 `aside` 的和没有 `used` 的，取最大的）：

```go
func magpieShare(c Card) float64 {
	share := 0.0
	for _, w := range c.Windows {
		if w.Aside || w.Used == nil {
			continue
		}
		if *w.Used > share {
			share = *w.Used
		}
	}
	return share
}

func TestOneAccountOutIsNotTheGatewayOut(t *testing.T) {
	now := time.Now()
	c := Of(
		[]store.UsageSnapshot{
			{AccountID: "acc_01", HasAmounts: true, Granted: 500, Consumed: 500, Remaining: 0, CreatedAt: now},
			{AccountID: "acc_02", HasAmounts: true, Granted: 500, Consumed: 10, Remaining: 490, CreatedAt: now},
		},
		[]store.Account{
			{ID: "acc_01", Name: "用完的号"},
			{ID: "acc_02", Name: "还有的号"},
		},
		nil,
	)
	if got := magpieShare(c); got >= 90 {
		t.Errorf("the provider reads as %v%% used, want under 90%%: one account out is not the gateway out", got)
	}
}
```

（另外三个：`TestTheAccountsWindowsAreAside` —— 带「 · 」的那些行都标了 `aside`；`TestOneAccountIsTheProvidersOwnAllowance` —— 只有一个号的时候它的 `Credits` 不标 `aside`、`used` 是 50；`TestAnAccountThatHasNoCreditsIsNotCounted` —— 余额是「490 credits」、那个号的窗口说「用完」；`TestThePoolSaysItIsUsedUpWhenEveryAccountIs` —— 全池那一行说「用完」、`used` 是 100、余额是「0 credits」。）

- [ ] **Step 2: 跑测试，确认它失败**

```bash
go test ./internal/card/
```

失败的样子：份额是 100（一个号用完，整个网关就是用完）；账号那些行没有 `aside`；余额是「990 credits」（两个号都算进去了）；没有全池「用完」那一行。

- [ ] **Step 3: 改 `internal/card/card.go`**

三处：

**一、读出来是零的号算「用完」。** 在 `Of` 的循环里：

```go
		mark := marks[s.AccountID]
		if s.HasAmounts && s.Remaining <= 0 {
			// 读出来是零就是没有了：网关不会把它给客户端，卡上就不能还
			// 摆着它的数（它是「用完了」的那一条路，标记是另一条）。
			mark.out = true
		}
```

**二、账号那些行标成 `aside`。** 摆账号窗口的那一段：

```go
	for _, p := range notable {
		prefix := ""
		aside := false
		if several {
			prefix = p.name + " · "
			// 账号的那些行摆在旁边：magpie 算份额的时候跳过它们，路由
			// 就不会因为一个号用完了把我们整个排到最后去（规格 §7）。
			// 数还摆着 —— 人要看得见哪个号用完了。
			aside = true
		}
		if p.credit != nil {
			w := *p.credit
			w.Name = prefix + "Credits"
			w.Aside = w.Aside || aside
			c.Windows = append(c.Windows, w)
		}
		for _, w := range p.plans {
			w.Name = prefix + w.Name
			w.Aside = w.Aside || aside
			c.Windows = append(c.Windows, w)
		}
	}
```

**三、全池都没了才说「用完」。** `modelsFor` 旁边那个池窗口：

```go
	switch {
	case several && c.readable && granted > 0:
		c.Windows = append(c.Windows, poolWindow(granted, used, expires))
	case several && c.readable:
		// 全池的积分都没了（每个号读出来都是零）：卡上得说「用完」，份
		// 额是 100 —— magpie 拿这个数把我们排到最后去，它就该这样：网
		// 关现在答不了请求。不说的话，magpie 以为我们还有额度，一个
		// 请求打过来扑个空。
		c.Windows = append(c.Windows, usedUpWindow())
	}
```

还有那个新函数：

```go
func usedUpWindow() Window {
	used := 100.0
	zero := 0.0
	return Window{
		Name:    "Credits",
		Used:    &used,
		Display: "用完",
		Amount:  &zero,
		Limit:   &zero,
		Unit:    "credits",
	}
}
```

- [ ] **Step 4: 跑测试，确认它过了**

```bash
go test ./internal/card/
```

- [ ] **Step 5: 提交**

```bash
git add internal/card/card.go internal/card/card_test.go
git commit -m "fix(card): 账号的那些行摆到旁边去 —— 一个号用完不是整个网关用完"
```

### Task 2: 候选 —— 读出来是零的号不进候选

**Files:**
- Modify: `internal/store/pool.go`
- Test: `internal/store/pool_test.go`

- [ ] **Step 1: 写失败的测试**

```go
func saveCheckin(t *testing.T, s *Store, accountID string, credit float64, at time.Time) {
	t.Helper()
	err := s.SaveCheckin(context.Background(), Checkin{
		AccountID: accountID,
		Day:       DayKey(at),
		Outcome:   "claimed",
		Credit:    credit,
		CreatedAt: at,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAnAccountThatHasNoCreditsIsNotACandidate(t *testing.T) {
	s := openTest(t)
	now := time.Now()
	makeAccount(t, s, "empty")
	makeAccount(t, s, "has")
	saveReading(t, s, "empty", 0, now.Add(-time.Hour))
	saveReading(t, s, "has", 400, now.Add(-time.Hour))

	ids := candidateIDs(t, s, 10, nil, now.Add(-time.Hour))
	if len(ids) != 1 || ids[0] != "has" {
		t.Fatalf("candidates = %v, want [has]: the account that has no credits does not go in", ids)
	}
}
```

（另外三个：`TestAnAccountThatCheckedInAfterItsReadingIsACandidate` —— 签到（比读数新）救回来的号是候选；`TestTheCandidateCarriesTheCreditsTheCheckinGave` —— 它带着签到给的 500；`TestACheckinOlderThanTheReadingDoesNotCount` —— 签到比读数早的不算，不能算两遍。）

- [ ] **Step 2: 跑测试，确认它失败**

```bash
go test ./internal/store/ -run 'Candidate|Checkin'
```

- [ ] **Step 3: 改 `internal/store/pool.go`**

一句 SQL（`WHERE` 里多一条）和一处 Go（把签到给的积分算进去）：

```go
const checkinCreditWindow = 7 * 24 * time.Hour
```

```go
	creditSince := ms(s.now().Add(-checkinCreditWindow))
```

```sql
			(SELECT SUM(c.credit) FROM checkins c
			  WHERE c.account_id = a.id AND c.credit > 0
			    AND u.created_at IS NOT NULL
			    AND c.created_at > u.created_at
			    AND c.created_at >= ?) AS checkin_credit
```

```sql
		  AND (u.remaining IS NULL OR u.remaining > 0 OR EXISTS (
			SELECT 1 FROM checkins c2
			WHERE c2.account_id = a.id AND c2.credit > 0
			  AND u.created_at IS NOT NULL
			  AND c2.created_at > u.created_at
			  AND c2.created_at >= ?))
```

```go
		if credit.Valid && credit.Float64 > 0 && c.Known {
			// 签到给的积分比读数新：它加在读数的那一份上（读数是签到之
			// 前读的话，那一份还没有它）。池里那一份是进池那一刻的数 ——
			// 签到给的积分要算进去，不然这个号排在有数的号后面，一天下来
			// 没人碰它，积分就过期了（规格 §5.3）。
			c.Remaining += credit.Float64
		}
```

- [ ] **Step 4: 跑测试，确认它过了**

```bash
go test ./internal/store/
```

- [ ] **Step 5: 提交**

```bash
git add internal/store/pool.go internal/store/pool_test.go
git commit -m "fix(pool): 读出来是零的号不进候选 —— 签到给的积分比读数新的话还算数"
```

### Task 3: 池 —— 最后一道闸

**Files:**
- Modify: `internal/pool/pool.go`
- Test: `internal/pool/pool_test.go`

- [ ] **Step 1: 写失败的测试**

```go
func TestAnAccountWithoutCreditsDoesNotGoIntoThePool(t *testing.T) {
	p := New(10)
	if p.Admit(Entry{Account: anAccount("empty"), Remaining: 0, Known: true}) {
		t.Fatal("an account that reads as spent went into the pool")
	}
	if p.Len() != 0 {
		t.Fatalf("len = %d, want 0", p.Len())
	}
}
```

（另外两个：`TestAnAccountThatWasNeverReadGoesIntoThePool` —— 不知道是多少不算没有；`TestAnAccountWithCreditsGoesIntoThePool`。）

- [ ] **Step 2: 跑测试，确认它失败**

```bash
go test ./internal/pool/
```

- [ ] **Step 3: 改 `internal/pool/pool.go`**

```go
func (p *Pool) Admit(e Entry) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cap > 0 && len(p.byID) >= p.cap {
		return false
	}
	if _, ok := p.byID[e.Account.ID]; ok {
		return false
	}
	if e.Known && e.Remaining <= 0 {
		return false
	}
	entry := e
	p.byID[e.Account.ID] = &entry
	p.order = append(p.order, e.Account.ID)
	return true
}
```

- [ ] **Step 4: 跑测试，确认它过了**

```bash
go test ./internal/pool/
```

- [ ] **Step 5: 提交**

```bash
git add internal/pool/pool.go internal/pool/pool_test.go
git commit -m "fix(pool): 读到是空的号不进池 —— 池里装的是能答的号"
```

### Task 4: M2.7 —— 站点不摆它了，可它还答得

**Files:**
- Modify: `internal/gateway/models.go`
- Test: `internal/gateway/models_test.go`
- Modify: `../mmxcode-auth/index.mjs`
- Test: `../mmxcode-auth/index.test.mjs`

- [ ] **Step 1: 写失败的测试**

`internal/gateway/models_test.go`：

```go
func TestTheModelsTheSiteDoesNotListAreServed(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(oneModelAnswer))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	ids := modelIDs(t, w.Body.String())
	for _, want := range []string{"MiniMax-M2.7", "MiniMax-M2.7-highspeed"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Errorf("the list %v has no %s: the site answers with it", ids, want)
		}
	}
}
```

（还有 `TestAModelTheSiteListsIsNotAddedTwice` —— 站点摆了的不摆两遍。`TestTheModelListIsTheSitesOwn` 改成「站点说的那个排在最前」。）

`../mmxcode-auth/index.test.mjs`：

```js
test("the built-in list has the models the site does not list", async () => {
  const plugin = await thePlugin()
  const config = {}
  await plugin.config(config)
  const p = config.provider.mmxcode
  assert.ok(p, "the provider is not there")
  assert.ok(p.models["MiniMax-M2.7"], "M2.7 is not in the built-in list")
  assert.ok(p.models["MiniMax-M2.7-highspeed"], "M2.7-highspeed is not in the built-in list")
})
```

- [ ] **Step 2: 跑测试，确认它失败**

```bash
go test ./internal/gateway/ -run Model
cd ../mmxcode-auth && node --test index.test.mjs
```

- [ ] **Step 3: 改 `internal/gateway/models.go`**

```go
var extraModels = []site.Model{
	{
		ID: "MiniMax-M2.7", Name: "M2.7",
		Context: 200000, Output: 128000,
		Inputs:   []string{"text"},
		Thinking: site.ThinkingOn,
	},
	{
		ID: "MiniMax-M2.7-highspeed", Name: "M2.7-highspeed",
		Context: 200000, Output: 128000,
		Inputs:   []string{"text"},
		Thinking: site.ThinkingOn,
	},
}

func withExtraModels(ms []site.Model) []site.Model {
	out := append([]site.Model(nil), ms...)
	for _, e := range extraModels {
		listed := false
		for _, m := range out {
			if m.ID == e.ID {
				listed = true
				break
			}
		}
		if listed {
			continue
		}
		out = append(out, e)
	}
	return out
}
```

`modelsFor` 里两处：`s.models = withExtraModels(site.FallbackModels())` 和 `s.models = withExtraModels(ms)`。

- [ ] **Step 4: 改 `../mmxcode-auth/index.mjs` 的兜底名单**

```js
  { id: "MiniMax-M2.7", name: "M2.7", context: 200000, output: 128000, inputs: ["text"], thinking: "on", efforts: [] },
  { id: "MiniMax-M2.7-highspeed", name: "M2.7-highspeed", context: 200000, output: 128000, inputs: ["text"], thinking: "on", efforts: [] },
```

- [ ] **Step 5: 跑测试，确认它过了**

```bash
go test ./internal/gateway/ -run Model
cd ../mmxcode-auth && node --test index.test.mjs
```

- [ ] **Step 6: 提交**

```bash
git add internal/gateway/models.go internal/gateway/models_test.go
git commit -m "feat(models): 补上站点不摆、但还答得的 M2.7"
cd ../mmxcode-auth
git add index.mjs index.test.mjs
git commit -m "feat(models): 兜底名单里补上 M2.7"
```

### Task 5: 全部跑一遍，然后推上去、换服务器上的

**Files:**
- Modify: `docs/superpowers/specs/2026-12-30-mmxcode-pool-credit-selection-design.md`（这份）

- [ ] **Step 1: 全部跑一遍**

```bash
go build ./... && go vet ./... && go test ./...
cd ../mmxcode-auth && node --test index.test.mjs
```

- [ ] **Step 2: 推上去**

```bash
git push origin master
```

- [ ] **Step 3: 换服务器上的**

服务器的 `/opt/mmxcode/docker-compose.yml` 里的镜像是 `ghcr.io/lingoo12138/mmxcode:sha-<commit>`，推上去之后镜像才会在 GHCR 上有新的 tag：

```bash
sh /e/tmp/vps.sh "cd /opt/mmxcode && docker compose pull && docker compose up -d"
```

- [ ] **Step 4: 看一眼卡上摆的是什么**

```bash
sh /e/tmp/vps.sh "curl -s http://127.0.0.1:8080/v1/usage -H 'x-api-key: <聊天那把 key>'"
```

份额那一行（`Credits`）的 `used` 该是几十，不是 100；账号那些行该带着 `aside`。
