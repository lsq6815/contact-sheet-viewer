import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test } from 'vitest';

import type { SheetImage, Tile } from '../../lib/api/generated';
import { HoverPreview } from './HoverPreview';
import { previewStyle } from './hover';

afterEach(cleanup);

const page: SheetImage = {
  assetId: 'asset_page',
  url: '/v1/assets/asset_page',
  width: 1200,
  height: 600,
  cols: 6,
  rows: 4,
  tileWidth: 192,
  tileHeight: 108,
};

const tile: Tile = {
  index: 6,
  time: 1.5,
  frame: 36,
  sheet: 0,
  x: 200,
  y: 100,
  w: 192,
  h: 108,
};

test('crops the enlarged preview from the sheet image', () => {
  const style = previewStyle(page, tile, { x: 500, y: 400 }, { width: 1000, height: 800 });
  expect(style.width).toBe(260);
  expect(style.left).toBe(516);
  expect(style.top).toBe(416);
  expect(style.backgroundImage).toBe('url(/v1/assets/asset_page)');
  expect(style.backgroundSize).toBe('1625px 812.5px');
  const [offsetX, offsetY] = String(style.backgroundPosition)
    .split(' ')
    .map((value) => Number.parseFloat(value));
  expect(offsetX).toBeCloseTo(-((tile.x * 260) / tile.w));
  expect(offsetY).toBeCloseTo(-((tile.y * 260) / tile.w));
});

test('clamps the preview inside the viewport', () => {
  const style = previewStyle(page, tile, { x: 990, y: 790 }, { width: 1000, height: 800 });
  expect(style.left).toBe(1000 - 260 - 16);
  expect(Number(style.top)).toBeLessThanOrEqual(800 - 146.25 - 16 + 0.001);
});

test('renders the hovered timecode', () => {
  render(<HoverPreview target={{ page, tile, x: 200, y: 200 }} />);
  expect(screen.getByTestId('tile-preview')).toBeInTheDocument();
  expect(screen.getByTestId('tile-preview-time')).toHaveTextContent('00:01.500');
});

test('renders nothing without a target', () => {
  render(<HoverPreview />);
  expect(screen.queryByTestId('tile-preview')).not.toBeInTheDocument();
});
