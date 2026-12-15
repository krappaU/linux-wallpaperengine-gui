# AGENTS.md

Guidance for AI coding agents working in this repository. Human-facing docs live in
`README.md` and `CONTRIBUTING.md`.

## What this is

A desktop GUI for [linux-wallpaperengine](https://github.com/Almamu/linux-wallpaperengine).
Two processes:

- **Go backend** (`src/backend/`): the long-running process. Owns config, spawns and
  kills `linux-wallpaperengine` processes, runs playlists, the system tray, fullscreen
  detection, and launches/restarts the Electron UI.
- **Electron + Svelte 5 frontend** (`src/frontend/`): the UI. It can be closed while
  wallpapers keep running in the backend.

They talk over a Unix socket at `$TMPDIR/linux-wallpaperengine-gui.sock` using
newline-delimited JSON (`{id, method, params}` → `{id, result|error}`, plus
server-pushed events `{method, params}` such as `log`).

## Layout

```
src/backend/
  main.go                     entry; app.ParseOptions() → app.NewApp().Run()
  internal/app/               wiring of services, startup, signal handling
  internal/api/server.go      socket server, event broadcast (BroadcastEvent)
  internal/api/handlers/      base.go dispatches method names → Handle* per domain
  internal/api/models/        Request / Response / Event types
  internal/config/            ~/.config/linux-wallpaperengine-gui/config.json, autostart
  internal/core/              domain services: wallpaper, playlist, filter, pause
  internal/platform/          OS integration: engine, process, display, fullscreen,
                              notification, gpumonitor, gpumem, staticwallpaper
  internal/ui/                electron launcher, tray (embeds icon.png)
  internal/i18n/locales/      GENERATED mirror of tray strings — do not hand-edit

src/frontend/
  main/                       Electron main process
    main.ts, preload.ts       preload exposes window.electronAPI via contextBridge
    socket-client.ts          client for the Go socket
    services/*Service.ts      ipcMain.handle(...) handlers; many forward to socketClient.send
  shared/                     types/constants shared by main and renderer
  svelte/                     renderer (Svelte 5, runes)
    core/                     stores, i18n, theme, utils
    core/i18n/locales/<lang>/ translation JSON, one file per namespace
    features/<area>/          home, logs, settings, wallpaper, workshop
    ui/                       reusable components and icons

utils/                        bun scripts: check, i18n-check, i18n-generate, versioning
```

## Commands

Package manager is **bun** (not npm/yarn/pnpm). Go module root is `src/backend`.

| Command | Purpose |
| :--- | :--- |
| `bun install` | Install JS deps |
| `bun run build:backend` | Build Go binary to `build/backend/` |
| `bun run dev` | Build backend and run it (it launches the UI) |
| `bun run dev:frontend` | Vite dev server only |
| `bun run build` | Backend + Vite + electron-builder `--dir` → `dist/linux-unpacked/` |
| `bun run check` | All checks (see below) — run before declaring work done |
| `bun run check:frontend` / `check:backend` | Subsets |
| `bun run i18n:generate` | Sync locale keys/files from `en` to other languages |
| `cd src/backend && go test ./...` | Go tests only |

`bun run check` runs svelte-check, `tsc`, i18n generate + check, `go vet`,
`golangci-lint`, and `go test`. Building the backend needs GTK3 and
libayatana-appindicator dev headers (systray uses cgo). If `golangci-lint` is not
installed, run it with
`cd src/backend && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run ./...`
(CI installs the latest version).

`makepkg` with the repo's `PKGBUILD` builds the package from the local working tree
(uncommitted changes included, ignored files excluded), not from a clone. Its `pkgver`
line is rewritten on every build: reset it to `r1.0000000` before committing.

## Adding a backend method end to end

1. Implement the logic in the relevant `internal/core/*` or `internal/platform/*` package.
2. Add the method name to the `switch` in `internal/api/handlers/base.go` and handle it
   in the matching `handlers/<domain>.go`. Unknown names return `unknown method`.
3. In `src/frontend/main/services/<domain>Service.ts`, add an `ipcMain.handle` that calls
   `socketClient.send("<method>", params)`.
4. Expose it in `src/frontend/main/preload.ts` (`createInvokeMethod("<channel>")`) and
   add its type in `src/frontend/svelte/vite-env.d.ts`.
5. Call it from the Svelte side.

Backend → UI push: `api.BroadcastEvent(method, params)`; the main process receives it in
`socketClient.onEvent` (`main.ts`) and forwards to the renderer.

## Wallpaper pause (GPU memory)

Wallpapers can be paused from the tray or automatically when VRAM is nearly full
(Settings → GPU Memory; `gpuMemoryPauseEnabled`, `gpuMemoryPauseThreshold`).

- Every engine started by `wallpaper.Service.ApplyWallpapers` gets `--screenshot` into
  `~/.cache/linux-wallpaperengine-gui/frames/` (`Frames()` lists them). The engine can
  only screenshot at startup, so that frame is the paused image.
- `core/pause` shows the frames through awww/swww (`platform/staticwallpaper`, background
  layer, below the engine), then kills the engines. Without awww/swww or a frame it
  freezes them with SIGSTOP instead. While paused, `ApplyWallpapers` starts nothing.
- Span screenshots are not saved as displayed: the engine writes the whole span view,
  scaled to each screen's size, once per screen. `cutSpan` stretches one copy back to
  the layout size (from `xrandr`) and cuts it per screen.
- `platform/gpumonitor` pauses at load ≥ threshold and resumes after 10 s below
  threshold − 10. Load is VRAM in use plus the wallpapers' own memory (from
  `/proc/<pid>/fdinfo`), recorded at pause time once the engines are stopped, so pausing
  cannot trigger a resume loop. It never ends a manual pause.
- A frozen engine ignores SIGTERM until continued; `process.Manager` sends SIGCONT after
  SIGTERM for that reason.

## Config

Config is a single JSON file. The Go struct is in `internal/config/types.go` with defaults
in `NewDefaultConfig()` (`config.go`); the TS shape is in `src/frontend/shared/types.ts`.
When adding a field, update both, give it a default, and keep JSON tag names in sync
(mostly camelCase; copy the existing tag style). Older configs without the field must still load.

## i18n

- English (`src/frontend/svelte/core/i18n/locales/en/`) is the source of truth. Add keys
  there only, then run `bun run i18n:generate`; other languages get the key with a
  `[NYT_LANG]` prefix. Do not invent translations unless asked.
- Tray strings are mirrored into `src/backend/internal/i18n/locales/` by the generator and
  embedded in the Go binary. Commit the regenerated files; never edit them directly.
- No hard-coded user-facing strings in components.

## Style

- TS/Svelte: Prettier config in `.prettierrc` — **tabs**, single quotes, no trailing
  commas, width 80. Match surrounding code where it differs.
- Svelte 5 runes (`$state`, `$derived`, `$props`). Component logic that grows large goes
  into a sibling `Component.svelte.ts` (existing pattern).
- Go: `gofmt`, must pass `go vet` and `golangci-lint`. Log through
  `internal/logger` (its output is streamed to the UI's Logs view), not `fmt`/`log`.
  Use descriptive receiver/variable names as the existing code does
  (`handler`, `application`, not `h`, `a`).
- Keep platform-specific code (X11/Wayland, GPU, `/proc`, external tools like `xrandr`,
  `xprop`, `killall`) inside `internal/platform/`.

## Git and branches

- `main` is the release branch; PRs go to **`dev`**. CI (`.github/workflows/build-check.yml`)
  runs on `dev` pushes and PRs.
- Version in `package.json` is managed by scripts in `utils/` and CI — don't bump it by hand.

## Things to leave alone

- `src/go/`, `src/go-build/`, `src/bun-cache/`, `src/bun-install/`, `src/electron-cache/`,
  `src/linux-wallpaperengine-gui/`, `pkg/` and `*.pkg.tar.zst` are local `makepkg`
  build artifacts (makepkg's build folder is the repo's own `src/`), not source. They are
  in `.gitignore` and excluded in `tsconfig.json`. Don't read, search, edit or commit
  them; exclude them from greps.
- `build/`, `dist/`, `node_modules/` are generated.

## Testing the running app

`linux-wallpaperengine` must be installed for wallpapers to actually render. Only one
backend instance can own the socket; stop an existing instance before starting another.
`bun run start` builds and launches with `--debug-mode`.
