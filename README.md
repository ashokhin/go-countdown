# go-countdown

[![CI](https://github.com/ashokhin/go-countdown/actions/workflows/ci.yml/badge.svg)](https://github.com/ashokhin/go-countdown/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ashokhin/go-countdown)](https://github.com/ashokhin/go-countdown/releases/latest)

A small desktop countdown-timer app: add a name and a target date/time,
watch it count down live (`Xday(s) Xhour(s) Xminute(s) Xsecond(s)`), soonest
timer first.

Built with [Wails](https://wails.io/) — a Go backend driving the OS's native
WebView (WebView2 on Windows, WebKitGTK on Linux, WKWebView on macOS), with
a plain HTML/CSS/JS frontend.

## Features

- Add / edit / delete timers, sorted soonest-first (timers due at the same
  moment keep a fixed order)
- Confirmation before delete, expired timers highlighted, long names cut
  with an ellipsis (full name on hover)
- System notification when a timer expires — once: a timer that expired
  while the app was closed is announced at the next launch, never again
- `−` / `+` zoom for the timer list (toolbar and dialogs keep their size);
  window size, maximised state and zoom are remembered between launches
- Keyboard: `Ctrl+N` adds a timer, `Ctrl` `+` / `−` / `0` zoom in / out /
  reset (`Cmd` on macOS), `Esc` closes the topmost dialog; dialogs keep
  focus inside them and hand it back when closed
- Single instance: launching the app again raises the window that is already
  running
- Update check at startup and every 10 minutes: a banner and a system
  notification announce new releases. On Windows, **Install** downloads the
  installer, verifies its SHA256 and updates in place
- Cross-platform build (Linux native, Windows cross-compiled with no extra
  toolchain), with a custom app icon embedded in both the running window and
  the built binary itself

## How it's wired

- **Go → JS**: `App`'s exported methods (`GetTimers`, `AddTimer`,
  `UpdateTimer`, `RemoveTimer`, `GetAppInfo` in
  [`internal/app/app.go`](internal/app/app.go)) are bound via
  `wails.Run(&options.App{Bind: ...})` and become callable from the frontend
  through generated bindings (`frontend/wailsjs/go/app/App.js`), each call
  resolving as a JS `Promise`.
- **Go → JS push**: `runtime.EventsEmit(ctx, "timers:updated", ...)` fires
  only when the timer list actually changes (add/edit/remove) — the frontend
  keeps its own `setInterval` to tick the displayed countdown locally from
  each timer's target timestamp, rather than polling the backend every
  second.
- **Local tick**: the frontend redraws just past every whole second, and
  only rewrites the cells whose text changed
  ([`timer-list.js`](frontend/src/timer-list.js)), so a focused or hovered
  row button is never rebuilt under the user.
- **Validation**: the backend trims names, caps them at 100 characters and
  rejects invalid dates, whatever the frontend sent.
- **Notifications**: `runtime.SendNotification` is a native OS call Go makes
  directly; the frontend has no way to trigger it itself. Each timer's
  `notified` mark is saved with it, so a notification fires once.
- **Single instance**: Wails' `SingleInstanceLock` (in [`main.go`](main.go))
  makes a second launch exit after telling the first one to restore and raise
  its window.
- **Updates**: the frontend calls `CheckForUpdate` at startup and every 10
  minutes; it asks the GitHub API for the latest release and sends one system
  notification per new version. A dismissed banner stays hidden until a newer
  version appears or the app restarts. Dev builds never report updates. On Windows, `InstallUpdate` downloads the release's
  `*-amd64-installer.exe`, checks it against the SHA256 digest GitHub
  reports for the asset (nothing is run on a mismatch, a foreign URL or a
  missing digest), starts it with `/S` and quits the app. The installer
  waits for the old exe to unlock, installs, and relaunches the app. Other
  platforms just get a link to the release page. See
  [`internal/app/update.go`](internal/app/update.go).

## Layout

```
go-countdown/
├── main.go               entry point: embeds frontend/dist + icon, wires window options
├── internal/app/           backend logic (not importable outside this module)
│   ├── app.go                 bound API (App struct) + notification ticker
│   ├── timer.go                  timer data model
│   ├── storage.go                   load/save timers (atomic, fsynced writes)
│   ├── update.go                      release check + Windows self-update
│   └── prefs.go                        window size/state persistence
├── assets/                               icon source (svg/png)
├── build/                                  Wails-managed platform resources (icons, manifests)
└── frontend/
    ├── index.html                           page markup
    └── src/
        ├── main.js                            UI logic, Go bindings, dialogs, shortcuts
        ├── timer-list.js                        keyed rendering of the timer table
        ├── countdown.js                         time-left breakdown, tick alignment
        ├── update-banner.js                       new-release banner
        ├── zoom.js                                  zoom limits and shortcuts
        └── style.css                            styling (light/dark, timer-list zoom)
```

`main.go` stays a thin entrypoint — it owns the `go:embed` directives (which
can only reach files in their own directory tree, so `frontend/` and
`assets/` have to stay root-adjacent to it) and the `wails.Run` wiring; all
actual behavior lives in `internal/app`, bound into the frontend as
`backend := app.New()` → `Bind: []interface{}{backend}`.

## Build & run

Requires Go 1.27+, Node.js/npm, the [Wails CLI](https://wails.io/docs/gettingstarted/installation),
and on Linux the `webkit2gtk-4.1` dev package. Windows cross-builds need no
extra toolchain — Wails talks to WebView2 via pure-Go syscalls.

```sh
make           # -> bin/go-countdown and bin/countdown.exe (both platforms)
make build-linux   # Linux only
make build-windows # Windows only
make build-installer # Windows per-user installer (needs makensis, e.g. apt install nsis)
make build-deb        # Debian/Ubuntu package (needs nfpm)
make run            # build + launch
make test            # Go (with -race) and frontend tests
make vet             # go vet, staticcheck, golangci-lint (Linux + Windows files)
```

For hot-reload frontend development: `wails dev` (Vite dev server with fast
reload, plus a browser-devtools bridge at http://localhost:34115).

Timers are saved to `$XDG_CONFIG_HOME/wails-timer/events.json` (or the OS
equivalent via `os.UserConfigDir`). If that file can't be parsed at
startup, it is moved aside to `events.json.corrupt-<timestamp>` rather than
overwritten by the next save, so its timers can be recovered by hand.

## Installing on Linux

Download `go-countdown-linux-amd64.deb` from the latest release and install
it (`sudo apt install ./go-countdown-linux-amd64.deb`); apt pulls in the
`webkit2gtk-4.1` and GTK3 runtime libraries and the app appears in the
application menu. Other distros can run the plain `go-countdown-linux-amd64`
binary, given those libraries are installed. The in-app update banner only
links to the release page on Linux — updating is up to the package manager.

## Versioning & releases

The version shown in the app's About dialog comes from the nearest git tag
(`git describe --tags --always --dirty`), injected at link time by the
Makefile — see `VERSION`/`LDFLAGS` there and `Version` in
[`internal/app/info.go`](internal/app/info.go). A build from a commit with
no tag yet, or outside a git checkout entirely, falls back to `dev`.

Pushing a `vX.Y.Z` tag triggers [`release.yml`](.github/workflows/release.yml),
which builds the Linux binary, a `.deb` package, and the Windows installer
(`go-countdown-windows-amd64-installer.exe`, the only Windows asset) and
publishes them as a GitHub Release. Each asset is built by its own job and
attached as soon as it is ready. The release becomes "latest" (and so visible
to the in-app update check) only once the Windows installer is attached. If a
job fails, "Re-run failed jobs" adds the missing asset:

```sh
git tag v1.1.0
git push origin v1.1.0
```

The installer is per-user (`%LOCALAPPDATA%\Programs\Countdown Timers`, no UAC
prompt) and is stamped with the tag's `X.Y.Z`. Run by hand it shows the usual
wizard; the in-app updater runs it silently (`/S`) and it relaunches the app
afterwards. The uninstaller has an "Also delete my saved timers and
settings" checkbox (`%AppData%\wails-timer`), unchecked by default. In-app updates need the installer to be attached to the release,
so keep that asset name when changing the release workflow.

[`ci.yml`](.github/workflows/ci.yml) checks `gofmt`, runs `go vet`,
`staticcheck` and `golangci-lint` (for Linux and, for the Windows-only
files, Windows), `go test -race` and the frontend tests on every push and
pull request against `main`.

`make vet` needs the two linters locally, built with a Go at least as new
as `go.mod`'s — a prebuilt binary from an older Go refuses to run. Install
the versions CI pins:

```sh
go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
```

## License

[MIT](LICENSE)
