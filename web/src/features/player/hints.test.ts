import { expect, test } from 'vitest';

import { hdrBadge, videoHints } from './hints';

test('detects HDR transfers and alpha channels', () => {
  expect(videoHints({ colorTransfer: 'smpte2084' })).toEqual({ hdr: true, alpha: false });
  expect(videoHints({ colorTransfer: 'arib-std-b67' })).toEqual({ hdr: true, alpha: false });
  expect(videoHints({ colorTransfer: 'bt709', hasAlpha: true })).toEqual({
    hdr: false,
    alpha: true,
  });
  expect(videoHints({ colorTransfer: 'bt709', hasAlpha: false })).toEqual({
    hdr: false,
    alpha: false,
  });
  expect(videoHints(undefined)).toEqual({ hdr: false, alpha: false });
});

test('describes tone mapping availability', () => {
  expect(hdrBadge(true).label).toContain('tonemap 转 SDR');
  expect(hdrBadge(true).title).toContain('zscale/tonemap');
  expect(hdrBadge(false).label).toContain('无 tonemap');
  expect(hdrBadge(false).title).toContain('色彩可能不准确');
});
