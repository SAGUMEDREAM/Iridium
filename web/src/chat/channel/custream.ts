// Binary dirty-tile preview stream decoder and per-channel mini-screen state.
// Wire packet: [4-byte big-endian headerLen][UTF-8 JSON CUStreamHeader][raw JPEG patch bytes...].
import { useSyncExternalStore } from "react";
import type { CUStreamHeader } from "../../api/types.gen";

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

export async function paintCUPacket(canvas: HTMLCanvasElement, pkt: CUPacket): Promise<boolean> {
  const { header, slices } = pkt;
  const patches = header.patches ?? [];
  if (patches.length === 0 || slices.length === 0) return false;
  const w = header.w ?? 0;
  const h = header.h ?? 0;
  if (w > 0 && h > 0 && (canvas.width !== w || canvas.height !== h)) {
    canvas.width = w;
    canvas.height = h;
  }
  const ctx = canvas.getContext("2d");
  if (!ctx) return false;
  const mime = header.mime || "image/jpeg";

  const drawOne = async (slice: Uint8Array, x: number, y: number, pw: number, ph: number) => {
    const blob = new Blob([slice as unknown as BlobPart], { type: mime });
    if (typeof createImageBitmap === "function") {
      const bmp = await createImageBitmap(blob);
      try {
        ctx.drawImage(bmp, x, y, pw, ph);
      } finally {
        bmp.close();
      }
      return;
    }
    const url = URL.createObjectURL(blob);
    try {
      await new Promise<void>((resolve, reject) => {
        const img = new Image();
        img.onload = () => {
          ctx.drawImage(img, x, y, pw, ph);
          resolve();
        };
        img.onerror = () => reject(new Error("decode patch failed"));
        img.src = url;
      });
    } finally {
      URL.revokeObjectURL(url);
    }
  };

  for (let i = 0; i < patches.length && i < slices.length; i++) {
    const p = patches[i]!;
    await drawOne(slices[i]!, p.x, p.y, p.w, p.h);
  }
  return true;
}

/** Per-channel visibility state shared between TopRight's toggle key and ChannelPage's mini-screen. */
export type CUScreenMode = "auto" | "open" | "hidden";

const modes = new Map<string, CUScreenMode>();
const subs = new Set<() => void>();
const notify = () => subs.forEach((f) => f());

export function setCUScreenMode(channel: string, mode: CUScreenMode) {
  if (modes.get(channel) === mode) return;
  modes.set(channel, mode);
  notify();
}

export function getCUScreenMode(channel: string): CUScreenMode {
  return modes.get(channel) ?? "auto";
}

export function useCUScreenMode(channel: string): CUScreenMode {
  return useSyncExternalStore(
    (f) => (subs.add(f), () => void subs.delete(f)),
    () => getCUScreenMode(channel),
    () => "auto",
  );
}

export function formatBytesCompact(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
