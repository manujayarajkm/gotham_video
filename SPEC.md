# Windows Glass Video Player — Architecture & Design Spec
- **Stack:** Wails v3 (Go 1.26+), React 19, TypeScript, Tailwind CSS v4, `github.com/gen2brain/go-mpv` (`-tags nocgo`, `CGO_ENABLED=0`).
- **Target OS:** Windows 10/11 (`Frameless: true`, `BackgroundType: application.BackgroundTypeTransparent`).
- **Video Architecture:** Native `libmpv-2.dll` rendered onto a child Win32 `HWND` (`--wid=<hwnd>`) inside the main window, with the transparent WebView2 UI floating over it (`SetWindowPos` Z-order sync on move/resize).
- **Visual Style (Stellio-inspired Dark Glass):** Deep obsidian frosted glass (`rgba(10, 12, 18, 0.72)`), `backdrop-filter: blur(24px)`, 1px `rgba(255,255,255,0.09)` borders, auto-hiding HUD after 2.5s of mouse inactivity, ambient accent glow sampled from video thumbnails.
- **Wails v3 Windows Rules (CRITICAL):**
  - Never set `HiddenOnTaskbar: true` on frameless windows (breaks keyboard shortcuts via `WS_EX_NOACTIVATE`).
  - Pass a single JSON struct to `Events.Emit` (never multiple variadic args).
- **Token Rule:** Output ONLY newly created or modified files. Use concise edits for existing files. Never explain basic code.