// Four seasonal composer themes mapped by Northern Hemisphere solar terms (立春/立夏/立秋/立冬),
// plus a calm wall-clock "flow" cycle that smoothly cross-dissolves across all four seasons.
export type Frost = "spring" | "summer" | "autumn" | "winter";
export type Season = "auto" | "flow" | Frost | "off";

export const SEASONS: readonly Frost[] = ["spring", "summer", "autumn", "winter"];

/** Default wall-clock cadence for "flow" in chat composers (seconds). */
export const FLOW_HOLD = 48;
export const FLOW_FADE = 14;

export type FlowState = {
  /** Primary (outgoing while mix > 0) season. */
  from: Frost;
  /** Target season when cross-dissolving, or equal to `from` while holding steady. */
  to: Frost;
  /** 0 while holding steady; 0..1 smooth transition progress during the dissolve window. */
  mix: number;
};

export function frost(mode: Season, date: Date): Frost | null {
  if (mode === "off") return null;
  if (mode === "flow") return flowSeason(date.getTime()).to;
  if (mode !== "auto") return mode;
  const day = (date.getMonth() + 1) * 100 + date.getDate();
  if (day >= 204 && day <= 504) return "spring";
  if (day >= 505 && day <= 806) return "summer";
  if (day >= 807 && day <= 1106) return "autumn";
  return "winter";
}

export function flowSeason(nowMs: number, holdSec = FLOW_HOLD, fadeSec = FLOW_FADE): FlowState {
  const slotSec = Math.max(0.1, holdSec + fadeSec);
  const pos = (((nowMs / 1000) / slotSec) % SEASONS.length + SEASONS.length) % SEASONS.length;
  const idx = Math.floor(pos);
  const inSlot = (pos - idx) * slotSec;
  const from = SEASONS[idx]!;
  if (inSlot <= holdSec || fadeSec <= 0) return { from, to: from, mix: 0 };
  const to = SEASONS[(idx + 1) % SEASONS.length]!;
  const mix = Math.max(0, Math.min(1, (inSlot - holdSec) / fadeSec));
  return { from, to, mix };
}
