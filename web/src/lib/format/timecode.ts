export function formatTimecode(seconds: number): string {
  const clamped = Number.isFinite(seconds) && seconds > 0 ? seconds : 0;
  const totalMilliseconds = Math.round(clamped * 1000);
  const milliseconds = totalMilliseconds % 1000;
  const totalSeconds = Math.floor(totalMilliseconds / 1000);
  const secs = totalSeconds % 60;
  const totalMinutes = Math.floor(totalSeconds / 60);
  const mins = totalMinutes % 60;
  const hours = Math.floor(totalMinutes / 60);

  const pad = (value: number, length = 2) => String(value).padStart(length, '0');

  if (hours > 0) {
    return `${hours}:${pad(mins)}:${pad(secs)}.${pad(milliseconds, 3)}`;
  }
  return `${pad(mins)}:${pad(secs)}.${pad(milliseconds, 3)}`;
}

export type TimedTile = { time: number };

/** Returns the index of the tile containing the given playback time. */
export function findTileIndex(tiles: TimedTile[], seconds: number): number {
  if (tiles.length === 0) {
    return -1;
  }
  if (seconds <= tiles[0].time) {
    return 0;
  }

  let low = 0;
  let high = tiles.length - 1;
  while (low < high) {
    const mid = Math.ceil((low + high) / 2);
    if (tiles[mid].time <= seconds) {
      low = mid;
    } else {
      high = mid - 1;
    }
  }
  return low;
}
