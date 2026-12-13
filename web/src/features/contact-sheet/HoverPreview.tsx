import { formatTimecode } from '../../lib/format/timecode';
import { previewStyle } from './hover';
import type { HoverTarget } from './hover';

export function HoverPreview({ target }: { target?: HoverTarget }) {
  if (!target) {
    return null;
  }

  return (
    <div
      data-testid="tile-preview"
      aria-hidden="true"
      className="pointer-events-none fixed z-50 overflow-hidden rounded-lg border border-emerald-500/60 bg-zinc-900 shadow-2xl shadow-black/60"
      style={previewStyle(target.page, target.tile, { x: target.x, y: target.y })}
    >
      <span
        data-testid="tile-preview-time"
        className="absolute bottom-1.5 left-1.5 rounded bg-black/75 px-1.5 py-0.5 font-mono text-xs text-zinc-100"
      >
        {formatTimecode(target.tile.time)}
      </span>
    </div>
  );
}
