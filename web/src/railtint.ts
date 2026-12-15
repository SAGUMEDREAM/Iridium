// 侧栏 (kumo #564): the app's rail's own colour, apart from 颜色 (tint.ts, the pages' dock key, grip
// and line) so that every look of before can be had again: 流动 (the default), 黑白 (as the rail was), or a colour
// chosen as a tag's is (internal/desktop/tint.go railGround). Kept on this device, the app's as
// 颜色 is (irapp.ts tellRailTint, the look it gives back).
import { deviceSetting } from "./devicesetting";
import { isTint, type Tint } from "./tint";

const rail = deviceSetting<Tint>("railTint", (v) => (isTint(v) ? v : "wave"), "wave");

/** This device's 侧栏. */
export const railTintNow = rail.now;

/** Sets this device's 侧栏, kept. */
export const setRailTint = rail.set;

/** 侧栏 as the setting shows it. */
export const useRailTint = rail.use;
