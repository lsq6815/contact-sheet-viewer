import { useEffect, useRef, useState } from 'react';
import type { DragEvent, FormEvent } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  Download,
  Film,
  FolderOpen,
  Grid2X2,
  Maximize,
  Pause,
  Play,
  Server,
  Upload,
  X,
} from 'lucide-react';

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
import {
  COLS_MAX,
  COLS_MIN,
  DENSITY_PRESETS,
  defaultSheetOptions,
  nextDensity,
  optionsKey,
  strategyLabel,
  tileWidthForDpr,
  toCreateSheetRequest,
} from '../lib/contact-sheet/options';
import type { SheetOptions, SheetStrategy } from '../lib/contact-sheet/options';
import { formatJobError } from '../lib/format/errors';
import { findTileIndex, formatTimecode } from '../lib/format/timecode';
import { isDesktop, pickMediaFile } from '../lib/desktop';
import { usePlayerStore } from '../stores/player';
import { downloadSheet } from '../features/contact-sheet/export';
import { HoverPreview } from '../features/contact-sheet/HoverPreview';
import type { HoverTarget } from '../features/contact-sheet/hover';
import { hdrBadge, videoHints } from '../features/player/hints';
import { PlaybackSurface } from '../features/player/PlaybackSurface';
import { endTime, frameNumber, frameStepTime, seekByTime } from '../features/player/seek';
import { usePlayback } from '../features/player/usePlayback';
import { usePlayerHotkeys } from '../features/player/usePlayerHotkeys';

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
  const sheetRef = useRef<HTMLElement>(null);
  const lastRequestKey = useRef('');
  const [sheetOptions, setSheetOptions] = useState<SheetOptions>(() =>
    defaultSheetOptions(tileWidthForDpr(window.devicePixelRatio)),
  );
  const [colsDraft, setColsDraft] = useState(6);
  const [intervalDraft, setIntervalDraft] = useState('2');
  const [thresholdDraft, setThresholdDraft] = useState('0.3');
  const [hover, setHover] = useState<HoverTarget>();
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<string>();
  const desktop = isDesktop();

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
      setJobError(formatJobError(job.error ?? '拼图任务失败。'));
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
  const fps = source?.probe.video?.fps ?? 0;
  const hints = videoHints(source?.probe.video);
  const hdrHint = hdrBadge(capabilitiesBody?.features.includes('hdr-tonemap') ?? false);
  const activeIndex =
    sheet && playback.session && !nativeImage ? findTileIndex(sheet.tiles, currentTime) : -1;

  useEffect(() => {
    setColsDraft(sheetOptions.cols);
  }, [sheetOptions.cols]);

  useEffect(() => {
    setIntervalDraft(String(sheetOptions.intervalSeconds));
  }, [sheetOptions.intervalSeconds]);

  useEffect(() => {
    setThresholdDraft(String(sheetOptions.sceneThreshold));
  }, [sheetOptions.sceneThreshold]);

  useEffect(() => {
    function handleResize() {
      const tileWidth = tileWidthForDpr(window.devicePixelRatio);
      setSheetOptions((previous) =>
        previous.tileWidth === tileWidth ? previous : { ...previous, tileWidth },
      );
    }
    window.addEventListener('resize', handleResize);
    return () => {
      window.removeEventListener('resize', handleResize);
    };
  }, []);

  useEffect(() => {
    if (!source || busy) {
      return;
    }
    const key = `${source.id}:${optionsKey(sheetOptions)}`;
    if (lastRequestKey.current === key) {
      return;
    }
    lastRequestKey.current = key;
    createSheet.mutate({ sourceId: source.id, data: toCreateSheetRequest(sheetOptions) });
  }, [source, sheetOptions, busy, createSheet]);

  useEffect(() => {
    setHover(undefined);
  }, [sheet]);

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

  async function handlePickFile() {
    if (!desktop) {
      fileInputRef.current?.click();
      return;
    }
    if (!sessionData || busy) {
      return;
    }
    try {
      const selected = await pickMediaFile();
      if (!selected) {
        return;
      }
      beginOpen();
      createSource.reset();
      setPath(selected);
      createSource.mutate({ data: { path: selected } });
    } catch (error) {
      setLocalError(error instanceof Error ? error.message : '无法打开文件选择器。');
    }
  }

  function beginOpen() {
    resetPlayer();
    setSource(undefined);
    setSheet(undefined);
    setJobId(undefined);
    setJobError(undefined);
    setLocalError(undefined);
    setExportError(undefined);
    setHover(undefined);
    lastRequestKey.current = '';
  }

  function startSource(next: Source) {
    beginOpen();
    setSheetOptions(defaultSheetOptions(tileWidthForDpr(window.devicePixelRatio)));
    setSource(next);
  }

  function updateSheetOptions(patch: Partial<SheetOptions>) {
    setJobError(undefined);
    setSheetOptions((previous) => ({ ...previous, ...patch }));
  }

  function dismissErrors() {
    setJobError(undefined);
    setLocalError(undefined);
    setExportError(undefined);
    createSource.reset();
    createUpload.reset();
    createSheet.reset();
    playback.clearError();
  }

  function commitCols() {
    const value = Math.min(Math.max(Math.round(colsDraft), COLS_MIN), COLS_MAX);
    setColsDraft(value);
    updateSheetOptions({ cols: value });
  }

  function commitInterval() {
    const parsed = Number.parseFloat(intervalDraft);
    const value = Number.isFinite(parsed) ? Math.min(Math.max(parsed, 0.1), 3600) : 2;
    setIntervalDraft(String(value));
    updateSheetOptions({ intervalSeconds: value });
  }

  function commitThreshold() {
    const parsed = Number.parseFloat(thresholdDraft);
    const value = Number.isFinite(parsed) ? Math.min(Math.max(parsed, 0.01), 1) : 0.3;
    setThresholdDraft(String(value));
    updateSheetOptions({ sceneThreshold: value });
  }

  async function exportSheet() {
    if (!sheet || !source || sheet.sheets.length === 0) {
      return;
    }
    setExporting(true);
    setExportError(undefined);
    try {
      await downloadSheet(sheet, source.name);
    } catch (error) {
      setExportError(error instanceof Error ? error.message : '导出拼图失败。');
    } finally {
      setExporting(false);
    }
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

  function pausePlayback() {
    videoRef.current?.pause();
  }

  function setVideoTime(target: number) {
    const video = videoRef.current;
    if (!video) {
      return;
    }

    const apply = () => {
      try {
        video.currentTime = target;
        setCurrentTime(target);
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

  function stepFrame(direction: -1 | 1) {
    const video = videoRef.current;
    if (!video || nativeImage) {
      return;
    }
    if (!video.paused) {
      video.pause();
    }
    const total = duration || video.duration || source?.probe.durationSeconds || 0;
    setVideoTime(frameStepTime(video.currentTime, fps, direction, total));
  }

  function seekBy(seconds: number) {
    const video = videoRef.current;
    if (!video || nativeImage) {
      return;
    }
    const total = duration || video.duration || source?.probe.durationSeconds || 0;
    setVideoTime(seekByTime(video.currentTime, seconds, total));
  }

  function seekEdge(edge: 'start' | 'end') {
    const video = videoRef.current;
    if (!video || nativeImage) {
      return;
    }
    if (edge === 'start') {
      setVideoTime(0);
      return;
    }
    const total = duration || video.duration || source?.probe.durationSeconds || 0;
    setVideoTime(endTime(total));
  }

  function focusSheet() {
    sheetRef.current?.focus();
  }

  function toggleFullscreen() {
    const video = videoRef.current;
    if (!video?.requestFullscreen) {
      return;
    }
    void video.requestFullscreen().catch(() => undefined);
  }

  function changeDensity(direction: -1 | 1) {
    if (!source) {
      return;
    }
    updateSheetOptions({ count: nextDensity(sheetOptions.count, direction) });
  }

  function seekTo(tile: Tile) {
    if (nativeImage) {
      return;
    }
    setVideoTime(tile.time);
  }

  usePlayerHotkeys({
    enabled: Boolean(source),
    onTogglePlayback: () => {
      void togglePlayback();
    },
    onPause: pausePlayback,
    onFrameStep: stepFrame,
    onSeekBy: seekBy,
    onSeekEdge: seekEdge,
    onFocusSheet: focusSheet,
    onFullscreen: toggleFullscreen,
    onDensityChange: changeDensity,
  });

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
      <header className="flex items-center justify-between gap-3 border-b border-zinc-800 px-4 py-3 sm:px-6 sm:py-4">
        <div className="flex min-w-0 items-center gap-3">
          <Film className="h-6 w-6 shrink-0 text-emerald-400" aria-hidden="true" />
          <div className="min-w-0">
            <h1 className="truncate text-lg font-semibold tracking-tight">Contact Sheet Viewer</h1>
            <p className="truncate text-xs text-zinc-500">
              Local-first contact sheets ·{' '}
              <span data-testid="app-version">{capabilitiesBody?.serverVersion ?? 'dev'}</span>
            </p>
          </div>
        </div>
        <span className="shrink-0 rounded-full border border-zinc-700 px-3 py-1 text-xs text-zinc-400">
          M3
        </span>
      </header>

      <form
        onSubmit={handleOpen}
        className="flex flex-col gap-3 border-b border-zinc-800 px-4 py-3 sm:flex-row sm:items-center sm:px-6 sm:py-4"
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
          onClick={() => void handlePickFile()}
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
          className="mx-4 mt-4 flex items-center gap-3 rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-300 sm:mx-6"
        >
          <Upload className="h-4 w-4 shrink-0 text-emerald-400" aria-hidden="true" />
          <span className="min-w-0 truncate">正在上传 {uploadingName}</span>
          <div className="ml-auto h-1.5 w-32 overflow-hidden rounded bg-zinc-800">
            <div className="h-full w-1/3 animate-pulse rounded bg-emerald-500" />
          </div>
        </div>
      ) : null}

      {error || jobError || localError || playback.error || exportError ? (
        <div
          role="alert"
          data-testid="error-banner"
          className="mx-4 mt-4 flex items-start gap-3 rounded-lg border border-red-900 bg-red-950/40 px-4 py-3 text-sm text-red-300 sm:mx-6"
        >
          <span className="min-w-0 flex-1">
            {jobError ?? localError ?? exportError ?? playback.error ?? describeError(error)}
          </span>
          <button
            type="button"
            data-testid="dismiss-error"
            aria-label="关闭错误提示"
            title="关闭提示"
            onClick={dismissErrors}
            className="inline-flex shrink-0 items-center gap-1 rounded border border-red-900 px-2 py-0.5 text-xs text-red-300 transition hover:border-red-600 hover:text-red-200"
          >
            <X className="h-3.5 w-3.5" aria-hidden="true" />
            关闭
          </button>
        </div>
      ) : null}

      <main className="grid gap-4 p-4 sm:gap-5 sm:p-6 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
        <section className="min-w-0 rounded-xl border border-zinc-800 bg-zinc-900/60">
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

          <div className="flex flex-wrap items-center gap-2 border-t border-zinc-800 px-3 py-3 sm:gap-3 sm:px-4">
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
                <button
                  type="button"
                  onClick={() => stepFrame(-1)}
                  disabled={!source || !playback.session || nativeImage}
                  data-testid="frame-back"
                  aria-label="上一帧"
                  title="上一帧（←，VFR 下为近似）"
                  className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-zinc-700 text-zinc-300 transition hover:border-emerald-600 hover:text-emerald-300 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  onClick={() => stepFrame(1)}
                  disabled={!source || !playback.session || nativeImage}
                  data-testid="frame-forward"
                  aria-label="下一帧"
                  title="下一帧（→，VFR 下为近似）"
                  className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-zinc-700 text-zinc-300 transition hover:border-emerald-600 hover:text-emerald-300 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                </button>
                <span
                  data-testid="timecode"
                  className="whitespace-nowrap font-mono text-xs text-zinc-400"
                >
                  {formatTimecode(currentTime)} / {formatTimecode(duration)}
                </span>
                <span
                  data-testid="frame-number"
                  className="whitespace-nowrap font-mono text-xs text-zinc-500"
                  title="VFR 下为近似帧号"
                >
                  帧 {frameNumber(currentTime, fps)}
                </span>
                {hints.hdr ? (
                  <span
                    data-testid="hdr-badge"
                    title={hdrHint.title}
                    className="rounded border border-amber-800 bg-amber-950/50 px-2 py-1 text-xs text-amber-300"
                  >
                    {hdrHint.label}
                  </span>
                ) : null}
                {hints.alpha ? (
                  <span
                    data-testid="alpha-badge"
                    title="H.264 转码会丢失透明通道"
                    className="rounded border border-sky-800 bg-sky-950/50 px-2 py-1 text-xs text-sky-300"
                  >
                    Alpha · 转码丢失
                  </span>
                ) : null}
              </>
            )}
            {source?.probe.video ? (
              <span className="w-full text-xs text-zinc-500 sm:ml-auto sm:w-auto sm:text-right">
                {source.probe.video.width}×{source.probe.video.height} ·{' '}
                {source.probe.video.codec.toUpperCase()} · {source.probe.video.fps.toFixed(2)} fps
              </span>
            ) : null}
            <button
              type="button"
              onClick={toggleFullscreen}
              disabled={!source || !playback.session || nativeImage}
              data-testid="fullscreen"
              aria-label="全屏"
              title="全屏（F）"
              className="hidden h-8 w-8 items-center justify-center rounded-md border border-zinc-700 text-zinc-300 transition hover:border-emerald-600 hover:text-emerald-300 disabled:cursor-not-allowed disabled:opacity-50 sm:inline-flex"
            >
              <Maximize className="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </section>

        <section
          ref={sheetRef}
          tabIndex={-1}
          aria-label="Contact sheet"
          data-testid="contact-sheet"
          className="min-w-0 rounded-xl border border-zinc-800 bg-zinc-900/60 outline-none"
        >
          <div className="flex items-center justify-between border-b border-zinc-800 px-4 py-3">
            <h2 className="flex items-center gap-2 text-sm font-medium">
              <Grid2X2 className="h-4 w-4" aria-hidden="true" />
              Contact Sheet
            </h2>
            <span data-testid="sheet-summary" className="text-xs text-zinc-500">
              {sheet
                ? `${sheet.tiles.length} 格 · ${strategyLabel(sheet.params.strategy)}`
                : `${sheetOptions.count} 格 · ${strategyLabel(sheetOptions.strategy)}`}
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800 px-3 py-2 text-xs text-zinc-400 sm:px-4">
            <label className="flex items-center gap-1">
              采样
              <select
                data-testid="strategy-select"
                aria-label="采样方式"
                value={sheetOptions.strategy}
                onChange={(event) =>
                  updateSheetOptions({ strategy: event.target.value as SheetStrategy })
                }
                className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-200 outline-none focus:border-emerald-500"
              >
                <option value="uniform">均匀</option>
                <option value="interval">固定间隔</option>
                <option value="scene">场景切换</option>
                <option value="keyframe">关键帧</option>
              </select>
            </label>

            {sheetOptions.strategy === 'interval' ? (
              <label className="flex items-center gap-1">
                间隔
                <input
                  data-testid="interval-input"
                  aria-label="采样间隔（秒）"
                  type="number"
                  min={0.1}
                  max={3600}
                  step={0.1}
                  value={intervalDraft}
                  onChange={(event) => setIntervalDraft(event.target.value)}
                  onBlur={commitInterval}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      commitInterval();
                    }
                  }}
                  className="w-16 rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-zinc-200 outline-none focus:border-emerald-500"
                />
                秒
              </label>
            ) : null}

            {sheetOptions.strategy === 'scene' ? (
              <label className="flex items-center gap-1">
                阈值
                <input
                  data-testid="scene-threshold"
                  aria-label="场景阈值"
                  type="number"
                  min={0.01}
                  max={1}
                  step={0.05}
                  value={thresholdDraft}
                  onChange={(event) => setThresholdDraft(event.target.value)}
                  onBlur={commitThreshold}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      commitThreshold();
                    }
                  }}
                  className="w-16 rounded border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-zinc-200 outline-none focus:border-emerald-500"
                />
              </label>
            ) : null}

            <div role="group" aria-label="密度" className="flex items-center gap-1">
              {DENSITY_PRESETS.map((preset) => (
                <button
                  key={preset}
                  type="button"
                  data-testid={`density-${preset}`}
                  aria-pressed={sheetOptions.count === preset}
                  onClick={() => updateSheetOptions({ count: preset })}
                  className={`rounded border px-2 py-1 font-mono transition ${
                    sheetOptions.count === preset
                      ? 'border-emerald-500 bg-emerald-500/15 text-emerald-300'
                      : 'border-zinc-700 text-zinc-400 hover:border-emerald-700 hover:text-emerald-300'
                  }`}
                >
                  {preset}
                </button>
              ))}
            </div>

            <label className="flex items-center gap-1">
              列数
              <input
                data-testid="cols-input"
                aria-label="列数"
                type="range"
                min={COLS_MIN}
                max={COLS_MAX}
                value={colsDraft}
                onChange={(event) => setColsDraft(Number(event.target.value))}
                onPointerUp={commitCols}
                onKeyUp={commitCols}
                onBlur={commitCols}
                className="w-20 accent-emerald-500"
              />
              <span className="font-mono text-zinc-500">{colsDraft}</span>
            </label>

            <button
              type="button"
              data-testid="export-sheet"
              disabled={!sheet || sheet.sheets.length === 0 || exporting}
              onClick={() => {
                void exportSheet();
              }}
              className="ml-auto inline-flex items-center gap-1 rounded border border-zinc-700 px-2 py-1 text-zinc-300 transition hover:border-emerald-600 hover:text-emerald-300 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Download className="h-3.5 w-3.5" aria-hidden="true" />
              {exporting ? '导出中…' : '导出'}
            </button>
          </div>

          <div className="p-3 sm:p-4">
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
                className="grid grid-cols-3 gap-2 sm:grid-cols-4"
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
              <div data-testid="sheet-scroll-area" className="overflow-x-auto overscroll-x-contain">
                <div className="space-y-4">
                  {sheet.sheets.map((page, pageIndex) => (
                    <div
                      key={page.assetId}
                      data-testid="sheet-scroll"
                      className="relative overflow-hidden rounded-lg border border-zinc-800"
                      style={{
                        aspectRatio: `${page.width} / ${page.height}`,
                        minWidth: `${Math.max(320, sheet.params.cols * 56)}px`,
                      }}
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
                              onPointerEnter={(event) => {
                                if (event.pointerType === 'touch') {
                                  return;
                                }
                                setHover({
                                  tile,
                                  page,
                                  x: event.clientX,
                                  y: event.clientY,
                                });
                              }}
                              onPointerMove={(event) => {
                                if (event.pointerType === 'touch') {
                                  return;
                                }
                                setHover({
                                  tile,
                                  page,
                                  x: event.clientX,
                                  y: event.clientY,
                                });
                              }}
                              onPointerLeave={() => setHover(undefined)}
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

      <aside className="mx-4 mb-4 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 sm:mx-6 sm:mb-6">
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

      <HoverPreview target={hover} />
    </div>
  );
}

function phaseLabel(phase: string): string {
  switch (phase) {
    case 'queued':
      return '排队中';
    case 'start':
      return '准备中';
    case 'detect':
      return '场景检测';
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
