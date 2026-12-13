import { unzipSync } from 'fflate';
import { describe, expect, test, vi } from 'vitest';

import type { Sheet } from '../../lib/api/generated';
import { downloadSheet, pageFilename, sanitizeBaseName, zipFilename, zipPages } from './export';

function sheetFixture(pages: number): Sheet {
  return {
    assetId: 'asset_1',
    sourceId: 'src_1',
    params: {
      strategy: 'uniform',
      count: 12,
      intervalSeconds: 2,
      sceneThreshold: 0.3,
      tileWidth: 192,
      cols: 6,
      gap: 8,
      format: 'jpeg',
      quality: 88,
    },
    tiles: [],
    sheets: Array.from({ length: pages }, (_, index) => ({
      assetId: `asset_page_${index}`,
      url: `/v1/assets/asset_page_${index}`,
      width: 120,
      height: 80,
      cols: 6,
      rows: 2,
      tileWidth: 192,
      tileHeight: 108,
    })),
  };
}

function imageResponse(bytes: number[]): Response {
  return new Response(new Uint8Array(bytes), {
    status: 200,
    headers: { 'Content-Type': 'image/jpeg' },
  });
}

describe('filenames', () => {
  test('sanitizes source names while keeping CJK characters', () => {
    expect(sanitizeBaseName('clip.mp4')).toBe('clip');
    expect(sanitizeBaseName('审片 素材 01.mov')).toBe('审片_素材_01');
    expect(sanitizeBaseName('...')).toBe('contact-sheet');
  });

  test('uses a single name for one page and numbered names for many', () => {
    expect(pageFilename('clip.mp4', 0, 1)).toBe('clip-sheet.jpg');
    expect(pageFilename('clip.mp4', 0, 3)).toBe('clip-sheet-01.jpg');
    expect(pageFilename('clip.mp4', 2, 3)).toBe('clip-sheet-03.jpg');
    expect(zipFilename('clip.mp4')).toBe('clip-sheets.zip');
  });
});

test('zipPages stores both pages losslessly', () => {
  const zip = zipPages([
    { name: 'a.jpg', data: new Uint8Array([1, 2]) },
    { name: 'b.jpg', data: new Uint8Array([3, 4]) },
  ]);
  const entries = unzipSync(zip);
  expect(Array.from(entries['a.jpg'] ?? [])).toEqual([1, 2]);
  expect(Array.from(entries['b.jpg'] ?? [])).toEqual([3, 4]);
});

test('downloads a single page directly', async () => {
  const apiFetch = vi.fn(async () => imageResponse([0xff, 0xd8]));
  const save = vi.fn();

  await downloadSheet(sheetFixture(1), 'clip.mp4', { fetch: apiFetch, save });

  expect(apiFetch).toHaveBeenCalledWith('/v1/assets/asset_page_0');
  expect(save).toHaveBeenCalledWith(new Uint8Array([0xff, 0xd8]), 'clip-sheet.jpg', 'image/jpeg');
});

test('zips multiple pages', async () => {
  const apiFetch = vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input);
    return imageResponse(url.endsWith('0') ? [1] : [2]);
  });
  const save = vi.fn();

  await downloadSheet(sheetFixture(2), 'clip.mp4', { fetch: apiFetch, save });

  expect(apiFetch).toHaveBeenCalledTimes(2);
  expect(save).toHaveBeenCalledTimes(1);
  const [data, filename, mime] = save.mock.calls[0] as [Uint8Array, string, string];
  expect(filename).toBe('clip-sheets.zip');
  expect(mime).toBe('application/zip');
  const entries = unzipSync(data);
  expect(Array.from(entries['clip-sheet-01.jpg'] ?? [])).toEqual([1]);
  expect(Array.from(entries['clip-sheet-02.jpg'] ?? [])).toEqual([2]);
});

test('reports failed page downloads', async () => {
  const apiFetch = vi.fn(async () => new Response('missing', { status: 404 }));
  await expect(
    downloadSheet(sheetFixture(1), 'clip.mp4', { fetch: apiFetch, save: vi.fn() }),
  ).rejects.toThrow('HTTP 404');
});
