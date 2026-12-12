package main

import (
	"embed"
	"log"
	"os"
	"sync"

	"noxplayer/internal/library"
	"noxplayer/internal/player"
	win32surface "noxplayer/internal/window"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

// WindowStateEvent is emitted as a single JSON struct whenever window state changes.
type WindowStateEvent struct {
	IsMaximised  bool `json:"isMaximised"`
	IsFullscreen bool `json:"isFullscreen"`
}

func init() {
	application.RegisterEvent[WindowStateEvent]("window:state")
	application.RegisterEvent[player.PlayerState]("player:state")
	application.RegisterEvent[library.LibrarySnapshot]("library:updated")
	application.RegisterEvent[library.QueueState]("library:queue")
}

func main() {
	playerService := player.NewPlayerService(nil, nil)
	libraryService := library.NewLibraryService(nil, nil)

	app := application.New(application.Options{
		Name:        "noxplayer",
		Description: "Glassmorphic hardware-accelerated video player",
		Services: []application.Service{
			application.NewService(playerService),
			application.NewService(libraryService),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: libraryService.AssetMiddleware,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "NoxPlayer",
		Width:            1120,
		Height:           640,
		MinWidth:         720,
		MinHeight:        420,
		Frameless:        true,
		EnableFileDrop:   true,
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
			BackdropType:                      application.None,
			Theme:                             application.Dark,
		},
		URL: "/",
	})

	playerService.Bind(app, mainWindow)
	libraryService.Bind(app, mainWindow)

	playerService.SetHooks(
		libraryService.SaveProgress,
		func(path string) {
			libraryService.QueueFromFile(path)
		},
		func() {
			if next := libraryService.NextInQueue(); next != "" {
				if err := playerService.LoadFile(next); err != nil {
					log.Printf("auto-next load error: %v", err)
				}
			}
		},
	)

	var (
		surfaceMu sync.Mutex
		surface   *win32surface.VideoSurface
		initOnce  sync.Once
	)

	initSurface := func() {
		ptr := mainWindow.NativeWindow()
		if ptr == nil {
			return
		}
		parentHWND := uintptr(ptr)
		application.InvokeAsync(func() {
			s, err := win32surface.NewVideoSurface(parentHWND)
			if err != nil {
				log.Printf("video surface init error: %v", err)
				return
			}
			surfaceMu.Lock()
			surface = s
			surfaceMu.Unlock()
			s.SyncBounds()

			go func() {
				if err := playerService.InitEngine(s.HWND()); err != nil {
					log.Printf("mpv init error: %v", err)
					return
				}
				if len(os.Args) > 1 {
					if first, _ := libraryService.HandleDroppedPaths(os.Args[1:]); first != "" {
						if err := playerService.LoadFile(first); err != nil {
							log.Printf("cli file load error: %v", err)
						}
					}
				}
			}()
		})
	}

	syncVideoSurface := func() {
		surfaceMu.Lock()
		s := surface
		surfaceMu.Unlock()
		if s != nil {
			s.SyncBounds()
			return
		}
		initOnce.Do(func() {
			go initSurface()
		})
	}

	emitWindowState := func() {
		app.Event.Emit("window:state", WindowStateEvent{
			IsMaximised:  mainWindow.IsMaximised(),
			IsFullscreen: mainWindow.IsFullscreen(),
		})
	}

	// Attempt immediate creation if the native HWND is already available.
	if ptr := mainWindow.NativeWindow(); ptr != nil {
		syncVideoSurface()
	}

	for _, evt := range []events.WindowEventType{
		events.Common.WindowShow,
		events.Common.WindowHide,
		events.Common.WindowRuntimeReady,
		events.Common.WindowDidMove,
		events.Common.WindowDidResize,
		events.Common.WindowDPIChanged,
		events.Common.WindowMinimise,
		events.Common.WindowUnMinimise,
		events.Common.WindowMaximise,
		events.Common.WindowUnMaximise,
		events.Common.WindowRestore,
		events.Common.WindowFullscreen,
		events.Common.WindowUnFullscreen,
		events.Windows.WindowZOrderChanged,
	} {
		mainWindow.OnWindowEvent(evt, func(_ *application.WindowEvent) {
			syncVideoSurface()
			go emitWindowState()
		})
	}

	mainWindow.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		if len(files) == 0 {
			return
		}
		if first, _ := libraryService.HandleDroppedPaths(files); first != "" {
			if err := playerService.LoadFile(first); err != nil {
				log.Printf("dropped file load error: %v", err)
			}
		}
	})

	mainWindow.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		playerService.Close()

		surfaceMu.Lock()
		defer surfaceMu.Unlock()
		if surface != nil {
			surface.Close()
			surface = nil
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
