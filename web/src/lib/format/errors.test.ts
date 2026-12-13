import { expect, test } from 'vitest';

import { formatJobError } from './errors';

test('explains scene sampling failures with actionable guidance', () => {
  const message =
    'no scene changes detected above threshold 0.30; lower the threshold or choose another sampling method';
  const formatted = formatJobError(message);
  expect(formatted).toContain('降低场景阈值');
  expect(formatted).toContain('均匀/固定间隔/关键帧');
  expect(formatted).not.toContain('no usable video stream');
});

test('explains missing keyframes', () => {
  expect(formatJobError('no keyframes found')).toContain('改用其他采样方式');
});

test('passes through unrelated errors', () => {
  expect(formatJobError('ffmpeg is unavailable')).toBe('ffmpeg is unavailable');
});
