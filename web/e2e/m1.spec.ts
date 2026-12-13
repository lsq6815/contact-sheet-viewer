import { execFileSync } from 'node:child_process';

import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';

function generateFixture(args: string[], path: string) {
  execFileSync('ffmpeg', ['-hide_banner', '-v', 'error', '-y', ...args, path], { stdio: 'pipe' });
}

async function openMedia(page: Page, path: string) {
  await page.goto('/');
  await expect(page.getByTestId('server-version')).toContainText('0.1.0');
  await page.getByLabel('本地媒体路径').fill(path);
  await page.getByRole('button', { name: '打开', exact: true }).click();
}

test('transcodes ProRes through HLS and plays in the browser', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('prores.mov');
  generateFixture(
    [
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
      'prores_ks',
      '-profile:v',
      '3',
      '-pix_fmt',
      'yuv422p10le',
      '-c:a',
      'pcm_s16le',
    ],
    fixture,
  );

  page.on('response', (response) => {
    if (response.status() >= 400) {
      console.log('HTTP', response.status(), response.url());
    }
  });

  const consoleErrors: string[] = [];
  page.on('console', (message) => {
    if (message.type() === 'error') {
      consoleErrors.push(message.text());
    }
  });

  await openMedia(page, fixture);

  const shell = page.getByTestId('player-shell');
  await expect(shell).toHaveAttribute('data-playback-mode', 'hls', { timeout: 15_000 });

  const player = page.getByTestId('player');
  await expect(player).toBeVisible();
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).readyState), {
      timeout: 15_000,
    })
    .toBeGreaterThanOrEqual(2);

  await page.getByTestId('play-toggle').click();
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime), {
      timeout: 15_000,
    })
    .toBeGreaterThan(0.1);

  await expect(page.getByTestId('tile')).toHaveCount(12, { timeout: 15_000 });
  expect(consoleErrors).toEqual([]);
});

test('plays an animated GIF natively and hides transport controls', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('animated.gif');
  generateFixture(
    ['-f', 'lavfi', '-i', 'testsrc2=size=320x240:rate=10', '-t', '2', '-r', '10'],
    fixture,
  );

  const consoleErrors: string[] = [];
  page.on('console', (message) => {
    if (message.type() === 'error') {
      consoleErrors.push(message.text());
    }
  });

  await openMedia(page, fixture);

  const shell = page.getByTestId('player-shell');
  await expect(shell).toHaveAttribute('data-playback-mode', 'native_image', { timeout: 15_000 });
  await expect(page.getByTestId('animated-player')).toBeVisible();
  await expect(page.getByTestId('native-image-badge')).toHaveText('动图 · 循环播放');
  await expect(page.getByTestId('play-toggle')).toHaveCount(0);

  expect(consoleErrors).toEqual([]);
});
