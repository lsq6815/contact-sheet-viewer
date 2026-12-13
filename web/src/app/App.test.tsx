import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';

import { App } from './App';

function renderApp() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);

      if (url.includes('/v1/session')) {
        return new Response(
          JSON.stringify({
            csrfToken: 'csrf-token',
            expiresAt: new Date(Date.now() + 3_600_000).toISOString(),
            version: '0.1.0',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }

      if (url.includes('/v1/capabilities')) {
        return new Response(
          JSON.stringify({
            serverVersion: '0.1.0',
            goVersion: 'go1.27.5',
            ffmpeg: { available: true, version: 'ffmpeg version test' },
            features: ['health', 'capabilities', 'session'],
            limits: { maxTiles: 500, maxUploadBytes: 53687091200 },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }

      return new Response('{}', { status: 200 });
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

test('renders the app shell and server capabilities', async () => {
  renderApp();

  expect(screen.getByRole('heading', { name: 'Contact Sheet Viewer' })).toBeInTheDocument();
  expect(screen.getByTestId('contact-sheet')).toBeInTheDocument();

  await waitFor(() => {
    expect(screen.getByTestId('server-version')).toHaveTextContent('0.1.0');
  });
  expect(screen.getByTestId('ffmpeg-status')).toHaveTextContent('ffmpeg version test');
});
