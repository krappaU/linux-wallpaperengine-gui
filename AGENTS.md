# AGENTS.md

Guidance for AI coding agents working in this repository.

This is a fork of [AzPepoze/linux-wallpaperengine-gui](https://github.com/AzPepoze/linux-wallpaperengine-gui).
Read `CLAUDE.md` first: upstream keeps its rules for layout, builds, checks, translations
and code style there and in `docs/`. This file only covers what the fork adds, so that
syncing with upstream stays easy. Keep fork changes small and out of upstream's docs
where possible.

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

The settings are in `src/frontend/qml/Features/Settings/GpuMemorySettings.qml`. Both keys
are in `uiOnlySettingKeys` (`App/Main.qml`) because the monitor reads the config itself:
saving them must not re-apply wallpapers, which would run the user's change hook.

## Arch package

`makepkg` in the repo root builds `linux-wallpaperengine-gui-krappau-git` from the local
working tree (uncommitted changes included), not from a clone.
Build and install steps come from upstream's `packaging/arch/steps.sh`. It conflicts with
the original packages because they install to the same paths.

- The `pkgver` line is rewritten on every build: reset it to `r1.0000000` before committing.
- `pkg/` and `*.pkg.tar.zst` are makepkg output. `src/linux-wallpaperengine-gui/`,
  `src/go*/`, `src/bun-*/` and `src/electron-cache/` are left over from older builds.
  All are ignored by git: don't read, search or edit them.
- Never run `makepkg` here with `-c` or `-C`: its build folder is the repo's own `src/`,
  which those options delete.

## Git

- `main` is this fork's main branch. Upstream's rule about pull requests into `dev`
  applies to pull requests sent upstream.
- To sync, merge `upstream/main` on a separate branch. Don't push upstream's `v*` tags to
  the fork: they start the release workflow.
