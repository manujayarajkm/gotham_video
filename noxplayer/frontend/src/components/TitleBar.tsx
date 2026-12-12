import React, { useEffect, useState } from 'react';
import { Events, Window } from '@wailsio/runtime';
import { Copy, Minus, Pin, Square, X } from 'lucide-react';
import { AppLogo } from './AppLogo';

interface WindowStateEvent {
  isMaximised: boolean;
  isFullscreen: boolean;
}

export interface TitleBarProps {
  filename?: string;
  isPlaying?: boolean;
  visible?: boolean;
}

export const TitleBar: React.FC<TitleBarProps> = ({
  filename,
  isPlaying = false,
  visible = true,
}) => {
  const [isPinned, setIsPinned] = useState(false);
  const [isMaximised, setIsMaximised] = useState(false);
  const [isHovered, setIsHovered] = useState(false);

  useEffect(() => {
    Window.IsMaximised()
      .then((max) => setIsMaximised(Boolean(max)))
      .catch(() => {});

    const unsub = Events.On('window:state', (ev: { data?: WindowStateEvent }) => {
      if (ev?.data) {
        setIsMaximised(Boolean(ev.data.isMaximised));
      }
    });

    return () => {
      if (typeof unsub === 'function') {
        unsub();
      }
    };
  }, []);

  const handleTogglePin = async () => {
    const next = !isPinned;
    try {
      await Window.SetAlwaysOnTop(next);
      setIsPinned(next);
    } catch (err) {
      console.error('Failed to toggle Always-On-Top:', err);
    }
  };

  const handleMinimise = () => {
    Window.Minimise().catch(console.error);
  };

  const handleToggleMaximise = () => {
    Window.ToggleMaximise()
      .then(() => Window.IsMaximised())
      .then((max) => setIsMaximised(Boolean(max)))
      .catch(console.error);
  };

  const handleClose = () => {
    Window.Close().catch(console.error);
  };

  const shouldShow = !isPlaying || visible || isHovered;

  return (
    <header
      onMouseEnter={() => setIsHovered(true)}
      onMouseLeave={() => setIsHovered(false)}
      style={{ '--wails-non-client-region': 'caption' } as React.CSSProperties}
      className={[
        'wails-drag fixed top-0 left-0 right-0 z-50 h-11 px-3',
        'flex items-center justify-between gap-3',
        'glass-surface border-t-0 border-x-0',
        'transition-all duration-300 ease-out',
        shouldShow
          ? 'opacity-100 translate-y-0 pointer-events-auto'
          : 'opacity-0 -translate-y-2 pointer-events-none',
      ].join(' ')}
    >
      {/* Left: Brand emblem + title + active filename badge */}
      <div className="flex items-center gap-2.5 min-w-0">
        <div className="flex items-center gap-2 shrink-0">
          <AppLogo size={20} className="drop-shadow-[0_0_8px_rgba(34,211,238,0.25)]" />
          <span className="text-xs font-semibold tracking-[0.14em] uppercase text-slate-200/90">
            NoxPlayer
          </span>
        </div>

        <div className="h-3.5 w-px bg-white/10 shrink-0" />

        <div
          className="flex items-center gap-2 px-2.5 py-0.5 rounded-full bg-white/[0.04] border border-white/[0.08] min-w-0 max-w-[340px]"
          title={filename || 'No media loaded'}
        >
          <span
            className={[
              'w-1.5 h-1.5 rounded-full shrink-0',
              filename
                ? isPlaying
                  ? 'bg-cyan-400 shadow-[0_0_6px_rgba(34,211,238,0.8)]'
                  : 'bg-slate-300'
                : 'bg-slate-500',
            ].join(' ')}
          />
          <span className="text-[11px] font-medium text-slate-300/90 truncate">
            {filename || 'No media loaded'}
          </span>
        </div>
      </div>

      {/* Right: Always-On-Top pin & window controls */}
      <div
        style={{ '--wails-non-client-region': 'no-drag' } as React.CSSProperties}
        className="wails-no-drag flex items-center gap-1 shrink-0"
      >
        <button
          type="button"
          onClick={handleTogglePin}
          title={isPinned ? 'Unpin Always on Top' : 'Pin Always on Top'}
          aria-label="Toggle Always on Top"
          aria-pressed={isPinned}
          className={[
            'h-7 w-7 rounded-md flex items-center justify-center transition-colors duration-150 border',
            isPinned
              ? 'text-cyan-300 bg-cyan-400/15 border-cyan-400/35 shadow-[0_0_10px_rgba(34,211,238,0.18)]'
              : 'text-slate-400 border-transparent hover:text-slate-100 hover:bg-white/[0.08]',
          ].join(' ')}
        >
          <Pin className={['w-3.5 h-3.5 transition-transform duration-150', isPinned ? 'rotate-45' : ''].join(' ')} />
        </button>

        <div className="h-3.5 w-px bg-white/10 mx-0.5" />

        <button
          type="button"
          onClick={handleMinimise}
          title="Minimize"
          aria-label="Minimize window"
          className="h-7 w-8 rounded-md flex items-center justify-center text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors duration-150"
        >
          <Minus className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={handleToggleMaximise}
          title={isMaximised ? 'Restore' : 'Maximize'}
          aria-label={isMaximised ? 'Restore window' : 'Maximize window'}
          className="h-7 w-8 rounded-md flex items-center justify-center text-slate-300 hover:text-white hover:bg-white/[0.08] transition-colors duration-150"
        >
          {isMaximised ? (
            <Copy className="w-3 h-3" />
          ) : (
            <Square className="w-3 h-3" />
          )}
        </button>

        <button
          type="button"
          onClick={handleClose}
          title="Close"
          aria-label="Close window"
          className="h-7 w-8 rounded-md flex items-center justify-center text-slate-300 hover:text-white hover:bg-rose-500/85 transition-colors duration-150"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>
    </header>
  );
};

export default TitleBar;
