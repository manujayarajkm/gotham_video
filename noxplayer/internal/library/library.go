package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gen2brain/go-mpv"
	"github.com/wailsapp/wails/v3/pkg/application"
)

var supportedVideoExts = map[string]bool{
	".mp4":  true,
	".mkv":  true,
	".avi":  true,
	".flv":  true,
	".webm": true,
	".mov":  true,
	".wmv":  true,
	".m4v":  true,
	".ts":   true,
	".3gp":  true,
}

// MediaItem represents a video file in the library or playback queue.
type MediaItem struct {
	Hash           string  `json:"hash"`
	Path           string  `json:"path"`
	Name           string  `json:"name"`
	Folder         string  `json:"folder"`
	Size           int64   `json:"size"`
	ThumbURL       string  `json:"thumbUrl"`
	ResumePosition float64 `json:"resumePosition"`
	Duration       float64 `json:"duration"`
	LastPlayedAt   int64   `json:"lastPlayedAt,omitempty"`
	Favorite       bool    `json:"favorite"`
}

// Playlist stores a user-curated list of media file paths.
type Playlist struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Items []string `json:"items"`
}

// LibraryData is the persisted JSON schema stored in %AppData%/NoxPlayer/library.json.
type LibraryData struct {
	Folders         []string           `json:"folders"`
	Playlists       []Playlist         `json:"playlists"`
	Favorites       []string           `json:"favorites"`
	ResumePositions map[string]float64 `json:"resumePositions"`
	Durations       map[string]float64 `json:"durations"`
	LastPlayed      map[string]int64   `json:"lastPlayed"`
}

// LibrarySnapshot is emitted to the frontend whenever the library changes.
type LibrarySnapshot struct {
	Folders   []string    `json:"folders"`
	Items     []MediaItem `json:"items"`
	Playlists []Playlist  `json:"playlists"`
}

// QueueState represents the active playback queue and current item index.
type QueueState struct {
	Items        []MediaItem `json:"items"`
	CurrentIndex int         `json:"currentIndex"`
	CurrentPath  string      `json:"currentPath"`
}

// LibraryService manages media folders, natural-ordered queues, persistence, and /thumb/<hash>.jpg caching.
type LibraryService struct {
	app    *application.App
	window *application.WebviewWindow

	mu         sync.RWMutex
	dataDir    string
	cacheDir   string
	dataPath   string
	data       LibraryData
	queue      QueueState
	hashToPath map[string]string
	lastSaveAt map[string]time.Time

	thumbMu     sync.Mutex
	thumbInProg map[string]chan struct{}
}

// NewLibraryService creates a LibraryService backed by %AppData%/NoxPlayer.
func NewLibraryService(app *application.App, win *application.WebviewWindow) *LibraryService {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		cfgDir = os.TempDir()
	}
	dataDir := filepath.Join(cfgDir, "NoxPlayer")
	cacheDir := filepath.Join(dataDir, "thumb_cache")
	_ = os.MkdirAll(cacheDir, 0o755)

	svc := &LibraryService{
		app:        app,
		window:     win,
		dataDir:    dataDir,
		cacheDir:   cacheDir,
		dataPath:   filepath.Join(dataDir, "library.json"),
		hashToPath: make(map[string]string),
		lastSaveAt: make(map[string]time.Time),
		thumbInProg: make(map[string]chan struct{}),
		data: LibraryData{
			Folders:         []string{},
			Playlists:       []Playlist{},
			Favorites:       []string{},
			ResumePositions: make(map[string]float64),
			Durations:       make(map[string]float64),
			LastPlayed:      make(map[string]int64),
		},
		queue: QueueState{
			Items:        []MediaItem{},
			CurrentIndex: -1,
		},
	}
	svc.loadFromDisk()
	return svc
}

// Bind attaches the Wails application and window after construction.
func (s *LibraryService) Bind(app *application.App, win *application.WebviewWindow) {
	s.mu.Lock()
	s.app = app
	s.window = win
	s.mu.Unlock()
}

func pathHash(p string) string {
	clean := strings.ToLower(filepath.Clean(p))
	sum := sha256.Sum256([]byte(clean))
	return hex.EncodeToString(sum[:16])
}

func isVideoFile(path string) bool {
	return supportedVideoExts[strings.ToLower(filepath.Ext(path))]
}

// naturalLess compares two strings using natural alphanumeric order (e.g. Ep2 < Ep10).
func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := rune(a[ia]), rune(b[ib])
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			ja := ia
			for ja < len(a) && unicode.IsDigit(rune(a[ja])) {
				ja++
			}
			jb := ib
			for jb < len(b) && unicode.IsDigit(rune(b[jb])) {
				jb++
			}
			na, errA := strconv.ParseUint(a[ia:ja], 10, 64)
			nb, errB := strconv.ParseUint(b[ib:jb], 10, 64)
			if errA == nil && errB == nil && na != nb {
				return na < nb
			}
			if (ja - ia) != (jb - ib) {
				return (ja - ia) < (jb - ib)
			}
			ia, ib = ja, jb
			continue
		}

		la, lb := unicode.ToLower(ca), unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

func (s *LibraryService) loadFromDisk() {
	raw, err := os.ReadFile(s.dataPath)
	if err != nil {
		return
	}
	var loaded LibraryData
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return
	}
	if loaded.Folders == nil {
		loaded.Folders = []string{}
	}
	if loaded.Playlists == nil {
		loaded.Playlists = []Playlist{}
	}
	if loaded.Favorites == nil {
		loaded.Favorites = []string{}
	}
	if loaded.ResumePositions == nil {
		loaded.ResumePositions = make(map[string]float64)
	}
	if loaded.Durations == nil {
		loaded.Durations = make(map[string]float64)
	}
	if loaded.LastPlayed == nil {
		loaded.LastPlayed = make(map[string]int64)
	}
	s.data = loaded
}

func (s *LibraryService) saveToDiskLocked() error {
	_ = os.MkdirAll(s.dataDir, 0o755)
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.dataPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.dataPath)
}

func (s *LibraryService) buildMediaItemLocked(path string, size int64) MediaItem {
	clean := filepath.Clean(path)
	h := pathHash(clean)
	s.hashToPath[h] = clean

	fav := false
	for _, f := range s.data.Favorites {
		if strings.EqualFold(filepath.Clean(f), clean) {
			fav = true
			break
		}
	}

	return MediaItem{
		Hash:           h,
		Path:           clean,
		Name:           filepath.Base(clean),
		Folder:         filepath.Dir(clean),
		Size:           size,
		ThumbURL:       fmt.Sprintf("/thumb/%s.jpg", h),
		ResumePosition: s.data.ResumePositions[clean],
		Duration:       s.data.Durations[clean],
		LastPlayedAt:   s.data.LastPlayed[clean],
		Favorite:       fav,
	}
}

func scanFolderVideos(folder string) []MediaItem {
	var items []MediaItem
	_ = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if !isVideoFile(path) {
			return nil
		}
		var size int64
		if info, statErr := d.Info(); statErr == nil {
			size = info.Size()
		}
		items = append(items, MediaItem{
			Path:   filepath.Clean(path),
			Name:   d.Name(),
			Folder: filepath.Dir(path),
			Size:   size,
		})
		return nil
	})
	sort.Slice(items, func(i, j int) bool {
		return naturalLess(items[i].Name, items[j].Name)
	})
	return items
}

func scanImmediateSiblings(dir string) []MediaItem {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var items []MediaItem
	for _, entry := range entries {
		if entry.IsDir() || !isVideoFile(entry.Name()) {
			continue
		}
		full := filepath.Join(dir, entry.Name())
		var size int64
		if info, statErr := entry.Info(); statErr == nil {
			size = info.Size()
		}
		items = append(items, MediaItem{
			Path:   filepath.Clean(full),
			Name:   entry.Name(),
			Folder: filepath.Clean(dir),
			Size:   size,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return naturalLess(items[i].Name, items[j].Name)
	})
	return items
}

// AddFolder opens a native folder picker, persists the folder, and returns the updated library.
func (s *LibraryService) AddFolder() (LibrarySnapshot, error) {
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Add Media Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false)
	if s.window != nil {
		dlg.AttachToWindow(s.window)
	}

	folder, err := dlg.PromptForSingleSelection()
	if err != nil || folder == "" {
		return s.GetLibrary(), err
	}

	s.AddFolderPath(folder)
	return s.GetLibrary(), nil
}

// AddFolderPath adds a folder path directly to the persisted library.
func (s *LibraryService) AddFolderPath(folder string) {
	clean := filepath.Clean(folder)
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.data.Folders {
		if strings.EqualFold(filepath.Clean(existing), clean) {
			return
		}
	}
	s.data.Folders = append(s.data.Folders, clean)
	_ = s.saveToDiskLocked()
	s.emitLibraryLocked()
}

// RemoveFolder removes a folder from the persisted library.
func (s *LibraryService) RemoveFolder(folder string) LibrarySnapshot {
	clean := filepath.Clean(folder)
	s.mu.Lock()
	filtered := make([]string, 0, len(s.data.Folders))
	for _, f := range s.data.Folders {
		if !strings.EqualFold(filepath.Clean(f), clean) {
			filtered = append(filtered, f)
		}
	}
	s.data.Folders = filtered
	_ = s.saveToDiskLocked()
	snap := s.snapshotLocked()
	s.mu.Unlock()

	if s.app != nil {
		s.app.Event.Emit("library:updated", snap)
	}
	return snap
}

func (s *LibraryService) snapshotLocked() LibrarySnapshot {
	seen := make(map[string]bool)
	var all []MediaItem

	for _, folder := range s.data.Folders {
		for _, raw := range scanFolderVideos(folder) {
			key := strings.ToLower(raw.Path)
			if seen[key] {
				continue
			}
			seen[key] = true
			all = append(all, s.buildMediaItemLocked(raw.Path, raw.Size))
		}
	}

	return LibrarySnapshot{
		Folders:   append([]string(nil), s.data.Folders...),
		Items:     all,
		Playlists: append([]Playlist(nil), s.data.Playlists...),
	}
}

func (s *LibraryService) emitLibraryLocked() {
	if s.app == nil {
		return
	}
	snap := s.snapshotLocked()
	s.app.Event.Emit("library:updated", snap)
}

// GetLibrary returns all scanned media items, folders, and playlists.
func (s *LibraryService) GetLibrary() LibrarySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// QueueFromFile auto-queues all sibling video files in the same folder in natural alphanumeric order.
func (s *LibraryService) QueueFromFile(filePath string) QueueState {
	clean := filepath.Clean(filePath)
	rawItems := scanImmediateSiblings(filepath.Dir(clean))

	s.mu.Lock()
	defer s.mu.Unlock()

	items := make([]MediaItem, 0, len(rawItems))
	currentIdx := -1
	for _, raw := range rawItems {
		item := s.buildMediaItemLocked(raw.Path, raw.Size)
		if strings.EqualFold(item.Path, clean) {
			currentIdx = len(items)
		}
		items = append(items, item)
	}
	if len(items) == 0 && isVideoFile(clean) {
		var size int64
		if info, err := os.Stat(clean); err == nil {
			size = info.Size()
		}
		items = append(items, s.buildMediaItemLocked(clean, size))
		currentIdx = 0
	}

	s.queue = QueueState{
		Items:        items,
		CurrentIndex: currentIdx,
		CurrentPath:  clean,
	}
	if s.app != nil {
		s.app.Event.Emit("library:queue", s.queue)
	}
	return s.queue
}

// HandleDroppedPaths processes dropped video files or folders, updating the library and queue.
// Returns the first playable file path if any.
func (s *LibraryService) HandleDroppedPaths(paths []string) (string, QueueState) {
	var videoFiles []string
	var folders []string

	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.IsDir() {
			folders = append(folders, filepath.Clean(p))
		} else if isVideoFile(p) {
			videoFiles = append(videoFiles, filepath.Clean(p))
		}
	}

	for _, folder := range folders {
		s.AddFolderPath(folder)
	}

	if len(videoFiles) == 1 && len(folders) == 0 {
		q := s.QueueFromFile(videoFiles[0])
		return videoFiles[0], q
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var rawItems []MediaItem
	for _, f := range videoFiles {
		var size int64
		if info, err := os.Stat(f); err == nil {
			size = info.Size()
		}
		rawItems = append(rawItems, MediaItem{
			Path:   f,
			Name:   filepath.Base(f),
			Folder: filepath.Dir(f),
			Size:   size,
		})
	}
	for _, folder := range folders {
		rawItems = append(rawItems, scanFolderVideos(folder)...)
	}

	sort.Slice(rawItems, func(i, j int) bool {
		return naturalLess(rawItems[i].Name, rawItems[j].Name)
	})

	items := make([]MediaItem, 0, len(rawItems))
	seen := make(map[string]bool)
	for _, raw := range rawItems {
		key := strings.ToLower(raw.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, s.buildMediaItemLocked(raw.Path, raw.Size))
	}

	if len(items) > 0 {
		s.queue = QueueState{
			Items:        items,
			CurrentIndex: 0,
			CurrentPath:  items[0].Path,
		}
		if s.app != nil {
			s.app.Event.Emit("library:queue", s.queue)
		}
		return items[0].Path, s.queue
	}

	return "", s.queue
}

// GetQueue returns the active playback queue.
func (s *LibraryService) GetQueue() QueueState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.queue
}

// NextInQueue advances the queue cursor and returns the next file path, or "" at the end.
func (s *LibraryService) NextInQueue() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queue.CurrentIndex+1 >= len(s.queue.Items) {
		return ""
	}
	s.queue.CurrentIndex++
	s.queue.CurrentPath = s.queue.Items[s.queue.CurrentIndex].Path
	if s.app != nil {
		s.app.Event.Emit("library:queue", s.queue)
	}
	return s.queue.CurrentPath
}

// PrevInQueue moves the queue cursor back and returns the previous file path, or "".
func (s *LibraryService) PrevInQueue() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queue.CurrentIndex <= 0 || len(s.queue.Items) == 0 {
		return ""
	}
	s.queue.CurrentIndex--
	s.queue.CurrentPath = s.queue.Items[s.queue.CurrentIndex].Path
	if s.app != nil {
		s.app.Event.Emit("library:queue", s.queue)
	}
	return s.queue.CurrentPath
}

// ToggleFavorite toggles favorite status for a media file path.
func (s *LibraryService) ToggleFavorite(path string) (bool, error) {
	clean := filepath.Clean(path)
	s.mu.Lock()
	defer s.mu.Unlock()

	found := -1
	for i, f := range s.data.Favorites {
		if strings.EqualFold(filepath.Clean(f), clean) {
			found = i
			break
		}
	}

	isFav := false
	if found >= 0 {
		s.data.Favorites = append(s.data.Favorites[:found], s.data.Favorites[found+1:]...)
	} else {
		s.data.Favorites = append(s.data.Favorites, clean)
		isFav = true
	}

	err := s.saveToDiskLocked()
	s.emitLibraryLocked()
	return isFav, err
}

// CreatePlaylist creates a new named playlist.
func (s *LibraryService) CreatePlaylist(name string) (Playlist, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return Playlist{}, fmt.Errorf("playlist name cannot be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pl := Playlist{
		ID:    fmt.Sprintf("pl_%d", time.Now().UnixNano()),
		Name:  trimmed,
		Items: []string{},
	}
	s.data.Playlists = append(s.data.Playlists, pl)
	err := s.saveToDiskLocked()
	s.emitLibraryLocked()
	return pl, err
}

// AddToPlaylist appends a media file path to a playlist.
func (s *LibraryService) AddToPlaylist(playlistID, path string) error {
	clean := filepath.Clean(path)
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.data.Playlists {
		if s.data.Playlists[i].ID == playlistID {
			for _, item := range s.data.Playlists[i].Items {
				if strings.EqualFold(filepath.Clean(item), clean) {
					return nil
				}
			}
			s.data.Playlists[i].Items = append(s.data.Playlists[i].Items, clean)
			err := s.saveToDiskLocked()
			s.emitLibraryLocked()
			return err
		}
	}
	return fmt.Errorf("playlist not found: %s", playlistID)
}

// RemoveFromPlaylist removes a media file path from a playlist.
func (s *LibraryService) RemoveFromPlaylist(playlistID, path string) error {
	clean := filepath.Clean(path)
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.data.Playlists {
		if s.data.Playlists[i].ID == playlistID {
			filtered := make([]string, 0, len(s.data.Playlists[i].Items))
			for _, item := range s.data.Playlists[i].Items {
				if !strings.EqualFold(filepath.Clean(item), clean) {
					filtered = append(filtered, item)
				}
			}
			s.data.Playlists[i].Items = filtered
			err := s.saveToDiskLocked()
			s.emitLibraryLocked()
			return err
		}
	}
	return fmt.Errorf("playlist not found: %s", playlistID)
}

// GetResumePosition returns the saved playback timestamp in seconds for a file.
func (s *LibraryService) GetResumePosition(path string) float64 {
	clean := filepath.Clean(path)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ResumePositions[clean]
}

// SaveProgress persists the last playback timestamp per video, auto-clearing once >95% watched.
func (s *LibraryService) SaveProgress(path string, position, duration float64, force bool) {
	if path == "" || duration <= 0 {
		return
	}
	clean := filepath.Clean(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	last := s.lastSaveAt[clean]
	if !force && time.Since(last) < 3*time.Second {
		return
	}
	s.lastSaveAt[clean] = time.Now()

	if position/duration > 0.95 {
		delete(s.data.ResumePositions, clean)
	} else if position > 1.0 {
		s.data.ResumePositions[clean] = position
	}
	s.data.Durations[clean] = duration
	s.data.LastPlayed[clean] = time.Now().Unix()
	_ = s.saveToDiskLocked()
}

// AssetMiddleware intercepts /thumb/<hash>.jpg requests to serve cached or freshly extracted thumbnails.
func (s *LibraryService) AssetMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/thumb/") && strings.HasSuffix(r.URL.Path, ".jpg") {
			s.serveThumbnail(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *LibraryService) serveThumbnail(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/thumb/")
	hash := strings.TrimSuffix(name, ".jpg")
	if hash == "" || strings.ContainsAny(hash, `/\..`) {
		http.NotFound(w, r)
		return
	}

	cachePath := filepath.Join(s.cacheDir, hash+".jpg")
	if _, err := os.Stat(cachePath); err == nil {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, cachePath)
		return
	}

	s.mu.RLock()
	mediaPath := s.hashToPath[hash]
	s.mu.RUnlock()
	if mediaPath == "" {
		http.NotFound(w, r)
		return
	}

	if err := s.ensureThumbnail(hash, mediaPath, cachePath); err != nil {
		http.Error(w, "thumbnail generation failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, cachePath)
}

func (s *LibraryService) ensureThumbnail(hash, mediaPath, cachePath string) error {
	s.thumbMu.Lock()
	if ch, running := s.thumbInProg[hash]; running {
		s.thumbMu.Unlock()
		<-ch
		if _, err := os.Stat(cachePath); err == nil {
			return nil
		}
		return fmt.Errorf("thumbnail generation failed")
	}
	ch := make(chan struct{})
	s.thumbInProg[hash] = ch
	s.thumbMu.Unlock()

	defer func() {
		s.thumbMu.Lock()
		delete(s.thumbInProg, hash)
		close(ch)
		s.thumbMu.Unlock()
	}()

	if _, err := os.Stat(cachePath); err == nil {
		return nil
	}

	tmpDir, err := os.MkdirTemp(s.cacheDir, "tmp_"+hash+"_")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	mpv.SetLocale(mpv.LCNumeric, "C")
	m := mpv.New()
	if m == nil {
		return fmt.Errorf("mpv.New returned nil")
	}
	defer m.TerminateDestroy()

	opts := [][2]string{
		{"vo", "image"},
		{"ao", "null"},
		{"aid", "no"},
		{"sid", "no"},
		{"hwdec", "no"},
		{"frames", "1"},
		{"start", "15%"},
		{"vf", "scale=480:-2"},
		{"vo-image-format", "jpg"},
		{"vo-image-jpeg-quality", "85"},
		{"vo-image-outdir", tmpDir},
		{"osc", "no"},
		{"terminal", "no"},
	}
	for _, opt := range opts {
		if err := m.SetOptionString(opt[0], opt[1]); err != nil {
			return err
		}
	}
	if err := m.Initialize(); err != nil {
		return err
	}
	if err := m.Command([]string{"loadfile", mediaPath, "replace"}); err != nil {
		return err
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		ev := m.WaitEvent(0.1)
		if ev == nil || ev.EventID == mpv.EventNone {
			continue
		}
		if ev.EventID == mpv.EventEnd || ev.EventID == mpv.EventShutdown {
			break
		}
	}

	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".jpg") {
			return os.Rename(filepath.Join(tmpDir, entry.Name()), cachePath)
		}
	}
	return fmt.Errorf("no thumbnail image produced for %s", mediaPath)
}
