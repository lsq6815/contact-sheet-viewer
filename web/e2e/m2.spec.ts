import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';

import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';

function generateFixture(args: string[], path: string) {
  execFileSync('ffmpeg', ['-hide_banner', '-v', 'error', '-y', ...args, path], { stdio: 'pipe' });
}

async function openMedia(page: Page, path: string) {
  await page.getByLabel('本地媒体路径').fill(path);
  await page.getByRole('button', { name: '打开', exact: true }).click();
}

function collectConsoleErrors(page: Page) {
  const errors: string[] = [];
  page.on('console', (message) => {
    if (message.type() === 'error') {
      errors.push(message.text());
    }
  });
  return errors;
}

function videoFixtureArgs(): string[] {
  return [
    '-f',
    'lavfi',
    '-i',
    'testsrc2=size=640x360:rate=24',
    '-f',
    'lavfi',
    '-i',
    'sine=frequency=440',
    '-t',
    '2',
    '-c:v',
    'libx264',
    '-pix_fmt',
    'yuv420p',
    '-c:a',
    'aac',
    '-movflags',
    '+faststart',
  ];
}

test('switches sampling strategies', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('segments.mp4');
  generateFixture(
    [
      '-f',
      'lavfi',
      '-i',
      'color=c=red:s=320x180:r=24:d=2',
      '-f',
      'lavfi',
      '-i',
      'color=c=blue:s=320x180:r=24:d=2',
      '-f',
      'lavfi',
      '-i',
      'color=c=green:s=320x180:r=24:d=2',
      '-filter_complex',
      '[0:v][1:v][2:v]concat=n=3:v=1:a=0[v]',
      '-map',
      '[v]',
      '-c:v',
      'libx264',
      '-g',
      '24',
      '-pix_fmt',
      'yuv420p',
    ],
    fixture,
  );

  const consoleErrors = collectConsoleErrors(page);
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);

  const tiles = page.getByTestId('tile');
  await expect(tiles).toHaveCount(12, { timeout: 15_000 });

  await page.getByTestId('strategy-select').selectOption('interval');
  await expect(tiles).toHaveCount(3, { timeout: 15_000 });
  await expect(page.getByTestId('sheet-summary')).toContainText('固定间隔');

  await page.getByTestId('strategy-select').selectOption('keyframe');
  await expect(tiles).toHaveCount(6, { timeout: 15_000 });
  await expect(page.getByTestId('sheet-summary')).toContainText('关键帧');

  await page.getByTestId('strategy-select').selectOption('scene');
  await expect(tiles).toHaveCount(2, { timeout: 15_000 });
  await expect(page.getByTestId('sheet-summary')).toContainText('场景切换');

  expect(consoleErrors).toEqual([]);
});

test('dismisses the no-scene-changes error', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('static.mp4');
  generateFixture(
    [
      '-f',
      'lavfi',
      '-i',
      'color=c=gray:s=320x180:r=24:d=2',
      '-c:v',
      'libx264',
      '-pix_fmt',
      'yuv420p',
    ],
    fixture,
  );

  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);
  await expect(page.getByTestId('tile')).toHaveCount(12, { timeout: 15_000 });

  await page.getByTestId('strategy-select').selectOption('scene');
  const banner = page.getByTestId('error-banner');
  await expect(banner).toBeVisible({ timeout: 15_000 });
  await expect(banner).toContainText('未检测到超过当前阈值');
  await expect(banner).not.toContainText('no usable video stream');

  await page.getByTestId('dismiss-error').click();
  await expect(banner).toHaveCount(0);
});

test('changes density and column count', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('density.mp4');
  generateFixture(videoFixtureArgs(), fixture);

  const consoleErrors = collectConsoleErrors(page);
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);

  const tiles = page.getByTestId('tile');
  await expect(tiles).toHaveCount(12, { timeout: 15_000 });

  await page.getByTestId('density-24').click();
  await expect(tiles).toHaveCount(24, { timeout: 15_000 });
  await expect(page.getByTestId('density-24')).toHaveAttribute('aria-pressed', 'true');

  const colsRequest = page.waitForRequest(
    (request) => request.url().includes('/sheets') && request.method() === 'POST',
  );
  await page.getByTestId('cols-input').focus();
  await page.keyboard.press('ArrowRight');
  const request = await colsRequest;
  expect((request.postDataJSON() as { cols?: number }).cols).toBe(7);
  await expect(tiles).toHaveCount(24, { timeout: 15_000 });

  await page.getByTestId('cols-input').focus();
  await page.keyboard.press('End');
  const scroller = page.getByTestId('sheet-scroll-area');
  await expect
    .poll(async () => scroller.evaluate((element) => element.scrollWidth - element.clientWidth), {
      timeout: 15_000,
    })
    .toBeGreaterThan(0);
  const pageOverflow = await page.evaluate(() => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  });
  expect(pageOverflow).toBeLessThanOrEqual(1);

  expect(consoleErrors).toEqual([]);
});

test('shows an enlarged preview with the tile timecode on hover', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('hover.mp4');
  generateFixture(videoFixtureArgs(), fixture);

  const consoleErrors = collectConsoleErrors(page);
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);

  const tiles = page.getByTestId('tile');
  await expect(tiles).toHaveCount(12, { timeout: 15_000 });

  const tile = tiles.nth(6);
  const tileLabel = await tile.locator('span').innerText();
  await tile.hover();

  await expect(page.getByTestId('tile-preview')).toBeVisible();
  await expect(page.getByTestId('tile-preview-time')).toHaveText(tileLabel);
  expect(consoleErrors).toEqual([]);
});

test('steps frames and responds to keyboard shortcuts', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('frames.mp4');
  generateFixture(videoFixtureArgs(), fixture);

  const consoleErrors = collectConsoleErrors(page);
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);

  const player = page.getByTestId('player');
  await expect(player).toBeVisible();
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).readyState), {
      timeout: 15_000,
    })
    .toBeGreaterThanOrEqual(2);

  await page.evaluate(() => {
    const video = document.querySelector('[data-testid="player"]') as HTMLVideoElement | null;
    if (video) {
      video.pause();
      video.currentTime = 0;
    }
  });
  await page.getByTestId('player-shell').click();

  await page.keyboard.press('ArrowRight');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime))
    .toBeGreaterThan(0.03);

  await page.keyboard.press('ArrowLeft');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime))
    .toBeLessThan(0.01);

  await page.evaluate(() => {
    const video = document.querySelector('[data-testid="player"]') as HTMLVideoElement | null;
    if (video) {
      video.currentTime = 0;
    }
  });
  await page.keyboard.press('Shift+ArrowRight');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime))
    .toBeGreaterThan(0.9);

  await page.keyboard.press(' ');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime))
    .toBeGreaterThan(1.1);

  await page.keyboard.press('k');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).paused))
    .toBe(true);

  expect(consoleErrors).toEqual([]);
});

test('exports a single-page sheet as JPEG', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('export.mp4');
  generateFixture(videoFixtureArgs(), fixture);

  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);
  await expect(page.getByTestId('tile')).toHaveCount(12, { timeout: 15_000 });

  const downloadPromise = page.waitForEvent('download');
  await page.getByTestId('export-sheet').click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toMatch(/-sheet\.jpg$/);

  const downloadPath = await download.path();
  expect(downloadPath).toBeTruthy();
  const bytes = readFileSync(downloadPath as string);
  expect(bytes[0]).toBe(0xff);
  expect(bytes[1]).toBe(0xd8);
});

test('labels HDR sources', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('hdr.mp4');
  generateFixture(
    [
      '-f',
      'lavfi',
      '-i',
      'testsrc2=size=320x180:rate=24',
      '-t',
      '2',
      '-c:v',
      'libx264',
      '-pix_fmt',
      'yuv420p',
      '-x264-params',
      'colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc',
      '-movflags',
      '+faststart',
    ],
    fixture,
  );

  const consoleErrors = collectConsoleErrors(page);
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);

  await expect(page.getByTestId('hdr-badge')).toBeVisible({ timeout: 15_000 });
  await expect(page.getByTestId('hdr-badge')).toContainText(
    /HDR · (tonemap 转 SDR|无 tonemap，色彩近似)/,
  );

  await expect(page.getByTestId('player-shell')).toHaveAttribute('data-playback-mode', 'hls', {
    timeout: 15_000,
  });
  const player = page.getByTestId('player');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).readyState), {
      timeout: 15_000,
    })
    .toBeGreaterThanOrEqual(2);
  expect(consoleErrors).toEqual([]);
});

test('labels alpha sources', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('alpha.mov');
  generateFixture(
    [
      '-f',
      'lavfi',
      '-i',
      'testsrc2=size=320x180:rate=24',
      '-t',
      '2',
      '-c:v',
      'prores_ks',
      '-profile:v',
      '4',
      '-pix_fmt',
      'yuva444p10le',
    ],
    fixture,
  );

  const consoleErrors = collectConsoleErrors(page);
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await openMedia(page, fixture);

  await expect(page.getByTestId('alpha-badge')).toBeVisible({ timeout: 15_000 });
  await expect(page.getByTestId('alpha-badge')).toContainText('Alpha · 转码丢失');
  expect(consoleErrors).toEqual([]);
});
