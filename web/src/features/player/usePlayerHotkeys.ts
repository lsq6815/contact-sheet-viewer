import { useEffect, useRef } from 'react';

export type PlayerHotkeyHandlers = {
  enabled: boolean;
  onTogglePlayback: () => void;
  onPause: () => void;
  onFrameStep: (direction: -1 | 1) => void;
  onSeekBy: (seconds: number) => void;
  onSeekEdge: (edge: 'start' | 'end') => void;
  onFocusSheet: () => void;
  onFullscreen: () => void;
  onDensityChange: (direction: -1 | 1) => void;
};

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  const tag = target.tagName.toLowerCase();
  return tag === 'input' || tag === 'textarea' || tag === 'select' || target.isContentEditable;
}

export function usePlayerHotkeys(handlers: PlayerHotkeyHandlers): void {
  const ref = useRef(handlers);
  ref.current = handlers;

  useEffect(() => {
    function handleKeyDown(event: KeyboardEvent) {
      const current = ref.current;
      if (!current.enabled || event.defaultPrevented) {
        return;
      }
      if (event.metaKey || event.ctrlKey || event.altKey) {
        return;
      }
      if (isEditableTarget(event.target)) {
        return;
      }

      const key = event.key;
      if (key === ' ' || key === 'Spacebar') {
        event.preventDefault();
        current.onTogglePlayback();
        return;
      }
      if (key === 'ArrowLeft') {
        event.preventDefault();
        if (event.shiftKey) {
          current.onSeekBy(-1);
        } else {
          current.onFrameStep(-1);
        }
        return;
      }
      if (key === 'ArrowRight') {
        event.preventDefault();
        if (event.shiftKey) {
          current.onSeekBy(1);
        } else {
          current.onFrameStep(1);
        }
        return;
      }
      if (key === 'j' || key === 'J') {
        event.preventDefault();
        current.onSeekBy(-1);
        return;
      }
      if (key === 'k' || key === 'K') {
        event.preventDefault();
        current.onPause();
        return;
      }
      if (key === 'l' || key === 'L') {
        event.preventDefault();
        current.onSeekBy(1);
        return;
      }
      if (key === 'Home') {
        event.preventDefault();
        current.onSeekEdge('start');
        return;
      }
      if (key === 'End') {
        event.preventDefault();
        current.onSeekEdge('end');
        return;
      }
      if (key === 'g' || key === 'G') {
        event.preventDefault();
        current.onFocusSheet();
        return;
      }
      if (key === 'f' || key === 'F') {
        event.preventDefault();
        current.onFullscreen();
        return;
      }
      if (key === '+' || key === '=') {
        event.preventDefault();
        current.onDensityChange(1);
        return;
      }
      if (key === '-' || key === '_') {
        event.preventDefault();
        current.onDensityChange(-1);
      }
    }

    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, []);
}
