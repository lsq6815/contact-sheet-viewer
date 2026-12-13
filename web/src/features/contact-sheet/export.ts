import { zipSync } from 'fflate';

import type { Sheet } from '../../lib/api/generated';

export type ExportFile = {
  name: string;
  data: Uint8Array;
};

export type ExportDeps = {
  fetch: (input: RequestInfo | URL) => Promise<Response>;
  save: (data: Uint8Array, filename: string, mime: string) => void;
};

export function sanitizeBaseName(name: string): string {
  const withoutExtension = name.replace(/\.[^.\\/]+$/, '');
  const sanitized = withoutExtension
    .replace(/[^\p{L}\p{N}._-]+/gu, '_')
    .replace(/^[._-]+|[._-]+$/g, '');
  return sanitized || 'contact-sheet';
}

export function pageFilename(sourceName: string, pageIndex: number, total: number): string {
  const base = sanitizeBaseName(sourceName);
  if (total <= 1) {
    return `${base}-sheet.jpg`;
  }
  return `${base}-sheet-${String(pageIndex + 1).padStart(2, '0')}.jpg`;
}

export function zipFilename(sourceName: string): string {
  return `${sanitizeBaseName(sourceName)}-sheets.zip`;
}

export function zipPages(files: ExportFile[]): Uint8Array {
  const entries: Record<string, Uint8Array> = {};
  for (const file of files) {
    entries[file.name] = file.data;
  }
  return zipSync(entries, { level: 0 });
}

export function saveFile(data: Uint8Array, filename: string, mime: string): void {
  const body = new Blob([data.slice()], { type: mime });
  const url = URL.createObjectURL(body);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
}

export async function downloadSheet(
  sheet: Sheet,
  sourceName: string,
  deps: Partial<ExportDeps> = {},
): Promise<void> {
  if (sheet.sheets.length === 0) {
    throw new Error('拼图还没有可导出的图片。');
  }

  const apiFetch = deps.fetch ?? ((input: RequestInfo | URL) => fetch(input));
  const save = deps.save ?? saveFile;
  const total = sheet.sheets.length;

  const files = await Promise.all(
    sheet.sheets.map(async (page, index) => {
      const response = await apiFetch(page.url);
      if (!response.ok) {
        throw new Error(`下载第 ${index + 1} 页失败（HTTP ${response.status}）。`);
      }
      return {
        name: pageFilename(sourceName, index, total),
        data: new Uint8Array(await response.arrayBuffer()),
      };
    }),
  );

  if (files.length === 1) {
    save(files[0].data, files[0].name, 'image/jpeg');
    return;
  }

  save(zipPages(files), zipFilename(sourceName), 'application/zip');
}
