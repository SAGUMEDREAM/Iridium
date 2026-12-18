import { beforeEach, describe, expect, test } from "vitest";
import type { CUStreamHeader } from "../src/api/types.gen";
import {
  clientToCanvasNorm,
  CUFrameDecoder,
  cuScreenAutoOn,
  getCUScreenMode,
  isCUScreenShown,
  mapKeyboardEventToCU,
  objectContainRect,
  resetCUScreenMemoryForTest,
  setCUScreenAuto,
  setCUScreenMode,
} from "../src/chat/channel/custream";

function pack(header: CUStreamHeader, payloads: Uint8Array[]): Uint8Array {
  const meta = new TextEncoder().encode(JSON.stringify(header));
  const payloadLen = payloads.reduce((n, p) => n + p.byteLength, 0);
  const out = new Uint8Array(4 + meta.byteLength + payloadLen);
  const dv = new DataView(out.buffer);
  dv.setUint32(0, meta.byteLength, false);
  out.set(meta, 4);
  let off = 4 + meta.byteLength;
  for (const p of payloads) {
    out.set(p, off);
    off += p.byteLength;
  }
  return out;
}

describe("CUFrameDecoder", () => {
  test("decodes coalesced and arbitrarily split binary packets", () => {
    const p1 = new Uint8Array([0xff, 0xd8, 1, 2, 3, 0xff, 0xd9]);
    const p2a = new Uint8Array([0xff, 0xd8, 9, 8]);
    const p2b = new Uint8Array([7, 6, 5, 0xff, 0xd9]);

    const pkt1 = pack({ seq: 1, kind: "full", mime: "image/jpeg", w: 480, h: 300, patches: [{ x: 0, y: 0, w: 480, h: 300, len: p1.length }] }, [p1]);
    const keepalive = pack({ seq: 0, kind: "keepalive" }, []);
    const pkt2 = pack(
      {
        seq: 2,
        kind: "patch",
        mime: "image/jpeg",
        w: 480,
        h: 300,
        patches: [
          { x: 32, y: 64, w: 64, h: 32, len: p2a.length },
          { x: 160, y: 96, w: 32, h: 32, len: p2b.length },
        ],
      },
      [p2a, p2b],
    );

    const combined = new Uint8Array(pkt1.length + keepalive.length + pkt2.length);
    combined.set(pkt1, 0);
    combined.set(keepalive, pkt1.length);
    combined.set(pkt2, pkt1.length + keepalive.length);

    // Feed 3 bytes at a time to exercise every header/payload boundary split.
    const dec = new CUFrameDecoder();
    const got = [];
    for (let i = 0; i < combined.length; i += 3) {
      got.push(...dec.push(combined.subarray(i, Math.min(combined.length, i + 3))));
    }

    expect(got).toHaveLength(3);
    expect(got[0]!.header.kind).toBe("full");
    expect(Array.from(got[0]!.slices[0]!)).toEqual(Array.from(p1));
    expect(got[1]!.header.kind).toBe("keepalive");
    expect(got[1]!.slices).toHaveLength(0);
    expect(got[2]!.header.kind).toBe("patch");
    expect(got[2]!.slices).toHaveLength(2);
    expect(Array.from(got[2]!.slices[0]!)).toEqual(Array.from(p2a));
    expect(Array.from(got[2]!.slices[1]!)).toEqual(Array.from(p2b));
  });
});

describe("CU mini-screen preferences", () => {
  beforeEach(() => {
    localStorage.clear();
    resetCUScreenMemoryForTest();
  });

  test("auto-show defaults on and persists across reloads", () => {
    expect(cuScreenAutoOn()).toBe(true);
    expect(isCUScreenShown(getCUScreenMode("ch-1"), cuScreenAutoOn(), true)).toBe(true);

    setCUScreenAuto(false);
    resetCUScreenMemoryForTest();
    expect(cuScreenAutoOn()).toBe(false);
    expect(isCUScreenShown(getCUScreenMode("ch-1"), cuScreenAutoOn(), true)).toBe(false);
    // Manual open still works when auto-show is off.
    setCUScreenMode("ch-1", "open");
    expect(isCUScreenShown(getCUScreenMode("ch-1"), cuScreenAutoOn(), true)).toBe(true);
  });

  test("manually hiding a channel persists across reloads until reopened", () => {
    setCUScreenMode("ch-a", "hidden");
    expect(getCUScreenMode("ch-a")).toBe("hidden");
    expect(isCUScreenShown(getCUScreenMode("ch-a"), cuScreenAutoOn(), true)).toBe(false);
    // Another channel is unaffected.
    expect(getCUScreenMode("ch-b")).toBe("auto");

    // Simulate reload.
    resetCUScreenMemoryForTest();
    expect(getCUScreenMode("ch-a")).toBe("hidden");
    expect(isCUScreenShown(getCUScreenMode("ch-a"), cuScreenAutoOn(), true)).toBe(false);

    // Reopening clears the persisted hidden entry.
    setCUScreenMode("ch-a", "open");
    resetCUScreenMemoryForTest();
    expect(getCUScreenMode("ch-a")).toBe("auto");
  });
});

describe("CU interactive coordinate & keyboard mapping", () => {
  test("clientToCanvasNorm accounts for object-contain letterboxing and pillarboxing", () => {
    // 16:10 remote frame inside a 400x400 square box -> 400x250 centered vertically (top offset 75).
    const box = { left: 10, top: 20, width: 400, height: 400 };
    const r = objectContainRect(box, 1600, 1000);
    expect(r).toEqual({ left: 10, top: 95, width: 400, height: 250 });

    const mid = clientToCanvasNorm(box, 1600, 1000, 210, 220);
    expect(mid.x).toBeCloseTo(0.5, 3);
    expect(mid.y).toBeCloseTo(0.5, 3);
  });

  test("mapKeyboardEventToCU forwards shortcuts, defers Cmd/Ctrl+V to native paste, and types plain chars", () => {
    expect(mapKeyboardEventToCU({ key: "v", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false })).toBeNull();
    expect(mapKeyboardEventToCU({ key: "v", ctrlKey: false, metaKey: true, altKey: false, shiftKey: false })).toBeNull();
    expect(mapKeyboardEventToCU({ key: "c", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false })).toEqual({
      kind: "key",
      key: "ctrl+c",
    });
    expect(mapKeyboardEventToCU({ key: "Enter", ctrlKey: false, metaKey: false, altKey: false, shiftKey: false })).toEqual({
      kind: "key",
      key: "enter",
    });
    expect(mapKeyboardEventToCU({ key: "a", ctrlKey: false, metaKey: false, altKey: false, shiftKey: false })).toEqual({
      kind: "type",
      text: "a",
    });
  });
});
