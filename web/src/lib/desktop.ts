type TauriWindow = Window & { __TAURI_INTERNALS__?: unknown };

export function isDesktop(): boolean {
  return typeof window !== 'undefined' && Boolean((window as TauriWindow).__TAURI_INTERNALS__);
}

const mediaExtensions = [
  'mp4',
  'm4v',
  'mov',
  'mkv',
  'webm',
  'avi',
  'gif',
  'apng',
  'webp',
  'hevc',
  'mxf',
];

export async function pickMediaFile(): Promise<string | null> {
  const { open } = await import('@tauri-apps/plugin-dialog');
  const selected = await open({
    multiple: false,
    directory: false,
    title: '打开媒体',
    filters: [{ name: '媒体文件', extensions: mediaExtensions }],
  });
  return typeof selected === 'string' ? selected : null;
}
