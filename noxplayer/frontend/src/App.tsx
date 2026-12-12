import { useCallback, useEffect, useRef, useState } from 'react';
import { Events } from '@wailsio/runtime';
import { FolderOpen, FolderPlus } from 'lucide-react';
import * as PlayerService from '../bindings/noxplayer/internal/player/playerservice';
import * as LibraryService from '../bindings/noxplayer/internal/library/libraryservice';
import type { PlayerState } from '../bindings/noxplayer/internal/player/models';
import type {
  LibrarySnapshot,
  MediaItem,
  QueueState,
} from '../bindings/noxplayer/internal/library/models';
import { AppLogo } from './components/AppLogo';
import { TitleBar } from './components/TitleBar';
import { PlayerHUD } from './components/PlayerHUD';
import { LibraryDrawer } from './components/LibraryDrawer';
import { useHotkeys } from './hooks/useHotkeys';

const HUD_IDLE_TIMEOUT_MS = 2500;

const INITIAL_PLAYER_STATE: PlayerState = {
  loaded: false,
  filePath: '',
  mediaTitle: '',
  paused: true,
  muted: false,
  timePos: 0,
  duration: 0,
  cacheDuration: 0,
  volume: 100,
  speed: 1.0,
  subDelay: 0,
  videoWidth: 0,
  videoHeight: 0,
  videoCodec: '',
  tracks: [],
  chapters: [],
};

export function App() {
  const [playerState, setPlayerState] = useState<PlayerState>(INITIAL_PLAYER_STATE);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [library, setLibrary] = useState<LibrarySnapshot>({
    folders: [],
    items: [],
    playlists: [],
  });
  const [queue, setQueue] = useState<QueueState>({
    items: [],
    currentIndex: -1,
    currentPath: '',
  });
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [hudVisible, setHudVisible] = useState(true);
  const idleTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const isPlaying = playerState.loaded && !playerState.paused;

  const resetIdleTimer = useCallback(() => {
    setHudVisible(true);
    if (idleTimerRef.current) {
      clearTimeout(idleTimerRef.current);
    }
    if (isPlaying && !drawerOpen) {
      idleTimerRef.current = setTimeout(() => {
        setHudVisible(false);
      }, HUD_IDLE_TIMEOUT_MS);
    }
  }, [isPlaying, drawerOpen]);

  useEffect(() => {
    resetIdleTimer();
    window.addEventListener('mousemove', resetIdleTimer, { passive: true });
    return () => {
      window.removeEventListener('mousemove', resetIdleTimer);
      if (idleTimerRef.current) {
        clearTimeout(idleTimerRef.current);
      }
    };
  }, [resetIdleTimer]);

  useEffect(() => {
    LibraryService.GetLibrary().then(setLibrary).catch(console.error);
    LibraryService.GetQueue().then(setQueue).catch(console.error);

    const unsubPlayer = Events.On('player:state', (ev: { data?: PlayerState }) => {
      if (ev?.data) {
        setPlayerState(ev.data);
      }
    });
    const unsubWin = Events.On(
      'window:state',
      (ev: { data?: { isFullscreen?: boolean } }) => {
        if (ev?.data && typeof ev.data.isFullscreen === 'boolean') {
          setIsFullscreen(ev.data.isFullscreen);
        }
      },
    );
    const unsubLib = Events.On(
      'library:updated',
      (ev: { data?: LibrarySnapshot }) => {
        if (ev?.data) {
          setLibrary(ev.data);
        }
      },
    );
    const unsubQueue = Events.On('library:queue', (ev: { data?: QueueState }) => {
      if (ev?.data) {
        setQueue(ev.data);
      }
    });

    return () => {
      if (typeof unsubPlayer === 'function') unsubPlayer();
      if (typeof unsubWin === 'function') unsubWin();
      if (typeof unsubLib === 'function') unsubLib();
      if (typeof unsubQueue === 'function') unsubQueue();
    };
  }, []);

  useHotkeys({
    volume: playerState.volume,
    tracks: playerState.tracks || [],
    onActivity: resetIdleTimer,
  });

  const handleOpenFile = () => {
    PlayerService.OpenFileDialog().catch(console.error);
  };

  const handlePlayItem = async (item: MediaItem) => {
    try {
      await PlayerService.LoadFile(item.path);
      if (item.resumePosition > 1) {
        setTimeout(() => {
          PlayerService.Seek(item.resumePosition).catch(console.error);
        }, 250);
      }
    } catch (err) {
      console.error(err);
    }
  };

  const handlePrevTrack = async () => {
    const prev = await LibraryService.PrevInQueue().catch(() => '');
    if (prev) {
      PlayerService.LoadFile(prev).catch(console.error);
    }
  };

  const handleNextTrack = async () => {
    const next = await LibraryService.NextInQueue().catch(() => '');
    if (next) {
      PlayerService.LoadFile(next).catch(console.error);
    }
  };

  const activeFilename =
    playerState.mediaTitle ||
    (playerState.filePath ? playerState.filePath.split(/[\\/]/).pop() : undefined);

  const activeResolution =
    playerState.videoHeight > 0 ? `${playerState.videoHeight}p` : undefined;

  const hasPrev = queue.currentIndex > 0;
  const hasNext =
    queue.currentIndex >= 0 && queue.currentIndex + 1 < (queue.items?.length || 0);

  return (
    <div
      data-file-drop-target
      onMouseMove={resetIdleTimer}
      onMouseDown={resetIdleTimer}
      className={[
        'relative w-screen h-screen overflow-hidden flex flex-col transition-colors duration-300',
        playerState.loaded
          ? 'bg-transparent'
          : 'bg-[#080A10]/92 bg-[radial-gradient(circle_at_50%_35%,rgba(34,211,238,0.08),transparent_65%)]',
        isPlaying && !hudVisible && !drawerOpen ? 'cursor-none' : '',
      ].join(' ')}
    >
      <TitleBar
        filename={activeFilename}
        isPlaying={isPlaying}
        visible={hudVisible || drawerOpen}
      />

      <LibraryDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        library={library}
        queue={queue}
        activePath={playerState.filePath}
        activeResolution={activeResolution}
        onPlayItem={handlePlayItem}
      />

      {/* Transparent video viewport overlay (double-click to toggle fullscreen) */}
      <main
        onDoubleClick={() => PlayerService.ToggleFullscreen().catch(console.error)}
        className="flex-1 flex items-center justify-center"
      >
        {!playerState.loaded && (
          <div className="glass-surface rounded-2xl px-8 py-7 flex flex-col items-center gap-4 text-center shadow-2xl max-w-sm">
            <AppLogo
              size={48}
              className="drop-shadow-[0_0_16px_rgba(34,211,238,0.3)]"
            />
            <div>
              <h1 className="text-sm font-semibold tracking-wide text-slate-100">
                NoxPlayer
              </h1>
              <p className="text-xs text-slate-400 mt-1">
                Drop video files or folders anywhere to play
              </p>
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={handleOpenFile}
                className="flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-medium bg-cyan-400/18 text-cyan-200 border border-cyan-400/35 hover:bg-cyan-400/28 transition-colors"
              >
                <FolderOpen className="w-3.5 h-3.5" />
                Open Video
              </button>
              <button
                type="button"
                onClick={() => setDrawerOpen(true)}
                className="flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-medium bg-white/[0.06] text-slate-200 border border-white/[0.1] hover:bg-white/[0.12] transition-colors"
              >
                <FolderPlus className="w-3.5 h-3.5" />
                Library
              </button>
            </div>
          </div>
        )}
      </main>

      <PlayerHUD
        state={playerState}
        visible={hudVisible || drawerOpen}
        isFullscreen={isFullscreen}
        hasPrev={hasPrev}
        hasNext={hasNext}
        onPrevTrack={handlePrevTrack}
        onNextTrack={handleNextTrack}
        onToggleLibrary={() => setDrawerOpen((o) => !o)}
        onOpenFile={handleOpenFile}
        onActivity={resetIdleTimer}
      />
    </div>
  );
}

export default App;
