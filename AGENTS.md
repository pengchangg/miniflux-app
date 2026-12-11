# AGENTS.md

Guidance for AI coding agents in this repository: a MyGo desktop app (Go, native UI, no web frontend) created with `mygo init`. It pins MyGo `1.0.0-beta.11` and Go `1.27.5`; when this file and the pinned toolchain disagree, `go tool mygo ...` wins.

## Commands

- `go tool mygo skills` lists the MyGo guides matching the pinned version; `go tool mygo skills get maintenance` prints one (`automation`, `maintenance`, `native-modules`). Read the guide the task needs instead of relying on memory.
- `go test ./...` runs `main_test.go`, which drives the view through `ui.NewTester` (click, type, `Advance` instead of sleeping) and checks `tt.Untracked()` stays empty.
- `go tool mygo vet .` checks the native UI for signal reads outside bindings and elements made outside views. Run it after any UI change.
- `go tool mygo dev` builds and launches the dev app at `.mygo/dev/windows-amd64/my-app-go Dev.exe` with live reload: Go, `mygo.json`, icon and resource changes rebuild and relaunch. `-web` serves the same native UI as wasm in a browser.
- `go tool mygo build` writes the production app to `build/` (on Windows an exe plus an NSIS `-setup-` installer; `-skip-installer` omits it).
- `go tool mygo migrate-ui .` previews a MyGo upgrade; `-write` applies it and leaves `// TODO(mygo 1.0)` comments to work through.

## Sandboxed sessions

- Go's build cache lives outside the workspace and is denied under a workspace-write sandbox, so set it first: `$env:GOCACHE = Join-Path $env:TEMP 'gocache'`.
- `.mygo/` was created before the sandbox grant and is not writable in a confined session, so `mygo dev` fails to write its dev app. Delete `.mygo/` so it is recreated with inherited permissions, or run that one command with full access.

## Layout

- `main.go` is the whole app: `app` holds the window's state in signals, `newApp` makes it, `view` builds the interface once as the window opens, `main` configures the window and runs the app.
- `mygo.json` is the app identity and build config: name `my-app-go`, identifier `com.example.myappgo`, version `0.1.0`, `out` `build`, iOS 17 and Android 26 minimums.
- `resources/icon.png` is the app icon; files there ship inside the app.
- `.agents/skills/mygo-skills/` points agents at the CLI's guidance; `go tool mygo install-skills` refreshes it.
- `.mygo/` and `build/` are generated (see `.gitignore`); never edit or commit them. This directory is not a Git repository, so do not run `git`.

## MyGo conventions

- Elements are made only while a view or component function runs. Making one in a handler, goroutine, `init` or package variable panics; change a signal and let `ui.Show`, `ui.For` or `ui.Dynamic` make it.
- State lives in signals: `ui.NewSignal` for comparable values, `ui.NewSignalFunc(v, equal)` for slices, maps and structs holding them, `ui.NewMemo` for derived values. Write signals in handlers, never while a binding runs.
- A signal read in a component body outside a property function is read once and never updates. Hand the property the signal or a function: `ui.Textf("%d", a.count)`, `ui.Text(func() string { ... })`, `s.Width(w)`, `.Disabled(func() bool { ... })`.
- Plain `if` and `for` decide once; structure that changes is `ui.Show`, `ui.For` and `ui.Dynamic` (keep `Dynamic` small). `For` keys come from the item, never a constant.
- Style with package `style` imported as `s`: bundles made once at package level with `s.Of(...)` (later attributes win, so a call-site `.Style(...)` overrides), spacing from `s.Padding`/`s.Gap`, colors from `s.Palette`.
- Keep slow work off the main thread: take `c := ui.Current()` before starting a goroutine and change signals through `c.Post(func() { ... })`, never directly from the goroutine.
- Interactive states are attributes (`s.Hover`, `s.Pressed`, `s.Focused`, `s.Disabled`) rather than handlers that rewrite styles.
