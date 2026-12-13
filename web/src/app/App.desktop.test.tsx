import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';

import { App } from './App';

const mocks = vi.hoisted(() => ({
  pickMediaFile: vi.fn(),
}));

vi.mock('../lib/desktop', () => ({
  isDesktop: () => true,
  pickMediaFile: mocks.pickMediaFile,
}));

const sessionBody = {
  csrfToken: 'csrf-token',
  expiresAt: new Date(Date.now() + 3_600_000).toISOString(),
  version: '0.1.0',
};

const capabilitiesBody = {
  serverVersion: '0.1.0',
  goVersion: 'go1.27.5',
  ffmpeg: { available: true, version: 'ffmpeg version test' },
  features: ['health', 'capabilities', 'session', 'uploads'],
  limits: { maxTiles: 500, maxUploadBytes: 53687091200 },
};

const sourceBody = {
  id: 'src_desktop',
  path: '/tmp/clip.mp4',
  name: 'clip.mp4',
  sizeBytes: 5,
  fingerprint: 'fingerprint',
  probe: {
    kind: 'video',
    durationSeconds: 2,
    formatName: 'mov,mp4,m4a,3gp,3g2,mj2',
    video: { codec: 'h264', width: 640, height: 360, fps: 24, rotation: 0, hasAlpha: false },
  },
  suggestedPlayback: 'direct',
  createdAt: new Date().toISOString(),
};

function jsonResponse(body: unknown, status: number) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

beforeEach(() => {
  mocks.pickMediaFile.mockResolvedValue('/tmp/clip.mp4');
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes('/v1/session')) {
        return jsonResponse(sessionBody, 200);
      }
      if (url.includes('/v1/capabilities')) {
        return jsonResponse(capabilitiesBody, 200);
      }
      if (url.endsWith('/v1/sources') && init?.method === 'POST') {
        return jsonResponse(sourceBody, 201);
      }
      if (url.endsWith('/v1/uploads') && init?.method === 'POST') {
        return jsonResponse(sourceBody, 201);
      }
      if (url.includes('/sheets')) {
        return jsonResponse(
          {
            assetId: 'asset_1',
            sourceId: 'src_desktop',
            params: {
              strategy: 'uniform',
              count: 12,
              intervalSeconds: 2,
              sceneThreshold: 0.3,
              tileWidth: 192,
              cols: 6,
              gap: 8,
              format: 'jpeg',
              quality: 88,
            },
            sheets: [],
            tiles: [],
          },
          200,
        );
      }
      if (url.includes('/playback')) {
        return jsonResponse({ mode: 'direct', url: '/v1/sources/src_desktop/stream' }, 200);
      }
      return jsonResponse({}, 200);
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

test('desktop picker registers the selected path with the sidecar', async () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>,
  );

  await waitFor(() => {
    expect(screen.getByTestId('server-version')).toHaveTextContent('0.1.0');
  });

  fireEvent.click(screen.getByRole('button', { name: '选择文件' }));

  await waitFor(() => {
    expect(mocks.pickMediaFile).toHaveBeenCalledTimes(1);
  });
  await waitFor(() => {
    expect(screen.getByLabelText('本地媒体路径')).toHaveValue('/tmp/clip.mp4');
  });
  await waitFor(() => {
    expect(fetch).toHaveBeenCalledWith(
      '/v1/sources',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ path: '/tmp/clip.mp4' }),
      }),
    );
  });
  expect(await screen.findByText('clip.mp4')).toBeInTheDocument();
});

test('desktop drag and drop uploads a dropped gif through the browser upload path', async () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>,
  );

  await waitFor(() => {
    expect(screen.getByTestId('server-version')).toHaveTextContent('0.1.0');
  });

  const file = new File(['gif'], 'anim.gif', { type: 'image/gif' });
  fireEvent.drop(screen.getByTestId('app-root'), {
    dataTransfer: { files: [file], types: ['Files'] },
  });

  await waitFor(() => {
    expect(
      vi
        .mocked(fetch)
        .mock.calls.some(
          ([input, init]) => String(input) === '/v1/uploads' && init?.method === 'POST',
        ),
    ).toBe(true);
  });

  const uploadCall = vi.mocked(fetch).mock.calls.find(([input]) => String(input) === '/v1/uploads');
  expect((uploadCall?.[1]?.body as FormData).get('file')).toBe(file);
  expect(mocks.pickMediaFile).not.toHaveBeenCalled();

  await waitFor(() => {
    expect(vi.mocked(fetch).mock.calls.some(([input]) => String(input).includes('/sheets'))).toBe(
      true,
    );
  });
});
