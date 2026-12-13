import { afterEach, expect, test, vi } from 'vitest';

import { detectPlaybackCapabilities } from './capabilities';

afterEach(() => {
  vi.unstubAllGlobals();
});

test('maps MediaSource support to playback capabilities', () => {
  const supported = new Set([
    'video/mp4; codecs="avc1.640028"',
    'video/webm; codecs="vp9"',
    'audio/mp4; codecs="mp4a.40.2"',
  ]);
  vi.stubGlobal('MediaSource', {
    isTypeSupported: (contentType: string) => supported.has(contentType),
  });

  const capabilities = detectPlaybackCapabilities();

  expect(capabilities.containers).toEqual(['mp4', 'webm']);
  expect(capabilities.videoCodecs).toEqual(['avc1.640028']);
  expect(capabilities.audioCodecs).toEqual(['mp4a.40.2']);
  expect(capabilities.maxWidth).toBe(3840);
});

test('falls back to conservative capabilities without MediaSource', () => {
  vi.stubGlobal('MediaSource', undefined);

  const capabilities = detectPlaybackCapabilities();

  expect(capabilities.containers).toEqual(['mp4']);
  expect(capabilities.videoCodecs).toEqual(['avc1.640028']);
});
