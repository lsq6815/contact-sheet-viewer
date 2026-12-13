import type { CreateSheetRequest } from '../api/generated';

export const DENSITY_PRESETS = [12, 24, 48, 96] as const;
export const BASE_TILE_WIDTH = 192;
export const COLS_MIN = 2;
export const COLS_MAX = 12;

export type SheetStrategy = NonNullable<CreateSheetRequest['strategy']>;

export type SheetOptions = {
  strategy: SheetStrategy;
  count: number;
  intervalSeconds: number;
  sceneThreshold: number;
  cols: number;
  tileWidth: number;
};

export function defaultSheetOptions(tileWidth = BASE_TILE_WIDTH): SheetOptions {
  return {
    strategy: 'uniform',
    count: 12,
    intervalSeconds: 2,
    sceneThreshold: 0.3,
    cols: 6,
    tileWidth,
  };
}

export function tileWidthForDpr(dpr: number): number {
  const level = !Number.isFinite(dpr) || dpr < 1.5 ? 1 : 2;
  return BASE_TILE_WIDTH * level;
}

export function nextDensity(current: number, direction: -1 | 1): number {
  const presets: readonly number[] = DENSITY_PRESETS;
  let index = 0;
  let bestDistance = Number.POSITIVE_INFINITY;
  presets.forEach((preset, presetIndex) => {
    const distance = Math.abs(preset - current);
    if (distance < bestDistance) {
      bestDistance = distance;
      index = presetIndex;
    }
  });

  const nextIndex = Math.min(Math.max(index + direction, 0), presets.length - 1);
  return presets[nextIndex] ?? current;
}

export function toCreateSheetRequest(options: SheetOptions): CreateSheetRequest {
  return {
    strategy: options.strategy,
    count: options.count,
    intervalSeconds: options.intervalSeconds,
    sceneThreshold: options.sceneThreshold,
    cols: options.cols,
    tileWidth: options.tileWidth,
  };
}

export function optionsKey(options: SheetOptions): string {
  return JSON.stringify(toCreateSheetRequest(options));
}

export function strategyLabel(strategy: string): string {
  switch (strategy) {
    case 'interval':
      return '固定间隔';
    case 'scene':
      return '场景切换';
    case 'keyframe':
      return '关键帧';
    default:
      return '均匀';
  }
}
