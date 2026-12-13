import { useEffect } from 'react';
import { Film, Grid2X2, Play, Pause, Server } from 'lucide-react';

import { useGetCapabilities, useGetSession } from '../lib/api/generated';
import { setCsrfToken } from '../lib/api/http';
import { usePlayerStore } from '../stores/player';

export function App() {
  const session = useGetSession();
  const capabilities = useGetCapabilities({
    query: { enabled: Boolean(session.data) },
  });

  const sessionData = session.data?.data;
  const capabilitiesData = capabilities.data;
  const capabilitiesBody = capabilitiesData?.status === 200 ? capabilitiesData.data : undefined;

  const isPlaying = usePlayerStore((state) => state.isPlaying);
  const togglePlayback = usePlayerStore((state) => state.togglePlayback);

  useEffect(() => {
    if (sessionData) {
      setCsrfToken(sessionData.csrfToken);
    }
  }, [sessionData]);

  const ffmpeg = capabilitiesBody?.ffmpeg;

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100">
      <header className="flex items-center justify-between border-b border-zinc-800 px-6 py-4">
        <div className="flex items-center gap-3">
          <Film className="h-6 w-6 text-emerald-400" aria-hidden="true" />
          <div>
            <h1 className="text-lg font-semibold tracking-tight">Contact Sheet Viewer</h1>
            <p className="text-xs text-zinc-500">Local-first scaffold · 0.1.0</p>
          </div>
        </div>
        <span className="rounded-full border border-zinc-700 px-3 py-1 text-xs text-zinc-400">
          M0 baseline
        </span>
      </header>

      <main className="grid gap-5 p-6 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <section
          aria-label="播放器占位"
          className="rounded-xl border border-zinc-800 bg-zinc-900/60"
        >
          <div className="flex items-center justify-between border-b border-zinc-800 px-4 py-3">
            <h2 className="flex items-center gap-2 text-sm font-medium">
              <Play className="h-4 w-4" aria-hidden="true" />
              播放器
            </h2>
            <span className="text-xs text-zinc-500">等待接入媒体管线</span>
          </div>

          <div className="flex aspect-video items-center justify-center bg-[radial-gradient(circle_at_center,_#1f2937_0%,_#09090b_72%)]">
            <div className="text-center text-zinc-500">
              <Film className="mx-auto mb-3 h-10 w-10" aria-hidden="true" />
              <p className="text-sm">本地视频 / 动图预览区</p>
            </div>
          </div>

          <div className="flex items-center gap-3 border-t border-zinc-800 px-4 py-3">
            <button
              type="button"
              onClick={togglePlayback}
              className="inline-flex items-center gap-2 rounded-md bg-emerald-500 px-3 py-1.5 text-sm font-medium text-emerald-950 transition hover:bg-emerald-400"
            >
              {isPlaying ? (
                <Pause className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Play className="h-4 w-4" aria-hidden="true" />
              )}
              {isPlaying ? '暂停' : '播放'}
            </button>
            <span className="text-xs text-zinc-500">时间轴占位 · 逐帧 / 跳转将在 M0 接入</span>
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
            <span className="text-xs text-zinc-500">占位网格</span>
          </div>

          <div className="grid grid-cols-4 gap-2 p-4">
            {Array.from({ length: 12 }).map((_, index) => (
              <div
                key={index}
                className="flex aspect-video items-center justify-center rounded-md border border-zinc-800 bg-zinc-800/70 text-[10px] text-zinc-600"
              >
                {String(index + 1).padStart(2, '0')}
              </div>
            ))}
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
