import { describe, expect, test } from 'vitest';

import { clampTime, endTime, frameNumber, frameStepTime, seekByTime } from './seek';

describe('clampTime', () => {
  test('clamps into the media range', () => {
    expect(clampTime(-1, 10)).toBe(0);
    expect(clampTime(5, 10)).toBe(5);
    expect(clampTime(12, 10)).toBe(10);
  });

  test('keeps values when duration is unknown', () => {
    expect(clampTime(5, 0)).toBe(5);
    expect(clampTime(Number.NaN, 10)).toBe(0);
  });
});

describe('frameStepTime', () => {
  test('steps by one nominal frame', () => {
    expect(frameStepTime(1, 24, 1, 2)).toBeCloseTo(1 + 1 / 24);
    expect(frameStepTime(1, 24, -1, 2)).toBeCloseTo(1 - 1 / 24);
  });

  test('falls back to 25 fps and clamps at the edges', () => {
    expect(frameStepTime(0, 0, 1, 2)).toBeCloseTo(0.04);
    expect(frameStepTime(0, 24, -1, 2)).toBe(0);
    expect(frameStepTime(2, 24, 1, 2)).toBe(2);
  });
});

describe('seekByTime and endTime', () => {
  test('offsets and clamps', () => {
    expect(seekByTime(1, 1, 5)).toBe(2);
    expect(seekByTime(4.5, 1, 5)).toBe(5);
  });

  test('end lands just before the duration', () => {
    expect(endTime(2)).toBe(1.999);
    expect(endTime(0)).toBe(0);
  });
});

describe('frameNumber', () => {
  test('rounds seconds into a frame index', () => {
    expect(frameNumber(1, 24)).toBe(24);
    expect(frameNumber(0.02, 24)).toBe(0);
    expect(frameNumber(1, 0)).toBe(0);
  });
});
