import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';

import { App } from './App';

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
  id: 'src_1',
  path: '/cache/uploads/upload-1/clip.mp4',
  name: 'clip.mp4',
  sizeBytes: 5,
  fingerprint: 'fingerprint',
  probe: {
    kind: 'video',
    durationSeconds: 2,
    formatName: 'mov,mp4,m4a,3gp,3g2,mj2',
    video: {
      codec: 'h264',
      width: 640,
      height: 360,
      fps: 24,
      rotation: 0,
      hasAlpha: false,
    },
  },
  suggestedPlayback: 'direct',
  createdAt: new Date().toISOString(),
};

const sheetBody = {
  assetId: 'asset_00000000000000000000000000000001',
  sourceId: 'src_1',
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
};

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

function jsonResponse(body: unknown, status: number) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function mockOpenFlow() {
  const uploadRequests: RequestInit[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);

    if (url.includes('/v1/session')) {
      return jsonResponse(sessionBody, 200);
    }
    if (url.includes('/v1/capabilities')) {
      return jsonResponse(capabilitiesBody, 200);
    }
    if (url.endsWith('/v1/uploads')) {
      if (init) {
        uploadRequests.push(init);
      }
      return jsonResponse(sourceBody, 201);
    }
    if (url.includes('/sheets')) {
      return jsonResponse(sheetBody, 200);
    }
    if (url.includes('/playback')) {
      return jsonResponse({ mode: 'direct', url: '/v1/sources/src_1/stream' }, 200);
    }

    return jsonResponse({}, 200);
  });

  vi.stubGlobal('fetch', fetchMock);
  return { fetchMock, uploadRequests };
}

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);

      if (url.includes('/v1/session')) {
        return jsonResponse(sessionBody, 200);
      }

      if (url.includes('/v1/capabilities')) {
        return jsonResponse(capabilitiesBody, 200);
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
  expect(screen.getByTestId('app-version')).toHaveTextContent('0.1.0');
  expect(screen.getByTestId('ffmpeg-status')).toHaveTextContent('ffmpeg version test');
});

test('uploads a dropped file and starts the sheet flow', async () => {
  const { fetchMock, uploadRequests } = mockOpenFlow();
  renderApp();

  await waitFor(() => {
    expect(screen.getByTestId('server-version')).toHaveTextContent('0.1.0');
  });

  const file = new File(['video'], 'clip.mp4', { type: 'video/mp4' });
  fireEvent.drop(screen.getByTestId('app-root'), {
    dataTransfer: { files: [file], types: ['Files'] },
  });

  await waitFor(() => {
    expect(uploadRequests).toHaveLength(1);
  });

  const request = uploadRequests[0];
  expect(request?.method).toBe('POST');
  expect(request?.body).toBeInstanceOf(FormData);
  expect((request?.body as FormData).get('file')).toBe(file);

  await waitFor(() => {
    expect(fetchMock.mock.calls.some(([input]) => String(input).includes('/sheets'))).toBe(true);
  });
  expect(await screen.findByText('clip.mp4')).toBeInTheDocument();
});

test('uploads a file chosen from the system file dialog', async () => {
  const { fetchMock, uploadRequests } = mockOpenFlow();
  renderApp();

  await waitFor(() => {
    expect(screen.getByTestId('server-version')).toHaveTextContent('0.1.0');
  });

  const file = new File(['video'], 'clip.mp4', { type: 'video/mp4' });
  fireEvent.change(screen.getByTestId('file-input'), { target: { files: [file] } });

  await waitFor(() => {
    expect(uploadRequests).toHaveLength(1);
  });

  await waitFor(() => {
    expect(fetchMock.mock.calls.some(([input]) => String(input).includes('/sheets'))).toBe(true);
  });
  expect(await screen.findByText('clip.mp4')).toBeInTheDocument();
});

test('rejects files larger than the upload limit without a request', async () => {
  const { uploadRequests } = mockOpenFlow();
  renderApp();

  await waitFor(() => {
    expect(screen.getByTestId('server-version')).toHaveTextContent('0.1.0');
  });

  const file = new File(['video'], 'huge.mp4', { type: 'video/mp4' });
  Object.defineProperty(file, 'size', { value: 53687091201 });
  fireEvent.change(screen.getByTestId('file-input'), { target: { files: [file] } });

  expect(await screen.findByTestId('error-banner')).toHaveTextContent('超过上传上限');
  expect(uploadRequests).toHaveLength(0);

  fireEvent.click(screen.getByTestId('dismiss-error'));
  await waitFor(() => {
    expect(screen.queryByTestId('error-banner')).not.toBeInTheDocument();
  });
});
