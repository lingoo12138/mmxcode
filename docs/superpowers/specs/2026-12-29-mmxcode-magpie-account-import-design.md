# mmxcode 认 magpie 的账号文件设计文档

日期：2026-12-29
状态：待评审

## 1. 目标与范围

### 1.1 一句话

让 mmxcode 的导入**多认一种文件**：magpie 的账号文件（`~/.config/magpie/plugin-auth.json`）传进来，mmxcode 自己把它读成账号，直接走「令牌已经在手」那条路入库。

### 1.2 为什么

magpie 里已经登好了 MiniMax Code (Global) 的账号，凭据都在它自己的配置目录里。mmxcode 是另一个池子，它要这些号，就得有人把那份数据搬过来。搬的方式有两条：

- 人在 magpie 里导出一份，再传到 mmxcode —— magpie 没有这个功能，导不出。
- **mmxcode 自己认 magpie 的文件** —— 把 `plugin-auth.json` 传到网页的导入框（或者交给命令行），mmxcode 读它。

选第二条：服务器上不用装 magpie，传一个文件就行。

### 1.3 范围内

- **读 magpie 的账号文件**：认出它、挑出全球站那个 provider 的账号、变成清单里的记录
- **过期时间的单位**：magpie 写的是毫秒
- **没有邮箱的账号**：magpie 那边有一个账号在站点上没有邮箱，mmxcode 现在建行时拿邮箱当名字，会建出一个没有名字的账号
- **刷新之后 subject 丢了**：magpie 的令牌是不透明的，刷新出来的新令牌读不出 subject，签名用的用户 id 得带着走
- 命令行和网页两个入口都走同一个读法

### 1.4 范围外（明确不做）

- **不做 magpie 的插件**：不动 magpie 本体，不改它的插件包，不给它加导出功能
- **不做中国站**：magpie 里还有一个 `minimax-code`（`agent.minimax.cn`）。mmxcode 是国际站的，那边的令牌在这儿用不了，**不读**
- **不猜 provider 是谁**：provider 的 id 认不出来的时候，把文件里有的 id 列出来让人选，不去按令牌的样子猜
- **不实测**：不拿真账号跑一次导入（用户明说不用）。测试里更不许出现 `account.minimax.io` / `agent.minimax.io`
- **不改 `internal/portability` 之外的清单格式**：清单长什么样还是只由 `internal/portability` 一处说了算

### 1.5 和上一份设计的关系

《2026-12-28 账号导入导出设计》里的**令牌那条路**（access token 在手 → 直接入库）不用改一个字。magpie 的文件只是**另一种进清单的方式**：进去以后照样是令牌那条路。

## 2. magpie 的账号文件长什么样

### 2.1 文件

magpie 把每个 provider 的凭据放在一个文件里：`~/.config/magpie/plugin-auth.json`。它的形状是**一个 JSON 对象**，键是「provider 的 id」或者「provider 的 id + `#` + 一段后缀」，值是那个账号的凭据：

```json
{
  "minimax-code-global": {
    "type": "oauth",
    "access": "mmoat_…",
    "refresh": "mmort_…",
    "expires": 1798413702279,
    "accountId": "MiniMax410262",
    "uid": "578078539524956167",
    "realUserID": "578078539524956167",
    "name": "MiniMax410262"
  },
  "minimax-code-global#ouv85s": {
    "type": "oauth",
    "access": "mmoat_…",
    "refresh": "mmort_…",
    "expires": 1798413679753,
    "accountId": "someone@example.com",
    "uid": "578078539524956168",
    "realUserID": "578078539524956168",
    "name": "MiniMax410262",
    "email": "someone@example.com"
  }
}
```

（上面是形状，不是真数据。）

一个文件里还有别的 provider —— mmxcode 自己的 api key 也在里面（`type` 是 `api-key`，没有 access）。那些不读。

### 2.2 为什么这些令牌能用

magpie 的插件包（`@magpie-community/opencode-minimax-auth`）写得很清楚：它跟 mmxcode 用的是**同一个 OAuth 服务**（`site.account` = `https://account.minimax.io`）、**同一个 client id**（`mcode-public`）、同一套设备码 + PKCE 流程。

所以 magpie 手里的 refresh token 拿给 mmxcode 的 `oauth.Refresh` 用，是同一把钥匙；access token 拿给 mmxcode 的账号 API 用，也是同一张通行证。

### 2.3 字段对照

| magpie | 清单（`portability.Record`） | 说明 |
|---|---|---|
| `access` | `Access`（文件里叫 `access_token`） | 直接用 |
| `refresh` | `Refresh`（`refresh_token`） | 直接用 |
| `expires` | `ExpiresAt`（`expires_at`） | **毫秒**，要换算（§3.3） |
| `realUserID` | `Subject`（`subject`） | 签名用的用户 id。magpie 的令牌是不透明的（`mmoat_…`，不是 JWT），mmxcode 自己从令牌里读不出这个，只能靠 magpie 给的 |
| `uid` | `Subject` | `realUserID` 没有的时候用它（两者在真文件里是同一个值） |
| `email` | `Email` | 有一个账号有，另一个没有 |
| `name` | `Name` | 两个账号都有 |
| `accountId` | — | 站点那边的账号 id，mmxcode 不用（`portability.Record.AccountID` 是 mmxcode 自己库里的 id，导出的文件里才有，导入时不认） |
| 键名里的 provider id | — | 用来挑账号（§3.2） |
| `type` | — | 只读 `oauth` 的（`api-key` 的没有令牌） |

## 3. 怎么读

### 3.1 认出 magpie 的文件

清单的读法是**按行**的（JSON Lines，外加老的 `邮箱|密码` 行）。magpie 的文件是**一个** JSON 对象，两种形状撞不上：

- 整个文件按一个 JSON 对象读得通，**而且**对象里至少有一个值是对象，**而且**那个值里有 `access` 或者 `refresh` 键 → 这是 magpie 的形状
- 否则 → 照旧按行读

判据为什么这么定：mmxcode 自己导出的清单，一行一个对象，每个对象的值都是字符串（有 `name`、`email` 这些），**没有一个值是对象**。所以「值是对象」这一条不会把清单误认成 magpie 的文件。

反过来，magpie 的文件被按行读的话，每一行都不是一个完整的 JSON 对象，会被读成一堆坏行 —— 所以宁可认错一次也不能认漏。

### 3.2 挑哪个 provider

magpie 的键名里，`#` 前面那段是 provider 的 id。全球站那个 provider 的 id 是 `minimax-code-global`（中国站那个是 `minimax-code`，不读）。

- 键正好是 `minimax-code-global` 的，和键是 `minimax-code-global#` 后面接一串的，都算
- 别的 provider 一律不读 —— **别的 provider 的令牌不能拿给 minimax 用**：发了也是白发（`invalid_grant`），还白花一次请求
- 文件是 magpie 的形状、但里面没有这个 provider 的账号 → 这不是「清单里没有能用的账号」，而是「这个 provider 不在里头」。要把文件里有的 provider id 列出来（**只列 id，不列别的东西**），让人知道该改哪一处

provider 的 id 是 magpie 内部的命名。写死一个常量，注释里写清楚它是哪一家的；id 变了的话，改一个常量就行。

### 3.3 过期时间的单位

magpie 写的 `expires` 是**毫秒**（插件里是 `Date.now() + expires_in * 1000`）。

清单里 `expires_at` 写的是 RFC3339，读的时候数字是当**秒**读的。所以转换的时候直接换算成时间：`time.UnixMilli(expires)`。清单的读法一个字不用改。

（直接把 magpie 的数字塞进清单会被当秒读成 57979 年 —— 变成「令牌过期了」，白刷新一次。）

### 3.4 一个入口，两个地方用

命令行和网页现在各调一次 `portability.Parse`。改成各调一次新的 `portability.Read`：

```
Read(读流) →
    整个文件是一个 JSON 对象、值里有 access/refresh 键？
        是 → 按 provider 挑出来，一条一个 Record
        否 → 照旧按行读（JSON Lines + 老的 邮箱|密码 行）
```

`Parse`（按行读那个）留着不动 —— 它的测试一个字不用改，导出那边也不碰它。

magpie 的读法**放在 `internal/portability` 里**，跟清单格式放在一起：格式在这一处说了算，magpie 的文件也是一种「进清单的东西」，它的读法自然也在这一处。命令行的导入和网页的导入都调 `Read`，不各写一遍。

## 4. 两个小坑

### 4.1 没有邮箱的账号

`internal/provision` 建行的时候，名字是拿邮箱当的（`acc.Name = mail`）。magpie 那两个账号里有一个在站点上就没有邮箱（站点那边的身份接口不报邮箱），于是会建出一个**没有名字、也没有邮箱**的账号 —— 页面上是一行空白。

改法：没有邮箱的时候，名字用清单上写的名字（magpie 那个 `name`，例如 `MiniMax410262`）。清单上也没有名字，才留空。

这个账号进库以后没法重登（没有邮箱也没有密码），但那是账号自己的事 —— 站点那边就没有邮箱。

### 4.2 刷新之后 subject 丢了

`oauth.Refresh` 从新令牌的 claims 里读 subject。magpie 的令牌是不透明的（`mmoat_…`，不是 JWT），读不出东西 —— 于是**刷新一次，签名用的用户 id 就没了**，下一次问身份的时候签名里那个 `user_id` 是 `0`。

改法：刷新出来的新令牌，把原来的 subject 带过去（新的没有才带）。

（mmxcode 自己的令牌也是不透明的，所以这个毛病本来就有一半在这儿；带过去对两种令牌都是对的。）

## 5. 数据流

```
~/.config/magpie/plugin-auth.json
        │
        │  传到网页的导入框，或者 --file 给命令行
        ▼
portability.Read ──► []portability.Record
        │              （令牌那条路：有 access token）
        ▼
provision.Chain.Import ──► 令牌那条路
        │   令牌过期了？→ oauth.Refresh（把 subject 带过去）
        │   问身份 ──► 站点那边报 email / realUserID / name
        ▼
库里：accounts 一行 + tokens 一行
```

**一个网页登录的请求都不发**：令牌那条路从头到尾只跟 OAuth 服务和账号 API 说话，跟被 Akamai 挡住的密码登录没有关系。

## 6. 错误与边界

| 情况 | 说什么 |
|---|---|
| 文件不是 magpie 的形状 | 照旧按行读；坏行照旧报（坏行里只有邮箱，没有秘密） |
| 文件是 magpie 的形状，但没有这个 provider | 「这个 magpie 的账号文件里没有 minimax-code-global 的账号」，后面列出文件里有的 provider id |
| 文件是 magpie 的形状，但这个 provider 的那条没有令牌 | 当坏行报：这个 provider 的哪一条没有令牌。**不报它的 access/refresh** |
| 令牌过期了，刷新也失败 | 站点自己的话（`invalid_grant` 就是 `invalid_grant`），不猜 |
| 问不出身份 | 令牌那条路上这是失败：这个号活不过今天。消息里带着站点答的原文 |

**秘密不进消息**：access token、refresh token、cookie、密码，一个都不许出现在坏行、结果表、日志里。magpie 的文件里还有别的 provider 的 api key —— 那些连读都不读，更不会出现在任何地方。

## 7. 测试

**不许碰真站**：测试里不许出现 `account.minimax.io` / `agent.minimax.io` —— 那会真的用掉一个 refresh token、真的登一次号。用 `https://account.example.com` 这种假地址。

- `internal/portability`：假 magpie 文件 → 记录对不对（令牌、过期时间、subject、邮箱、名字）；provider 挑得对不对；毫秒换算；清单文件不会被误认成 magpie 的文件；magpie 的文件不会被误读成坏行；消息里没有秘密
- `internal/provision`：没有邮箱的账号建出来有名字；刷新之后 subject 还在
- `cmd/mmxcode`：拿一份假 magpie 文件导入，命令行认得出来
- `internal/webui`：网页上传一份假 magpie 文件，认得出来；没有这个 provider 的时候，页面上说的是那句话

## 8. 要改的文件

| 文件 | 改什么 |
|---|---|
| `internal/portability/magpie.go` | **新文件**：认 magpie 的形状、挑 provider、变成记录 |
| `internal/portability/portability.go` | 加 `Read`：先试 magpie 的形状，不对就按行读 |
| `internal/provision/chain.go` | 没有邮箱时名字用清单上的名字 |
| `internal/provision/routes.go` | 刷新出来的新令牌把 subject 带过去 |
| `cmd/mmxcode/import.go` | `Parse` → `Read` |
| `internal/webui/webui.go` | `Parse` → `Read`；没有能用的账号时，把 magpie 那句话给出去 |
| `internal/webui/templates/import.html` | 导入页上写一句：magpie 的账号文件也认 |
| `README.md` | 导入那一节写一句 |

## 9. 已知的后果

**令牌链归谁**：MiniMax 的 refresh token 是一次性的。mmxcode 刷新一次，magpie 手里那个 refresh token 就作废了（站点轮换的话），magpie 那边再要用这个号得重新登一次。

真文件里那两个 access token 在 2026-12-27 就过期了，所以导入时一定会刷新一次 —— 也就是说，**导进去的号，magpie 那边就用不了了**。要两个都用，就在 magpie 那边重新登一次拿新的令牌，再导一遍。

这件事在文档里写清楚，也在使用说明里提一句。
