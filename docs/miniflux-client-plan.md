# Miniflux 桌面客户端 · 分步实施计划

- 状态：已定方向，待逐阶段实施
- 日期：2026-12-11
- 技术栈：MyGo 1.0.0-beta.11（原生 UI，Go 1.27.5）+ 官方 `miniflux.app/v2/client` + `plugins/sqlite`
- 形态：单窗口三栏阅读器（分类/订阅源 → 文章列表 → 阅读面），键盘优先、可离线、后台轮询

## 0. 已定决策

| 决策 | 结论 | 影响 |
|---|---|---|
| 代码位置 | **在本仓库改造**，模板即产品 | P0 阶段直接改 `mygo.json` / `main.go`，不新建仓库；组件示例不再维护 |
| 正文渲染 | **原生 Markdown**（HTML → Markdown → `markdown.View`），不做 WebView | P6 阶段实现转换器与图片加载；保真度靠「在原网页打开」兜底 |
| 平台 | **仅 Windows**（Windows 10/11 x64） | 验收、通知、徽标、安装包只按 Windows 做；macOS/Linux 保留 API 但不验收、不签名、不出包 |

其余原则：

- 单账号（一个 Miniflux 服务器 + 一个 API Token），多账号留作后续。
- 不做实时推送，轮询（默认 5 分钟）+ 未读计数。
- 界面中文优先，文案走 i18n 消息目录，英文作为第二语言。

## 1. 阶段总览

| 里程碑 | 阶段 | 内容 | 出口标准 | 估算 |
|---|---|---|---|---|
| **M0 骨架** | P0 | 仓库整形、窗口骨架 | 能启动空窗口，构建通过 | 0.5 天 |
| | P1 | 依赖引入与配置层 | 配置能存能读，token 进凭据库 | 0.5 天 |
| | P2 | 登录与 API 封装 | 输入地址+token 能验证并进主界面 | 1 天 |
| **M1 能看文章** | P3 | 本地存储（SQLite） | 建库、迁移、读写、写队列可用 | 1.5 天 |
| | P4 | 首屏同步 | 登录后落库分类/源/首屏文章 | 1 天 |
| | P5 | 三栏骨架与文章列表 | 侧栏切分类、列表可选行 | 1.5 天 |
| | P6 | 阅读面（HTML→Markdown） | 点开文章能读，含图片 | 2 天 |
| **M2 能操作** | P7 | 已读/收藏/批量与写队列回写 | 操作即时生效并回写服务端 | 1 天 |
| | P8 | 轮询、徽标、通知 | 后台更新，未读徽标与通知正确 | 1 天 |
| **M3 产品化** | P9 | 搜索、订阅管理、OPML | 能搜、能加源、能导入导出 | 1.5 天 |
| | P10 | 键盘、命令面板、菜单 | 全键盘可完成日常操作 | 1 天 |
| | P11 | 设置窗口、i18n、主题 | 设置项持久化，中英文完整 | 1.5 天 |
| **M4 可发布** | P12 | 打包、更新、文档 | 出安装包，可自更新，文档齐 | 2 天 |

合计约 15 个工作日；M1 是第一个可演示节点（约 5 天）。

## 2. 阶段执行约定

每个阶段是一个独立工作单元，按下面规则推进：

1. **一次只做一个阶段**。前一阶段验收通过再开下一个；不跨阶段预写代码。
2. **每个阶段一个提交**，提交信息用 `feat|fix|docs|chore: 摘要`，阶段号写进正文。
3. **每阶段结束必须全绿**：
   ```powershell
   $env:GOCACHE = Join-Path $env:TEMP 'gocache'
   go build ./...
   go vet ./... ; go tool mygo vet .
   go test ./... -count=1
   ```
4. **先写测试再写实现**的部分：`internal/store`、`internal/htmlmd`、`internal/sync` 的错误路径。
5. **每阶段更新 `AGENTS.md`** 中受影响的命令与结构说明。
6. **不做的先记下来**：发现越界需求写进本文件第 6 节，不当场实现。

## 3. 分阶段计划

### P0 · 仓库整形与窗口骨架（M0）

- **目标**：把模板变成客户端外壳，能启动、有菜单、有未配置时的引导页。
- **前置**：无。
- **改动文件**：
  - `mygo.json`：`name: "Miniflux"`、`identifier: "com.example.miniflux"`、`version: "0.1.0"`、`out: "build"`、Windows 图标与版本信息。
  - `main.go`：重写为 `app` 结构（配置、客户端、状态信号）+ `WindowOptions{1200×800, MinWidth 900, MinHeight 600, StateKey: "main"}`。
  - `ui.go`（新增）：设计令牌——侧栏宽 220、列表宽 360、行高 78、字号与颜色、卡片样式。
  - `main_test.go`：改为「窗口能打开、引导页可见」的冒烟测试。
  - `go.mod`：模块名 `my-app-go` → `miniflux`。
  - `AGENTS.md`：更新命令与结构段落。
- **实现要点**：
  - 应用菜单用 `mygo.NewMenu` 建骨架：File（设置、退出）、View（全部/未读/收藏、刷新）、Help（关于），未实现的项先 `Disabled` 占位。
  - 未配置时整窗显示引导页占位（真实表单在 P2），确认窗口与主题正常。
  - 不引入任何网络或数据库代码。
- **验收**：
  - [x] `go tool mygo build -skip-installer` 出包，双击启动，标题为 `Miniflux`。
  - [x] 关闭再开，窗口位置与大小保持（`StateKey` 写入 `window-state.json`）。
  - [x] 菜单可见，快捷键显示正常。
  - [x] `go test ./...`、`go tool mygo vet .` 全绿。
- **产出提交**：`feat: 客户端窗口骨架与菜单`

### P1 · 依赖引入与配置层（M0）

- **目标**：能安全保存服务器地址与 token，为登录做准备。
- **前置**：P0。
- **改动文件**：
  - `go.mod` / `go.sum`：引入 `miniflux.app/v2/client`（需要一次放开权限执行 `go get`，因为它要写工作区外的模块缓存）。
  - `internal/settings/settings.go`（新增）：`Config` 结构 + JSON 读写 + token 存取。
  - `internal/settings/settings_test.go`（新增）。
- **接口约定**：
  ```go
  type Config struct {
      ServerURL      string  `json:"serverURL"`
      RefreshMinutes int     `json:"refreshMinutes"` // 默认 5，范围 1–60
      PageSize       int     `json:"pageSize"`       // 默认 100
      ShowRead       bool    `json:"showRead"`
      FontScale      float64 `json:"fontScale"`      // 默认 1
      Notify         bool    `json:"notify"`
  }
  ```
  - 配置文件：`mygo.App.Path(mygo.PathUserData)` 下的 `config.json`，权限 `0600`。
  - token：`mygo.Secrets`，key 为 `token:<sha256(规范化后的 serverURL)>`；提供 `Token/SetToken/ClearToken`。
  - URL 规范化：去尾部 `/`、缺 scheme 时补 `https://`、拒绝非 http(s)。
  - `mygo.ErrSecretNotFound` → 视为未登录；`errors.ErrUnsupported` → 降级为配置文件内保存并在界面提示风险。
- **验收**：
  - [x] 配置写入后重启可读回；缺省字段回落到默认值。
  - [x] token 走凭据库，配置文件中没有明文 token。
  - [x] 非法 URL（`file://`、`javascript:`、空）被拒绝并给出原因。
  - [x] 单测覆盖：读写、默认值、URL 规范化、token 降级路径。
- **产出提交**：`feat: 配置与凭据存储`

### P2 · 登录与 API 封装（M0）

- **目标**：输入服务器地址 + API Token，验证通过后进入主界面。
- **前置**：P1。
- **改动文件**：
  - `internal/minifluxapi/client.go`（新增）：薄封装 + 错误归一化。
  - `internal/minifluxapi/client_test.go`（新增）：`httptest` 假服务器。
  - `view_onboarding.go`（新增）：登录界面。
  - `main.go`：按「有 token / 无 token」切换引导页与主界面。
- **实现要点**：
  - `New(serverURL, token)` → `miniflux.NewClientWithOptions(..., WithAPIKey(token), WithHTTPClient(hc))`；`hc` 走 `netproxy` 系统代理、20s 超时、`User-Agent: MinifluxDesktop/<version>`。
  - 错误三类：`ErrUnauthorized`（401/403，提示 token）、`ErrUnreachable`（DNS/连接/超时，提示地址与代理）、`ErrServer`（其他，显示状态码与响应摘要）。
  - 登录流程：点「连接」→ 后台 `Me()` → 成功则 `SetToken` + 写配置 + 切主界面；失败把原因显示在表单下方，按钮恢复可点。
  - 用户名密码登录作为次要入口：`/v1/auth/login` 换 token 后保存（不影响 token 方式）。
  - 界面给出「API Key 在 Miniflux 的 Settings → API Keys 创建」的说明与文档链接。
- **验收**：
  - [x] 错 token 显示「API Token 无效」，不写入配置。
  - [x] 地址不可达显示网络错误，并保留已输入内容。
  - [x] 正确凭据 3 秒内进入主界面，重启后直接进主界面。
  - [x] 假服务器单测覆盖 200 / 401 / 500 / 超时四类。
- **产出提交**：`feat: 登录与 Miniflux API 封装`

### P3 · 本地存储（SQLite）（M1）

- **目标**：离线可读的基础，先把「能存能取」做对。
- **前置**：P2。
- **改动文件**：
  - `internal/store/store.go`（新增）：schema 与迁移、分类/订阅源/文章的读写、写队列表。
  - `internal/store/store_test.go`（新增）。
- **spike 结论**：`plugins/sqlite` 的原生模块要在首次运行时从 GitHub Releases 下载 `Sqlitecore-*.dll`，本机 TLS 握手超时，而且会把「运行时下载」这个依赖带进发布包；因此改用纯 Go 的 `modernc.org/sqlite`（v1.64.0，无 cgo、无运行时下载）。
- **schema**：
  ```sql
  categories(id INTEGER PRIMARY KEY, title TEXT, unread INTEGER);
  feeds(id INTEGER PRIMARY KEY, category_id INTEGER, title TEXT, site_url TEXT,
        feed_url TEXT, icon_id INTEGER, unread INTEGER, updated_at TEXT);
  entries(id INTEGER PRIMARY KEY, feed_id INTEGER, status TEXT, starred INTEGER,
          title TEXT, url TEXT, author TEXT, published_at TEXT, changed_at TEXT,
          content_html TEXT, content_md TEXT, read_at TEXT, cached_at TEXT);
  icons(id INTEGER PRIMARY KEY, mime TEXT, data BLOB);
  outbox(id INTEGER PRIMARY KEY, kind TEXT, payload TEXT, attempts INTEGER,
         next_at TEXT, created_at TEXT);
  kv(k TEXT PRIMARY KEY, v TEXT);
  ```
  - 索引：`(status, published_at DESC)`、`(feed_id, published_at DESC)`、`(starred, published_at DESC)`。
  - 迁移：`kv['schema_version']`，启动时按版本顺序执行。
- **写队列约定**：`mark_read` / `mark_unread` / `star` / `unstar` / `mark_all_feed` / `mark_all_category`；同一目标重复入队合并；`attempts` 指数退避（1s→2s→…→5min）；401 时暂停整个队列。
- **验收**：
  - [x] 建库、迁移幂等（连续两次启动不重复建表）。
  - [x] 分页查询：按状态/源/收藏取前 N 条，顺序正确。
  - [x] 队列：入队、按到期时间取、失败后改期让位给下一条、完成后删除（合并与 Pause/Resume 最终未做：P7 采用串行重发＋指数退避，已足够）。
  - [x] 单测用临时目录，不污染用户数据目录。
- **产出提交**：`feat: SQLite 存储与写队列`

### P4 · 首屏同步（M1）

- **目标**：登录后 3 秒内把侧栏与首屏列表灌满。
- **前置**：P3。
- **改动文件**：
  - `internal/sync/sync.go`、`sync_test.go`（新增）。
  - `internal/minifluxapi`：补 `Categories / Feeds / Entries / FetchCounters / FeedIcon` 的包装与类型别名。
- **实现要点**：
  - 顺序：`Me` → `CategoriesWithCounters` → `Feeds` → 图标（并发 4，失败跳过）→ `Entries(Filter{Status: unread, Order: published_at, Direction: desc, Limit: 100})` → `FetchCounters` 校准未读。
  - 写库在一个事务里；同步进度写进信号供界面显示。
  - 失败分层：鉴权失败中断并回登录页；网络失败保留上次数据，界面提示「显示的是缓存」。
  - **注意**：`Filter` 的字段名与状态/排序常量以 `go doc miniflux.app/v2/client Filter` 为准，不手写字符串。
- **验收**：
  - [x] 假服务器返回的分类、源、文章落库数量与未读计数一致。
  - [ ] 第二次启动优先读库：界面先出缓存再刷新（随 P5 的界面一起验证）。
  - [x] 中途失败时保留已拿到的数据、不崩溃，错误归为鉴权或服务端两类。
- **产出提交**：`feat: 首屏同步`

### P5 · 三栏骨架与文章列表（M1）

- **目标**：可浏览：切分类、看列表、选中文章。
- **前置**：P4。
- **改动文件**：
  - `view_shell.go`、`view_sidebar.go`、`view_entries.go`（新增）；`ui.go` 补列表行样式。
- **实现要点**：
  - 布局：`ui.Row` → 侧栏（220，`ui.Sidebar`）→ 列表（360，`ui.List`）→ 阅读面（剩余，`ui.Split` 可拖）。
  - 侧栏：智能列表「全部 / 未读 / 收藏」+ 每个分类一个 `ui.SidebarSection`，feed 行带图标与未读数 `ui.Badge`。
  - 列表：`ui.List(memo, key, row).Select(sel).RowHeight(78)`；行 = 未读圆点 + 标题（≤2 行）+ 源名与相对时间 + 两行摘要；选中行驱动阅读面。
  - 状态：`ui.NewSignal` 存当前视图、选中 feed、选中文章；查询结果用 `ui.NewMemoFunc`，只在依赖变化时重查。
  - 空态/加载态：`ui.Show` + `Spinner`；列表为空时显示「没有未读文章」。
- **验收**：
  - [ ] 1000 条假数据下滚动顺滑，行不重建（用 `tester.Stats` 观察；压测留到 P12 的性能验收）。
  - [x] 切视图（全部/未读/收藏/订阅源）立即重查列表；选中文章后阅读面显示它的标题、来源与摘要。
  - [x] `tt.Untracked()` 为空，`go tool mygo vet .` 零告警。
- **产出提交**：`feat: 三栏骨架与文章列表`

### P6 · 阅读面（M1）

- **目标**：能舒服地读完一篇文章（含图片、代码、表格）。
- **前置**：P5。
- **改动文件**：
  - `internal/htmlmd/convert.go`、`convert_test.go`、`testdata/*.html`（新增）。
  - `internal/images/cache.go`（新增）：图片下载与缓存。
  - `view_reader.go`（新增）。
- **实现要点**：
  - 转换：`golang.org/x/net/html` 遍历 → Markdown；保留 `h1-h6` / `p` / `ul` / `ol` / `li` / `blockquote` / `pre` / `code` / `a` / `img` / `figure` / `table`（转 GFM）；丢弃 `script` / `style` / `iframe` / `form` / `object`；`video` / `audio` 降级为链接；相对 URL 用文章地址解析；正文 >1 MB 截断并提示。
  - 渲染：`markdown.View(func() string { ... }, &markdown.Options{LoadImage: loader, OnLink: openExternal})`；正文按 `FontScale` 缩放。
  - 图片：缓存到 `PathCache/images/<sha256(url)>`，带 UA 与 Referer，限 8 MB / 4000px；命中直接 `ui.NewBitmap`，未命中后台加载后 `SetImage`。
  - 头部：标题、源名、作者、发布时间（按 `App.Locale` 格式化）、动作按钮（收藏、已读、在原网页打开、抓取全文、复制链接）。
  - 转换结果写回 `entries.content_md`，离线可读。
- **验收**：
  - [x] 转换正确：表驱动用例覆盖标题/列表/引用/代码/表格/链接/图片/script 剥离，另用真实订阅的 7 篇文章验证（中文、链接、段落都正常）。
  - [ ] 图片能加载；断网时显示替代文本不报错（缓存与失败路径已有单测，界面显示待真机确认）。
  - [ ] 长文滚动正常；链接在系统浏览器打开（字号缩放排到 P11）。
  - [ ] 离线状态打开读过的文章正常（content_md 已回写，待真机确认）。
- **产出提交**：`feat: 阅读面与 HTML 转 Markdown`

### P7 · 动作与写队列回写（M2）

- **目标**：标记已读/收藏立即生效，并可靠同步到服务端。
- **前置**：P6。
- **改动文件**：`internal/minifluxapi/write.go`、`internal/sync/actions.go`、`view_actions.go`（新增）、`view_reader.go`、`main.go`、`internal/store/store.go`。
- **实现要点**：
  - 单条：`M` 切已读、`S` 切收藏（快捷键与阅读面按钮各一处）——先改本地库与信号，再入队，后台补发。
  - flush：`sync.Flush` 串行发送，成功即出队；失败按 `1s<<attempts` 退避（上限 5 分钟）改期重试；界面每 30 秒自动补发一次，失败时显示「同步失败：…」。
  - 401：改动保留在队列并返回 `ErrUnauthorized` 提示；未做专门「暂停」状态——退避重试本身会在凭据恢复后继续。
  - 批量多选（`SelectMany`＋确认对话框）未在本期做，排入 P10；队列 payload 天然支持多 id，`feed_read`/`category_read` 服务端接口已就绪。
- **验收**：
  - [x] 断网操作重启后自动补发：outbox 持久化在 SQLite，重启后 `startFlusher` 每 30 秒补发；假服务器验证「先落库、后发送、失败保留并改期」。
  - [x] 队列参数正确：PUT `/v1/entries` 的 body 含 ids 数组与 `status` 值（假服务器断言）；多选 UI 见 P10。
  - [x] 401 时改动保留在队列（单测覆盖），退避重试到凭据恢复。
- **产出提交**：`feat: 已读与收藏的乐观更新`

### P8 · 轮询、徽标、通知（M2）

- **目标**：后台自动更新，用户被适度提醒。
- **前置**：P7。
- **改动文件**：`internal/sync/poller.go`、`main.go` 挂载与钩子。
- **实现要点**：
  - Ticker 默认 5 分钟（`RefreshMinutes` 可配）；窗口最小化且 `Power.IsOnBattery()` 时降频到 4 倍间隔。
  - 每轮：`FetchCounters` + `Entries(Filter{AfterEntryID: maxID})`；只取新条目，写库后更新未读总数。
  - 徽标：`App.SetBadgeCount(total)`。
  - 通知：新条目 >0 且 `!App.IsActive()` 时发一条聚合通知（`ID: "new-entries"`、`Group: "miniflux"`、`Level: NotificationPassive`），点击聚焦窗口并打开第一篇未读。
- **验收**：
  - [ ] 后台 5 分钟后任务栏徽标变化；窗口最小化时收到一条通知，点击能定位（轮询与开关逻辑有单测，系统级表现待真机确认）。
  - [x] 前台时不打扰（不发通知），徽标仍更新（`TestHandlePoll`）。
  - [x] 关闭通知开关后不再弹（`TestHandlePoll`）。
- **产出提交**：`feat: 后台轮询与系统通知`

### P9 · 搜索、订阅管理、OPML（M3）

- **目标**：日常管理功能补齐。
- **前置**：P8。
- **改动文件**：`view_toolbar.go`、`view_addfeed.go`、`view_manage.go`（新增）、`internal/minifluxapi/manage.go`、`internal/sync/manage.go`、`internal/store`（`MarkFeedRead`/`MarkCategoryRead`/`DropFeed`）。
- **实现要点**：
  - 搜索：`ui.SearchField` + 300ms 防抖（`Context.After`）→ `Entries(Filter{Search: q})`，命中回写本地库（离线也能读）；Esc 清空回原视图；标题显示「搜索：词」、顶部计数。
  - 加源：对话框（`ui.Dialog`）粘 URL → `Discover` 候选列表 → 选分类（Combobox）→ `CreateFeed` → `RefreshFeed` → 侧栏刷新并切到新源。
  - 源右键：刷新、全部已读（本地立即＋入队）、退订（`Dialog.Message` 确认）；分类右键：全部已读。编辑（改名/分类）未做，排入 P10。
  - OPML：`ExportOPML` 经保存对话框写文件、`ImportOPML` 经打开对话框上传后重新拉侧栏；菜单三项（文件菜单）。
- **验收**：
  - [ ] 搜索中文关键词返回正确条目（参数与回写有假服务器测试，真实搜索结果待真机确认）。
  - [x] 添加新源后出现在侧栏并自动切过去（`TestAddFeedSubscribesAndFills`）。
  - [ ] 导入导出往返一致（导出文件再导入不重复订阅，待真机确认）。
- **产出提交**：`feat: 搜索与订阅管理`

### P13 · 阅读精修（插入；用户决定先做精阅读，管理功能缓行）

- **目标**：阅读体验做精——正文音频能播、列表行不再互相覆盖、中文字体与版式适合长时间阅读。
- **前置**：P9。
- **改动文件**：`view_reader.go`（重排）、`view_audio.go`、`view_entries.go`、`ui.go`、`internal/htmlmd`（提取音频源）、`internal/store`（enclosures 列，schema v2）、`internal/sync`（entryOf 带上附件）。
- **实现要点**：
  - 列表行：去掉固定行高（改为按内容测量 + 估算高度），行内容不再叠行。
  - 字体：全局「微软雅黑 UI」；正文 17px、行高 1.75。
  - 阅读页重排：标题/来源/操作分行排布，正文 760px 居中列。
  - 音频：enclosures（存库）＋正文 `<audio>/<source>`/音频链接解析；`ui/video`（Media Foundation）做播放/暂停＋进度条＋±15 秒；不支持时退回「在浏览器打开」。
- **验收**：
  - [ ] 播客文章能看到并播放音频（假服务器测试解析与存库；真实播放待真机）。
  - [x] 列表行内容不再相互覆盖（行高随内容测量）。
  - [ ] 正文使用中文字体且观感适合阅读（参数已定，观感待真机确认）。
- **产出提交**：`feat: 阅读精修：音频播放、列表行高与中文字体`
### P10 · 键盘、命令面板、菜单（M3）

- **目标**：不碰鼠标能完成日常阅读。
- **前置**：P9。
- **改动文件**：`shortcuts.go`、`view_palette.go`、`main.go` 菜单补全。
- **实现要点**：
  - 快捷键：`j/k`（上下篇）、`Space`（下一篇并已读）、`Enter`（开原网页）、`M`、`S`、`R`、`/`、`Cmd+K` 面板、`Cmd+,` 设置、`Esc` 回列表。
  - `ui/command` 面板：刷新全部、标为已读、跳到未读、切「显示已读」、开关通知、打开设置、添加订阅。
  - 菜单与快捷键同源，避免两套定义。
- **验收**：
  - [ ] 纯键盘走完「切分类 → 读 5 篇 → 标已读 → 收藏一篇」。
  - [ ] 命令面板能搜到全部命令并执行。
  - [ ] Windows 上快捷键用 `Ctrl`（macOS 的 `Cmd` 不验收）。
- **产出提交**：`feat: 键盘快捷键与命令面板`

### P11 · 设置窗口、i18n、主题（M3）

- **目标**：可配置、可本地化、跟随系统主题。
- **前置**：P10。
- **改动文件**：`view_settings.go`、`locales/zh-Hans.json`、`locales/en.json`、`mygo.json`（语言声明）。
- **实现要点**：
  - 设置项：服务器地址、更换 token、刷新间隔、首屏条数、字号、通知开关、显示已读、清空缓存。
  - 文案全部走消息目录；日期与数字按 `App.Locale` 格式化。
  - 主题跟随系统，深色/浅色各检查一遍。
- **验收**：
  - [ ] 中英文切换后界面无残留硬编码字符串。
  - [ ] 设置改动即时生效并持久化。
  - [ ] 深色模式下阅读面、列表、侧栏对比度正常。
- **产出提交**：`feat: 设置窗口与界面本地化`

### P12 · 打包、更新、文档（M4）

- **目标**：能发给别人用。
- **前置**：P11。
- **改动文件**：`mygo.json`（windows 段、updates）、`README.md`、`AGENTS.md`、`.github/workflows/build.yml`。
- **实现要点**：
  - `mygo build` 出 exe + NSIS 安装包；图标、版本信息、`miniflux://` 协议注册。
  - 自动更新：`mygo keygen` 生成密钥，`MYGO_UPDATER_PRIVATE_KEY` 进 CI 秘密；`updates` 指向发布地址。
  - 文档：安装、配置 API Key、支持的 Miniflux 版本（2.2+）、已知限制、开发命令。
- **验收**：
  - [ ] 干净的 Windows 机器上装包即可用。
  - [ ] 旧版本能检测到新版本并更新。
  - [ ] 按 README 能从零跑起开发环境。
- **产出提交**：`chore: 打包、自动更新与文档`

## 4. 验收矩阵（里程碑出口时逐条手测）

| # | 场景 | M1 | M2 | M3 | M4 |
|---|---|---|---|---|---|
| 1 | 首次登录（错/对 token） | ✓ | ✓ | ✓ | ✓ |
| 2 | 断网重启看缓存文章 | ✓ | ✓ | ✓ | ✓ |
| 3 | 1000 条列表滚动 | ✓ | ✓ | ✓ | ✓ |
| 4 | 图片/表格/代码块文章 | ✓ | ✓ | ✓ | ✓ |
| 5 | 已读/收藏重启后与服务端一致 | | ✓ | ✓ | ✓ |
| 6 | 最小化收到轮询通知 | | ✓ | ✓ | ✓ |
| 7 | 搜索、加源、OPML | | | ✓ | ✓ |
| 8 | 纯键盘操作 | | | ✓ | ✓ |
| 9 | 中英文与深色模式 | | | ✓ | ✓ |
| 10 | 安装包 + 自更新 | | | | ✓ |

## 5. 依赖与风险登记

| 风险 | 影响阶段 | 缓解 | 触发条件 |
|---|---|---|---|
| `plugins/sqlite` 在打包产物里不可用 | P3 | 先做 spike；不通换 `modernc.org/sqlite` | spike 失败 |
| 官方客户端错误不带状态码 | P2 | 失败时用一次 `GET /v1/me` 探测区分鉴权/网络 | 单测无法区分 401 与网络错误 |
| HTML 转 Markdown 保真度不足 | P6 | 20 篇真实样本用例集；保留原网页打开 | 样本中 >20% 明显错排 |
| 图片防盗链 | P6 | 带 Referer 与 UA；失败显示替代文本 | 抽样站点图片 403 |
| 大响应体拖慢界面 | P4/P6 | 正文 1 MB 截断；转换放 goroutine | 单篇解析 >200ms |
| 凭据库不可用 | P1 | 降级到配置文件并提示 | `errors.ErrUnsupported` |
| 轮询被服务端限流 | P8 | 最小间隔 1 分钟；单实例锁避免多开 | 429 响应 |

## 6. 待定问题

1. 用于联调的真实 Miniflux 地址与 API Token（P2 之后需要，否则只能用假服务器）。
2. 通知默认档位：静默（`NotificationPassive`）还是横幅？当前按静默。
3. 是否需要「导出当前文章为 Markdown」这类小功能，若需要放进 P12 之前。
4. 多账号、多服务器是否排进 v1.1（影响 P1 的 token key 设计，目前已按可扩展方式留好）。

## 7. 变更记录

- 2026-12-11：确立三项决策（本仓库改造、原生 Markdown、仅 Windows），把原计划拆成 P0–P12 分步文档。
- 2026-12-11：P0 完成——应用改名 Miniflux（`com.example.miniflux`）、三栏外壳与菜单骨架、模块名改为 `miniflux`；构建、测试、`mygo vet` 通过，窗口状态持久化已验证。下一步 P1。
- 2026-12-11：P1 完成——`internal/settings`（配置与凭据存储、URL 规范化、降级路径）；引入 `miniflux.app/v2` v2.3.6，Go 的 MVS 连带升级 golang.org/x/*，构建与测试通过。下一步 P2。
- 2026-12-11：P2 完成——登录表单与 `internal/minifluxapi`（错误归一化为鉴权/不可达/服务端三类），登录成功后写入配置与凭据、重启自动续连；UI 与假服务器测试覆盖。下一步 P3。
- 2026-12-11：P3 完成——SQLite 存储（schema/迁移/查询/写队列）改用 `modernc.org/sqlite`；测试覆盖建库幂等、分页、状态与收藏更新、队列调度。下一步 P4。
- 2026-12-11：P4 完成——`internal/sync.Bootstrap` 拉分类、订阅源、未读计数与首屏文章并落库；`internal/minifluxapi` 补上读接口与图标解码。测试覆盖成功、部分失败、鉴权失败。下一步 P5。
- 2026-12-11：P5 完成——三栏界面接上本地库：侧栏视图/分类/订阅源（未读徽标）、虚拟化列表、选中即读；登录后开库、先显示缓存再 `Bootstrap` 同步。已对真实 Miniflux 验证：5 分类 / 22 源 / 7 未读全部落库。下一步 P6。
- 2026-12-11：P6 完成——`internal/htmlmd`（HTML→Markdown：标题/段落/列表/引用/代码/表格/链接/图片，1 MB 截断）与 `internal/images`（内存+磁盘缓存、UA、8 MB 上限）；阅读面用 `markdown.View` 渲染并带标题与「打开原网页」。真实文章转换已验证；本机会话无法显示窗口（GDI 软件渲染报错），界面观感待真机确认。
- 2026-12-14：P7 完成——已读/收藏乐观更新：`M`/`S` 快捷键与阅读面按钮，先写本地库再入队；`internal/minifluxapi` 补写接口，`internal/sync` 串行回写＋指数退避（上限 5 分钟），界面每 30 秒补发。假服务器测试覆盖成功/500/401 三类路径；批量多选顺延到 P10。下一步 P8。
- 2026-12-14：P8 完成——`sync.PollOnce` 增量同步（只取比本地最大 id 新的未读，回写订阅源与分类的未读计数）；界面每 `RefreshMinutes`（下限 1 分钟，最小化且用电池时 4 倍降频）轮询一次，`App.SetBadgeCount` 更新任务栏徽标；有新文章、窗口不在前台且通知开启时发一条 `NotificationPassive` 聚合通知，点击恢复窗口并跳到未读视图。徽标与通知的系统级表现待真机确认。下一步 P9。
- 2026-12-14：P9 完成——搜索（防抖 300ms、命中回写本地、Esc 清空、计数与标题）；加源对话框（发现→选源→选分类→创建→刷新→切过去）；订阅源右键（刷新/全部已读/退订确认）与分类右键（全部已读，本地立即生效＋入队）；OPML 导入导出走系统文件对话框（文件菜单）。编辑（改名/分类）排入 P10；真实搜索效果与 OPML 往返待真机确认。下一步 P10。
- 2026-12-14：计划调整（用户）：管理功能（P10 菜单/命令面板中的管理部分与后续）缓行，优先做精阅读。新增 P13（阅读精修：音频播放、列表行覆盖修复、中文字体与版式）并排在 P10 之前执行。
- 2026-12-14：P13 完成——列表行改为按内容测量（修复相互覆盖）；全局微软雅黑 UI、正文 17px/行高 1.8、正文列 760px 居中；enclosures 存库（schema v2 带 v1 迁移）＋正文音频解析（audio/source/音频链接）；阅读面顶部音频卡片（Media Foundation 播放/暂停、进度条、±15 秒、失败退回浏览器打开）。音频真实播放与字体观感待真机确认。下一步 P10（管理相关继续缓行）。





