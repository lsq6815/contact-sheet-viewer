import { afterEach, expect, test } from 'vitest';

import { isDesktop } from './desktop';

type TauriWindow = Window & { __TAURI_INTERNALS__?: unknown };

afterEach(() => {
  delete (window as TauriWindow).__TAURI_INTERNALS__;
});

test('detects the Tauri runtime', () => {
  expect(isDesktop()).toBe(false);
  (window as TauriWindow).__TAURI_INTERNALS__ = {};
  expect(isDesktop()).toBe(true);
});
