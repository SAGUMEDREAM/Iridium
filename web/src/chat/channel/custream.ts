// Binary dirty-tile preview stream decoder and per-channel mini-screen state.
// Wire packet: [4-byte big-endian headerLen][UTF-8 JSON CUStreamHeader][raw JPEG patch bytes...].
import { useSyncExternalStore } from "react";
import type { CUStreamHeader } from "../../api/types.gen";
import { keep, kept } from "../../ui";

export interface CUPacket {
  header: CUStreamHeader;
  slices: Uint8Array[];
  wireBytes: number;
}

const textDecoder = new TextDecoder();

/** Incremental zero-copy-friendly binary packet parser resilient to arbitrary chunk splits. */
export class CUFrameDecoder {
  private buf = new Uint8Array(0);
  private len = 0;

  push(chunk: Uint8Array): CUPacket[] {
    if (chunk.byteLength === 0) return [];
    const needed = this.len + chunk.byteLength;
    if (needed > this.buf.byteLength) {
      let cap = Math.max(4096, this.buf.byteLength * 2);
      while (cap < needed) cap *= 2;
      const next = new Uint8Array(cap);
      if (this.len > 0) next.set(this.buf.subarray(0, this.len), 0);
      this.buf = next;
    }
    this.buf.set(chunk, this.len);
    this.len = needed;

    const out: CUPacket[] = [];
    let off = 0;
    while (this.len - off >= 4) {
      const hdrLen =
        ((this.buf[off]! << 24) >>> 0) |
        (this.buf[off + 1]! << 16) |
        (this.buf[off + 2]! << 8) |
        this.buf[off + 3]!;
      if (hdrLen === 0 || hdrLen > 1 << 20) {
        throw new Error(`invalid cu stream header length: ${hdrLen}`);
      }
      if (this.len - off < 4 + hdrLen) break;

      const hdrText = textDecoder.decode(this.buf.subarray(off + 4, off + 4 + hdrLen));
      const header = JSON.parse(hdrText) as CUStreamHeader;
      const patches = header.patches ?? [];
      let payloadLen = 0;
      for (const p of patches) payloadLen += p.len;
      const packetLen = 4 + hdrLen + payloadLen;
      if (this.len - off < packetLen) break;

      const slices: Uint8Array[] = [];
      let pOff = off + 4 + hdrLen;
      for (const p of patches) {
        // Copy out slice so buffer compaction does not alias queued bitmaps.
        slices.push(this.buf.slice(pOff, pOff + p.len));
        pOff += p.len;
      }
      out.push({ header, slices, wireBytes: packetLen });
      off += packetLen;
    }

    if (off > 0) {
      const rem = this.len - off;
      if (rem > 0) this.buf.copyWithin(0, off, this.len);
      this.len = rem;
    }
    return out;
  }
}

export async function paintCUPacket(
  canvas: HTMLCanvasElement,
  pkt: CUPacket,
  isCancelled?: () => boolean,
): Promise<boolean> {
  const { header, slices } = pkt;
  const patches = header.patches ?? [];
  if (patches.length === 0 || slices.length === 0) return false;
  const mime = header.mime || "image/jpeg";
  const count = Math.min(patches.length, slices.length);

  // Decode all patches before mutating canvas dimensions so resizing between
  // tiers (mini 480px <-> large/high 1280px) never flashes a blank frame and an
  // aborted stream never paints over a newer tier stream.
  const decoded: Array<{ img: ImageBitmap | HTMLImageElement; x: number; y: number; w: number; h: number; close?: () => void }> = [];
  try {
    for (let i = 0; i < count; i++) {
      const p = patches[i]!;
      const blob = new Blob([slices[i]! as unknown as BlobPart], { type: mime });
      if (typeof createImageBitmap === "function") {
        const bmp = await createImageBitmap(blob);
        decoded.push({ img: bmp, x: p.x, y: p.y, w: p.w, h: p.h, close: () => bmp.close() });
      } else {
        const url = URL.createObjectURL(blob);
        try {
          const img = await new Promise<HTMLImageElement>((resolve, reject) => {
            const el = new Image();
            el.onload = () => resolve(el);
            el.onerror = () => reject(new Error("decode patch failed"));
            el.src = url;
          });
          decoded.push({ img, x: p.x, y: p.y, w: p.w, h: p.h });
        } finally {
          URL.revokeObjectURL(url);
        }
      }
      if (isCancelled?.()) return false;
    }

    if (isCancelled?.()) return false;
    const w = header.w ?? 0;
    const h = header.h ?? 0;
    if (w > 0 && h > 0 && (canvas.width !== w || canvas.height !== h)) {
      canvas.width = w;
      canvas.height = h;
    }
    const ctx = canvas.getContext("2d");
    if (!ctx) return false;
    for (const d of decoded) {
      ctx.drawImage(d.img, d.x, d.y, d.w, d.h);
    }
    return true;
  } finally {
    for (const d of decoded) d.close?.();
  }
}

/** Per-channel visibility state shared between TopRight's toggle key and ChannelPage's mini-screen. */
export type CUScreenMode = "auto" | "open" | "hidden";

const AUTO_KEY = "cu-screen-auto";
const HIDDEN_KEY = "cu-screen-hidden";
const MAX_HIDDEN_CHANNELS = 200;

const openChannels = new Set<string>();
let hiddenCache: string[] | null = null;
const subs = new Set<() => void>();
const notify = () => subs.forEach((f) => f());

function readHidden(): string[] {
  if (hiddenCache !== null) return hiddenCache;
  const raw = kept(HIDDEN_KEY);
  if (!raw) {
    hiddenCache = [];
    return hiddenCache;
  }
  try {
    const parsed = JSON.parse(raw);
    hiddenCache = Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === "string" && x.length > 0) : [];
  } catch {
    hiddenCache = [];
  }
  return hiddenCache;
}

function writeHidden(list: string[]) {
  const next = list.length > MAX_HIDDEN_CHANNELS ? list.slice(-MAX_HIDDEN_CHANNELS) : list;
  hiddenCache = next;
  keep(HIDDEN_KEY, next.length > 0 ? JSON.stringify(next) : null);
}

/** Resets in-memory caches (for tests simulating a page reload). */
export function resetCUScreenMemoryForTest() {
  openChannels.clear();
  hiddenCache = null;
}

/** Whether the ICU mini-screen opens automatically when a channel uses ICU (default: on). */
export const cuScreenAutoOn = () => kept(AUTO_KEY) !== "0";

/** Persists the "Auto-show ICU mini screen" preference on this device. */
export function setCUScreenAuto(on: boolean) {
  keep(AUTO_KEY, on ? null : "0");
  notify();
}

export const useCUScreenAuto = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => void subs.delete(f)),
    cuScreenAutoOn,
    () => true,
  );

export function setCUScreenMode(channel: string, mode: CUScreenMode) {
  const hidden = readHidden();
  const isHidden = hidden.includes(channel);
  const isOpen = openChannels.has(channel);
  if (mode === "hidden") {
    if (isHidden && !isOpen) return;
    openChannels.delete(channel);
    if (!isHidden) writeHidden([...hidden, channel]);
    notify();
    return;
  }
  if (mode === "open") {
    if (isOpen && !isHidden) return;
    openChannels.add(channel);
    if (isHidden) writeHidden(hidden.filter((c) => c !== channel));
    notify();
    return;
  }
  if (!isOpen && !isHidden) return;
  openChannels.delete(channel);
  if (isHidden) writeHidden(hidden.filter((c) => c !== channel));
  notify();
}

export function getCUScreenMode(channel: string): CUScreenMode {
  if (openChannels.has(channel)) return "open";
  if (readHidden().includes(channel)) return "hidden";
  return "auto";
}

export function useCUScreenMode(channel: string): CUScreenMode {
  return useSyncExternalStore(
    (f) => (subs.add(f), () => void subs.delete(f)),
    () => getCUScreenMode(channel),
    () => "auto",
  );
}

/** Resolves whether the mini-screen should currently be shown for a channel. */
export function isCUScreenShown(mode: CUScreenMode, autoOn: boolean, liveActive: boolean): boolean {
  return mode === "open" || (mode === "auto" && autoOn && liveActive);
}

export function formatBytesCompact(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

export interface RenderedRect {
  left: number;
  top: number;
  width: number;
  height: number;
}

/** Computes the actual object-contain content box inside an element bounding rect. */
export function objectContainRect(
  box: { left: number; top: number; width: number; height: number },
  intrinsicW: number,
  intrinsicH: number,
): RenderedRect {
  if (box.width <= 0 || box.height <= 0 || intrinsicW <= 0 || intrinsicH <= 0) {
    return { left: box.left, top: box.top, width: Math.max(1, box.width), height: Math.max(1, box.height) };
  }
  const boxAspect = box.width / box.height;
  const imgAspect = intrinsicW / intrinsicH;
  if (imgAspect > boxAspect) {
    const h = box.width / imgAspect;
    return { left: box.left, top: box.top + (box.height - h) / 2, width: box.width, height: h };
  }
  const w = box.height * imgAspect;
  return { left: box.left + (box.width - w) / 2, top: box.top, width: w, height: box.height };
}

/** Maps a client pointer coordinate onto normalized [0..1] remote screen coordinates, accounting for object-contain letterboxing. */
export function clientToCanvasNorm(
  box: { left: number; top: number; width: number; height: number },
  intrinsicW: number,
  intrinsicH: number,
  clientX: number,
  clientY: number,
): { x: number; y: number } {
  const r = objectContainRect(box, intrinsicW, intrinsicH);
  const nx = Math.max(0, Math.min(0.9995, (clientX - r.left) / Math.max(1, r.width)));
  const ny = Math.max(0, Math.min(0.9995, (clientY - r.top) / Math.max(1, r.height)));
  return { x: nx, y: ny };
}

const SPECIAL_KEY_MAP: Record<string, string> = {
  Enter: "enter",
  Tab: "tab",
  " ": "space",
  Backspace: "backspace",
  Delete: "delete",
  Escape: "esc",
  ArrowUp: "up",
  ArrowDown: "down",
  ArrowLeft: "left",
  ArrowRight: "right",
  Home: "home",
  End: "end",
  PageUp: "pageup",
  PageDown: "pagedown",
  F1: "f1",
  F2: "f2",
  F3: "f3",
  F4: "f4",
  F5: "f5",
  F6: "f6",
  F7: "f7",
  F8: "f8",
  F9: "f9",
  F10: "f10",
  F11: "f11",
  F12: "f12",
};

const DIRECT_PUNCT = new Set(["-", "=", "[", "]", "\\", ";", "'", ",", ".", "/", "`"]);

/** Maps a browser KeyboardEvent into either a CU key combo, plain text to type, or null (for modifier-only / browser-handled paste). */
export function mapKeyboardEventToCU(ev: {
  key: string;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
}): { kind: "key"; key: string } | { kind: "type"; text: string } | null {
  const k = ev.key;
  if (!k || k === "Shift" || k === "Control" || k === "Alt" || k === "Meta" || k === "CapsLock" || k === "Process" || k === "Unidentified") {
    return null;
  }
  const hasPrimaryMod = ev.ctrlKey || ev.metaKey || ev.altKey;
  // Let native paste event deliver clipboard text cleanly when pressing Cmd+V / Ctrl+V.
  if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && !ev.shiftKey && k.toLowerCase() === "v") {
    return null;
  }

  const mods: string[] = [];
  if (ev.ctrlKey) mods.push("ctrl");
  if (ev.altKey) mods.push("alt");
  if (ev.shiftKey) mods.push("shift");
  if (ev.metaKey) mods.push("cmd");

  const special = SPECIAL_KEY_MAP[k];
  if (special) {
    return { kind: "key", key: mods.length > 0 ? `${mods.join("+")}+${special}` : special };
  }

  if (k.length === 1) {
    const lower = k.toLowerCase();
    const isAlphaNum = (lower >= "a" && lower <= "z") || (lower >= "0" && lower <= "9");
    if (hasPrimaryMod) {
      if (isAlphaNum || DIRECT_PUNCT.has(lower)) {
        return { kind: "key", key: `${mods.join("+")}+${lower}` };
      }
      return null;
    }
    return { kind: "type", text: k };
  }
  return null;
}
