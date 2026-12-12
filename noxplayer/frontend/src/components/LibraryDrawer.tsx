import React, { useMemo, useState } from 'react';
import {
  Clock,
  Film,
  FolderPlus,
  Heart,
  ListMusic,
  ListVideo,
  Plus,
  Trash2,
  X,
} from 'lucide-react';
import * as LibraryService from '../../bindings/noxplayer/internal/library/libraryservice';
import type {
  LibrarySnapshot,
  MediaItem,
  QueueState,
} from '../../bindings/noxplayer/internal/library/models';
import { formatTime } from './PlayerHUD';

type DrawerTab = 'queue' | 'folders' | 'playlists' | 'resume';

export interface LibraryDrawerProps {
  open: boolean;
  onClose: () => void;
  library: LibrarySnapshot;
  queue: QueueState;
  activePath: string;
  activeResolution?: string;
  onPlayItem: (item: MediaItem) => void;
}

function getExtBadge(name: string): string {
  const idx = name.lastIndexOf('.');
  if (idx === -1) return 'VID';
  return name.slice(idx + 1).toUpperCase();
}

export const LibraryDrawer: React.FC<LibraryDrawerProps> = ({
  open,
  onClose,
  library,
  queue,
  activePath,
  activeResolution,
  onPlayItem,
}) => {
  const [tab, setTab] = useState<DrawerTab>('queue');
  const [newPlaylistName, setNewPlaylistName] = useState('');

  const resumeItems = useMemo(() => {
    return (library.items || [])
      .filter((item) => item.resumePosition > 1)
      .sort((a, b) => (b.lastPlayedAt || 0) - (a.lastPlayedAt || 0));
  }, [library.items]);

  const itemByPath = useMemo(() => {
    const map = new Map<string, MediaItem>();
    for (const item of library.items || []) {
      map.set(item.path.toLowerCase(), item);
    }
    return map;
  }, [library.items]);

  const handleAddFolder = () => {
    LibraryService.AddFolder().catch(console.error);
  };

  const handleCreatePlaylist = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = newPlaylistName.trim();
    if (!trimmed) return;
    try {
      await LibraryService.CreatePlaylist(trimmed);
      setNewPlaylistName('');
    } catch (err) {
      console.error(err);
    }
  };

  const renderMediaCard = (item: MediaItem, showResume = false) => {
    const isActive =
      activePath && item.path.toLowerCase() === activePath.toLowerCase();
    const ext = getExtBadge(item.name);
    const badgeText =
      isActive && activeResolution ? `${ext} • ${activeResolution}` : ext;
    const progressPct =
      item.duration > 0 && item.resumePosition > 0
        ? Math.min(100, (item.resumePosition / item.duration) * 100)
        : 0;

    return (
      <div
        key={item.path}
        onClick={() => onPlayItem(item)}
        className={[
          'group relative flex items-center gap-3 p-2 rounded-xl cursor-pointer transition-all border',
          isActive
            ? 'bg-cyan-400/12 border-cyan-400/35 shadow-[0_0_16px_rgba(34,211,238,0.12)]'
            : 'bg-white/[0.03] border-white/[0.06] hover:bg-white/[0.07] hover:border-white/[0.12]',
        ].join(' ')}
      >
        {/* Thumbnail */}
        <div className="relative w-24 h-14 rounded-lg overflow-hidden bg-slate-900/90 shrink-0 border border-white/[0.08] flex items-center justify-center">
          <Film className="w-5 h-5 text-slate-600" />
          <img
            src={item.thumbUrl}
            alt=""
            loading="lazy"
            onError={(e) => {
              e.currentTarget.style.display = 'none';
            }}
            className="absolute inset-0 w-full h-full object-cover"
          />
          {item.duration > 0 && (
            <span className="absolute bottom-1 right-1 px-1 py-0.5 rounded bg-black/75 text-[9px] font-mono text-slate-200">
              {formatTime(item.duration)}
            </span>
          )}
          {progressPct > 0 && (
            <div className="absolute bottom-0 inset-x-0 h-0.5 bg-white/20">
              <div
                style={{ width: `${progressPct}%` }}
                className="h-full bg-cyan-400"
              />
            </div>
          )}
        </div>

        {/* Metadata */}
        <div className="flex-1 min-w-0">
          <div
            className={[
              'text-xs font-medium truncate',
              isActive ? 'text-cyan-200' : 'text-slate-200',
            ].join(' ')}
            title={item.name}
          >
            {item.name}
          </div>

          <div className="flex items-center gap-1.5 mt-1">
            <span className="px-1.5 py-0.5 rounded bg-white/[0.07] border border-white/[0.08] text-[9px] font-semibold tracking-wider text-slate-300">
              {badgeText}
            </span>
            {showResume && item.resumePosition > 0 && (
              <span className="text-[10px] font-mono text-cyan-300/90">
                Resume {formatTime(item.resumePosition)}
              </span>
            )}
          </div>
        </div>

        {/* Favorite toggle */}
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            LibraryService.ToggleFavorite(item.path).catch(console.error);
          }}
          title={item.favorite ? 'Remove from Favorites' : 'Add to Favorites'}
          aria-label="Toggle Favorite"
          className={[
            'p-1.5 rounded-lg transition-colors shrink-0',
            item.favorite
              ? 'text-rose-400 bg-rose-500/10'
              : 'text-slate-500 opacity-0 group-hover:opacity-100 hover:text-slate-200 hover:bg-white/[0.08]',
          ].join(' ')}
        >
          <Heart className={['w-3.5 h-3.5', item.favorite ? 'fill-current' : ''].join(' ')} />
        </button>
      </div>
    );
  };

  return (
    <aside
      className={[
        'fixed top-11 bottom-0 left-0 z-40 w-80 sm:w-96',
        'glass-surface border-y-0 border-l-0 shadow-[16px_0_48px_rgba(0,0,0,0.65)]',
        'flex flex-col transition-transform duration-300 ease-out',
        open ? 'translate-x-0' : '-translate-x-full',
      ].join(' ')}
    >
      {/* Drawer Header */}
      <div className="px-4 py-3 border-b border-white/[0.08] flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-[0.12em] text-slate-200">
          Media Library
        </span>
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={handleAddFolder}
            title="Add Folder"
            className="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-cyan-400/15 text-cyan-200 border border-cyan-400/30 hover:bg-cyan-400/25 text-[11px] font-medium transition-colors"
          >
            <FolderPlus className="w-3.5 h-3.5" />
            Add Folder
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close Library Drawer"
            className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-white/[0.08] transition-colors"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      </div>

      {/* Tabs */}
      <div className="px-3 pt-2.5 pb-2 border-b border-white/[0.06] grid grid-cols-4 gap-1">
        {(
          [
            { id: 'queue', label: 'Queue', icon: ListVideo },
            { id: 'folders', label: 'Folders', icon: Film },
            { id: 'playlists', label: 'Lists', icon: ListMusic },
            { id: 'resume', label: 'Resume', icon: Clock },
          ] as const
        ).map(({ id, label, icon: Icon }) => (
          <button
            key={id}
            type="button"
            onClick={() => setTab(id)}
            className={[
              'flex items-center justify-center gap-1 py-1.5 rounded-lg text-[11px] font-medium transition-colors border',
              tab === id
                ? 'bg-cyan-400/15 text-cyan-200 border-cyan-400/30'
                : 'text-slate-400 border-transparent hover:text-slate-200 hover:bg-white/[0.05]',
            ].join(' ')}
          >
            <Icon className="w-3 h-3" />
            {label}
          </button>
        ))}
      </div>

      {/* Tab Content */}
      <div className="flex-1 overflow-y-auto p-3 space-y-2">
        {tab === 'queue' && (
          <>
            {(queue.items || []).length === 0 ? (
              <div className="text-center py-10 text-xs text-slate-500">
                Drop a video file or folder to build your queue.
              </div>
            ) : (
              (queue.items || []).map((item) => renderMediaCard(item))
            )}
          </>
        )}

        {tab === 'folders' && (
          <>
            {(library.folders || []).length > 0 && (
              <div className="space-y-1 mb-3">
                {(library.folders || []).map((folder) => (
                  <div
                    key={folder}
                    className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg bg-white/[0.04] border border-white/[0.06] text-[11px] text-slate-300"
                  >
                    <span className="truncate" title={folder}>
                      {folder}
                    </span>
                    <button
                      type="button"
                      onClick={() =>
                        LibraryService.RemoveFolder(folder).catch(console.error)
                      }
                      aria-label={`Remove folder ${folder}`}
                      className="text-slate-500 hover:text-rose-400 transition-colors shrink-0"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}

            {(library.items || []).length === 0 ? (
              <div className="text-center py-10 text-xs text-slate-500">
                No folders added yet. Click &ldquo;Add Folder&rdquo; above.
              </div>
            ) : (
              (library.items || []).map((item) => renderMediaCard(item))
            )}
          </>
        )}

        {tab === 'playlists' && (
          <>
            <form onSubmit={handleCreatePlaylist} className="flex gap-1.5 mb-3">
              <input
                type="text"
                value={newPlaylistName}
                onChange={(e) => setNewPlaylistName(e.target.value)}
                placeholder="New playlist name..."
                className="flex-1 px-2.5 py-1.5 rounded-lg bg-white/[0.05] border border-white/[0.1] text-xs text-slate-200 placeholder:text-slate-500 focus:outline-none focus:border-cyan-400/50"
              />
              <button
                type="submit"
                aria-label="Create Playlist"
                className="px-2.5 py-1.5 rounded-lg bg-cyan-400/15 text-cyan-200 border border-cyan-400/30 hover:bg-cyan-400/25 transition-colors"
              >
                <Plus className="w-4 h-4" />
              </button>
            </form>

            {(library.playlists || []).length === 0 ? (
              <div className="text-center py-8 text-xs text-slate-500">
                No playlists yet.
              </div>
            ) : (
              (library.playlists || []).map((pl) => (
                <div
                  key={pl.id}
                  className="p-2.5 rounded-xl bg-white/[0.03] border border-white/[0.07] space-y-2"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-slate-200">
                      {pl.name}
                    </span>
                    <span className="text-[10px] text-slate-400">
                      {pl.items?.length || 0} items
                    </span>
                  </div>
                  {(pl.items || []).map((p) => {
                    const item = itemByPath.get(p.toLowerCase());
                    return item ? (
                      renderMediaCard(item)
                    ) : (
                      <div
                        key={p}
                        onClick={() =>
                          onPlayItem({
                            hash: '',
                            path: p,
                            name: p.split(/[\\/]/).pop() || p,
                            folder: '',
                            size: 0,
                            thumbUrl: '',
                            resumePosition: 0,
                            duration: 0,
                            favorite: false,
                          })
                        }
                        className="px-2 py-1.5 rounded-lg bg-white/[0.03] hover:bg-white/[0.07] text-xs text-slate-300 truncate cursor-pointer"
                      >
                        {p.split(/[\\/]/).pop() || p}
                      </div>
                    );
                  })}
                </div>
              ))
            )}
          </>
        )}

        {tab === 'resume' && (
          <>
            {resumeItems.length === 0 ? (
              <div className="text-center py-10 text-xs text-slate-500">
                No partially watched videos.
              </div>
            ) : (
              resumeItems.map((item) => renderMediaCard(item, true))
            )}
          </>
        )}
      </div>
    </aside>
  );
};

export default LibraryDrawer;
