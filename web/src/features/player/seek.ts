export function clampTime(value: number, duration: number): number {
  if (!Number.isFinite(value) || value < 0) {
    return 0;
  }
  if (Number.isFinite(duration) && duration > 0) {
    return Math.min(value, duration);
  }
  return value;
}

export function frameStepTime(
  current: number,
  fps: number,
  direction: -1 | 1,
  duration: number,
): number {
  const step = fps > 0 ? 1 / fps : 1 / 25;
  return clampTime(current + direction * step, duration);
}

export function seekByTime(current: number, seconds: number, duration: number): number {
  return clampTime(current + seconds, duration);
}

export function endTime(duration: number): number {
  if (!Number.isFinite(duration) || duration <= 0) {
    return 0;
  }
  return Math.max(0, duration - 0.001);
}

export function frameNumber(seconds: number, fps: number): number {
  if (!Number.isFinite(seconds) || seconds <= 0 || fps <= 0) {
    return 0;
  }
  return Math.round(seconds * fps);
}
