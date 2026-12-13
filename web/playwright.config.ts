import path from 'node:path';

import { defineConfig, devices } from '@playwright/test';

const port = 18788;
const binary = path.resolve(
  process.cwd(),
  '..',
  'dist',
  `csviewer${process.platform === 'win32' ? '.exe' : ''}`,
);

export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
  fullyParallel: false,
  workers: 1,
  reporter: 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: 'retain-on-failure',
  },
  webServer: {
    command: `"${binary}" serve --port ${port} --open=false --cache-dir .tmp/e2e-cache --log-level error`,
    url: `http://127.0.0.1:${port}/healthz`,
    reuseExistingServer: !process.env.CI,
    timeout: 30_000,
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
      testIgnore: /mobile\.spec\.ts/,
    },
    {
      name: 'mobile',
      testMatch: /mobile\.spec\.ts/,
      use: {
        ...devices['Pixel 7'],
        viewport: { width: 393, height: 873 },
      },
    },
  ],
});
