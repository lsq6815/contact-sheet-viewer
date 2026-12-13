import { useEffect, useRef, useState } from 'react';
import type { DragEvent, FormEvent } from 'react';
import { Film, FolderOpen, Grid2X2, Pause, Play, Server, Upload } from 'lucide-react';

import {
  useCancelJob,
  useCreateSheet,
  useCreateSource,
  useCreateUpload,
  useGetCapabilities,
  useGetJob,
  useGetSession,
  type Problem,
  type Sheet,
  type Source,
  type Tile,
} from '../lib/api/generated';
import { ApiError, setCsrfToken } from '../lib/api/http';
import { findTileIndex, formatTimecode } from '../lib/format/timecode';
import { usePlayerStore } from '../stores/player';
import { PlaybackSurface } from '../features/player/PlaybackSurface';
import { usePlayback } from '../features/player/usePlayback';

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
  const [source, setSource] = useState<Source>();
  const [jobId, setJobId] = useState<string>();
  const [jobError, setJobError] = useState<string>();
  const [localError, setLocalError] = useState<string>();
  const [uploadingName, setUploadingName] = useState<string>();
  const [dragActive, setDragActive] = useState(false);
  const dragDepth = useRef(0);
  const fileInputRef = useRef<HTMLInputElement>(null);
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
          setJobId(undefined);
          return;
        }
        if (response.status === 202) {
          setJobError(undefined);
          setJobId(response.data.id);
        }
      },
    },
  });

  const jobQuery = useGetJob(jobId ?? '', {
    query: {
      enabled: Boolean(jobId),
      refetchInterval: 100,
    },
  });

  const cancelJob = useCancelJob({
    mutation: {
      onSuccess: (response) => {
        if (response.status === 202 && response.data.state === 'cancelled') {
          setJobId(undefined);
          setJobError('拼图任务已取消。');
        }
      },
    },
  });

  const createSource = useCreateSource({
    mutation: {
      onSuccess: (response) => {
        if (response.status === 201) {
          startSource(response.data);
        }
      },
    },
  });

  const createUpload = useCreateUpload({
    mutation: {
      onSuccess: (response) => {
        if (response.status === 201) {
          startSource(response.data);
        }
      },
    },
  });

  useEffect(() => {
    if (sessionData) {
      setCsrfToken(sessionData.csrfToken);
    }
  }, [sessionData]);

  useEffect(() => {
    if (jobQuery.data?.status !== 200) {
      return;
    }

    const job = jobQuery.data.data;
    if (job.state === 'completed') {
      if (job.result?.sheet) {
        setSheet(job.result.sheet);
      }
      setJobId(undefined);
      return;
    }
    if (job.state === 'failed') {
      setJobError(job.error ?? '拼图任务失败。');
      setJobId(undefined);
      return;
    }
    if (job.state === 'cancelled') {
      setJobError('拼图任务已取消。');
      setJobId(undefined);
    }
  }, [jobQuery.data]);

  useEffect(() => {
    if (jobQuery.error) {
      setJobError(describeError(jobQuery.error));
      setJobId(undefined);
    }
  }, [jobQuery.error]);

  const playback = usePlayback(source);
  const ffmpeg = capabilitiesBody?.ffmpeg;
  const activeJob = jobQuery.data?.status === 200 ? jobQuery.data.data : undefined;
  const jobRunning = Boolean(jobId);
  const busy =
    createSource.isPending || createUpload.isPending || createSheet.isPending || jobRunning;
  const error = createSource.error ?? createUpload.error ?? createSheet.error;
  const nativeImage = playback.session?.mode === 'native_image';
  const activeIndex =
    sheet && playback.session && !nativeImage ? findTileIndex(sheet.tiles, currentTime) : -1;

  function handleOpen(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = path.trim();
    if (!trimmed) {
      return;
    }
    beginOpen();
    createSource.reset();
    createSource.mutate({ data: { path: trimmed } });
  }

  function beginOpen() {
    resetPlayer();
    setSource(undefined);
    setSheet(undefined);
    setJobId(undefined);
    setJobError(undefined);
    setLocalError(undefined);
  }

  function startSource(next: Source) {
    beginOpen();
    setSource(next);
    createSheet.mutate({ sourceId: next.id, data: { count: 12 } });
  }

  function handleFile(file: File) {
    if (!sessionData || busy) {
      return;
    }
    const limit = capabilitiesBody?.limits.maxUploadBytes ?? 0;
    if (limit > 0 && file.size > limit) {
      setLocalError(
        `「${file.name}」为 ${formatBytes(file.size)}，超过上传上限 ${formatBytes(limit)}，请改用本地路径打开。`,
      );
      return;
    }

    beginOpen();
    createSource.reset();
    createUpload.reset();
    setUploadingName(file.name);
    createUpload.mutate(
      { data: { file } },
      {
        onSettled: () => {
          setUploadingName(undefined);
        },
      },
    );
  }

  function handleDrop(event: DragEvent<HTMLDivElement>) {
    event.preventDefault();
    dragDepth.current = 0;
    setDragActive(false);
    const file = event.dataTransfer.files?.[0];
    if (file) {
      handleFile(file);
    }
  }

  function handleDragEnter(event: DragEvent<HTMLDivElement>) {
    if (!event.dataTransfer.types.includes('Files')) {
      return;
    }
    event.preventDefault();
    dragDepth.current += 1;
    setDragActive(true);
  }

  function handleDragOver(event: DragEvent<HTMLDivElement>) {
    if (!event.dataTransfer.types.includes('Files')) {
      return;
    }
    event.preventDefault();
  }

  function handleDragLeave(event: DragEvent<HTMLDivElement>) {
    if (!event.dataTransfer.types.includes('Files')) {
      return;
    }
    dragDepth.current = Math.max(0, dragDepth.current - 1);
    if (dragDepth.current === 0) {
      setDragActive(false);
    }
  }

  async function togglePlayback() {
    const video = videoRef.current;
    if (!video) {
      return;
    }
    if (video.paused) {
      try {
        await video.play();
      } catch {
        video.addEventListener(
          'canplay',
          () => {
            void video.play().catch(() => undefined);
          },
          { once: true },
        );
      }
    } else {
      video.pause();
    }
  }

  function seekTo(tile: Tile) {
    if (nativeImage) {
      return;
    }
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
    <div
      data-testid="app-root"
      className="min-h-screen bg-zinc-950 text-zinc-100"
      onDragEnter={handleDragEnter}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      {dragActive ? (
        <div
          data-testid="drop-overlay"
          className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-zinc-950/80 p-8"
        >
          <div className="flex w-full max-w-2xl flex-col items-center gap-3 rounded-2xl border-2 border-dashed border-emerald-500 px-8 py-16 text-center">
            <Upload className="h-10 w-10 text-emerald-400" aria-hidden="true" />
            <p className="text-lg font-medium">松开以打开媒体</p>
            <p className="text-sm text-zinc-500">视频或动图会复制到本地缓存</p>
          </div>
        </div>
      ) : null}
      <header className="flex items-center justify-between border-b border-zinc-800 px-6 py-4">
        <div className="flex items-center gap-3">
          <Film className="h-6 w-6 text-emerald-400" aria-hidden="true" />
          <div>
            <h1 className="text-lg font-semibold tracking-tight">Contact Sheet Viewer</h1>
            <p className="text-xs text-zinc-500">Local-first contact sheets · 0.1.0</p>
          </div>
        </div>
        <span className="rounded-full border border-zinc-700 px-3 py-1 text-xs text-zinc-400">
          M1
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
        <input
          ref={fileInputRef}
          type="file"
          accept="video/*,image/*"
          aria-label="选择媒体文件"
          data-testid="file-input"
          className="sr-only"
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = '';
            if (file) {
              handleFile(file);
            }
          }}
        />
        <button
          type="button"
          onClick={() => fileInputRef.current?.click()}
          disabled={!sessionData || busy}
          className="inline-flex items-center justify-center gap-2 rounded-md border border-zinc-700 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:border-emerald-600 hover:text-emerald-300 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <FolderOpen className="h-4 w-4" aria-hidden="true" />
          选择文件
        </button>
        <button
          type="submit"
          disabled={!sessionData || busy || path.trim() === ''}
          className="inline-flex items-center justify-center gap-2 rounded-md bg-emerald-500 px-4 py-2 text-sm font-medium text-emerald-950 transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <Film className="h-4 w-4" aria-hidden="true" />
          打开
        </button>
      </form>

      {uploadingName ? (
        <div
          data-testid="upload-progress"
          className="mx-6 mt-4 flex items-center gap-3 rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-300"
        >
          <Upload className="h-4 w-4 shrink-0 text-emerald-400" aria-hidden="true" />
          <span className="min-w-0 truncate">正在上传 {uploadingName}</span>
          <div className="ml-auto h-1.5 w-32 overflow-hidden rounded bg-zinc-800">
            <div className="h-full w-1/3 animate-pulse rounded bg-emerald-500" />
          </div>
        </div>
      ) : null}

      {error || jobError || localError || playback.error ? (
        <div
          role="alert"
          data-testid="error-banner"
          className="mx-6 mt-4 rounded-lg border border-red-900 bg-red-950/40 px-4 py-3 text-sm text-red-300"
        >
          {jobError ?? localError ?? playback.error ?? describeError(error)}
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

          <div
            data-testid="player-shell"
            data-playback-mode={playback.session?.mode ?? 'pending'}
            className="flex aspect-video items-center justify-center overflow-hidden bg-[radial-gradient(circle_at_center,_#1f2937_0%,_#09090b_72%)]"
          >
            {source && playback.session ? (
              <PlaybackSurface
                session={playback.session}
                source={source}
                videoRef={videoRef}
                onPlay={() => setIsPlaying(true)}
                onPause={() => setIsPlaying(false)}
                onTimeUpdate={setCurrentTime}
                onLoadedMetadata={(value) => {
                  setDuration(value);
                  setCurrentTime(videoRef.current?.currentTime ?? 0);
                }}
                onError={playback.retryWithHLS}
              />
            ) : source && playback.loading ? (
              <p className="text-sm text-zinc-500">准备播放…</p>
            ) : (
              <div className="text-center text-zinc-500">
                <Film className="mx-auto mb-3 h-10 w-10" aria-hidden="true" />
                <p className="text-sm">拖入视频/动图，或点击「选择文件」</p>
                <p className="mt-1 text-xs text-zinc-600">也可在上方输入本地路径以跳过复制</p>
              </div>
            )}
          </div>

          <div className="flex items-center gap-3 border-t border-zinc-800 px-4 py-3">
            {nativeImage ? (
              <span
                data-testid="native-image-badge"
                className="rounded-md border border-emerald-800 bg-emerald-950/50 px-3 py-1.5 text-sm text-emerald-300"
              >
                动图 · 循环播放
              </span>
            ) : (
              <>
                <button
                  type="button"
                  onClick={() => {
                    void togglePlayback();
                  }}
                  disabled={!source || !playback.session}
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
              </>
            )}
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
            {jobRunning ? (
              <div
                data-testid="job-progress"
                className="mb-3 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2"
              >
                <div className="flex items-center justify-between gap-3 text-xs text-zinc-400">
                  <span className="font-mono">
                    {activeJob
                      ? `${phaseLabel(activeJob.progress.phase)} ${activeJob.progress.percent}%`
                      : '任务排队中…'}
                  </span>
                  <button
                    type="button"
                    data-testid="cancel-job"
                    disabled={cancelJob.isPending}
                    onClick={() => {
                      if (jobId) {
                        cancelJob.mutate({ jobId });
                      }
                    }}
                    className="rounded border border-zinc-700 px-2 py-0.5 text-zinc-300 transition hover:border-red-700 hover:text-red-300 disabled:opacity-50"
                  >
                    取消
                  </button>
                </div>
                <div className="mt-2 h-1.5 overflow-hidden rounded bg-zinc-800">
                  <div
                    className="h-full bg-emerald-500 transition-[width] duration-150"
                    style={{ width: `${activeJob?.progress.percent ?? 0}%` }}
                  />
                </div>
              </div>
            ) : null}

            {createSheet.isPending || jobRunning ? (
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

function phaseLabel(phase: string): string {
  switch (phase) {
    case 'queued':
      return '排队中';
    case 'start':
      return '准备中';
    case 'extract':
      return '抽帧';
    case 'compose':
      return '合成';
    default:
      return phase;
  }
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

function formatBytes(value: number): string {
  if (value <= 0) {
    return '0 B';
  }
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  const exponent = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1);
  const amount = value / 1024 ** exponent;
  return `${amount >= 10 || exponent === 0 ? Math.round(amount) : amount.toFixed(1)} ${units[exponent]}`;
}
