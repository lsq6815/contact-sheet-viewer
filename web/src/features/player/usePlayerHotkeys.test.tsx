import { cleanup, fireEvent, renderHook } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';

import { usePlayerHotkeys } from './usePlayerHotkeys';
import type { PlayerHotkeyHandlers } from './usePlayerHotkeys';

afterEach(cleanup);

function setup(overrides: Partial<PlayerHotkeyHandlers> = {}) {
  const handlers: PlayerHotkeyHandlers = {
    enabled: true,
    onTogglePlayback: vi.fn(),
    onPause: vi.fn(),
    onFrameStep: vi.fn(),
    onSeekBy: vi.fn(),
    onSeekEdge: vi.fn(),
    onFocusSheet: vi.fn(),
    onFullscreen: vi.fn(),
    onDensityChange: vi.fn(),
    ...overrides,
  };
  renderHook(() => usePlayerHotkeys(handlers));
  return handlers;
}

test('maps playback, frame, and seek shortcuts', () => {
  const handlers = setup();

  fireEvent.keyDown(window, { key: ' ' });
  expect(handlers.onTogglePlayback).toHaveBeenCalledTimes(1);

  fireEvent.keyDown(window, { key: 'ArrowRight' });
  expect(handlers.onFrameStep).toHaveBeenLastCalledWith(1);

  fireEvent.keyDown(window, { key: 'ArrowLeft' });
  expect(handlers.onFrameStep).toHaveBeenLastCalledWith(-1);

  fireEvent.keyDown(window, { key: 'ArrowRight', shiftKey: true });
  expect(handlers.onSeekBy).toHaveBeenLastCalledWith(1);

  fireEvent.keyDown(window, { key: 'j' });
  expect(handlers.onSeekBy).toHaveBeenLastCalledWith(-1);

  fireEvent.keyDown(window, { key: 'k' });
  expect(handlers.onPause).toHaveBeenCalledTimes(1);

  fireEvent.keyDown(window, { key: 'L' });
  expect(handlers.onSeekBy).toHaveBeenLastCalledWith(1);

  fireEvent.keyDown(window, { key: 'Home' });
  expect(handlers.onSeekEdge).toHaveBeenLastCalledWith('start');

  fireEvent.keyDown(window, { key: 'End' });
  expect(handlers.onSeekEdge).toHaveBeenLastCalledWith('end');
});

test('maps editor shortcuts', () => {
  const handlers = setup();

  fireEvent.keyDown(window, { key: 'g' });
  expect(handlers.onFocusSheet).toHaveBeenCalledTimes(1);

  fireEvent.keyDown(window, { key: 'F' });
  expect(handlers.onFullscreen).toHaveBeenCalledTimes(1);

  fireEvent.keyDown(window, { key: '+' });
  expect(handlers.onDensityChange).toHaveBeenLastCalledWith(1);

  fireEvent.keyDown(window, { key: '-' });
  expect(handlers.onDensityChange).toHaveBeenLastCalledWith(-1);
});

test('ignores editable targets, modifier keys, and disabled mode', () => {
  const handlers = setup();
  const input = document.createElement('input');
  document.body.appendChild(input);

  fireEvent.keyDown(input, { key: 'ArrowRight' });
  fireEvent.keyDown(window, { key: 'ArrowRight', ctrlKey: true });
  expect(handlers.onFrameStep).not.toHaveBeenCalled();
  input.remove();

  const disabled = setup({ enabled: false });
  fireEvent.keyDown(window, { key: ' ' });
  expect(disabled.onTogglePlayback).not.toHaveBeenCalled();
});
