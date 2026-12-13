import { describe, expect, test } from 'vitest';

import { findTileIndex, formatTimecode } from './timecode';

describe('formatTimecode', () => {
  test('formats sub-hour timecodes with milliseconds', () => {
    expect(formatTimecode(0)).toBe('00:00.000');
    expect(formatTimecode(1.5)).toBe('00:01.500');
    expect(formatTimecode(61.25)).toBe('01:01.250');
  });

  test('formats long timecodes with hours', () => {
    expect(formatTimecode(3661.234)).toBe('1:01:01.234');
  });

  test('clamps invalid values', () => {
    expect(formatTimecode(-4)).toBe('00:00.000');
    expect(formatTimecode(Number.NaN)).toBe('00:00.000');
  });
});

describe('findTileIndex', () => {
  const tiles = [{ time: 0.1 }, { time: 0.4 }, { time: 0.7 }, { time: 1.0 }];

  test('returns the tile containing the time', () => {
    expect(findTileIndex(tiles, 0)).toBe(0);
    expect(findTileIndex(tiles, 0.1)).toBe(0);
    expect(findTileIndex(tiles, 0.399)).toBe(0);
    expect(findTileIndex(tiles, 0.4)).toBe(1);
    expect(findTileIndex(tiles, 0.85)).toBe(2);
    expect(findTileIndex(tiles, 5)).toBe(3);
  });

  test('handles empty sheets', () => {
    expect(findTileIndex([], 1)).toBe(-1);
  });
});
