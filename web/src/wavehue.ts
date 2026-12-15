import { onTint, tintNow } from "./tint";
/** The line's soft hues (oklch), ping-ponging across teal, blue, lavender, rose, peach
 *  so no step passes through green (kumo, 2026-12-07: 不要绿). */
const HUES = [200, 238, 285, 335, 410];
const ROUND = [...HUES, ...HUES.slice(1, -1).reverse()];
/** Each hue held this long (s), drifting a little, then over to the next in MOVE (s). */
const HOLD = 16, MOVE = 7;
export const WAVE_CYCLE_SEC = (HOLD + MOVE) * ROUND.length;

/** Random starting phase per page load so initial tint is evenly spread across the palette. */
const START_OFFSET_SEC = Math.random() * WAVE_CYCLE_SEC;

/** The line's hue at time t (s): held a while, drifting slowly (a tenth of the way), then going
 *  over a little quicker to the next, eased in and out. Hues past 360 are turned round by oklch. */
export function waveHue(t: number): number {
  const all = HOLD + MOVE, n = Math.floor(t / all), u = t / all - n, i = ((n % ROUND.length) + ROUND.length) % ROUND.length;
  const a = ROUND[i]!, b = ROUND[(i + 1) % ROUND.length]!;
  const k = Math.max(0, Math.min(1, (u * all - HOLD) / MOVE)), e = k * k * (3 - 2 * k);
  return a + (b - a) * (0.1 * u + 0.9 * e);
}

/** Current live wave hue (degrees) using this page load's random phase offset. */
export const liveWaveHue = (nowMs = Date.now(), offsetSec = START_OFFSET_SEC): number => waveHue(nowMs / 1000 + offsetSec);

// Keep the same phase across surfaces, but never invalidate inherited styles
// across the entire document. Desktop chats have no wave surface or timer.
const surfaces = new Set<HTMLElement>();
let timer: ReturnType<typeof setInterval> | undefined;
let offTint: (() => void) | undefined;

function paint() {
  const hue = liveWaveHue().toFixed(2);
  for (const surface of surfaces) surface.style.setProperty("--wave-h", hue);
}

function visibility() {
  clearInterval(timer);
  if (document.hidden || !surfaces.size || tintNow() !== "wave") return;
  paint();
  timer = setInterval(paint, 110);
}

/** Attach the wave to the smallest container shared by its colored elements. */
export function waveTint(surface: HTMLElement | null) {
  if (!surface) return;
  surfaces.add(surface);
  if (surfaces.size === 1) {
    document.addEventListener("visibilitychange", visibility);
    offTint = onTint(visibility);
    visibility();
  } else {
    surface.style.setProperty("--wave-h", liveWaveHue().toFixed(2));
  }
  return () => {
    surfaces.delete(surface);
    if (!surfaces.size) {
      document.removeEventListener("visibilitychange", visibility);
      offTint?.();
      clearInterval(timer);
    }
  };
}
