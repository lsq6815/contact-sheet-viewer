import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { Film, Grid2X2, Pause, Play, Server } from 'lucide-react';

import {
  useCreateSheet,
  useCreateSource,
  useGetCapabilities,
  useGetSession,
  type Problem,
  type Sheet,
  type Tile,
} from '../lib/api/generated';
import { ApiError, setCsrfToken } from '../lib/api/http';
import { findTileIndex, formatTimecode } from '../lib/format/timecode';
import { usePlayerStore } from '../stores/player';

export function App() {
  const session = useGetSession();
  const capabilities = useGetCapabilities({
    query: { enabled: Boolean(session.data) },
  });

  const sessionData = session.data?.data;
  const capabilitiesData = capabilities.data;
  const capabilitiesBody = capabilitiesData?.status === 200 ? capabilitiesData.data : undefined;

  const [path, setPath] = useState('');
  const [sheet, setSheet] = useState<Sheet>();
  const videoRef = useRef<HTMLVideoElement>(null);

  const isPlaying = usePlayerStore((state) => state.isPlaying);
  const currentTime = usePlayerStore((state) => state.currentTime);
  const duration = usePlayerStore((state) => state.duration);
  const setIsPlaying = usePlayerStore((state) => state.setIsPlaying);
  const setCurrentTime = usePlayerStore((state) => state.setCurrentTime);
  const setDuration = usePlayerStore((state) => state.setDuration);
  const resetPlayer = usePlayerStore((state) => state.reset);

  const createSheet = useCreateSheet({
    mutation: {
      onSuccess: (response) => {
        if (response.status === 200) {
          setSheet(response.data);
        }
      },
    },
  });

  const createSource = useCreateSource({
    mutation: {
      onSuccess: (response) => {
        if (response.status !== 201) {
          return;
        }
        resetPlayer();
        setSheet(undefined);
        createSheet.mutate({
          sourceId: response.data.id,
          data: { count: 12 },
        });
      },
    },
  });

  useEffect(() => {
    if (sessionData) {
      setCsrfToken(sessionData.csrfToken);
    }
  }, [sessionData]);

  const source = createSource.data?.status === 201 ? createSource.data.data : undefined;
  const ffmpeg = capabilitiesBody?.ffmpeg;
  const busy = createSource.isPending || createSheet.isPending;
  const error = createSource.error ?? createSheet.error;
  const activeIndex = sheet ? findTileIndex(sheet.tiles, currentTime) : -1;
  const streamUrl = source ? `/v1/sources/${source.id}/stream` : undefined;

  function handleOpen(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = path.trim();
    if (!trimmed) {
      return;
    }
    resetPlayer();
    setSheet(undefined);
    createSource.reset();
    createSource.mutate({ data: { path: trimmed } });
  }

  async function togglePlayback() {
    const video = videoRef.current;
    if (!video) {
      return;
    }
    if (video.paused) {
      await video.play().catch(() => undefined);
    } else {
      video.pause();
    }
  }

  function seekTo(tile: Tile) {
    setCurrentTime(tile.time);
    const video = videoRef.current;
    if (!video) {
      return;
    }

    const apply = () => {
      try {
        video.currentTime = tile.time;
      } catch {
        // The media element may not be seekable yet; retry after metadata.
      }
    };

    if (video.readyState >= 1) {
      apply();
    } else {
      video.addEventListener('loadedmetadata', apply, { once: true });
    }
  }

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100">
      <header className="flex items-center justify-between border-b border-zinc-800 px-6 py-4">
        <div className="flex items-center gap-3">
          <Film className="h-6 w-6 text-emerald-400" aria-hidden="true" />
          <div>
            <h1 className="text-lg font-semibold tracking-tight">Contact Sheet Viewer</h1>
            <p className="text-xs text-zinc-500">Local-first contact sheets · 0.1.0</p>
          </div>
        </div>
        <span className="rounded-full border border-zinc-700 px-3 py-1 text-xs text-zinc-400">
          M0
        </span>
      </header>

      <form
        onSubmit={handleOpen}
        className="flex flex-col gap-3 border-b border-zinc-800 px-6 py-4 sm:flex-row sm:items-center"
      >
        <label htmlFor="media-path" className="text-sm text-zinc-400">
          本地媒体路径
        </label>
        <input
          id="media-path"
          aria-label="本地媒体路径"
          value={path}
          onChange={(event) => setPath(event.target.value)}
          placeholder="C:\videos\clip.mp4"
          className="min-w-0 flex-1 rounded-md border border-zinc-700 bg-zinc-900 px-3 py-2 text-sm text-zinc-100 outline-none placeholder:text-zinc-600 focus:border-emerald-500"
          spellCheck={false}
        />
        <button
          type="submit"
          disabled={!sessionData || busy || path.trim() === ''}
          className="inline-flex items-center justify-center gap-2 rounded-md bg-emerald-500 px-4 py-2 text-sm font-medium text-emerald-950 transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <Film className="h-4 w-4" aria-hidden="true" />
          打开
        </button>
      </form>

      {error ? (
        <div
          role="alert"
          data-testid="error-banner"
          className="mx-6 mt-4 rounded-lg border border-red-900 bg-red-950/40 px-4 py-3 text-sm text-red-300"
        >
          {describeError(error)}
        </div>
      ) : null}

      <main className="grid gap-5 p-6 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60">
          <div className="flex items-center justify-between border-b border-zinc-800 px-4 py-3">
            <h2 className="flex items-center gap-2 text-sm font-medium">
              <Play className="h-4 w-4" aria-hidden="true" />
              播放器
            </h2>
            <span className="max-w-[60%] truncate text-xs text-zinc-500">
              {source ? source.name : '等待打开媒体'}
            </span>
          </div>

          <div className="flex aspect-video items-center justify-center bg-[radial-gradient(circle_at_center,_#1f2937_0%,_#09090b_72%)]">
            {source && streamUrl ? (
              <video
                ref={videoRef}
                data-testid="player"
                src={streamUrl}
                preload="metadata"
                className="h-full w-full bg-black object-contain"
                onPlay={() => setIsPlaying(true)}
                onPause={() => setIsPlaying(false)}
                onTimeUpdate={(event) => setCurrentTime(event.currentTarget.currentTime)}
                onLoadedMetadata={(event) => {
                  setDuration(event.currentTarget.duration || source.probe.durationSeconds);
                  setCurrentTime(event.currentTarget.currentTime);
                }}
              />
            ) : (
              <div className="text-center text-zinc-500">
                <Film className="mx-auto mb-3 h-10 w-10" aria-hidden="true" />
                <p className="text-sm">输入本地路径以打开视频</p>
              </div>
            )}
          </div>

          <div className="flex items-center gap-3 border-t border-zinc-800 px-4 py-3">
            <button
              type="button"
              onClick={() => {
                void togglePlayback();
              }}
              disabled={!source}
              data-testid="play-toggle"
              className="inline-flex items-center gap-2 rounded-md bg-emerald-500 px-3 py-1.5 text-sm font-medium text-emerald-950 transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {isPlaying ? (
                <Pause className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Play className="h-4 w-4" aria-hidden="true" />
              )}
              {isPlaying ? '暂停' : '播放'}
            </button>
            <span data-testid="timecode" className="font-mono text-xs text-zinc-400">
              {formatTimecode(currentTime)} / {formatTimecode(duration)}
            </span>
            {source?.probe.video ? (
              <span className="ml-auto text-xs text-zinc-500">
                {source.probe.video.width}×{source.probe.video.height} ·{' '}
                {source.probe.video.codec.toUpperCase()} · {source.probe.video.fps.toFixed(2)} fps
              </span>
            ) : null}
          </div>
        </section>

        <section
          aria-label="Contact sheet"
          data-testid="contact-sheet"
          className="rounded-xl border border-zinc-800 bg-zinc-900/60"
        >
          <div className="flex items-center justify-between border-b border-zinc-800 px-4 py-3">
            <h2 className="flex items-center gap-2 text-sm font-medium">
              <Grid2X2 className="h-4 w-4" aria-hidden="true" />
              Contact Sheet
            </h2>
            <span className="text-xs text-zinc-500">
              {sheet ? `${sheet.tiles.length} 格` : '12 格 · uniform'}
            </span>
          </div>

          <div className="p-4">
            {createSheet.isPending ? (
              <div
                data-testid="sheet-loading"
                className="grid grid-cols-4 gap-2"
                aria-label="正在生成拼图"
              >
                {Array.from({ length: 12 }).map((_, index) => (
                  <div
                    key={index}
                    className="aspect-video animate-pulse rounded-md border border-zinc-800 bg-zinc-800/70"
                  />
                ))}
              </div>
            ) : sheet ? (
              <div className="space-y-4">
                {sheet.sheets.map((page, pageIndex) => (
                  <div
                    key={page.assetId}
                    className="relative w-full overflow-hidden rounded-lg border border-zinc-800"
                    style={{ aspectRatio: `${page.width} / ${page.height}` }}
                  >
                    <img
                      src={page.url}
                      alt={`Contact sheet 第 ${pageIndex + 1} 页`}
                      className="block h-full w-full select-none"
                      draggable={false}
                    />
                    {sheet.tiles
                      .filter((tile) => tile.sheet === pageIndex)
                      .map((tile) => {
                        const active = tile.index === activeIndex;
                        return (
                          <button
                            key={tile.index}
                            type="button"
                            data-testid="tile"
                            data-index={tile.index}
                            data-time={tile.time}
                            aria-label={`跳转到 ${formatTimecode(tile.time)}`}
                            aria-pressed={active}
                            onClick={() => seekTo(tile)}
                            className={`absolute rounded-[2px] border-2 transition ${
                              active
                                ? 'border-emerald-400 bg-emerald-400/20'
                                : 'border-transparent hover:border-emerald-500/70 hover:bg-emerald-500/10'
                            }`}
                            style={{
                              left: `${(tile.x / page.width) * 100}%`,
                              top: `${(tile.y / page.height) * 100}%`,
                              width: `${(tile.w / page.width) * 100}%`,
                              height: `${(tile.h / page.height) * 100}%`,
                            }}
                          >
                            <span className="absolute bottom-1 left-1 rounded bg-black/70 px-1 font-mono text-[10px] leading-4 text-zinc-200">
                              {formatTimecode(tile.time)}
                            </span>
                          </button>
                        );
                      })}
                  </div>
                ))}
              </div>
            ) : (
              <div className="grid grid-cols-4 gap-2">
                {Array.from({ length: 12 }).map((_, index) => (
                  <div
                    key={index}
                    className="flex aspect-video items-center justify-center rounded-md border border-zinc-800 bg-zinc-800/40 text-[10px] text-zinc-600"
                  >
                    {String(index + 1).padStart(2, '0')}
                  </div>
                ))}
              </div>
            )}
          </div>
        </section>
      </main>

      <aside className="mx-6 mb-6 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
        <h2 className="mb-3 flex items-center gap-2 text-sm font-medium">
          <Server className="h-4 w-4" aria-hidden="true" />
          服务端能力
        </h2>

        {session.isError || capabilities.isError ? (
          <p className="text-sm text-red-400">无法连接本地后端，请先运行 `task dev:backend`。</p>
        ) : (
          <dl className="grid gap-3 text-sm sm:grid-cols-3">
            <div>
              <dt className="text-xs uppercase tracking-wide text-zinc-500">Server</dt>
              <dd data-testid="server-version" className="mt-1 font-mono text-zinc-200">
                {capabilitiesBody?.serverVersion ?? '加载中…'}
              </dd>
            </div>
            <div>
              <dt className="text-xs uppercase tracking-wide text-zinc-500">Go</dt>
              <dd className="mt-1 font-mono text-zinc-200">
                {capabilitiesBody?.goVersion ?? '加载中…'}
              </dd>
            </div>
            <div>
              <dt className="text-xs uppercase tracking-wide text-zinc-500">FFmpeg</dt>
              <dd data-testid="ffmpeg-status" className="mt-1 font-mono text-zinc-200">
                {ffmpeg
                  ? ffmpeg.available
                    ? ffmpeg.version || 'available'
                    : 'unavailable'
                  : '加载中…'}
              </dd>
            </div>
          </dl>
        )}
      </aside>
    </div>
  );
}

function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    const body = error.body as Partial<Problem> | null;
    if (body) {
      return [body.code, body.detail ?? body.title].filter(Boolean).join(': ');
    }
  }
  if (error instanceof Error) {
    return error.message;
  }
  return '发生未知错误。';
}
