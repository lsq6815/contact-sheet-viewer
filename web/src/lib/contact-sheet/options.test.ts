import { describe, expect, test } from 'vitest';

import {
  DENSITY_PRESETS,
  defaultSheetOptions,
  nextDensity,
  optionsKey,
  strategyLabel,
  tileWidthForDpr,
  toCreateSheetRequest,
} from './options';

describe('tileWidthForDpr', () => {
  test('uses 1x below 1.5 dpr and 2x from 1.5', () => {
    expect(tileWidthForDpr(1)).toBe(192);
    expect(tileWidthForDpr(1.4)).toBe(192);
    expect(tileWidthForDpr(1.5)).toBe(384);
    expect(tileWidthForDpr(2)).toBe(384);
    expect(tileWidthForDpr(Number.NaN)).toBe(192);
  });
});

describe('nextDensity', () => {
  test('moves between presets and stops at the ends', () => {
    expect(DENSITY_PRESETS).toEqual([12, 24, 48, 96]);
    expect(nextDensity(12, 1)).toBe(24);
    expect(nextDensity(24, 1)).toBe(48);
    expect(nextDensity(96, 1)).toBe(96);
    expect(nextDensity(96, -1)).toBe(48);
    expect(nextDensity(11, 1)).toBe(24);
    expect(nextDensity(13, -1)).toBe(12);
  });
});

describe('sheet request options', () => {
  test('maps every sampling field into the API request', () => {
    const options = {
      ...defaultSheetOptions(384),
      strategy: 'scene' as const,
      count: 48,
      intervalSeconds: 5,
      sceneThreshold: 0.5,
      cols: 8,
    };
    expect(toCreateSheetRequest(options)).toEqual({
      strategy: 'scene',
      count: 48,
      intervalSeconds: 5,
      sceneThreshold: 0.5,
      cols: 8,
      tileWidth: 384,
    });
  });

  test('cache keys change with sampling parameters', () => {
    const base = defaultSheetOptions();
    expect(optionsKey(base)).not.toBe(optionsKey({ ...base, strategy: 'keyframe' }));
    expect(optionsKey(base)).not.toBe(optionsKey({ ...base, intervalSeconds: 5 }));
    expect(optionsKey(base)).not.toBe(optionsKey({ ...base, sceneThreshold: 0.5 }));
    expect(optionsKey(base)).not.toBe(optionsKey({ ...base, cols: 8 }));
  });

  test('labels strategies for the toolbar', () => {
    expect(strategyLabel('uniform')).toBe('均匀');
    expect(strategyLabel('interval')).toBe('固定间隔');
    expect(strategyLabel('scene')).toBe('场景切换');
    expect(strategyLabel('keyframe')).toBe('关键帧');
  });
});
