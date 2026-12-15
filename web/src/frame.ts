// 头像框 (kumo #507): the rim round the Iridium shown in the app's rail (internal/desktop/tint.go
// railFrame): "" the theme's (white by day, black at night), or a colour chosen as a tag's is.
// Kept on this device, the app's as 颜色 is (irapp.ts tellFrame, the look it gives back).
import { useSyncExternalStore } from "react";
import type { Color } from "./api/types.gen";
import { isColor } from "./tagcolor";
import { keep, kept } from "./ui";

export type Frame = Color | "";

const KEY = "frame";
const subs = new Set<() => void>();

const read = (): Frame => {
  const v = kept(KEY) ?? undefined;
  return isColor(v) ? v : "";
};

/** This device's 头像框. */
export const frameNow = read;

/** Sets this device's 头像框, kept. */
export function setFrame(c: Frame) {
  keep(KEY, c || null);
  for (const f of subs) f();
}

/** 头像框 as the setting shows it. */
export const useFrame = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => void subs.delete(f)),
    read,
    () => "" as Frame,
  );
