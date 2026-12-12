import { useEffect } from 'react';
import { Window } from '@wailsio/runtime';
import * as PlayerService from '../../bindings/noxplayer/internal/player/playerservice';
import type { TrackInfo } from '../../bindings/noxplayer/internal/player/models';

export interface HotkeyOptions {
  volume: number;
  tracks: TrackInfo[];
  onActivity?: () => void;
}

export function useHotkeys({ volume, tracks, onActivity }: HotkeyOptions) {
  useEffect(() => {
    const handleKeyDown = async (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      ) {
        return;
      }

      const key = e.key.toLowerCase();

      switch (key) {
        case ' ': {
          e.preventDefault();
          onActivity?.();
          PlayerService.TogglePlay().catch(console.error);
          break;
        }
        case 'arrowleft': {
          e.preventDefault();
          onActivity?.();
          PlayerService.SeekRelative(-5).catch(console.error);
          break;
        }
        case 'arrowright': {
          e.preventDefault();
          onActivity?.();
          PlayerService.SeekRelative(5).catch(console.error);
          break;
        }
        case 'arrowup': {
          e.preventDefault();
          onActivity?.();
          const nextVol = Math.min(150, Math.round(volume + 5));
          PlayerService.SetVolume(nextVol).catch(console.error);
          break;
        }
        case 'arrowdown': {
          e.preventDefault();
          onActivity?.();
          const nextVol = Math.max(0, Math.round(volume - 5));
          PlayerService.SetVolume(nextVol).catch(console.error);
          break;
        }
        case 'f': {
          e.preventDefault();
          onActivity?.();
          PlayerService.ToggleFullscreen().catch(console.error);
          break;
        }
        case 'm': {
          e.preventDefault();
          onActivity?.();
          PlayerService.ToggleMute().catch(console.error);
          break;
        }
        case 's': {
          e.preventDefault();
          onActivity?.();
          const subTracks = tracks.filter((t) => t.type === 'sub');
          if (subTracks.length === 0) break;
          const activeIdx = subTracks.findIndex((t) => t.selected);
          const nextTrack =
            activeIdx === -1
              ? subTracks[0]
              : activeIdx + 1 < subTracks.length
                ? subTracks[activeIdx + 1]
                : null;
          PlayerService.SetSubtitleTrack(nextTrack ? nextTrack.id : 0).catch(console.error);
          break;
        }
        case 'escape': {
          onActivity?.();
          try {
            const isFs = await Window.IsFullscreen();
            if (isFs) {
              e.preventDefault();
              await Window.UnFullscreen();
            }
          } catch (err) {
            console.error(err);
          }
          break;
        }
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [volume, tracks, onActivity]);
}
