import Hls from 'hls.js';
import { useEffect, useRef } from 'react';
import type { RefObject } from 'react';

import type { PlaybackSession, Source } from '../../lib/api/generated';

type PlaybackSurfaceProps = {
  session: PlaybackSession;
  source: Source;
  videoRef: RefObject<HTMLVideoElement | null>;
  onPlay: () => void;
  onPause: () => void;
  onTimeUpdate: (time: number) => void;
  onLoadedMetadata: (duration: number) => void;
  onError: () => void;
};

export function PlaybackSurface({
  session,
  source,
  videoRef,
  onPlay,
  onPause,
  onTimeUpdate,
  onLoadedMetadata,
  onError,
}: PlaybackSurfaceProps) {
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;

  const url = session.url ?? '';
  const isHLS = session.mode === 'hls';

  useEffect(() => {
    if (!isHLS || !url) {
      return;
    }

    const video = videoRef.current;
    if (!video) {
      return;
    }

    if (Hls.isSupported()) {
      const hls = new Hls({ enableWorker: true });
      hls.loadSource(url);
      hls.attachMedia(video);
      hls.on(Hls.Events.ERROR, (_event, data) => {
        if (data.fatal) {
          onErrorRef.current();
        }
      });

      return () => {
        hls.destroy();
      };
    }

    if (video.canPlayType('application/vnd.apple.mpegurl')) {
      video.src = url;
      return () => {
        video.removeAttribute('src');
        video.load();
      };
    }

    onErrorRef.current();
    return;
  }, [isHLS, url, videoRef]);

  if (session.mode === 'native_image') {
    return (
      <img
        data-testid="animated-player"
        src={url}
        alt={source.name}
        className="h-full w-full bg-black object-contain"
        draggable={false}
      />
    );
  }

  return (
    <video
      key={`${session.mode}:${session.sessionId ?? 'direct'}`}
      ref={videoRef}
      data-testid="player"
      data-playback-mode={session.mode}
      src={isHLS ? undefined : url}
      preload="metadata"
      playsInline
      className="h-full w-full bg-black object-contain"
      onPlay={onPlay}
      onPause={onPause}
      onTimeUpdate={(event) => onTimeUpdate(event.currentTarget.currentTime)}
      onLoadedMetadata={(event) => {
        onLoadedMetadata(event.currentTarget.duration || source.probe.durationSeconds);
      }}
      onError={() => {
        onErrorRef.current();
      }}
    />
  );
}
