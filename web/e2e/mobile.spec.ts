import { execFileSync } from 'node:child_process';

import { expect, test } from '@playwright/test';

test('keeps the review UI usable in a 393x873 mobile viewport', async ({ page }, testInfo) => {
  const fixture = testInfo.outputPath('mobile.mp4');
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

  const expectNoPageOverflow = async () => {
    const overflow = await page.evaluate(() => {
      const root = document.documentElement;
      return {
        document: root.scrollWidth - root.clientWidth,
        body: document.body.scrollWidth - root.clientWidth,
      };
    });
    expect(overflow.document).toBeLessThanOrEqual(1);
    expect(overflow.body).toBeLessThanOrEqual(1);
  };

  await page.goto('/');
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await expect(page.getByRole('heading', { name: 'Contact Sheet Viewer' })).toBeVisible();
  await expect(page.getByTestId('player-shell')).toBeVisible();
  await expect(page.getByTestId('contact-sheet')).toBeVisible();
  await expectNoPageOverflow();

  await page.getByTestId('file-input').setInputFiles(fixture);
  await expect(page.getByTestId('tile')).toHaveCount(12, { timeout: 15_000 });
  await expectNoPageOverflow();

  await page.getByTestId('cols-input').focus();
  await page.keyboard.press('End');
  const scroller = page.getByTestId('sheet-scroll-area');
  await expect
    .poll(async () => scroller.evaluate((element) => element.scrollWidth - element.clientWidth), {
      timeout: 15_000,
    })
    .toBeGreaterThan(0);
  await expectNoPageOverflow();

  const playToggle = page.getByTestId('play-toggle');
  const playBox = await playToggle.boundingBox();
  expect(playBox).not.toBeNull();
  expect(playBox!.x).toBeGreaterThanOrEqual(0);
  expect(playBox!.x + playBox!.width).toBeLessThanOrEqual(393);

  await playToggle.click();
  const player = page.getByTestId('player');
  await expect
    .poll(async () => player.evaluate((element) => (element as HTMLVideoElement).currentTime), {
      timeout: 5_000,
    })
    .toBeGreaterThan(0.1);

  expect(consoleErrors).toEqual([]);
});
