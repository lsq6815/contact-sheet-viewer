import { expect, test } from '@playwright/test';

test('renders the app shell and server capabilities', async ({ page }) => {
  const consoleErrors: string[] = [];
  page.on('console', (message) => {
    if (message.type() === 'error') {
      consoleErrors.push(message.text());
    }
  });

  await page.goto('/');

  await expect(page.getByRole('heading', { name: 'Contact Sheet Viewer' })).toBeVisible();
  await expect(page.getByTestId('contact-sheet')).toBeVisible();
  await expect(page.getByTestId('server-version')).toHaveText(/^\d+\.\d+\.\d+$/);
  await expect(page.getByTestId('ffmpeg-status')).toBeVisible();
  await expect(page.getByText('12 格 · 均匀')).toBeVisible();

  expect(consoleErrors).toEqual([]);
});
