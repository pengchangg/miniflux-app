# AGENTS.md

Guidance for AI coding agents in this repository: **Miniflux**, a native desktop client for [Miniflux](https://miniflux.app) built with MyGo (Go, native UI, no web frontend). It pins MyGo `1.0.0-beta.11` and Go `1.27.5`; when this file and the pinned toolchain disagree, `go tool mygo ...` wins.

The product plan is [docs/miniflux-client-plan.md](docs/miniflux-client-plan.md): stages P0–P12, each one commit, with checklists. Work one stage at a time.

## Commands

- `go tool mygo skills` lists the MyGo guides matching the pinned version; `go tool mygo skills get maintenance` prints one (`automation`, `maintenance`, `native-modules`). Read the guide a task needs instead of relying on memory, and read the widget's source in the module for exact API.
- `go test ./...` runs the view tests in `main_test.go`, which drive the view through `ui.NewTester` and check `tt.Untracked()` stays empty.
- `go tool mygo vet .` checks the native UI for signal reads outside bindings and elements made outside views. Run it after any UI change.
- `go tool mygo build -skip-installer` writes `build/windows-amd64/Miniflux.exe`; run it to see the app.
- `go tool mygo dev` is the live-reload loop, but it fails in this checkout: `.mygo/` was created before the sandbox grant and its dev exe cannot be rewritten. Delete `.mygo/` outside the agent session (or after a reboot) to restore it; until then build and run as above.

## Sandboxed sessions

- Go's build cache lives outside the workspace and is denied under a workspace-write sandbox, so set it first: `$env:GOCACHE = Join-Path $env:TEMP 'gocache'`.
- A GUI app started by a command is killed with that command. To keep the window open, launch it from a background job that waits on `Get-Process`.
- Files created before the sandbox grant (some files from `mygo init`, `.gitignore`, `.mygo/`) can be read but not rewritten in place: writing them fails with `ReplaceFileW EIO (Win32 1175)` or `Access is denied`. Delete such a file first, then write it anew.

## Layout

- `main.go` is the window and its state: `app` holds every signal (login, the local copy, the panes), `open` opens the SQLite file and starts `sync.Bootstrap`, `reload`/`reloadEntries`/`loadCurrent` query it, `resume` connects with the stored token at startup, `menu` builds the application menu, `main` sets it up.
- `ui.go` holds the sizes and looks the window shares: `sideWidth`, `listWidth`, `listRowH` and the text styles, plus `placeholder` for panes a later stage fills.
- `view_shell.go`, `view_sidebar.go`, `view_entries.go` are the three panes: the sidebar of views/categories/feeds (`ui.Sidebar`, badges for unread), the virtualized entry list (`ui.List`, one row per entry with a dot, the title, its feed and age), and the reader, which shows the selected entry (`app.current`).
- `view_reader.go` is the reading pane: the header (title; feed, age and state; mark read, star, open original) and the entry's audio on top of a `markdown.View` of the converted text, in a column no wider than 760 DIPs, centred. `mdOptions` sets the Chinese reading theme (`readFont`, 17 DIP, line height 1.8), the image loader (`internal/images`) and links to the browser.
- `view_audio.go` plays what an article carries: `audioURLs` merges the entry's stored enclosures with the audio its HTML points at (`htmlmd.AudioSources`), `playerFor` opens each once with the system's media framework (`ui/video`, Media Foundation on Windows) and `closePlayers` frees those of the entry that closed, and `audioPlayer` is the card: play or pause, progress, times, ±15 seconds, or open in the browser when the system would not open it.
- `view_actions.go` is what the `M` and `S` keys and the reader buttons do: `toggleRead` and `toggleStarred` change the selected entry in the copy at once and queue the change for the server; `flush` sends the queue off the main thread, `startFlusher` retries it every 30 seconds.
- `poller.go` is the background update: `startPoller` asks `sync.PollOnce` every `RefreshMinutes` (every fourth tick when the window is minimised on battery), `handlePoll` refreshes the sidebar counts, sets the taskbar badge (`App.SetBadgeCount`) and, for new entries while the window is not in the foreground, one quiet notification whose click restores the window on the unread view. The `badge`, `notify`, `active` and `quiet` hooks on `app` are where those live, and what tests replace.
- `view_toolbar.go` is the list's search row: the field, a 300 ms pause before the server is asked (`sync.Search`, whose hits are kept in the copy), Esc back to the plain view, and the manual `refreshAll`.
- `view_addfeed.go` is the add-subscription dialog: a page address, the feeds `Discover` found behind it, a category, and Add (`sync.AddFeed`, which subscribes, fetches once and switches the sidebar to the new feed).
- `view_manage.go` holds the sidebar's right-click work: refreshing one feed, marking a feed or category read (local at once, queued for the server), and deleting a feed after a native confirm; the OPML export and import go through the system's file dialogs.
- `internal/htmlmd` converts an entry's HTML to Markdown for `markdown.View`: headings, paragraphs, lists, quotes, code, links, images and tables, with the entry's URL resolving relative ones and 1 MB of input; `audio.go` pulls the audio out of the same HTML (`AudioSources`: audio elements, their sources, links that end like audio).
- `internal/images` caches article pictures: decoded in memory, bytes on disk under `PathCache/images`, `User-Agent` set, 8 MB limit.
- `view_onboarding.go` is the login form: `onboarding` draws the two fields, `connect` checks them off the main thread and saves, `resume` connects with the stored token as the window opens, `hint` maps the API errors to what the form says.
- `internal/minifluxapi` wraps the official client: `New` builds it with the app's transport, `Me` checks the token, `read.go` fetches categories, feeds, entries, counters and icons, `write.go` sends the changes back (`UpdateEntries`, `UpdateEntriesStarred`, `MarkFeedAsRead`, `MarkCategoryAsRead`), `manage.go` runs the subscriptions (`Discover`, `CreateFeed`, `RefreshFeed`, `DeleteFeed`, `ExportOPML`, `ImportOPML`), and its errors are `ErrUnauthorized`, `ErrUnreachable` and `ErrServer` (the wrapper probes `/v1/me` once to tell them apart).
- `internal/store` is the offline copy: `Open` creates or migrates the SQLite file (pure Go `modernc.org/sqlite`, no cgo and no runtime download — the MyGo `plugins/sqlite` needs a downloaded native module, which this machine cannot fetch), then `ReplaceCategories`, `ReplaceFeeds`, `UpsertEntries`, `Entries(Filter)`, `Entry`, `SetStatus`, `SetStarred`, `SetContent`, `UnreadCount`, `MaxEntryID`, `UpdateCounters` (what the poller writes back), `MarkFeedRead`/`MarkCategoryRead`/`DropFeed` (what the sidebar's menus do locally), entries' `Enclosures` (schema v2, migrated from v1), and the `outbox` queue (`Enqueue`, `NextOutbox`, `DoneOutbox`, `RetryOutbox`).
- `internal/sync` fills that store from the server: `Bootstrap(ctx, client, store, pageSize)` writes the categories, the feeds with their unread counters, and the first page of unread entries, and returns how many of each. It leaves what it already wrote when a later call fails. `actions.go` is the other direction: `SetStatus`/`SetStarred`/`MarkFeedRead`/`MarkCategoryRead` change the copy and queue the change, and `Flush` sends the queue oldest-first with exponential backoff on failure. `poller.go` is the incremental fetch: `PollOnce` pulls only unread entries newer than the copy's newest, and rewrites the unread counts of every feed and category. `manage.go` is the daily management: `Search` (server search, hits kept in the copy), `RefreshAll`, `SyncFeed`, `RefreshFeedNow`, `AddFeed` (subscribe, fetch once, copy) and `DeleteFeed` (server, then the copy).
- `internal/settings` keeps `config.json` in `mygo.App.Path(mygo.PathUserData)` and the API token in `mygo.Secrets` (a file beside the config where the system has no credential store): `Load`, `(Config).Save`, `NormalizeServer`, `Token`, `SetToken`, `ClearToken`.
- `mygo.json` is the app identity and build config: name `Miniflux`, identifier `com.example.miniflux`, version `0.1.0`, `out` `build`.
- `resources/icon.png` is the app icon; files there ship inside the app.
- `.agents/skills/mygo-skills/` points agents at the CLI's guidance; `go tool mygo install-skills` refreshes it.
- `.mygo/` and `build/` are generated (see `.gitignore`); never edit or commit them.

## MyGo conventions

- Elements are made only while a view or component function runs. Making one in a handler, goroutine, `init` or package variable panics; change a signal and let `ui.Show`, `ui.For` or `ui.Dynamic` make it.
- State lives in signals: `ui.NewSignal` for comparable values, `ui.NewSignalFunc(v, equal)` for slices, maps and structs holding them, `ui.NewMemo` for derived values. Write signals in handlers, never while a binding runs.
- A signal read in a component body outside a property function is read once and never updates. Hand the property the signal or a function: `ui.Textf("%d", a.count)`, `ui.Text(func() string { ... })`, `s.Width(w)`, `.Disabled(func() bool { ... })`.
- Plain `if` and `for` decide once; structure that changes is `ui.Show`, `ui.For` and `ui.Dynamic` (keep `Dynamic` small). `For` keys come from the item, never a constant.
- Style with package `style` imported as `s`: bundles made once at package level with `s.Of(...)` (later attributes win, so a call-site `.Style(...)` overrides), spacing from `s.Padding`/`s.Gap`, colors from `s.Palette`.
- Keep slow work off the main thread: take `c := ui.Current()` before starting a goroutine and change signals through `c.Post(func() { ... })`, never directly from the goroutine.
- Interactive states are attributes (`s.Hover`, `s.Pressed`, `s.Focused`, `s.Disabled`) rather than handlers that rewrite styles.

## Git

- One stage, one commit: `feat|fix|docs|chore: 摘要`, with the stage name in the body.
- Commit only the files of the stage; do not commit `build/`, `.mygo/` or `*.exe`.
- Tick the stage's checkboxes in `docs/miniflux-client-plan.md` in the same commit.
