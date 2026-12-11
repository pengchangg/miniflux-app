# Miniflux 桌面客户端 · 实现计划

- 状态：待评审（未开工）
- 日期：2026-12-11
- 技术栈：MyGo 1.0.0-beta.11（原生 UI，Go 1.27.5）+ 官方 `miniflux.app/v2/client` + `plugins/sqlite`
- 目标程序：单窗口三栏的 Miniflux 阅读器，键盘优先、可离线、后台轮询更新

## 一、结论与关键决定

用当前这套 MyGo 原生 UI 做 Miniflux 客户端是合适的：数据层有官方 Go 客户端 `miniflux.app/v2/client`，UI 层 `ui.List` / `ui/markdown` / `ui.Sidebar` / `ui.Split` 正好对上「三栏阅读器」，令牌可以放系统凭据库 `mygo.Secrets`，离线缓存有 `plugins/sqlite`，未读数能挂到任务栏徽标，新文章能发系统通知。

**推荐形态**：单窗口三栏（分类/订阅源 → 文章列表 → 阅读面），键盘优先，SQLite 本地缓存 + 后台轮询，单账号，先做 Windows/macOS，文章正文用原生 Markdown 渲染而不是 WebView。

两个关键决定：

1. **正文不做 WebView**，用「HTML → Markdown → `markdown.View`」。性能、主题、选中复制、离线都更好；保真度靠转换器兜底，「在原网页打开」作为兜底出口，WebView 留作后续可选的阅读模式。
2. **不做实时推送**。Miniflux 没有推送通道，用轮询（默认 5 分钟）+ 未读计数接口，够用且省电。

## 二、现状与可复用资产

本仓库当前只有 `init` 提交的 MyGo 模板（`main.go`、`main_test.go`、`mygo.json`、`resources/`、`.agents/skills/mygo-skills`）。此前生成的组件示例页已从工作区移除，本计划不再依赖它；需要时可按记录重新生成，作为开发版里的参考窗口。

| 文件 | 现状 | 在客户端里的角色 |
|---|---|---|
| `main.go` | 模板的计数器窗口 | 重写为客户端入口：窗口、菜单、深链 |
| `ui.go` | 不存在 | 新增：设计令牌与共用样式 |
| `mygo.json` | `my-app-go` / `com.example.myappgo` | 改成客户端身份、窗口尺寸、`out: build` |
| `AGENTS.md` | 项目约定 | 补充客户端架构、数据流、测试方式 |

**已核对的 MyGo 能力**（v1.0.0-beta.11）：

- UI：`ui.List`（虚拟化行）、`ui.Table`、`ui.Sidebar` + `SidebarSection` + `Badge`、`ui.Split`、`ui.Toolbar`、`ui.SearchField`、`ui.Shortcut`、`ui/command`（命令面板）、`ui/markdown`（`LoadImage` / `SetImage` 图片钩子、`OnLink`）、`ui/netimage`、`ui.NewTester`；
- 系统：`mygo.Secrets`（Keychain / Credential Manager / Secret Service，`Get/Set/Delete`，`ErrSecretNotFound`，`errors.ErrUnsupported` 表示无凭据库）、`mygo.Notification`（`ID` / `Level` / `Group` / `OnClick`）、`App.SetBadgeCount`、`App.Path`（`PathUserData` / `PathCache` / `PathLogs`）、`App.SetMenu`、`App.OnOpenURL`（深链）、`App.SetOpenAtLogin`、`Power.IsOnBattery`；
- 其他：`i18n` 消息目录、`plugins/sqlite`（`sqlite.Open(ctx, "app.db", sqlite.OpenOptions{})`，默认落在 `PathUserData`）、`netproxy`（系统代理）。

**已核对的 Miniflux 侧**：

- 认证用 `X-Auth-Token`（或用户名密码），API Key 在 Miniflux 的 Settings → API Keys 生成；
- 官方客户端 v2.3.6 提供 `Me`、`CategoriesWithCounters`、`Feeds`、`Entries(filter)`、`Entry`、`UpdateEntries(ids, status)`、`UpdateEntriesStarred`、`ToggleStarred`、`SaveEntry`、`MarkFeedAsRead`、`MarkCategoryAsRead`、`FetchCounters`、`FeedIcon` / `Icon`、`FetchEntryOriginalContent`、`RefreshAllFeeds` / `RefreshFeed`、`CreateFeed`、`Discover`、`Export` / `Import`、`Version`；
- `NewClientWithOptions(WithAPIKey, WithHTTPClient)` 可注入自带代理和 UA 的 `*http.Client`。

## 三、目标结构

```
main.go                窗口、菜单、深链、WhenReady
gallery.go             （可选）开发版组件示例窗口
ui.go                  设计令牌与共用样式
views/onboarding.go    登录：服务器地址 + API Token（或用户名密码换 token）
views/shell.go         三栏骨架：侧栏 / 列表 / 阅读面
views/sidebar.go       智能列表 + 分类 + 订阅源（含未读徽标）
views/entries.go       文章列表（ui.List）
views/reader.go        正文（markdown.View）+ 头部动作栏
views/settings.go      设置窗口
internal/minifluxapi/  官方客户端封装：UA、超时、代理、错误归一化
internal/store/        SQLite：schema、迁移、查询、写队列
internal/sync/         首屏同步、轮询、动作回写
internal/htmlmd/       HTML → Markdown + 图片重写
internal/settings/     配置 JSON + token 存取（Secrets）
```

## 四、实施步骤

### 0. 骨架与身份（约半天）

- `mygo.json`：`name: "Miniflux"`、`identifier: "com.example.miniflux"`、`version: "0.1.0"`、`out: "build"`。
- `main.go` 重写为客户端入口：窗口 1200×800、`MinWidth 900`、`StateKey: "main"`；`App.SetMenu` 装 File / View / Feed / Entry 四组菜单；`App.OnOpenURL` 处理 `miniflux://entry/<id>`、`miniflux://add?url=`。
- `main_test.go` 改为「客户端窗口能打开」的冒烟测试。
- 测试：`go test ./...`、`go tool mygo vet .`。

### 1. 设置与登录（约 1 天）

- `internal/settings`：
  - `Config{ServerURL, TokenKey, RefreshInterval, FirstPage, ShowRead, Layout, FontScale, Locale}` 写 `PathUserData/config.json`（0600）；
  - token 存 `mygo.Secrets`，key 用 `token:<sha256(去尾斜杠的 serverURL)>`，便于以后支持多服务器；
  - `Secrets.Get` 返回 `ErrSecretNotFound` 进登录页；`errors.ErrUnsupported`（Linux 无凭据库）降级为配置文件加密串并在界面提示风险。
- `views/onboarding.go`：服务器地址、API Token 两个字段 +「连接」；`client.Me()` 验证，401 提示 token 错误、网络错误提示地址/代理；另提供「用户名密码登录」展开项，成功后换成 token 保存。
- 测试：settings 读写、token 存取（假 Secrets）、onboarding 在 `ui.NewTester` 下点「连接」进入主界面。

### 2. 客户端封装（约半天）

- `internal/minifluxapi/client.go`：`New(serverURL, token)` → `miniflux.NewClientWithOptions(serverURL, WithAPIKey(token), WithHTTPClient(hc))`；`hc` 走 `netproxy` 系统代理、20s 超时、`User-Agent: MinifluxDesktop/<version>`。
- 错误归一化：`ErrUnauthorized` / `ErrUnreachable` / `ErrServer`，UI 只处理这三类；401 全局提示重新登录。
- 实现前先用 `go doc miniflux.app/v2/client Filter` 核对 `Filter` 字段与状态/排序常量，避免手写字符串。
- 测试：`httptest` 假服务器验证 401 / 500 / 超时到三类错误的映射。

### 3. SQLite 与写队列（约 1.5 天）

- 先做一次打包 spike：Windows 产物里跑通 `sqlite.Open`（确认是否需要随包附带 sqlite 库）；不通则退到纯 Go 的 `modernc.org/sqlite`。
- `internal/store` schema：

```sql
categories(id, title, unread)
feeds(id, category_id, title, site_url, feed_url, icon_id, unread, updated_at)
entries(id, feed_id, status, starred, title, url, author, published_at, changed_at,
        content_html, content_md, read_at, cached_at)
icons(id, mime, data)
outbox(id, kind, payload, attempts, next_at, created_at)
kv(k, v)
```

- 索引：`entries(status, published_at DESC)`、`entries(feed_id, published_at DESC)`、`entries(starred, published_at DESC)`。
- 写队列 `outbox`：`mark_read` / `mark_unread` / `star` / `unstar` / `mark_all_feed` / `mark_all_category`；后台 goroutine 串行 flush，失败指数退避（1s→…→5min），401 暂停并通知 UI；同一目标重复入队要合并。
- 迁移：`schema_version` 存 `kv`，启动时按版本执行。
- 测试：临时目录下建库、CRUD、迁移幂等、队列重试与去重。

### 4. 首屏数据与三栏骨架（约 2 天）

- `internal/sync.Bootstrap(ctx)`：`Me` → `CategoriesWithCounters` → `Feeds` → 每个 feed 的 `FeedIcon`（限流、失败忽略）→ `Entries(Filter{Status: unread, Order: published_at, Direction: desc, Limit: 100})`，事务写库；最后 `FetchCounters` 校准未读数。
- `views/shell.go`：`ui.Row` 三栏 + `ui.Split`（列表/阅读面可拖）；侧栏 220、列表 360，宽度存设置。
- `views/sidebar.go`：`ui.Sidebar(selection)`：
  - 智能列表：全部 / 未读 / 收藏（`ui.Badge` 显示未读总数）；
  - 每个分类一个 `SidebarSection`（可折叠），分类下每个 feed 一行，带图标与未读数徽标；
  - 右键菜单：刷新、全部标为已读、编辑、删除（`AlertDialog` 确认）。
- `views/entries.go`：`ui.List(memo, key, row).Select(sel).RowLabel(...).OnActivate(open)`；固定行高 `RowHeight(78)`；行内：未读圆点、标题（最多两行）、feed 名 + 相对时间、两行摘要。
- 空态与加载态用 `ui.Show` + `Spinner`。
- 测试：`ui.NewTester` 用假 store 灌 200 条，切分类、点行，断言标题文本；`go tool mygo vet .` 零告警。

### 5. 阅读面（约 2 天）

- `internal/htmlmd`：`golang.org/x/net/html` 遍历 → Markdown：
  - 保留 `h1-h6` / `p` / `ul` / `ol` / `li` / `blockquote` / `pre` / `code` / `a` / `img` / `figure` / `figcaption` / `table`（转 GFM），`br` 转换行，`hr` 转分隔线；
  - 丢弃 `script` / `style` / `iframe` / `form` / `object`；`<video>` / `<audio>` 降级为链接；
  - 相对 URL 按文章 URL 解析为绝对地址；正文超过 1 MB 截断并提示；
  - 结果写回 `content_md` 供离线阅读。
- `views/reader.go`：
  - 头部：标题、feed + 作者 + 发布时间（按 `App.Locale` 格式化）、动作按钮（收藏、已读/未读、在原网页打开、抓取全文、复制链接、分享）；
  - 正文：`markdown.View(func() string { return md }, opts)`；`opts.LoadImage` 用带缓存的加载器（`PathCache/images/<sha256>`，限 8 MB / 4000px，命中直接 `ui.NewBitmap`，未命中后台下载后 `SetImage`）；
  - `opts.OnLink` → `ui.Current().OpenURL`，站内锚点保留默认行为；
  - 字号缩放（Cmd +/-）与阅读位置存设置。
- 测试：`htmlmd` 表驱动用例（表格、嵌套列表、script 剥离、相对图片、超长截断）；reader 在 Tester 下断言标题与关键段落。

### 6. 动作与乐观更新（约 1 天）

- 单条：`M` 切已读、`S` 切收藏 → 先改 store + 信号，再入队；失败回滚并 `Toast` 报错。
- 批量：列表多选（`SelectMany`）+「标为已读」；`Shift+A` 当前 feed 全部已读、当前分类全部已读，均先 `AlertDialog` 确认。
- 抓取全文：`FetchEntryOriginalContent` 成功后替换 `content_html` 并重新转换。
- 测试：假服务器记录请求体，验证批量接口参数与本地状态；401 时队列暂停。

### 7. 轮询、徽标、通知（约 1 天）

- `internal/sync.Poller`：`time.Ticker`（默认 5 分钟，可配 1–60）；暂停条件「窗口不可见且省电模式」；每轮并行 `FetchCounters` 与 `Entries(Filter{AfterEntryID: maxID})`，只取新条目。
- 新条目 > 0 且 `!App.IsActive()`：发一条聚合通知（`ID: "new-entries"`、`Group: "miniflux"`、默认 `NotificationPassive`），`OnClick` 聚焦窗口并打开第一篇未读。
- 未读总数变化时 `App.SetBadgeCount(total)`。
- 测试：poller 用可注入 ticker + 假服务器，验证「有新条目 → 一次通知、徽标更新」。

### 8. 搜索与订阅管理（约 1.5 天）

- 搜索：工具栏 `ui.SearchField`，300ms 防抖，走 `Entries(Filter{Search: q})`（服务端搜索），Esc 清空。
- 添加订阅：工具栏「+」→ 粘贴 URL → `Discover` 展示候选 → 选分类 → `CreateFeed` → `RefreshFeed` → 刷新侧栏。
- OPML：`Export()` 写文件、`Import(reader)` 上传，菜单各一项。
- 测试：假服务器覆盖 discover / create / OPML。

### 9. 键盘、命令面板、菜单（约 1 天）

- 快捷键：`j/k` 或 `↓/↑` 上下篇、`Space` 下一篇并标已读、`Enter` 开原网页、`M` 已读、`S` 收藏、`R` 刷新、`/` 搜索、`Cmd+K` 命令面板、`Cmd+,` 设置、`Esc` 回列表。
- `ui/command` 命令：刷新全部、标为已读、跳到未读、切换「显示已读」、开关通知、打开设置、添加订阅。
- 菜单项与快捷键同源，避免两套。

### 10. 打磨与发布（约 2 天）

- i18n：`zh-Hans` / `en` 两套消息目录，`mygo.json` 声明语言；界面字符串全部走消息目录。
- 设置窗口：服务器、token 更换、刷新间隔、首屏条数、字号、主题跟随、通知开关、清缓存。
- 打包：Windows 图标/NSIS、macOS 签名；自动更新用 `mygo keygen` + `updates`；GitHub Actions 参考官方 workflow。
- 文档：更新 `AGENTS.md`（架构、数据流、测试方式），README 说明支持的 Miniflux 版本与 API Key 获取方式。

## 五、验证方式

```powershell
$env:GOCACHE = Join-Path $env:TEMP 'gocache'
go build ./...
go vet ./... && go tool mygo vet .
go test ./internal/... -run 'Store|Html|Sync' -count=1
go test ./... -count=1
go tool mygo build -skip-installer      # 出 build\windows-amd64\*.exe
```

手工验收清单：

1. 首次启动进登录页，错误 token 有明确提示；正确 token 后 3 秒内出侧栏与列表。
2. 断网重启：侧栏、列表、读过的文章仍能打开（离线缓存生效）。
3. 列表滚动 1000+ 条不掉帧；切分类 < 100ms 出结果。
4. 含图片、表格、代码块的文章显示正常，缩放窗口不错位。
5. 标记已读/收藏后重开应用，状态与服务端一致（写队列已 flush）。
6. 窗口最小化、后台轮询 5 分钟后收到一条聚合通知，点通知打开对应文章；任务栏徽标与未读数一致。
7. 中文界面、深色模式、125% / 150% 缩放下无截断。

## 六、风险与待定问题

**风险（按影响排序）**

1. **HTML → Markdown 保真度**：newsletter 与复杂布局会退化。缓解：用真实 feed 抽样 50 篇建转换用例集，保留「在原网页打开」，必要时加 WebView 阅读模式。
2. **图片防盗链**：部分站点校验 Referer / UA。缓解：加载器带文章 Referer 与统一 UA，失败时显示替代文本。
3. **sqlite 插件打包**：需在打包产物里验证是否缺动态库；不通则换 `modernc.org/sqlite`（无 cgo，体积变大）。
4. **凭据库缺失**：Linux 精简环境 `Secrets` 可能 `ErrUnsupported`，需要明确的降级路径与提示。
5. **轮询不是同步**：网页端标记已读最多延迟一个周期；先接受，后续可加「窗口激活时立即刷新」。
6. **大响应体**：个别 feed 正文可达数 MB，转换与存储必须设上限。

**待定问题**

1. **在哪里做**：在本仓库改造（模板即产品），还是新建仓库、本仓库只当组件参考？
2. **阅读面技术**：原生 Markdown（推荐）还是 WebView 渲染原文？影响第 5 步实现与测试。
3. **平台优先级**：先 Windows only，还是同时保证 macOS（dmg 与签名需在 macOS 上构建）。
4. **多账号**：只支持一个服务器/账号是否够用？影响设置结构与 token key 设计。
5. **离线范围**：只缓存打开过的文章，还是后台预取全部未读正文？后者体验更好但流量与磁盘更大。

## 七、建议的推进顺序

先做第 0–4 步（骨架、登录、客户端封装、SQLite、三栏只读），跑到「能看文章」再继续；第 5–6 步决定阅读体验成败，第 7 步之后是产品化打磨。单人 + AI 辅助的粗略估计：到「能看文章」约 5 个工作日，到可发布的 v1 约 2–3 周。
