import { execFileSync } from 'node:child_process';

import { expect, test } from '@playwright/test';

test('opens an MP4, renders 12 tiles in time, plays, and seeks from a tile', async ({
  page,
}, testInfo) => {
  const fixture = testInfo.outputPath('fixture.mp4');
  execFileSync(
    'ffmpeg',
    [
      '-hide_banner',
      '-v',
      'error',
      '-y',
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
      fixture,
    ],
    { stdio: 'pipe' },
  );

  const consoleErrors: string[] = [];
  page.on('console', (message) => {
    if (message.type() === 'error') {
      consoleErrors.push(message.text());
    }
  });

  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);

  const started = Date.now();
  await page.getByLabel('本地媒体路径').fill(fixture);
  await page.getByRole('button', { name: '打开', exact: true }).click();

  const tiles = page.getByTestId('tile');
  await expect(tiles).toHaveCount(12, { timeout: 5_000 });
  const sheetLatency = Date.now() - started;
  expect(sheetLatency, '12 tiles should appear within 2 seconds').toBeLessThan(2_000);

  const player = page.getByTestId('player');
  await expect(player).toBeVisible();
  await page.getByTestId('play-toggle').click();
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime), {
      timeout: 5_000,
    })
    .toBeGreaterThan(0.1);

  const tile = tiles.nth(6);
  const expectedTime = Number(await tile.getAttribute('data-time'));
  expect(expectedTime).toBeGreaterThan(0);
  await tile.click();

  await expect
    .poll(
      async () =>
        Math.abs(
          (await player.evaluate((element) => (element as HTMLVideoElement).currentTime)) -
            expectedTime,
        ),
      { timeout: 5_000 },
    )
    .toBeLessThanOrEqual(1 / 24);

  expect(consoleErrors).toEqual([]);
});
