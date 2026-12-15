import type { Color } from "./api/types.gen";

const presets = ["red", "orange", "yellow", "green", "blue", "purple"] as const;

export const COLORS: readonly Color[] = presets;
export const isPreset = (c: Color): c is (typeof presets)[number] => COLORS.includes(c);
export const isColor = (c?: string): c is Color => !!c && (isPreset(c) || /^#[0-9a-f]{6}$/i.test(c));
export const colorVar = (c: Color) => (isPreset(c) ? `var(--tag-${c})` : c);

export type RGB = [number, number, number];

export const toHex = (rgb: RGB) => "#" + rgb.map((c) => Math.round(c).toString(16).padStart(2, "0")).join("");
export const toRGB = (hex: string): RGB => [parseInt(hex.slice(1, 3), 16), parseInt(hex.slice(3, 5), 16), parseInt(hex.slice(5, 7), 16)];

/** Pasted HEX (with or without #) or integer CSS rgb(). */
export function parseHex(raw: string): string | undefined {
  const s = raw.trim().toLowerCase();
  const hex = s.replace(/^#/, "");
  if (/^[0-9a-f]{3}$/.test(hex)) return "#" + hex.replace(/./g, "$&$&");
  if (/^[0-9a-f]{6}$/.test(hex)) return "#" + hex;
  const rgb = /^rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)$/.exec(s);
  if (!rgb) return;
  const bytes: RGB = [Number(rgb[1]), Number(rgb[2]), Number(rgb[3])];
  if (bytes.every((v) => v <= 255)) return toHex(bytes);
}

/** Choose the higher contrast of near black and white in linear sRGB. */
export function checkInk(hex: string) {
  const [r, g, b] = toRGB(hex).map((v) => (v <= 10 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.18 ? "#090909" : "#fff";
}

/** What stands on colour c (a check, a key's glyph): dark on the light presets and light HEX, else white. */
export const inkOn = (c: Color) => (c.startsWith("#") ? checkInk(c) : c === "yellow" || c === "orange" ? "#111" : "white");
