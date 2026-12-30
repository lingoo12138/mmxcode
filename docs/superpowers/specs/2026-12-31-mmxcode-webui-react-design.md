# mmxcode 后台换成 React —— 设计

**日期：** 2026-12-31
**相关：** `internal/webui`（页面、模板、静态文件、测试）、`internal/gateway/auth.go`（登录页那一段内联 HTML）
**相关规格：** `2026-11-16-mmxcode-magpie-plugin-polish-design.md`（卡片的形状 —— 后台的调色跟它是一套）

## 1. 要做成什么样

现在的后台是服务端渲染的：Go 把页面渲染成 HTML 交给浏览器，页面上的静态文件里有 2500 行手写脚本和 2700 行手写样式。要把它换成 React + TypeScript + shadcn/ui + TailwindCSS + Radix。

审美上定的是「**紧凑骨架 + 玻璃浮层**」：

- 骨架照 Linear / Vercel 那一路走：深色侧栏、字小、边框少、块之间靠底色和间距分开。
- 毛玻璃只落在**浮在内容之上**的东西上：顶栏、侧栏本身、命令面板、账号抽屉、对话框、提示条。内容区保持实体底色 —— 大面积毛玻璃会把 1300 多个账号的表格糊成一团，也不好读。

落地的东西：

- 主题：明暗两态 × 6 套强调色 = 12 个组合，存 `localStorage`，第一帧之前定好。
- 基础表单件全部用 shadcn/ui 的（Radix 原语）：输入、下拉、多选、单选、开关、标签、文本域、表单（react-hook-form + zod）、对话框、抽屉、菜单、选项卡、提示、气泡、命令面板、表格、进度条、骨架屏、提示条。
- 交互有动效：hover 上浮、按下压扁、抽屉滑入、骨架呼吸、数字滚动。走 `motion`，`prefers-reduced-motion` 时全关。
- 页面拆成组件：一个组件一件事，页面只做拼装。

## 2. 形态

**SPA 接管全部页面。** Go 那边只出 JSON，页面路由交给前端。

页面路由（history 模式，Go 那边对任何非 `/api/` 的路径都回 `index.html`）：

| 路由 | 页面 |
|---|---|
| `/` | 概览 |
| `/accounts` | 账号 |
| `/usage` | 用量 |
| `/egress` | 出口 |
| `/keys` | 密钥 |
| `/login` | 登录新账号 |
| `/import` | 导入 |
| `/relogin` | 重登 |
| `/signin` | 登录（进后台的那把 key） |

### 2.1 Go 侧新增的 JSON 口子

现在这些数据是渲染进 HTML 的，React 拿不到。开这些口子：

| 口子 | 内容 | 顶掉现在哪页的数据 |
|---|---|---|
| `GET /api/overview` | 统计、待处理、最近导入、出口健康 | `overviewData` |
| `GET /api/accounts`（扩） | 账号列表 + 各状态计数 + 出口组 | `accountsData` |
| `GET /api/usage/days?days=30` | 每天的消耗和用它的号（原始数据） | `chart.go` 画的折线图 |
| `GET /api/signins` | 正在等的签入 | `loginData` |
| `GET /api/import/runs` | 导入记录 | `importData` |
| `GET /api/relogin` | 要登回去的账号 | `reloginData` |

`chart.go`（363 行）删掉 —— 图由 Recharts 画，Go 只给原始的数。

### 2.2 认证

现在页面路由在 Go 的门口就被拦着：没 key 就给登录页。SPA 里这个顺序要反过来：

1. 网关对任何页面路径都回 `index.html`（里面没有秘密）。
2. SPA 调 `/api/*`；401 就弹登录卡片。
3. 登录卡片 `POST /api/session` 交 JSON（这个口已经支持 JSON 了 —— `wantsJSON` 认 `Content-Type: application/json`），拿到 cookie，重试原来那个请求。

`/signin` 也变成 SPA 的一条路由。`internal/gateway/auth.go` 里那一大段内联 HTML（`signInHTML`）删掉。

**注意：** `/api/*` 那扇门不动。没 key 的请求还是 401，还是 JSON —— API 客户端读不懂登录页。

## 3. 主题

`<html data-theme="light|dark" data-accent="indigo|cyan|emerald|violet|amber|rose">`。

CSS 变量一份，12 组取值。换主题只改这两个属性，不重渲染。

- 强调色六套：靛蓝（沿用现在的 `#1f5fd6` 浅 / `#5b93ff` 深）、青、翠绿、紫、琥珀、玫红。
- 明暗：浅色 / 深色 / 跟着系统。
- 存 `localStorage` 的两个键；`index.html` 里一段内联脚本在第一帧之前定好（不然深色的人会看见一帧白闪 —— 现在那套就是这么做的）。

变量的名字用 shadcn 那套（`--background` `--foreground` `--primary` `--ring` `--card` `--border` `--muted` …），shadcn 的组件直接吃这些。

**对比度还是那条线：** 正文和次要文字在各自底色上 ≥ 4.5:1。玻璃浮层上的字要在**它自己的底色**上算，不是玻璃底下那层。

## 4. 版面

- **侧栏**：深色玻璃。208px 宽，字 13px，项 34px 高。深色轨 —— 跟内容分得开靠的是深浅，不是一根线。
- **顶栏**：玻璃浮层，滚动时底下内容从它后面过去。
- **内容区**：实体底色。卡片之间靠底色差 + 8px 间隔分开，不画边框。表格吸顶表头 + 一道细线。
- **浮层**：玻璃 + 阴影。命令面板、账号抽屉、对话框、确认框、提示条。

毛玻璃有个硬约束：底下要有东西可模糊。所以页面底铺一层极淡的渐变/噪点，内容区本身不透明。

## 5. 组件

**基础件（shadcn/ui，Radix 原语）：**

`button` `input` `textarea` `label` `select` `checkbox` `radio-group` `switch` `form`（react-hook-form + zod）`dialog` `sheet` `dropdown-menu` `tabs` `tooltip` `popover` `command` `table` `card` `badge` `progress` `skeleton` `separator` `scroll-area` `sonner` `alert-dialog` `accordion`

**我们自己的（抽出来的）：**

`AppShell`（壳）`Sidebar`（侧栏）`Topbar`（顶栏）`CommandPalette`（命令面板）`StatCard`（一张数卡）`AccountTable`（账号表）`AccountDrawer`（账号抽屉）`UsageChart`（折线图）`EgressGroupCard`（出口组卡）`KeyTable`（密钥表）`ImportUploader`（导入）`SignInCard`（登录卡）`PendingSignIn`（在等的签入）`ReloginList`（重登列表）`EmptyState` `Skeleton*`（每页自己的骨架）

**骨架屏按页给**，不是通用转圈：账号表格出 8 行灰条，概览出 6 张卡的骨架。进度条给导入和补签。loading 是按钮里的 spinner + 顶栏一道 2px 的全局进度线（现在 `body.is-busy` 那道，改成 React 状态）。

## 6. 动效

`motion` 一套：hover 上浮 1px + 阴影加深（120ms）、按下压到 0.98（80ms）、骨架呼吸、抽屉从右滑入、面板展开、数字滚动到目标值。`prefers-reduced-motion: reduce` 时全关。

## 7. 怎么验

- **前端**：Vitest + Testing Library。测主题切换、账号表筛选、抽屉、命令面板、401 弹登录。
- **Go**：`internal/webui` 里那 72 个断言 HTML 文字的测试**改写成断言 JSON 字段** —— 不删断言，只换断言的地方。
- **照旧**：假数据服务（`cmd/previewtmp`，8793 管理页 / 8794 登录页）+ `scripts/uicheck.mjs` 点真实交互 + headless Chrome 截图。浅色深色各看一遍，窄屏也看。
- **构建**：`web/` 里 Vite 构建 → 产物落到 `internal/webui/dist/` → `go:embed` 进二进制。Dockerfile 加一个 node 阶段，CI 里自动跑前端构建。产物还是单文件单容器。

**开发时的回路**（只用于开发，生产架构一个字不动）：vite dev server 把 `/api` 和 `/signin` 代理到假数据服务 8793，前端改完刷新就看到，不用每次 `npm run build` + 重编 Go。

## 8. 不做什么

- 不做多租户 —— 这是一个人用的后台。
- 不换 Radix —— shadcn/ui 底下就是 Radix 原语，基础件按 shadcn 的方式用。
- 不保留旧模板 —— 全量换掉，旧模板和 `chart.go` 删掉。
- 不改 `/v1/*` 聊天接口 —— 那是给模型客户端用的，跟后台界面无关。
- 不动数据库 —— 只读现有的表，加的是几个 JSON 口子。

## 9. 风险

- **1316 个账号一次拉全量 JSON**：现在服务端渲染也是一次渲染全部。前端渲染 1300 行表格会比服务端慢一点，但 shadcn 的表格加虚拟滚动能解决。第一版先不虚拟化，看实际速度再定。
- **代理站点的 TLS**：拉 shadcn 的组件要走 `ui.shadcn.com`（本地代理和直连都试过，都通）。
- **旧的 72 个测试**：改写成端点测试是主体工作量之一，不是顺手就能改完的。
