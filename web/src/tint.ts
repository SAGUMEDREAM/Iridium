// 颜色 (kumo #301, #307): what the phone's dock key, the sheet's grip and the home's line are
// drawn in, kept on this device. 黑白 by default (ink on paper: black in the light theme, white in
// the dark), 流动 the colours drifting round as before (wavehue.ts), or one colour chosen as a
// tag's is (a preset or any HEX, colors.tsx ColorDots), drawn as a slight fixed gradient, a little
// see-through, fitted to either theme (styles.css [data-tint]). The root's data-tint, --tint and
// --tint-on alone carry it: turning it over redraws nothing.
import { useSyncExternalStore } from "react";
import type { Color } from "./api/types.gen";
import { colorVar, inkOn, isColor } from "./tagcolor";
import { keep, kept } from "./ui";

export type Tint = "ink" | "wave" | Color;

const KEY = "tint";
const subs = new Set<() => void>();

/** A 颜色 as said (kept, told by the app). */
export const isTint = (v: unknown): v is Tint => v === "ink" || v === "wave" || (typeof v === "string" && isColor(v));

const read = (): Tint => {
  const v = kept(KEY);
  return isTint(v) ? v : "ink";
};

const show = (t: Tint) => {
  const root = document.documentElement;
  const fixed = t !== "ink" && t !== "wave";
  root.dataset.tint = fixed ? "fixed" : t;
  if (fixed) {
    root.style.setProperty("--tint", colorVar(t));
    root.style.setProperty("--tint-on", inkOn(t));
  } else {
    root.style.removeProperty("--tint");
    root.style.removeProperty("--tint-on");
  }
};

/** This device's 颜色. */
export const tintNow = read;

/** Sets this device's 颜色, kept. */
export function setTint(t: Tint) {
  keep(KEY, t === "ink" ? null : t);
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
