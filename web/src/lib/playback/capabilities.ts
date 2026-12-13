import type { PlaybackCapabilities } from '../api/generated';

const DEFAULT_CAPABILITIES: PlaybackCapabilities = {
  containers: ['mp4'],
  videoCodecs: ['avc1.640028'],
  audioCodecs: ['mp4a.40.2'],
  maxWidth: 3840,
  maxHeight: 2160,
};

export function detectPlaybackCapabilities(): PlaybackCapabilities {
  if (typeof window === 'undefined' || typeof window.MediaSource === 'undefined') {
    return DEFAULT_CAPABILITIES;
  }

  const mediaSource = window.MediaSource;
  const supported = (contentType: string) => mediaSource.isTypeSupported(contentType);

  const containers: string[] = [];
  if (supported('video/mp4; codecs="avc1.640028"')) {
    containers.push('mp4');
  }
  if (supported('video/webm; codecs="vp9"')) {
    containers.push('webm');
  }

  const videoCodecs: string[] = [];
  if (supported('video/mp4; codecs="avc1.640028"')) {
    videoCodecs.push('avc1.640028');
  }
  if (supported('video/mp4; codecs="hvc1.1.6.L120.90"')) {
    videoCodecs.push('hvc1.1.6.L120.90');
  }
  if (supported('video/mp4; codecs="vp09.00.10.08"')) {
    videoCodecs.push('vp09.00.10.08');
  }
  if (supported('video/mp4; codecs="av01.0.08M.08"')) {
    videoCodecs.push('av01.0.08M.08');
  }
  if (supported('video/webm; codecs="vp8"')) {
    videoCodecs.push('vp8');
  }

  const audioCodecs: string[] = [];
  if (supported('audio/mp4; codecs="mp4a.40.2"')) {
    audioCodecs.push('mp4a.40.2');
  }
  if (supported('audio/mp4; codecs="mp4a.40.34"')) {
    audioCodecs.push('mp4a.40.34');
  }
  if (supported('audio/webm; codecs="opus"')) {
    audioCodecs.push('opus');
  }
  if (supported('audio/webm; codecs="vorbis"')) {
    audioCodecs.push('vorbis');
  }
  if (supported('audio/mp4; codecs="flac"')) {
    audioCodecs.push('flac');
  }

  return {
    containers,
    videoCodecs,
    audioCodecs,
    maxWidth: 3840,
    maxHeight: 2160,
  };
}
