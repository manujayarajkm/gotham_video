# Nox Player

A frameless, glassmorphic Windows desktop video player built with **Wails v3** (`CGO_ENABLED=0`), **Go**, **React 19**, **TypeScript**, **Tailwind CSS v4**, and **libmpv** (`github.com/gen2brain/go-mpv` in purego `nocgo` mode).

## Features

- **Hardware-Accelerated Video (`libmpv`):** Renders via `vo=gpu` (`gpu-api=d3d11`, `hwdec=auto-safe`) into a borderless Win32 `HWND` (`NoxVideoSurface`) positioned directly behind a transparent WebView2 HUD.
- **Dark Glass UI:** Frameless transparent window with auto-hiding `TitleBar` and floating `PlayerHUD` (2.5s mouse-inactivity fade), Always-On-Top pin toggle, and Mini Picture-in-Picture mode (`420×240`).
- **Playback Controls & Tracks:** Timeline scrubber with buffered indicator, hover timestamp/chapter tooltips, MKV/MP4 chapter markers, `0.5x–2.0x` playback speed, scroll-wheel volume (`0–150%`), embedded audio/subtitle switching, external `.srt/.ass/.ssa/.vtt` loader, and `±0.1s` subtitle sync delay.
- **Media Library & Smart Queue:** Slide-over `LibraryDrawer` with **Queue**, **Folders**, **Playlists**, and **Resume Watching** (`%AppData%/NoxPlayer/library.json`, auto-clearing once >95% watched), natural alphanumeric episode ordering, drag-and-drop files/folders, and `/thumb/<hash>.jpg` offscreen thumbnail caching.
- **Windows Explorer Integration:** NSIS installer adds a **"Play with Nox Player"** right-click context menu entry for `.mp4`, `.mkv`, `.avi`, `.flv`, `.webm`, `.mov`, `.wmv`, `.m4v`, `.ts`, and `.3gp`.

## Keyboard & Mouse Shortcuts

| Shortcut | Action |
| --- | --- |
| `Space` | Play / Pause |
| `Left` / `Right` | Seek `-5s` / `+5s` |
| `Up` / `Down` | Volume `+5` / `-5` (or scroll wheel on volume) |
| `F` / Double-Click | Toggle Fullscreen |
| `Esc` | Exit Fullscreen |
| `S` | Cycle Subtitles |
| `M` | Mute / Unmute |

## Prerequisites

- **Go 1.26+** (`CGO_ENABLED=0`)
- **Node.js 20+** & **npm**
- **Wails v3 CLI** (`v3.1.0+`)
- **`libmpv-2.dll`** (Windows x64): Place `libmpv-2.dll` in `build/windows/libmpv-2.dll` (or `noxplayer/libmpv-2.dll`); the Taskfile copies it into `bin/` during `dev` and `windows:package` builds.
- **NSIS (`makensis`)** (optional, for building the Windows installer via `windows:package`).

## Development & Packaging

```powershell
# Run in development mode (copies libmpv-2.dll, starts Vite + Wails v3)
wails3 task dev

# Build production Windows binary and NSIS installer
wails3 task windows:package
```
