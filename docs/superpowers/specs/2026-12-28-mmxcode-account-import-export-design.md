# mmxcode 账号导入导出设计文档

日期：2026-12-28
状态：待评审

## 1. 目标与范围

### 1.1 一句话

给 mmxcode 加**账号的进与出**：进来的一份账号文件里可以带 cookie 或已经授权好的令牌，出去了的一份文件里带着这些账号的全部凭据；有了 cookie，重登就绕开了被 Akamai 挡住的密码登录那一步。

### 1.2 为什么现在要做

MiniMax 国际站（`account.minimax.io`）的网页登录（`POST /oauth2/login`）加了 **Akamai 人机验证**。本项目没有浏览器，跑不过那一步，于是整条「密码登录 → 设备授权」的链在密码那一步就断了。

但是**设备授权那半截没有断**：批准设备码（`GET/POST /oauth2/device/authorize`）是未签名的，只要有一个有效的会话 cookie（`_sid`）就行。而这个 cookie 可以在别的电脑上登录一次拿到——那台电脑能过人机验证。

于是链条变成两段：

```
外部电脑（过得了 Akamai）        本项目
─────────────────────────         ────────────────────────────
网页登录 → 拿 _sid cookie   ──▶   用 cookie 批准设备码 → 换 access/refresh token
                                 → 账号入库，cookie 加密存着
                                 → 以后掉线了，用同一个 cookie 再来一次
```

另一条更省事的路：账号已经在别处授权好了（access/refresh token 在手），直接把那份数据导进来，连网页登录都不需要。

### 1.3 范围内

- **账号文件**：一份文件里两种记录，按行自动分辨（§2）
- **路线一（凭据）**：邮箱 + 密码 + cookie → 用 cookie 走 OAuth 授权登录；没有 cookie 就退回密码
- **路线二（已授权）**：access token / refresh token / 过期时间 / subject → 直接入库
- **cookie 加密入库**（和密码同一个密钥、同一种算法）
- **重登改造**：cookie 优先，密码兜底；「没有密码」改成「没有密码也没有 cookie」
- **导出**：明文 JSON Lines，含密码、cookie、令牌、出口信息；命令行 + 后台页面
- CLI：`mmxcode import`（认新格式）、`mmxcode accounts export`
- WebUI：导入页认新格式；账号页多「导出全部 / 导出选中」

### 1.4 范围外（明确不做）

- **中国站**（`minimax.cn` / `minimaxi.com`）——账号体系不互通，这次只做国际站
- 绕 Akamai 本身：不做指纹伪造、不做无头浏览器、不做打码平台对接。本设计**用别人登好的 cookie**，不是自己骗过验证
- 邮箱验证码登录、社交登录、子账号——见上一份批量导入设计 §1.3，那些路被 Akamai 挡得更死
- cookie 的**续命**：站点给的 cookie 会过期，过期了就是过期了；本设计只保证「过期之前能用，过期之后可以再从外部拿一份新的导进来」
- 导出文件的加密：导出是明文（人明确要的），保护靠文件本身（见 §8.3）

### 1.5 和上一份设计的关系

《2026-11-14 批量导入设计》里的那条链**照旧有效**：密码登录那一步没改，改动只是在它前面加一条「用 cookie 代替密码那一步」的岔路，以及在它后面加一条「令牌已经在手，直接入库」的短路。

术语沿用上一份：`_sid` 是会话 cookie；「mcode 凭据」= access token + refresh token。

## 2. 账号文件格式

### 2.1 一个文件，两种行

新格式是 **JSON Lines**（一行一个 JSON 对象）。但**老的 `邮箱|密码` 清单必须继续能用**——现在库里有一千多个号是这么进来的，不能让人为了导出再重新导一遍。

按**行**判断，一行一个样：

- 去掉行首空格后第一个字符是 `{` → 这是 JSON 行
- 否则 → 这是老的 `邮箱|密码` 行

两种行可以混在同一个文件里。这么判不会撞：老的行以邮箱开头，`looksLikeEmail` 要求 `@` 和一个点，`{` 开头的老行不存在。

### 2.2 JSON 行的字段

```json
{"email":"a@example.com","password":"...","cookie":"_sid=...; other=...","access_token":"...","refresh_token":"...","expires_at":"2026-12-28T20:00:00Z","subject":"12345","name":"标签","proxy_group":"g1","proxy_url":"http://127.0.0.1:7890"}
```

| 字段 | 必填 | 意思 |
|---|---|---|
| `email` | 路线一要 | 账号邮箱。站点那边认不认这个邮箱，最后以 `/v1/api/user/info` 读回来的为准 |
| `password` | 否 | 网页登录的密码。留着当**兜底**：cookie 过期之后还能试试 |
| `cookie` | 否 | 网页会话 cookie，`Cookie:` 请求头那种写法：`名=值; 名2=值2` |
| `access_token` | 路线二要 | 已经授权好的访问令牌 |
| `refresh_token` | 否 | 刷新令牌。access 过期时靠它换新的 |
| `expires_at` | 否 | access token 的过期时间。RFC3339 字符串，或者 Unix 秒（数字） |
| `subject` | 否 | 站点那边的用户标识（`sub`）。没有就从 access token 里解 |
| `name` | 否 | 账号标签 |
| `proxy_group` | 否 | 出口组名 |
| `proxy_url` | 否 | 出口地址 |
| `account_id` | 否 | 只有导出的文件里才有，给人对账用。导入的时候忽略它 |

没写进来的字段就是空。**没写的字段不猜、不填默认值。**

字段名的宽容度：令牌那几个字段同时认 `access` / `access_token` / `token`，`refresh` / `refresh_token`，`expires` / `expires_at` / `expiry`，`subject` / `sub` / `user_id`。因为「正常 OAuth 授权得到的数据」是从不同地方抄来的，字段名不统一。密码和 cookie 没有别名——`password` 和 `cookie` 就这两个名字。

### 2.3 老的 `邮箱|密码` 行

格式不变：`邮箱|密码`。`#` 开头是注释，空行跳过，邮箱按小写去重。

**去重对两种行一样**：邮箱一律按小写比。同一个邮箱在文件里出现两次（一次老的格式、一次 JSON），只留第一条。

### 2.4 坏行

一行读不出来时，记下来的是**行号 + 原因 + 一个不泄密的片段**：

- 老格式的行：片段是 `邮箱|***`（密码摘掉）
- JSON 行：片段**只留邮箱**（如果能解出来）；解不出来就写「这一行不是有效的 JSON」

**JSON 的原文绝不进日志、绝不进数据库、绝不进结果表**——那一行里可能有 cookie 和令牌。

## 3. 两条导入路线

### 3.1 怎么选路线

看记录里有没有 `access_token`：

| 记录里有 | 走哪条 | 要不要碰站点 |
|---|---|---|
| `access_token` | **路线二**：令牌已经在手 | 只在令牌过期时碰一次 token 端点 |
| 没有 `access_token`，有 `cookie` | **路线一·会话**：用 cookie 批准设备码 | 碰（device code + authorize + token） |
| 只有 `password` | **路线一·密码**：老路 | 碰（整条链） |

注意：**access_token 优先**。导出出来的记录同时带 cookie、密码和令牌，重新导入时走路线二——令牌立刻能用，不必再碰站点一次；cookie 和密码照样存下来，以后掉线还能用。

### 3.2 路线一·会话（用 cookie）

拿到一份 cookie 之后，链是这样：

| 步 | 请求 | 说明 |
|---|---|---|
| 1 | `POST /oauth2/device/code` | 换设备码（和上一份设计一样） |
| 2 | `GET /oauth2/device/authorize?user_code=…&app_id=3001` | **未签名**，带 cookie。读默认 `group_id` |
| 3 | `POST /oauth2/device/authorize` | **未签名**，带 cookie。批准 |
| 4 | `POST /oauth2/token` | 设备码换令牌（PKCE，和上一份设计一样） |

**跳过了两步**：`POST /v1/api/user/device/register`（注册设备）和两次 `POST /oauth2/login`（探测 + 密码登录）。

为什么跳过注册设备：那个 `device_id` 是**那台外部浏览器**的指纹。我们手里只有它的 cookie，不是它的设备号；在这儿再注册一个新设备，等于告诉站点「同一个会话忽然从另一台设备冒出来」。所以这条路就是「我是我，继续往下走」。

为什么跳过探测：探测（`authToken: null`）问的是「这个号能不能走密码」。我们不打算走密码。

批准那两步要的就是会话 cookie——`_sid` 就够了。

### 3.3 路线一·密码（老路）

一条命令都没改：`device code → register → probe → password → approve → token`。上一份设计里那份实测、那些错误码语义，全部照旧。

### 3.4 路线一：cookie 优先，密码兜底

一条记录里既有 cookie 又有密码时：

1. 先走会话路线
2. 会话路线失败，而密码还在 → 走密码路线
3. 两条都失败 → **两段话分别报出来**，不揉成一句「登录失败」

揉成一句的坏处很实际：cookie 失败往往是「cookie 过期了」，密码失败往往是「站点要人机验证」。这是两件事，要分开说。

导入时（不是重登时）也这么兜底：cookie 坏了但密码还能用，这个号照样进得来。

### 3.5 路线二：令牌已经在手

1. 令牌过期了（`expires_at` 在过去）而且有 `refresh_token` → **先换一次**（`POST /oauth2/token`，grant_type=refresh_token）——复用 `internal/oauth` 里已有的 `Refresh`，不另写一份
2. 令牌没过期，或者刷新成功 → 用它去 `/v1/api/user/info` 读身份（邮箱、`realUserID`）——复用 `internal/account` 的 `Identity`
3. 读身份的时候站点答 401（令牌其实已经废了，只是 `expires_at` 没写或者写错了）→ 如果有 `refresh_token`，刷新一次再读一次
4. 令牌废了，又没有 `refresh_token` → 这一行失败：**「令牌到期了，没有刷新令牌，这个号活不过今天」**
5. 读到了身份 → 入库（和路线一走的是同一段入库代码）

**路线二不碰网页登录的任何一步**，一个 Akamai 请求都不发。

`subject` 没有就自己从 access token 里解（JWT 的 `sub`）——上一份设计里设备流拿到的 subject 就是这么来的，同一套。

### 3.6 两条路都往库里写什么

不管走哪条路，入库写的东西是一样的：

| 写在哪 | 写什么 |
|---|---|
| `accounts` | 邮箱、`name`（记录里带的标签）、`user_id`（身份读回来的 `realUserID`，读不到就用 subject）、状态 active |
| `tokens` | access、refresh、过期时间、subject |
| `accounts.password` | 记录的密码，**密文**（§5.3） |
| `accounts.cookie` | 记录的 cookie，**密文**（§5.3） |
| 出口 | 记录里带的 `proxy_group` / `proxy_url` → 写进这个账号自己的出口 |

**密码和 cookie 两条路都存**——路线二来的记录也可能带着 cookie 和密码（导出的文件就是这样），存下来是为了以后掉线能重登。

没带的字段就不写：没有密码就别去动 `password` 那一列，别拿空值把它盖掉。

出口那块要注意：**只有记录里真的带了出口，才改这个账号的出口**。没带就让它跟着全局默认走。

### 3.7 走的是哪条路，看得见

结果里的**阶段**（stage）就是路线：

| 阶段 | 路线 |
|---|---|
| `session` | 路线一·会话（cookie） |
| `password` | 路线一·密码 |
| `token` | 路线二（令牌已经在手） |
| `store` | 前三样都过了，正在入库（入库失败时用这个） |

老的结果阶段（`read`/`probe`/`approve`/`store`）照旧，那些是**失败发生在哪一步**用的。

命令行的成功行照这个写法：`入库成功（会话；cookie: _sid）`——先是路线，再是这条记录的话（有话才写）。

## 4. cookie 怎么用

### 4.1 cookie 长什么样

`Cookie:` 请求头那种写法，一串 `名=值` 用 `; ` 分开。例：

```
_sid=abc123...; _abck=B1|xyz...; bm_sz=W1|abc...
```

**原样存，原样发。** 不在导入的时候自作聪明地挑名字、删名字——那是人的 cookie，他比我们知道哪个有用。

### 4.2 怎么塞进客户端

`internal/webauth` 的每个客户端有一个**自己的 cookie jar**（两个账号不能共用一个会话）。塞 cookie 就是往那个 jar 里放：

- 按 `; ` 切开，每段按第一个 `=` 分成名字和值
- 名字为空的、不是 `名=值` 形状的段落，跳过
- 一段都解不出来 → 报错：`cookie: 这串里没有一个能用的 名=值`
- 放进去的时候域是 `account.minimax.io`（host-only），跟浏览器在那个站上拿到的一样

`webauth.Client` 上多一个方法：

```go
func (c *Client) UseSession(cookie string) error
```

### 4.3 cookie 里的名字要报出来

导入结果里带一句：`cookie: _sid, _abck` ——**只报名，不报值**。

理由：Akamai 的那几样（`_abck`、`bm_sz`）是**跟出口 IP 绑着的**。从别的 IP 发过去，站点看到的可能是「一个 session 从两个地方来」，反而把嫌疑挑起来。人看到名字列表，就知道「先只导 `_sid` 试试」。

文档里也要写这一条：**先只导 `_sid`**。

### 4.4 cookie 会过期

站点给的 `_sid` 大约四十天。过期之后：

- 那个号重登不回来（cookie 路线失败）
- 但**密码还在**，兜底能试（前提是密码登录那步没被 Akamai 挡）
- 或者：再从外部电脑登一次，导一份新的 cookie 进来

导入时如果发现记录里的 cookie 已经不能用了，要说清楚是 cookie 的问题，不是账号的问题。

## 5. 存储变更

### 5.1 加一列

`accounts` 表加一列：

```
cookie TEXT
```

和 `password` 并排，**存的是密文**（§5.3）。

### 5.2 迁移

`schemaVersion` 从 9 走到 10，加一步迁移，照抄 `migrateBatchImport` 的写法：

1. `columnsOf` 看 `accounts` 有没有 `cookie` 这一列
2. 没有 → `rebuildTable` 重建
3. 重建时旧表没有的列走 `copyExprs` 的 `!ok` 分支（用列的默认值，即 NULL）

`internal/store/schema.go` 里 `accounts` 的表体和拷贝清单都要加上 `cookie`（拷贝清单里是 `nullable("cookie")`）。

**新库直接建在新的表体上**（第 1 步建表就是新形状），老库走第 10 步补列。

### 5.3 存的是密文

cookie 是会话凭据，能直接换成令牌——它的分量和密码一样。密码怎么存，cookie 就怎么存：

- 算法一样：AES-256-GCM
- 密钥一样：`MMXCODE_PASSWORD_KEY` 环境变量里的 base64 32 字节
- 存法一样：`base64(nonce‖ciphertext‖tag)`
- **密钥不进配置文件，不进数据库**

没有 `MMXCODE_PASSWORD_KEY` 的时候：cookie 用完就丢（和 `--no-store-password` 一样），并且**明说**：「cookie 没有存进库里（没有 MMXCODE_PASSWORD_KEY）」。

### 5.4 store 多出来的方法

```go
func (s *Store) SetCookie(ctx context.Context, id, cipher string, updatedAt time.Time) error
func (s *Store) Cookie(ctx context.Context, id string) (string, error)   // 读回密文
func (s *Store) ListTokens(ctx context.Context) ([]Token, error)
func (s *Store) ListCredentials(ctx context.Context) ([]Credential, error)
```

`Credential` 是新加的一个小结构：`{AccountID, Password, Cookie}`，两个都是**密文**。

`ListTokens` / `ListCredentials` 是为了导出：导出要一次拿完所有账号的令牌和密文，一个一个查是几千次数据库往返（见《2026-11-19 请求-数据库往返设计》）。

`SetPassword` / `Password` 原样不动。

## 6. 重登的变化

### 6.1 重登要带的东西变了

```go
type ReloginFunc func(ctx context.Context, acc store.Account, creds Credentials) error
type Credentials struct { Password, Cookie string }
```

`Credentials` 定义在 `internal/manager` 里。`manager` 把密码和 cookie 都解开（都用 `m.Key`），一起交给重登的实现。

### 6.2 重登怎么走

`Chain.SignIn` 的签名从 `(ctx, email, password)` 变成 `(ctx, email, password, cookie)`：

- 有 cookie → 先走会话路线；失败且有密码 → 走密码路线；两段错分别报
- 没 cookie → 走密码路线（老行为，一字不差）

### 6.3 「没有密码」的说法要改

| 原来 | 现在 |
|---|---|
| 「这个账号没有存密码，没法自己登回去」 | 「这个账号没有存密码，也没有存 cookie，没法自己登回去」 |
| 「没有密码的密钥，存着的密文开不了」 | 「没有密钥，存着的密文开不了」（密文可能是密码也可能是 cookie） |

`ReloginAll` 里「跳过没有密码的账号」也变成「跳过既没有密码也没有 cookie 的账号」。

后台的**重登页**上「有几个号能自己登回去」这个数，同样按「有密码**或**有 cookie」算。

### 6.4 存着的 cookie 要不要更新

重登成功了，cookie 还是那个（站点没给新的）。**不用更新**，也无处可更新——站点不发新的 `_sid`。

但有一件事要做：重登失败时**不动 cookie**。跟令牌一样的道理：清掉它只是毁掉一个还能用（本条走不通、但下次 cookie 换了还能走）的凭据。

## 7. 导出

### 7.1 导出什么

一条记录一行 JSON，字段跟导入的 JSON 行**完全对称**（§2.2）：

```json
{"email":"a@example.com","name":"标签","password":"明文密码","cookie":"_sid=...","access_token":"...","refresh_token":"...","expires_at":"2026-12-28T20:00:00Z","subject":"12345","proxy_group":"g1","proxy_url":"http://127.0.0.1:7890"}
```

- **密码和 cookie 是明文**（用 `MMXCODE_PASSWORD_KEY` 解开）
- 令牌本来就是明文存在 `tokens` 表里的，直接抄
- **带上出口信息**（`proxy_group`、`proxy_url`）：搬家的时候出口设置一起搬，不然新机器上这些号全走默认出口，等于换了个 IP 重新登录一遍
- 多带一个 `account_id`：只是给人对账用的，导入的时候忽略它

**解不开的字段就不写**（不是写空字符串）。比如没有 `MMXCODE_PASSWORD_KEY`，密码和 cookie 就整条不出现——空字符串会被误当成「这个号没有密码」。导出结束时要报一句：**「N 个账号没有密码和 cookie（没有密钥）」**。

### 7.2 命令行

```
mmxcode accounts export --file accounts.jsonl
mmxcode accounts export                  # 不给 --file 就打到标准输出
mmxcode accounts export --ids acc_1,acc_2   # 只导这几个
```

`--file` 写文件；不给就打到标准输出。打到标准输出的时候，**提醒写 stderr**（不污染管道）：

```
这个文件里有密码、cookie 和令牌，等于一串钥匙。收好它。
```

### 7.3 后台页面

- 账号页工具栏多一个 **「导出全部」**
- 批量栏（选中若干个之后出现的）多一个 **「导出选中」**
- 点下去先弹确认框，照着现有撤销按钮的样式写：

  > 导出的是明文密码、cookie 和令牌。下载下来的文件就是这一串账号的钥匙，别人拿到就能用你的号。确定要导出吗？

- 请求：`GET /api/accounts/export`（全部）或 `GET /api/accounts/export?ids=acc_1,acc_2`
- 响应：`Content-Type: application/x-ndjson`，`Content-Disposition: attachment; filename="mmxcode-accounts.jsonl"`

后台页面本来就在管理密钥后面（`/api` 前缀要过 `internal/gateway` 的 `auth`），这个接口自动继承，不用另设一道门。

### 7.4 搬家怎么搬

**导出的文件是这一串账号的全部身家**。两台机器同时用同一个 refresh token，两边轮着刷新，**先刷的那个会把后一个的作废**（refresh token 是一次性的）。

所以搬家只有一个对的顺序：

1. 在旧机器上导出
2. **旧机器上的服务停下来**（或者先把旧机器上这些号全删掉）
3. 在新机器上导入
4. 新机器上的这些号立刻能用（令牌是搬过去的，还热着）

不按这个顺序走，新旧两边会互相把对方的令牌作废，最后两边一起签出。

**两边要用同一个 `MMXCODE_PASSWORD_KEY`**，不然搬过去的密码和 cookie 是解不开的。

## 8. 秘密的边界

### 8.1 日志里永远不出现

密码、密文、cookie（含 `_sid`）、`authToken`、access token、refresh token。

这一条是上一份设计 §4 定下的，**这次把 cookie 和令牌也划进去**。

具体到实现：

- 坏行报告：JSON 行的原文不出现在任何地方（§2.4）
- 导入结果：cookie 只报名不报值（§4.3）
- `import` 命令的输出：每行只打邮箱、阶段、消息
- 导出的文件名、导出的提示语：不含账号信息
- 错误信息：webauth 那边是 `fmt.Errorf("approve: %w", err)` 这样包着站点原文的，站点原文里不带我们的 cookie；**我们要保证自己不要把 cookie 拼进错误信息**

### 8.2 数据库里

| 东西 | 存法 |
|---|---|
| 密码 | 密文（AES-256-GCM，密钥在 `MMXCODE_PASSWORD_KEY`） |
| cookie | 密文（同上） |
| access / refresh token | 明文（**跟现在一样**，上一份设计就是这么定的；`tokens` 表里本来就是明文） |
| 密钥本身 | 不在数据库、不在配置文件，只在环境变量里 |

### 8.3 导出的文件

导出的文件是明文，这是人明确要的。它就是这一串账号的钥匙：

- 放在只有自己能读的地方（`chmod 600`）
- 不进 git、不进网盘同步、不进聊天工具
- 搬完就删

## 9. 错误语义

失败要说清楚**是哪一步、为什么、接下来该做什么**。

| 情况 | 说什么 |
|---|---|
| 记录里既没密码也没 cookie 也没令牌 | 「这一行没有能用的凭据：至少要有 cookie、密码或者 access_token 之一」 |
| cookie 路线失败，密码也没有 | 「用 cookie 登录失败：<原话>」 |
| cookie 路线失败，密码也失败 | 「用 cookie 登录失败：<原话>；用密码登录失败：<原话>」 |
| cookie 过期（站点答 401） | 「会话不对了：这个 cookie 过期了或者不是这个站的。重新从外部电脑登一次，导一份新的 cookie 进来」 |
| 密码登录被 Akamai 挡（`/oauth2/login` 答 403 或挑战页） | 「站点要人机验证了，密码这条路走不通。改用 cookie 导入：在外部电脑登一次，把 cookie 拿过来」 |
| 令牌过期且没有 refresh token | 「令牌到期了，没有刷新令牌，这个号活不过今天」 |
| 令牌过期，刷新也失败 | 「令牌到期了，刷新也失败：<原话>」 |
| 拿不到 `MMXCODE_PASSWORD_KEY` | 「没有 MMXCODE_PASSWORD_KEY，密码和 cookie 用完就丢（不入库）」 |
| 重登时账号既没密码也没 cookie | 「这个账号没有存密码，也没有存 cookie，没法自己登回去」 |
| 重登时密文在但密钥没了 | 「没有密钥，存着的密文开不了」 |
| 导出时解不开密文 | 「N 个账号没有密码和 cookie（没有密钥）」，这些字段整条不写 |

**一条坏消息里不能同时出现两件事**：如果 cookie 和密码都试了，两段错分成两句，别揉。

## 10. WebUI 改动

### 10.1 导入页

- 上传和粘贴都走同一个新的解析器，两种格式都认
- 粘贴框的行数上限（`maxImportTextLines = 100`）不变
- 结果表多一列「路线」：会话 / 密码 / 令牌（阶段见 §3.7）
- 结果里带上 cookie 的名字（§4.3）

### 10.2 账号页

- 工具栏：「导出全部」
- 批量栏：「导出选中」
- 两者都先弹确认框（§7.3）

### 10.3 接口

| 路径 | 干什么 |
|---|---|
| `POST /api/import` | 传 JSON `{"list":"…"}` 或 multipart 文件，两种格式都认 |
| `GET /api/import/{id}` | 导入的进度（不变） |
| `GET /api/accounts/export` | 导出全部 |
| `GET /api/accounts/export?ids=…` | 导出选中的 |

## 11. 命令行

| 命令 | 说明 |
|---|---|
| `mmxcode import --file list.jsonl` | 认新格式，也认老格式。`--no-store-password` 扩成「密码和 cookie 都不存」 |
| `mmxcode accounts export --file out.jsonl` | 导出全部（明文） |
| `mmxcode accounts export --ids acc_1,acc_2` | 只导选中的 |
| `mmxcode relogin` | 不变，但内部走 cookie 优先（§6） |

`mmxcode import` 的帮助文字要改：现在写的是「每行 邮箱|密码」，要改成两种都认，并说明哪条记录走哪条路线。

## 12. 包的分法

| 包 | 放什么 | 为什么 |
|---|---|---|
| `internal/portability`（新） | `Record`、`Parse`、`Write`、`Export` | 账号文件的**格式**只有一份定义。导入读它、导出写它，两边不会各写一份然后慢慢长歪 |
| `internal/provision` | 导入的**驱动**：读文件 → 跑链 → 入库 | 上一份设计就在这儿，多两条路线而已 |
| `internal/webauth` | 多一个 `UseSession` | cookie 的活儿在网页客户端里最合适 |
| `internal/store` | 多一列、几个方法 | |
| `internal/manager` | `Credentials`、`ReloginFunc` 变签名 | 重登的入口在这儿 |
| `internal/webui` | 导入页认新格式、账号页的导出按钮、`/api/accounts/export` | |

`internal/portability` 的依赖方向：`portability → store`、`portability → secret`、`provision → portability`。没有环。

`portability.Export` 长这样（`Source` 是 `store.Store` 满足的一个小接口，好让测试能塞假的进来）：

```go
func Export(ctx context.Context, src Source, key secret.Key, ids []string) ([]Record, error)
```

`ids` 为空就是全部。返回的记录里，解不开的密码和 cookie **整条不写**。

`provision` 里原来的 `Entry`、`Parse`、`BadLine` **搬到 `portability`**：`Record` 一个类型就够，不留两份形状差不多的东西。`provision.Parse` 的调用点（`cmd/mmxcode/import.go`、`internal/webui/webui.go`）跟着改。

## 13. 测试

| 包 | 测什么 |
|---|---|
| `portability` | 老格式行解析；JSON 行解析；两种混在一个文件里；坏行不泄密（JSON 原文不出现在 `Text` 里）；`Write` 出来的行能被 `Parse` 读回去；令牌字段的别名；`expires_at` 认 RFC3339 也认 Unix 秒 |
| `provision` | 路线二**不碰**网页客户端（假的 `Web` 记下调用，应为空）；路线一·会话**不调** `Probe` 和 `Password`，只调 `Authorize`；cookie 失败且有密码 → 走密码；两条都失败 → 消息里有两段；令牌过期且有 refresh → 先刷新；令牌过期且无 refresh → 失败 |
| `webauth` | `UseSession` 之后，请求 `account.minimax.io` 时带着那个 cookie；一串里没有 `名=值` → 报错；空串 → 不塞 cookie |
| `store` | 第 10 步迁移给老库补上 `cookie` 列；`SetCookie`/`Cookie` 存的是密文不是明文；`ListTokens`/`ListCredentials` 一次拿全 |
| `manager` | 有 cookie 没密码 → 能重登（假的 `ReloginFn` 看拿到的凭据）；两个都没有 → 那句错；`ReloginAll` 跳过两个都没有的号 |
| `webui` | `/api/accounts/export` 出来的行数对；`Content-Disposition` 对；坏行不泄密 |
| `secret` | 不变（cookie 用同一个 `Key.Seal`/`Key.Open`） |

## 14. Docker 与配置

- **不加新的环境变量**：cookie 用的是 `MMXCODE_PASSWORD_KEY`
- docker-compose 里 `MMXCODE_PASSWORD_KEY` 的说明补一句：它现在同时管着密码和 cookie
- 导出的文件不进镜像、不进卷；它是人手动搬的

## 15. 待实测项

这些要拿真的站点试，写在这里免得当成已经验过的：

1. **Akamai 到底答什么**：`POST /oauth2/login` 被挡的时候，状态码和响应体长什么样。设计里写的是「403 或挑战页」，**没实测过**。实测之后把判定条件写死在 `internal/webauth` 里
2. **cookie 路线要不要先注册设备**：设计里说**不要**（理由见 §3.2）。如果实测下来站点要求那个 `device_id`，就把它加回去——加回去是一处改动
3. **`_sid` 的实际寿命**：设计里说「大约四十天」，是从别处听来的，**没在本项目里验过**
4. **cookie 能不能从别的 IP 用**：如果站点把 `_sid` 绑在 IP 上，路线一就只在「外部电脑和本项目同一个出口」时成立。这一点会决定 §7.4 的搬家流程要不要改
5. **refresh token 是不是一次性的**：§7.4 按「一次性的」写了。如果它不是，那新旧两台机器同时跑也没问题，搬家流程能松快很多

## 16. 做完了什么样

```console
$ cat accounts.jsonl
{"email":"a@example.com","password":"...","cookie":"_sid=abc...","name":"甲号"}
{"email":"b@example.com","access_token":"eyJ...","refresh_token":"...","expires_at":"2026-12-28T20:00:00Z","subject":"12345","name":"乙号"}

$ mmxcode import --file accounts.jsonl
读入 2 个账号。
  ✔ a@example.com	入库成功（会话；cookie: _sid）
  ✔ b@example.com	入库成功（令牌）
已处理 2 个，成功 2，失败 0。
密码和 cookie 已加密入库（MMXCODE_PASSWORD_KEY）。

$ mmxcode accounts export --file backup.jsonl
导出 2 个账号。
这个文件里有密码、cookie 和令牌，等于一串钥匙。收好它。
```

后台的账号页上多一个「导出全部」，点一下，下载下来的文件就是上面那个格式；反过来把这个文件丢回导入框里，那两个号又进来了。
