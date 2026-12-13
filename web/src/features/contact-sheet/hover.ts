import type { CSSProperties } from 'react';

import type { SheetImage, Tile } from '../../lib/api/generated';

export const PREVIEW_WIDTH = 260;
export const PREVIEW_MARGIN = 16;

export type HoverTarget = {
  tile: Tile;
  page: SheetImage;
  x: number;
  y: number;
};

export type Viewport = {
  width: number;
  height: number;
};

export function previewStyle(
  page: SheetImage,
  tile: Tile,
  pointer: { x: number; y: number },
  viewport: Viewport = { width: window.innerWidth, height: window.innerHeight },
): CSSProperties {
  const scale = tile.w > 0 ? PREVIEW_WIDTH / tile.w : 1;
  const height = Math.max(1, tile.h * scale);
  const left = Math.max(
    PREVIEW_MARGIN,
    Math.min(pointer.x + PREVIEW_MARGIN, viewport.width - PREVIEW_WIDTH - PREVIEW_MARGIN),
  );
  const top = Math.max(
    PREVIEW_MARGIN,
    Math.min(pointer.y + PREVIEW_MARGIN, viewport.height - height - PREVIEW_MARGIN),
  );

  return {
    left,
    top,
    width: PREVIEW_WIDTH,
    height,
    backgroundImage: `url(${page.url})`,
    backgroundSize: `${page.width * scale}px ${page.height * scale}px`,
    backgroundPosition: `-${tile.x * scale}px -${tile.y * scale}px`,
  };
}
