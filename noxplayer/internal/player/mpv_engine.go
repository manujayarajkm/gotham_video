package player

import (
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gen2brain/go-mpv"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const stateEmitInterval = 66 * time.Millisecond // ~15 Hz

// TrackInfo describes a media stream (video, audio, or subtitle) reported by libmpv.
type TrackInfo struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Lang     string `json:"lang"`
	Codec    string `json:"codec"`
	Selected bool   `json:"selected"`
	External bool   `json:"external"`
}

// ChapterInfo describes a chapter marker in MKV/MP4 media.
type ChapterInfo struct {
	Title string  `json:"title"`
	Time  float64 `json:"time"`
}

// PlayerState is the single JSON struct emitted to the frontend via Events.Emit.
type PlayerState struct {
	Loaded        bool          `json:"loaded"`
	FilePath      string        `json:"filePath"`
	MediaTitle    string        `json:"mediaTitle"`
	Paused        bool          `json:"paused"`
	Muted         bool          `json:"muted"`
	TimePos       float64       `json:"timePos"`
	Duration      float64       `json:"duration"`
	CacheDuration float64       `json:"cacheDuration"`
	Volume        float64       `json:"volume"`
	Speed         float64       `json:"speed"`
	SubDelay      float64       `json:"subDelay"`
	VideoWidth    int64         `json:"videoWidth"`
	VideoHeight   int64         `json:"videoHeight"`
	VideoCodec    string        `json:"videoCodec"`
	Tracks        []TrackInfo   `json:"tracks"`
	Chapters      []ChapterInfo `json:"chapters"`
}

// MpvEngine manages the libmpv instance, property observations, and throttled state emission.
type MpvEngine struct {
	mu           sync.RWMutex
	m            *mpv.Mpv
	state        PlayerState
	onState      func(PlayerState)
	onProgress   func(path string, pos, dur float64, force bool)
	onFileLoaded func(path string)
	onEOF        func()
	stopCh       chan struct{}
	doneCh       chan struct{}
	initOnce     sync.Once
	closed       bool
}

// NewMpvEngine creates an uninitialized MpvEngine with default state.
func NewMpvEngine(onState func(PlayerState)) *MpvEngine {
	return &MpvEngine{
		onState: onState,
		state: PlayerState{
			Volume:   100,
			Speed:    1.0,
			Paused:   true,
			Tracks:   []TrackInfo{},
			Chapters: []ChapterInfo{},
		},
	}
}

// Init initializes libmpv attached to the given child Win32 HWND (--wid)
// and starts the background event/property observation loop.
func (e *MpvEngine) Init(hwnd uintptr) error {
	if hwnd == 0 {
		return fmt.Errorf("cannot initialize mpv: child HWND is zero")
	}

	var initErr error
	e.initOnce.Do(func() {
		mpv.SetLocale(mpv.LCNumeric, "C")

		m := mpv.New()
		if m == nil {
			initErr = fmt.Errorf("mpv.New returned nil")
			return
		}

		opts := [][2]string{
			{"wid", strconv.FormatUint(uint64(hwnd), 10)},
			{"hwdec", "auto-safe"},
			{"vo", "gpu"},
			{"gpu-api", "d3d11"},
			{"keep-open", "yes"},
			{"sub-auto", "fuzzy"},
			{"osc", "no"},
		}
		for _, opt := range opts {
			if err := m.SetOptionString(opt[0], opt[1]); err != nil {
				m.TerminateDestroy()
				initErr = fmt.Errorf("mpv option %s=%s: %w", opt[0], opt[1], err)
				return
			}
		}

		if err := m.Initialize(); err != nil {
			m.TerminateDestroy()
			initErr = fmt.Errorf("mpv.Initialize: %w", err)
			return
		}

		observed := []struct {
			name   string
			format mpv.Format
		}{
			{"time-pos", mpv.FormatDouble},
			{"duration", mpv.FormatDouble},
			{"demuxer-cache-duration", mpv.FormatDouble},
			{"pause", mpv.FormatFlag},
			{"mute", mpv.FormatFlag},
			{"volume", mpv.FormatDouble},
			{"speed", mpv.FormatDouble},
			{"sub-delay", mpv.FormatDouble},
			{"width", mpv.FormatInt64},
			{"height", mpv.FormatInt64},
			{"video-codec", mpv.FormatString},
			{"track-list", mpv.FormatNode},
			{"chapter-list", mpv.FormatNode},
			{"media-title", mpv.FormatString},
		}
		for i, prop := range observed {
			if err := m.ObserveProperty(uint64(i+1), prop.name, prop.format); err != nil {
				m.TerminateDestroy()
				initErr = fmt.Errorf("mpv observe %s: %w", prop.name, err)
				return
			}
		}

		e.mu.Lock()
		e.m = m
		e.stopCh = make(chan struct{})
		e.doneCh = make(chan struct{})
		e.mu.Unlock()

		go e.eventLoop(m, e.stopCh, e.doneCh)
	})

	return initErr
}

func (e *MpvEngine) eventLoop(m *mpv.Mpv, stopCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)

	ticker := time.NewTicker(stateEmitInterval)
	defer ticker.Stop()

	dirty := false
	emitNow := func() {
		if e.onState == nil {
			dirty = false
			return
		}
		e.mu.RLock()
		snapshot := e.state
		snapshot.Tracks = append([]TrackInfo(nil), e.state.Tracks...)
		snapshot.Chapters = append([]ChapterInfo(nil), e.state.Chapters...)
		e.mu.RUnlock()
		e.onState(snapshot)
		dirty = false
	}

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			if dirty {
				emitNow()
			}
		default:
			ev := m.WaitEvent(0.04)
			if ev == nil || ev.EventID == mpv.EventNone {
				continue
			}

			switch ev.EventID {
			case mpv.EventShutdown:
				return
			case mpv.EventFileLoaded:
				title := m.GetPropertyString("media-title")
				e.mu.Lock()
				e.state.Loaded = true
				filePath := e.state.FilePath
				if title != "" {
					e.state.MediaTitle = title
				} else if filePath != "" {
					e.state.MediaTitle = filepath.Base(filePath)
				}
				onLoaded := e.onFileLoaded
				e.mu.Unlock()
				if onLoaded != nil && filePath != "" {
					go onLoaded(filePath)
				}
				dirty = true
				emitNow()
			case mpv.EventEnd:
				end := ev.EndFile()
				if end.Reason == mpv.EndFileEOF || end.Reason == mpv.EndFileStop || end.Reason == mpv.EndFileError {
					e.mu.Lock()
					e.state.Paused = true
					filePath := e.state.FilePath
					pos := e.state.TimePos
					dur := e.state.Duration
					onProg := e.onProgress
					onEOF := e.onEOF
					e.mu.Unlock()
					if onProg != nil && filePath != "" {
						if end.Reason == mpv.EndFileEOF && dur > 0 {
							onProg(filePath, dur, dur, true)
						} else {
							onProg(filePath, pos, dur, true)
						}
					}
					if end.Reason == mpv.EndFileEOF && onEOF != nil {
						go onEOF()
					}
					dirty = true
					emitNow()
				}
			case mpv.EventPropertyChange:
				prop := ev.Property()
				immediate := e.applyProperty(m, prop)
				if prop.Name == "time-pos" || prop.Name == "pause" {
					e.mu.RLock()
					filePath := e.state.FilePath
					pos := e.state.TimePos
					dur := e.state.Duration
					onProg := e.onProgress
					e.mu.RUnlock()
					if onProg != nil && filePath != "" {
						onProg(filePath, pos, dur, prop.Name == "pause")
					}
				}
				dirty = true
				if immediate {
					emitNow()
				}
			}
		}
	}
}

func (e *MpvEngine) applyProperty(m *mpv.Mpv, prop mpv.EventProperty) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	switch prop.Name {
	case "time-pos":
		if v, ok := prop.Data.(float64); ok {
			e.state.TimePos = v
		}
		return false // Throttled to ~15 Hz
	case "duration":
		if v, ok := prop.Data.(float64); ok {
			e.state.Duration = v
		}
		return true
	case "demuxer-cache-duration":
		if v, ok := prop.Data.(float64); ok {
			e.state.CacheDuration = v
		}
		return false
	case "pause":
		if v, ok := prop.Data.(int); ok {
			e.state.Paused = v != 0
		}
		return true
	case "mute":
		if v, ok := prop.Data.(int); ok {
			e.state.Muted = v != 0
		}
		return true
	case "volume":
		if v, ok := prop.Data.(float64); ok {
			e.state.Volume = v
		}
		return true
	case "speed":
		if v, ok := prop.Data.(float64); ok {
			e.state.Speed = v
		}
		return true
	case "sub-delay":
		if v, ok := prop.Data.(float64); ok {
			e.state.SubDelay = v
		}
		return true
	case "width":
		if v, ok := prop.Data.(int64); ok {
			e.state.VideoWidth = v
		}
		return true
	case "height":
		if v, ok := prop.Data.(int64); ok {
			e.state.VideoHeight = v
		}
		return true
	case "video-codec":
		if c := m.GetPropertyString("video-codec"); c != "" {
			e.state.VideoCodec = c
		}
		return true
	case "media-title":
		if title := m.GetPropertyString("media-title"); title != "" {
			e.state.MediaTitle = title
		}
		return true
	case "track-list":
		e.state.Tracks = parseTrackList(prop.Data)
		return true
	case "chapter-list":
		e.state.Chapters = parseChapterList(prop.Data)
		return true
	}
	return false
}

func parseChapterList(raw any) []ChapterInfo {
	items, ok := raw.([]any)
	if !ok {
		return []ChapterInfo{}
	}
	chapters := make([]ChapterInfo, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		t := 0.0
		if f, ok := m["time"].(float64); ok {
			t = f
		}
		chapters = append(chapters, ChapterInfo{
			Title: toString(m["title"]),
			Time:  t,
		})
	}
	return chapters
}

func parseTrackList(raw any) []TrackInfo {
	items, ok := raw.([]any)
	if !ok {
		return []TrackInfo{}
	}

	tracks := make([]TrackInfo, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		t := TrackInfo{
			ID:       toInt64(m["id"]),
			Type:     toString(m["type"]),
			Title:    toString(m["title"]),
			Lang:     toString(m["lang"]),
			Codec:    toString(m["codec"]),
			Selected: toBool(m["selected"]),
			External: toBool(m["external"]),
		}
		tracks = append(tracks, t)
	}
	return tracks
}

func toInt64(v any) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	default:
		return 0
	}
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func toBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case int64:
		return val != 0
	case int:
		return val != 0
	default:
		return false
	}
}

func (e *MpvEngine) mpv() (*mpv.Mpv, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed || e.m == nil {
		return nil, fmt.Errorf("mpv engine is not initialized")
	}
	return e.m, nil
}

// Close shuts down the event loop and terminates libmpv cleanly.
func (e *MpvEngine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	m := e.m
	stopCh := e.stopCh
	doneCh := e.doneCh
	e.m = nil
	e.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if m != nil {
		m.Wakeup()
	}
	if doneCh != nil {
		<-doneCh
	}
	if m != nil {
		m.TerminateDestroy()
	}
}

// PlayerService exposes playback, dialog, and track controls to the Wails v3 frontend.
type PlayerService struct {
	app        *application.App
	window     *application.WebviewWindow
	engine     *MpvEngine
	miniMu     sync.Mutex
	miniMode   bool
	prevWidth  int
	prevHeight int
	prevX      int
	prevY      int
}

// NewPlayerService constructs a PlayerService bound to the given Wails app and window.
func NewPlayerService(app *application.App, win *application.WebviewWindow) *PlayerService {
	svc := &PlayerService{
		app:    app,
		window: win,
	}
	svc.engine = NewMpvEngine(func(state PlayerState) {
		if svc.app != nil {
			svc.app.Event.Emit("player:state", state)
		}
	})
	return svc
}

// Bind attaches the Wails application and main window after construction.
func (p *PlayerService) Bind(app *application.App, win *application.WebviewWindow) {
	p.app = app
	p.window = win
}

// SetHooks registers optional callbacks for progress persistence, sibling queueing, and EOF auto-advance.
func (p *PlayerService) SetHooks(
	onProgress func(path string, pos, dur float64, force bool),
	onFileLoaded func(path string),
	onEOF func(),
) {
	p.engine.mu.Lock()
	p.engine.onProgress = onProgress
	p.engine.onFileLoaded = onFileLoaded
	p.engine.onEOF = onEOF
	p.engine.mu.Unlock()
}

// InitEngine initializes the underlying libmpv instance against the child Win32 HWND.
func (p *PlayerService) InitEngine(hwnd uintptr) error {
	return p.engine.Init(hwnd)
}

// Close releases the underlying libmpv instance.
func (p *PlayerService) Close() {
	p.engine.Close()
}

// OpenFileDialog opens a native Windows file picker for supported video formats.
func (p *PlayerService) OpenFileDialog() (string, error) {
	dlg := p.app.Dialog.OpenFile().
		SetTitle("Open Video File").
		AddFilter("Video Files", "*.mp4;*.mkv;*.avi;*.flv;*.webm;*.mov;*.wmv;*.m4v;*.ts;*.3gp").
		AddFilter("All Files", "*.*")
	if p.window != nil {
		dlg.AttachToWindow(p.window)
	}

	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path != "" {
		if err := p.LoadFile(path); err != nil {
			return "", err
		}
	}
	return path, nil
}

// LoadFile loads and starts playing the specified media file path.
func (p *PlayerService) LoadFile(path string) error {
	if path == "" {
		return fmt.Errorf("file path is empty")
	}
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}

	if err := m.Command([]string{"loadfile", path, "replace"}); err != nil {
		return err
	}
	_ = m.SetProperty("pause", mpv.FormatFlag, false)

	p.engine.mu.Lock()
	p.engine.state.FilePath = path
	if p.engine.state.MediaTitle == "" {
		p.engine.state.MediaTitle = filepath.Base(path)
	}
	p.engine.mu.Unlock()
	return nil
}

// TogglePlay toggles play/pause state.
func (p *PlayerService) TogglePlay() error {
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.Command([]string{"cycle", "pause"})
}

// Seek seeks to an absolute timestamp in seconds.
func (p *PlayerService) Seek(seconds float64) error {
	if seconds < 0 {
		seconds = 0
	}
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.Command([]string{"seek", strconv.FormatFloat(seconds, 'f', 3, 64), "absolute"})
}

// SeekRelative seeks relative to the current playback position by offset seconds.
func (p *PlayerService) SeekRelative(offset float64) error {
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.Command([]string{"seek", strconv.FormatFloat(offset, 'f', 3, 64), "relative"})
}

// SetVolume sets playback volume (0 to 150).
func (p *PlayerService) SetVolume(vol float64) error {
	if vol < 0 {
		vol = 0
	} else if vol > 150 {
		vol = 150
	}
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.SetProperty("volume", mpv.FormatDouble, vol)
}

// ToggleMute toggles audio mute state.
func (p *PlayerService) ToggleMute() error {
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.Command([]string{"cycle", "mute"})
}

// SetSpeed sets playback speed multiplier (0.25 to 4.0).
func (p *PlayerService) SetSpeed(rate float64) error {
	if rate < 0.25 {
		rate = 0.25
	} else if rate > 4.0 {
		rate = 4.0
	}
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.SetProperty("speed", mpv.FormatDouble, rate)
}

// ToggleFullscreen toggles fullscreen mode on the main Wails window.
func (p *PlayerService) ToggleFullscreen() {
	if p.window != nil {
		p.window.ToggleFullscreen()
	}
}

// ToggleMiniMode toggles compact 420x240 always-on-top Picture-in-Picture window mode.
func (p *PlayerService) ToggleMiniMode() (bool, error) {
	if p.window == nil {
		return false, fmt.Errorf("window not bound")
	}

	p.miniMu.Lock()
	defer p.miniMu.Unlock()

	if !p.miniMode {
		p.prevWidth, p.prevHeight = p.window.Size()
		p.prevX, p.prevY = p.window.Position()

		if p.window.IsFullscreen() {
			p.window.UnFullscreen()
		}
		if p.window.IsMaximised() {
			p.window.UnMaximise()
		}

		p.window.DisableSizeConstraints()
		p.window.SetSize(420, 240)
		p.window.SetAlwaysOnTop(true)

		if screen, err := p.window.GetScreen(); err == nil && screen != nil {
			wa := screen.WorkArea
			p.window.SetPosition(wa.X+wa.Width-440, wa.Y+wa.Height-260)
		}
		p.miniMode = true
	} else {
		p.window.SetAlwaysOnTop(false)
		p.window.EnableSizeConstraints()
		w, h := p.prevWidth, p.prevHeight
		if w < 720 {
			w = 1120
		}
		if h < 420 {
			h = 640
		}
		p.window.SetSize(w, h)
		p.window.SetPosition(p.prevX, p.prevY)
		p.miniMode = false
	}

	return p.miniMode, nil
}

// GetTracks returns the current audio, video, and subtitle tracks.
func (p *PlayerService) GetTracks() []TrackInfo {
	m, err := p.engine.mpv()
	if err == nil {
		if raw, propErr := m.GetProperty("track-list", mpv.FormatNode); propErr == nil {
			tracks := parseTrackList(raw)
			p.engine.mu.Lock()
			p.engine.state.Tracks = tracks
			p.engine.mu.Unlock()
			return tracks
		}
	}

	p.engine.mu.RLock()
	defer p.engine.mu.RUnlock()
	return append([]TrackInfo(nil), p.engine.state.Tracks...)
}

// SetSubtitleTrack selects a subtitle track by ID, or disables subtitles when id <= 0.
func (p *PlayerService) SetSubtitleTrack(id int) error {
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	if id <= 0 {
		return m.SetPropertyString("sid", "no")
	}
	return m.SetProperty("sid", mpv.FormatInt64, int64(id))
}

// LoadExternalSubtitle opens a native file picker for external subtitles and loads the selected file.
func (p *PlayerService) LoadExternalSubtitle() (string, error) {
	dlg := p.app.Dialog.OpenFile().
		SetTitle("Load Subtitle File").
		AddFilter("Subtitle Files", "*.srt;*.ass;*.ssa;*.vtt").
		AddFilter("All Files", "*.*")
	if p.window != nil {
		dlg.AttachToWindow(p.window)
	}

	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return path, err
	}

	m, err := p.engine.mpv()
	if err != nil {
		return "", err
	}
	if err := m.Command([]string{"sub-add", path, "select"}); err != nil {
		return "", err
	}
	return path, nil
}

// SetSubtitleDelay sets the subtitle timing offset in seconds.
func (p *PlayerService) SetSubtitleDelay(seconds float64) error {
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	return m.SetProperty("sub-delay", mpv.FormatDouble, seconds)
}

// SetAudioTrack selects an audio track by ID.
func (p *PlayerService) SetAudioTrack(id int) error {
	m, err := p.engine.mpv()
	if err != nil {
		return err
	}
	if id <= 0 {
		return m.SetPropertyString("aid", "no")
	}
	return m.SetProperty("aid", mpv.FormatInt64, int64(id))
}
