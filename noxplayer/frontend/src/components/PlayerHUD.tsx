import React, { useMemo, useRef, useState } from 'react';
import {
  Captions,
  FolderOpen,
  Gauge,
  ListVideo,
  Maximize,
  Minimize,
  Minus,
  Pause,
  PictureInPicture2,
  Play,
  Plus,
  RotateCcw,
  RotateCw,
  SkipBack,
  SkipForward,
  Upload,
  Volume2,
  VolumeX,
} from 'lucide-react';
import * as PlayerService from '../../bindings/noxplayer/internal/player/playerservice';
import type { PlayerState } from '../../bindings/noxplayer/internal/player/models';

const SPEED_OPTIONS = [0.5, 0.75, 1.0, 1.25, 1.5, 2.0];

export function formatTime(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '0:00';
  const total = Math.floor(sec);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) {
    return `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  }
  return `${m}:${String(s).padStart(2, '0')}`;
}

export interface PlayerHUDProps {
  state: PlayerState;
  visible: boolean;
  isFullscreen: boolean;
  hasPrev: boolean;
  hasNext: boolean;
  onPrevTrack: () => void;
  onNextTrack: () => void;
  onToggleLibrary: () => void;
  onOpenFile: () => void;
  onActivity: () => void;
}

export const PlayerHUD: React.FC<PlayerHUDProps> = ({
  state,
  visible,
  isFullscreen,
  hasPrev,
  hasNext,
  onPrevTrack,
  onNextTrack,
  onToggleLibrary,
  onOpenFile,
  onActivity,
}) => {
  const [hovered, setHovered] = useState(false);
  const [showTracksPopover, setShowTracksPopover] = useState(false);
  const [showSpeedPopover, setShowSpeedPopover] = useState(false);
  const [isMiniMode, setIsMiniMode] = useState(false);

  const [scrubTime, setScrubTime] = useState<number | null>(null);
  const [hoverPercent, setHoverPercent] = useState<number | null>(null);
  const [hoverTime, setHoverTime] = useState<number>(0);
  const barRef = useRef<HTMLDivElement | null>(null);
  const draggingRef = useRef(false);

  const duration = state.duration > 0 ? state.duration : 0;
  const displayTime = scrubTime !== null ? scrubTime : state.timePos;
  const progressPct = duration > 0 ? Math.min(100, Math.max(0, (displayTime / duration) * 100)) : 0;
  const bufferedPct =
    duration > 0
      ? Math.min(100, Math.max(progressPct, ((state.timePos + state.cacheDuration) / duration) * 100))
      : 0;

  const audioTracks = useMemo(
    () => (state.tracks || []).filter((t) => t.type === 'audio'),
    [state.tracks],
  );
  const subTracks = useMemo(
    () => (state.tracks || []).filter((t) => t.type === 'sub'),
    [state.tracks],
  );

  const hoverChapter = useMemo(() => {
    if (!state.chapters || state.chapters.length === 0 || hoverPercent === null) return null;
    let active: string | null = null;
    for (const ch of state.chapters) {
      if (hoverTime >= ch.time) {
        active = ch.title || null;
      }
    }
    return active;
  }, [state.chapters, hoverPercent, hoverTime]);

  const computeTimeFromPointer = (clientX: number) => {
    const el = barRef.current;
    if (!el || duration <= 0) return { pct: 0, time: 0 };
    const rect = el.getBoundingClientRect();
    const pct = Math.min(1, Math.max(0, (clientX - rect.left) / rect.width));
    return { pct: pct * 100, time: pct * duration };
  };

  const handlePointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (duration <= 0) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    draggingRef.current = true;
    const { time } = computeTimeFromPointer(e.clientX);
    setScrubTime(time);
    onActivity();
  };

  const handlePointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const { pct, time } = computeTimeFromPointer(e.clientX);
    setHoverPercent(pct);
    setHoverTime(time);
    if (draggingRef.current) {
      setScrubTime(time);
    }
  };

  const handlePointerUp = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!draggingRef.current) return;
    draggingRef.current = false;
    const { time } = computeTimeFromPointer(e.clientX);
    setScrubTime(null);
    PlayerService.Seek(time).catch(console.error);
  };

  const handleVolumeWheel = (e: React.WheelEvent<HTMLDivElement>) => {
    e.preventDefault();
    onActivity();
    const delta = e.deltaY < 0 ? 5 : -5;
    const next = Math.min(150, Math.max(0, Math.round(state.volume + delta)));
    PlayerService.SetVolume(next).catch(console.error);
  };

  const handleToggleMini = async () => {
    try {
      const next = await PlayerService.ToggleMiniMode();
      setIsMiniMode(next);
    } catch (err) {
      console.error(err);
    }
  };

  const shouldShow =
    !state.loaded || state.paused || visible || hovered || showTracksPopover || showSpeedPopover;

  return (
    <div
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => {
        setHovered(false);
        setHoverPercent(null);
      }}
      className={[
        'fixed bottom-4 left-1/2 -translate-x-1/2 z-40 w-[min(92vw,860px)]',
        'transition-all duration-300 ease-out',
        shouldShow
          ? 'opacity-100 translate-y-0 pointer-events-auto'
          : 'opacity-0 translate-y-4 pointer-events-none',
      ].join(' ')}
    >
      {/* Track & Subtitle Popover */}
      {showTracksPopover && (
        <div className="mb-3 ml-auto w-80 rounded-2xl glass-surface p-3.5 shadow-[0_16px_48px_rgba(0,0,0,0.65)] border border-white/[0.12] text-xs">
          <div className="flex items-center justify-between mb-2.5">
            <span className="font-semibold tracking-wide text-slate-200 uppercase text-[11px]">
              Audio & Subtitles
            </span>
            <button
              type="button"
              onClick={() =>
                PlayerService.LoadExternalSubtitle().catch(console.error)
              }
              className="flex items-center gap-1.5 px-2 py-1 rounded-lg bg-cyan-400/15 text-cyan-200 border border-cyan-400/30 hover:bg-cyan-400/25 transition-colors text-[11px]"
            >
              <Upload className="w-3 h-3" />
              Load .srt/.ass
            </button>
          </div>

          {/* Subtitle Sync Delay */}
          <div className="flex items-center justify-between px-2.5 py-1.5 rounded-xl bg-white/[0.04] border border-white/[0.06] mb-3">
            <span className="text-slate-400 text-[11px]">Subtitle Delay</span>
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={() =>
                  PlayerService.SetSubtitleDelay(
                    Number((state.subDelay - 0.1).toFixed(2)),
                  ).catch(console.error)
                }
                className="p-1 rounded-md hover:bg-white/10 text-slate-300"
                aria-label="Decrease subtitle delay"
              >
                <Minus className="w-3 h-3" />
              </button>
              <button
                type="button"
                onClick={() =>
                  PlayerService.SetSubtitleDelay(0).catch(console.error)
                }
                title="Reset subtitle delay"
                className="min-w-[46px] text-center font-mono text-[11px] text-cyan-300 hover:text-cyan-200"
              >
                {state.subDelay >= 0 ? `+${state.subDelay.toFixed(1)}s` : `${state.subDelay.toFixed(1)}s`}
              </button>
              <button
                type="button"
                onClick={() =>
                  PlayerService.SetSubtitleDelay(
                    Number((state.subDelay + 0.1).toFixed(2)),
                  ).catch(console.error)
                }
                className="p-1 rounded-md hover:bg-white/10 text-slate-300"
                aria-label="Increase subtitle delay"
              >
                <Plus className="w-3 h-3" />
              </button>
            </div>
          </div>

          {/* Subtitle Tracks */}
          <div className="mb-2.5">
            <div className="text-[10px] uppercase tracking-wider text-slate-400 mb-1 px-1">
              Subtitles
            </div>
            <div className="max-h-28 overflow-y-auto space-y-1 pr-1">
              <button
                type="button"
                onClick={() =>
                  PlayerService.SetSubtitleTrack(0).catch(console.error)
                }
                className={[
                  'w-full text-left px-2.5 py-1.5 rounded-lg transition-colors flex items-center justify-between',
                  subTracks.every((t) => !t.selected)
                    ? 'bg-cyan-400/15 text-cyan-200 border border-cyan-400/25'
                    : 'text-slate-300 hover:bg-white/[0.06]',
                ].join(' ')}
              >
                <span>Off</span>
              </button>
              {subTracks.map((t) => (
                <button
                  key={`sub-${t.id}`}
                  type="button"
                  onClick={() =>
                    PlayerService.SetSubtitleTrack(t.id).catch(console.error)
                  }
                  className={[
                    'w-full text-left px-2.5 py-1.5 rounded-lg transition-colors flex items-center justify-between gap-2',
                    t.selected
                      ? 'bg-cyan-400/15 text-cyan-200 border border-cyan-400/25'
                      : 'text-slate-300 hover:bg-white/[0.06]',
                  ].join(' ')}
                >
                  <span className="truncate">
                    {t.title || `Track ${t.id}`}
                    {t.external ? ' (Ext)' : ''}
                  </span>
                  <span className="text-[10px] uppercase text-slate-400 shrink-0">
                    {t.lang || t.codec || 'sub'}
                  </span>
                </button>
              ))}
            </div>
          </div>

          {/* Audio Tracks */}
          <div>
            <div className="text-[10px] uppercase tracking-wider text-slate-400 mb-1 px-1">
              Audio
            </div>
            <div className="max-h-24 overflow-y-auto space-y-1 pr-1">
              {audioTracks.length === 0 ? (
                <div className="px-2.5 py-1 text-slate-500">No audio tracks</div>
              ) : (
                audioTracks.map((t) => (
                  <button
                    key={`aud-${t.id}`}
                    type="button"
                    onClick={() =>
                      PlayerService.SetAudioTrack(t.id).catch(console.error)
                    }
                    className={[
                      'w-full text-left px-2.5 py-1.5 rounded-lg transition-colors flex items-center justify-between gap-2',
                      t.selected
                        ? 'bg-cyan-400/15 text-cyan-200 border border-cyan-400/25'
                        : 'text-slate-300 hover:bg-white/[0.06]',
                    ].join(' ')}
                  >
                    <span className="truncate">{t.title || `Audio ${t.id}`}</span>
                    <span className="text-[10px] uppercase text-slate-400 shrink-0">
                      {t.lang || t.codec || 'aud'}
                    </span>
                  </button>
                ))
              )}
            </div>
          </div>
        </div>
      )}

      {/* Playback Speed Popover */}
      {showSpeedPopover && (
        <div className="mb-3 ml-auto mr-24 w-44 rounded-2xl glass-surface p-2 shadow-2xl border border-white/[0.12] flex flex-wrap gap-1">
          {SPEED_OPTIONS.map((rate) => (
            <button
              key={rate}
              type="button"
              onClick={() => {
                PlayerService.SetSpeed(rate).catch(console.error);
                setShowSpeedPopover(false);
              }}
              className={[
                'flex-1 min-w-[54px] py-1.5 rounded-lg text-xs font-medium transition-colors',
                Math.abs(state.speed - rate) < 0.01
                  ? 'bg-cyan-400/20 text-cyan-200 border border-cyan-400/35'
                  : 'text-slate-300 hover:bg-white/[0.08]',
              ].join(' ')}
            >
              {rate}x
            </button>
          ))}
        </div>
      )}

      {/* Main Frosted Glass Control Dock */}
      <div className="rounded-2xl glass-surface backdrop-blur-2xl px-4 py-3 shadow-[0_12px_48px_rgba(0,0,0,0.6),0_0_24px_rgba(34,211,238,0.08)] border border-white/[0.11]">
        {/* Timeline Scrubber */}
        <div className="relative mb-2.5 flex items-center gap-3">
          <span className="text-[11px] font-mono text-slate-300 min-w-[44px]">
            {formatTime(displayTime)}
          </span>

          <div
            ref={barRef}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={handlePointerUp}
            onPointerLeave={() => {
              if (!draggingRef.current) setHoverPercent(null);
            }}
            className="relative flex-1 h-5 flex items-center cursor-pointer group"
          >
            {/* Hover timestamp + chapter tooltip */}
            {hoverPercent !== null && duration > 0 && (
              <div
                style={{ left: `${hoverPercent}%` }}
                className="absolute -top-8 -translate-x-1/2 px-2 py-0.5 rounded-md bg-[#0A0C12]/95 border border-white/15 text-[11px] font-mono text-slate-100 whitespace-nowrap pointer-events-none shadow-lg"
              >
                {formatTime(hoverTime)}
                {hoverChapter ? ` • ${hoverChapter}` : ''}
              </div>
            )}

            {/* Track background */}
            <div className="relative w-full h-1.5 group-hover:h-2 transition-all duration-150 rounded-full bg-white/15 overflow-hidden">
              {/* Buffered indicator */}
              <div
                style={{ width: `${bufferedPct}%` }}
                className="absolute inset-y-0 left-0 bg-white/20 rounded-full"
              />
              {/* Active progress */}
              <div
                style={{ width: `${progressPct}%` }}
                className="absolute inset-y-0 left-0 bg-gradient-to-r from-cyan-400 to-sky-300 rounded-full shadow-[0_0_10px_rgba(34,211,238,0.6)]"
              />
            </div>

            {/* Chapter markers */}
            {duration > 0 &&
              (state.chapters || []).map((ch, idx) => {
                const pct = Math.min(100, Math.max(0, (ch.time / duration) * 100));
                return (
                  <div
                    key={`${ch.time}-${idx}`}
                    style={{ left: `${pct}%` }}
                    title={ch.title || `Chapter ${idx + 1}`}
                    className="absolute w-0.5 h-2.5 bg-white/60 rounded-full pointer-events-none -translate-x-1/2"
                  />
                );
              })}

            {/* Scrub thumb */}
            <div
              style={{ left: `${progressPct}%` }}
              className="absolute w-3.5 h-3.5 -translate-x-1/2 rounded-full bg-white shadow-[0_0_10px_rgba(34,211,238,0.9)] opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none"
            />
          </div>

          <span className="text-[11px] font-mono text-slate-400 min-w-[44px] text-right">
            {formatTime(duration)}
          </span>
        </div>

        {/* Controls Row */}
        <div className="flex items-center justify-between gap-2">
          {/* Left: Library + Open + Volume */}
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={onToggleLibrary}
              title="Library & Queue"
              aria-label="Toggle Library Drawer"
              className="p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors"
            >
              <ListVideo className="w-4 h-4" />
            </button>

            <button
              type="button"
              onClick={onOpenFile}
              title="Open Video File"
              aria-label="Open Video File"
              className="p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors"
            >
              <FolderOpen className="w-4 h-4" />
            </button>

            {/* Volume with scroll-wheel support */}
            <div
              onWheel={handleVolumeWheel}
              className="hidden sm:flex items-center gap-1.5 px-2 py-1 rounded-xl hover:bg-white/[0.05] transition-colors"
              title={`Volume: ${Math.round(state.volume)}% (scroll to adjust)`}
            >
              <button
                type="button"
                onClick={() => PlayerService.ToggleMute().catch(console.error)}
                aria-label="Toggle Mute"
                className="text-slate-300 hover:text-white transition-colors"
              >
                {state.muted || state.volume === 0 ? (
                  <VolumeX className="w-4 h-4 text-rose-400" />
                ) : (
                  <Volume2 className="w-4 h-4" />
                )}
              </button>
              <input
                type="range"
                min={0}
                max={150}
                value={Math.round(state.volume)}
                onChange={(e) =>
                  PlayerService.SetVolume(Number(e.target.value)).catch(console.error)
                }
                aria-label="Volume"
                className="w-20 accent-cyan-400 cursor-pointer h-1"
              />
            </div>
          </div>

          {/* Center: Transport Controls */}
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={onPrevTrack}
              disabled={!hasPrev}
              title="Previous in Folder"
              aria-label="Previous Video"
              className="p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] disabled:opacity-30 disabled:pointer-events-none transition-colors"
            >
              <SkipBack className="w-4 h-4" />
            </button>

            <button
              type="button"
              onClick={() => PlayerService.SeekRelative(-10).catch(console.error)}
              title="Seek -10s"
              aria-label="Seek back 10 seconds"
              className="relative p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors"
            >
              <RotateCcw className="w-4 h-4" />
              <span className="sr-only">-10s</span>
            </button>

            <button
              type="button"
              onClick={() => PlayerService.TogglePlay().catch(console.error)}
              title={state.paused ? 'Play (Space)' : 'Pause (Space)'}
              aria-label={state.paused ? 'Play' : 'Pause'}
              className="w-10 h-10 rounded-full flex items-center justify-center bg-cyan-400/20 text-cyan-200 border border-cyan-400/45 shadow-[0_0_20px_rgba(34,211,238,0.35)] hover:bg-cyan-400/30 hover:scale-105 active:scale-95 transition-all"
            >
              {state.paused ? (
                <Play className="w-4 h-4 fill-current ml-0.5" />
              ) : (
                <Pause className="w-4 h-4 fill-current" />
              )}
            </button>

            <button
              type="button"
              onClick={() => PlayerService.SeekRelative(10).catch(console.error)}
              title="Seek +10s"
              aria-label="Seek forward 10 seconds"
              className="relative p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors"
            >
              <RotateCw className="w-4 h-4" />
              <span className="sr-only">+10s</span>
            </button>

            <button
              type="button"
              onClick={onNextTrack}
              disabled={!hasNext}
              title="Next in Folder"
              aria-label="Next Video"
              className="p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] disabled:opacity-30 disabled:pointer-events-none transition-colors"
            >
              <SkipForward className="w-4 h-4" />
            </button>
          </div>

          {/* Right: Speed, Tracks, Mini PiP, Fullscreen */}
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={() => {
                setShowSpeedPopover((s) => !s);
                setShowTracksPopover(false);
              }}
              title="Playback Speed"
              aria-label="Playback Speed"
              className={[
                'px-2.5 py-1 rounded-full text-[11px] font-medium flex items-center gap-1 border transition-colors',
                showSpeedPopover || Math.abs(state.speed - 1.0) > 0.01
                  ? 'bg-cyan-400/15 text-cyan-200 border-cyan-400/30'
                  : 'bg-white/[0.04] text-slate-300 border-white/[0.08] hover:bg-white/[0.08]',
              ].join(' ')}
            >
              <Gauge className="w-3 h-3" />
              {state.speed.toFixed(state.speed % 1 === 0 ? 1 : 2).replace(/0$/, '')}x
            </button>

            <button
              type="button"
              onClick={() => {
                setShowTracksPopover((s) => !s);
                setShowSpeedPopover(false);
              }}
              title="Subtitles & Audio Tracks"
              aria-label="Subtitles and Audio Tracks"
              className={[
                'p-2 rounded-xl transition-colors',
                showTracksPopover
                  ? 'bg-cyan-400/15 text-cyan-200'
                  : 'text-slate-300 hover:text-white hover:bg-white/[0.08]',
              ].join(' ')}
            >
              <Captions className="w-4 h-4" />
            </button>

            <button
              type="button"
              onClick={handleToggleMini}
              title="Mini Picture-in-Picture (420x240)"
              aria-label="Toggle Mini Picture-in-Picture"
              className={[
                'p-2 rounded-xl transition-colors',
                isMiniMode
                  ? 'bg-cyan-400/15 text-cyan-200'
                  : 'text-slate-300 hover:text-white hover:bg-white/[0.08]',
              ].join(' ')}
            >
              <PictureInPicture2 className="w-4 h-4" />
            </button>

            <button
              type="button"
              onClick={() => PlayerService.ToggleFullscreen().catch(console.error)}
              title="Fullscreen (F)"
              aria-label="Toggle Fullscreen"
              className="p-2 rounded-xl text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors"
            >
              {isFullscreen ? (
                <Minimize className="w-4 h-4" />
              ) : (
                <Maximize className="w-4 h-4" />
              )}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};

export default PlayerHUD;
