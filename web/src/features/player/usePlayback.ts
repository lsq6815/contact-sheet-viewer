import { useCallback, useEffect, useRef, useState } from 'react';

import {
  useCreatePlayback,
  type PlaybackRequest,
  type PlaybackSession,
  type Source,
} from '../../lib/api/generated';
import { detectPlaybackCapabilities } from '../../lib/playback/capabilities';

export type PlaybackState = {
  session?: PlaybackSession;
  loading: boolean;
  error?: string;
  retryWithHLS: () => void;
  clearError: () => void;
};

export function usePlayback(source: Source | undefined): PlaybackState {
  const { mutate } = useCreatePlayback();
  const [session, setSession] = useState<PlaybackSession>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string>();
  const retriedRef = useRef(false);
  const requestedForRef = useRef<string | undefined>(undefined);

  const request = useCallback(
    (target: Source, strategy?: PlaybackRequest['strategy']) => {
      setLoading(true);
      setError(undefined);

      const data: PlaybackRequest = { capabilities: detectPlaybackCapabilities() };
      if (strategy) {
        data.strategy = strategy;
      }

      mutate(
        { sourceId: target.id, data },
        {
          onSuccess: (response) => {
            if (response.status === 200) {
              setSession(response.data);
              if (response.data.mode === 'unsupported') {
                setError(response.data.reason ?? '该媒体无法在浏览器中播放。');
              }
            }
            setLoading(false);
          },
          onError: (mutationError) => {
            setError(mutationError instanceof Error ? mutationError.message : '无法创建播放会话。');
            setLoading(false);
          },
        },
      );
    },
    [mutate],
  );

  useEffect(() => {
    if (!source) {
      requestedForRef.current = undefined;
      retriedRef.current = false;
      setSession(undefined);
      setError(undefined);
      return;
    }
    if (requestedForRef.current === source.id) {
      return;
    }

    requestedForRef.current = source.id;
    retriedRef.current = false;
    setSession(undefined);
    request(source);
  }, [source, request]);

  const retryWithHLS = useCallback(() => {
    if (!source || retriedRef.current || session?.mode === 'hls') {
      return;
    }
    retriedRef.current = true;
    request(source, 'hls');
  }, [request, session?.mode, source]);

  const clearError = useCallback(() => {
    setError(undefined);
  }, []);

  return { session, loading, error, retryWithHLS, clearError };
}
