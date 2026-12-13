export type VideoHints = {
  hdr: boolean;
  alpha: boolean;
};

const HDR_TRANSFERS = new Set(['smpte2084', 'arib-std-b67']);

export function videoHints(video?: { colorTransfer?: string; hasAlpha?: boolean }): VideoHints {
  if (!video) {
    return { hdr: false, alpha: false };
  }
  return {
    hdr: HDR_TRANSFERS.has(video.colorTransfer ?? ''),
    alpha: Boolean(video.hasAlpha),
  };
}

export function hdrBadge(tonemapAvailable: boolean): { label: string; title: string } {
  if (tonemapAvailable) {
    return {
      label: 'HDR · tonemap 转 SDR',
      title: 'HDR 源将经 zscale/tonemap 映射为 SDR 播放',
    };
  }
  return {
    label: 'HDR · 无 tonemap，色彩近似',
    title: '当前 FFmpeg 缺少 zscale 或 tonemap，HDR 将直接转码为 SDR，色彩可能不准确',
  };
}
