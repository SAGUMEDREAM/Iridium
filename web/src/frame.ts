// 头像框 (kumo #507): the rim round the Iridium shown in the app's rail (internal/desktop/tint.go
// railFrame): "" the theme's (white by day, black at night), or a colour chosen as a tag's is.
// Kept on this device, the app's as 颜色 is (irapp.ts tellFrame, the look it gives back).
import type { Color } from "./api/types.gen";
import { deviceSetting } from "./devicesetting";
import { isColor } from "./tagcolor";

export type Frame = Color | "";

const frame = deviceSetting<Frame>("frame", (v) => (isColor(v ?? undefined) ? (v as Color) : ""), "");

/** This device's 头像框. */
export const frameNow = frame.now;

/** Sets this device's 头像框, kept. */
export const setFrame = frame.set;

/** 头像框 as the setting shows it. */
export const useFrame = frame.use;
