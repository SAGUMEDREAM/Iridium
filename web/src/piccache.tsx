// Shared decoded picture cache across Face, Avatar, Hand and FolderMark: once an immutable
// content-addressed avatar (?v=<sha256 hex> or ?v=g<sha256 hex>) has loaded anywhere on the page,
// any component drawing that same picture (even at another endpoint such as role -> joined session,
// or at another pixel size) draws its ImageBitmap as a transient frame-0 placeholder until the
// native <img> fires onLoad, eliminating both frame-0 blinks and persistent mobile canvas blanks.
import { useLayoutEffect, useRef } from "react";

const came = new Set<string>();
const drawn = new Map<string, ImageBitmap>();
const DRAWN = 400;

const pxOf = (size: number) => Math.ceil(size * (typeof devicePixelRatio === "number" ? devicePixelRatio : 1));

const redraws = new Set<() => void>();
let watching = false;
function onReveal() {
  if (typeof document !== "undefined" && document.hidden) return;
  for (const fn of redraws) fn();
}
function watchReveal(fn: () => void): () => void {
  redraws.add(fn);
  if (!watching && typeof document !== "undefined" && typeof window !== "undefined") {
    watching = true;
    document.addEventListener("visibilitychange", onReveal);
    window.addEventListener("pageshow", onReveal);
  }
  return () => {
    redraws.delete(fn);
    if (!redraws.size && watching && typeof document !== "undefined" && typeof window !== "undefined") {
      watching = false;
      document.removeEventListener("visibilitychange", onReveal);
      window.removeEventListener("pageshow", onReveal);
    }
  };
}

/** Extracts an immutable content-hash token ("v:<hash>") when src carries a content-addressed ?v=. */
export function picToken(src: string): string {
  const m = /[?&]v=(g?[0-9a-f]{12,})(?:&|$)/.exec(src);
  return m ? `v:${m[1]}` : src;
}

export const hasPicCame = (src: string): boolean => !!src && (came.has(src) || came.has(picToken(src)));

export function notePicCame(src: string): void {
  if (!src) return;
  came.add(src);
  came.add(picToken(src));
}

function liveBitmap(key: string): ImageBitmap | undefined {
  const b = drawn.get(key);
  if (!b) return undefined;
  if (!b.width || !b.height) {
    drawn.delete(key);
    return undefined;
  }
  // Touch for LRU order so frequently displayed avatars are not evicted first.
  drawn.delete(key);
  drawn.set(key, b);
  return b;
}

export function keptPicExact(src: string, size: number): ImageBitmap | undefined {
  const px = pxOf(size);
  return liveBitmap(`${src}@${px}`) ?? liveBitmap(`${picToken(src)}@${px}`);
}

export function keptPicAny(src: string, size: number): ImageBitmap | undefined {
  const exact = keptPicExact(src, size);
  if (exact) return exact;
  for (const prefix of [`${src}@`, `${picToken(src)}@`]) {
    for (const [k, b] of drawn) {
      if (!k.startsWith(prefix)) continue;
      if (!b.width || !b.height) {
        drawn.delete(k);
        continue;
      }
      drawn.delete(k);
      drawn.set(k, b);
      return b;
    }
  }
  return undefined;
}

/** Removes a closed or lost ImageBitmap from the cache so callers fall back to native <img>. */
export function dropPicBitmap(b: ImageBitmap): void {
  for (const [k, v] of drawn) {
    if (v === b) drawn.delete(k);
  }
}

export function keepPicBitmap(img: HTMLImageElement, src: string, size: number): void {
  notePicCame(src);
  const token = picToken(src);
  const key = `${token}@${pxOf(size)}`;
  const existing = drawn.get(key);
  if (existing) {
    if (existing.width > 0 && existing.height > 0) return;
    drawn.delete(key);
  }
  if (typeof createImageBitmap !== "function" || !img.naturalWidth || !img.naturalHeight) return;
  const s = Math.min(img.naturalWidth, img.naturalHeight);
  const px = pxOf(size);
  void createImageBitmap(img, (img.naturalWidth - s) / 2, (img.naturalHeight - s) / 2, s, s, { resizeWidth: px, resizeHeight: px, resizeQuality: "high" })
    .then((b) => {
      if (!b.width || !b.height) return;
      if (drawn.has(key)) return b.close();
      drawn.set(key, b);
      for (const [k, old] of drawn) {
        if (drawn.size <= DRAWN) break;
        drawn.delete(k);
        old.close();
      }
    })
    .catch(() => {});
}

/** A picture kept in memory, drawn synchronously before paint on frame 0 until the native <img> loads. */
export function KeptBitmap({ b, className, onBroken }: { b: ImageBitmap; className?: string; onBroken?: () => void }) {
  const ref = useRef<HTMLCanvasElement>(null);
  const brokenRef = useRef(onBroken);
  brokenRef.current = onBroken;
  useLayoutEffect(() => {
    const c = ref.current;
    if (!c) return;
    const draw = () => {
      if (!b.width || !b.height) {
        dropPicBitmap(b);
        brokenRef.current?.();
        return;
      }
      const ctx = c.getContext("2d");
      if (!ctx) {
        if (typeof CanvasRenderingContext2D !== "undefined") brokenRef.current?.();
        return;
      }
      if (typeof ctx.isContextLost === "function" && ctx.isContextLost()) {
        brokenRef.current?.();
        return;
      }
      try {
        ctx.clearRect(0, 0, c.width, c.height);
        ctx.drawImage(b, 0, 0);
      } catch {
        dropPicBitmap(b);
        brokenRef.current?.();
      }
    };
    const onLost = (e: Event) => {
      e.preventDefault();
      dropPicBitmap(b);
      brokenRef.current?.();
    };
    draw();
    c.addEventListener("contextlost", onLost);
    c.addEventListener("contextrestored", draw);
    const unwatch = watchReveal(draw);
    return () => {
      c.removeEventListener("contextlost", onLost);
      c.removeEventListener("contextrestored", draw);
      unwatch();
    };
  }, [b]);
  return <canvas ref={ref} width={b.width} height={b.height} aria-hidden className={["absolute inset-0 size-full rounded-face", className].filter(Boolean).join(" ")} />;
}
