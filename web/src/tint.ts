// 颜色 (kumo #301, #307): what the phone's dock key, the sheet's grip and the home's line are
// drawn in, kept on this device. 黑白 by default (ink on paper: black in the light theme, white in
// the dark), 流动 the colours drifting round as before (wavehue.ts), or one colour of the
// palette, a slight fixed gradient, a little see-through, fitted to either theme (styles.css
// [data-tint]). The root's data-tint and --tint-h alone carry it: turning it over redraws nothing.
import { useSyncExternalStore } from "react";
import { keep, kept } from "./ui";

/** The fixed colours, by hue (oklch degrees): coral, orange, gold, teal, blue, violet, rose; no
 *  green (kumo, 2026-12-07: 不要绿). */
export const TINT_HUES = [25, 55, 85, 200, 238, 285, 335] as const;

export type Tint = "ink" | "wave" | number;

const KEY = "tint";
const subs = new Set<() => void>();

const read = (): Tint => {
  const v = kept(KEY);
  if (v === "wave") return "wave";
  const h = Number(v);
  return v && TINT_HUES.includes(h as (typeof TINT_HUES)[number]) ? h : "ink";
};

const show = (t: Tint) => {
  const root = document.documentElement;
  root.dataset.tint = typeof t === "number" ? "fixed" : t;
  if (typeof t === "number") root.style.setProperty("--tint-h", String(t));
  else root.style.removeProperty("--tint-h");
};

/** This device's 颜色. */
export const tintNow = read;

/** Sets this device's 颜色, kept. */
export function setTint(t: Tint) {
  keep(KEY, t === "ink" ? null : String(t));
  show(t);
  for (const f of subs) f();
}

/** 颜色 as the setting shows it. */
export const useTint = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => subs.delete(f)),
    read,
    () => "ink" as Tint,
  );

/** Whenever it changes (wavehue.ts starts or stops its drift). */
export function onTint(f: () => void) {
  subs.add(f);
  return () => void subs.delete(f);
}

/** The root as kept, at the page's start. */
export function restoreTint() {
  show(read());
}
