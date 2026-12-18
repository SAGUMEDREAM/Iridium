// A conversation come back to (docs/动画.md "回访"): its rows near what is seen are drawn in the
// first frame, the rest stand as boxes of the heights they had when last drawn, each drawn as it
// comes within a pane of what is seen (scrolled to at once: in that frame). The column is as tall as it
// was, row for row, so where it scrolls to, what follows its end and what keeps its place work as
// with every row drawn; a row whose height turns out another is under what Stick already keeps
// for (stick.tsx under, the browser's anchoring). On first visit only premeasured rows
// outside the visible area can be deferred.
//
// Why: a long channel is thousands of elements, and going back to one drew all of them in the
// frame of the swap (measured 2026-11-27: 270 messages, 14 000 elements, 0.65 s of one task on a
// fast machine, with nothing fetched).
//
// Rows far from what is seen are boxes again once measured, drawn as they come near: only what
// is around the view is ever in the page, however long the conversation (kumo, 2026-12-18).
import { startTransition, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { flushSync } from "react-dom";
import { useChatSizes } from "../size";
import { persistedRowHeights, pruneRowHeights, rememberRowHeight } from "./rowheights";

/** A row as last drawn: what it was of (same says whether it still is), its height, the column's
 *  width then, and an optional stable signature for persisted heights across reloads. */
type Seen<G> = { g?: G; sig?: string; h: number; w: number };
type Cache<G> = { layout: ReturnType<typeof useChatSizes>; heights: Map<string, Seen<G>>; seeded?: boolean };
const seenOf = new WeakMap<object, Cache<unknown>>();
/** The width the rows of a conversation were last drawn at, any conversation's: one kept at
 *  another is a guest. */
let lastW = 0;

const layoutKey = (l: ReturnType<typeof useChatSizes>) => `${l.body.toFixed(4)}:${l.chat.toFixed(4)}`;

/** How much is drawn in the first frame, in panes: what is seen, and this much over and under. */
const OVER = 1.5;
const UNDER = 1;
/** Fewer rows than this left as boxes are not worth it. */
const MIN = 4;
/** How far from what is seen a row is far (a box again), in panes; how many rows at the end never are. */
const FAR = 2;
const LIVE = 3;

const idle = (f: () => void): (() => void) => {
  if (typeof requestIdleCallback === "function") {
    const h = requestIdleCallback(f, { timeout: 250 });
    return () => cancelIdleCallback(h);
  }
  const h = setTimeout(f, 30);
  return () => clearTimeout(h);
};

/** The scrollers whose rows are not all drawn yet, each with what draws them now. */
const waiting = new WeakMap<Element, () => void>();
/** Every row under root (a chat's scroller, or anything in it) drawn now: before a row is looked
 *  for by what it holds (a message gone to, channel/jump.ts). Says whether any was still a box. */
export function drawAllRows(root: ParentNode | null | undefined): boolean {
  const el = root instanceof Element ? root.closest('[role="log"]') : null;
  const all = el && waiting.get(el);
  if (!all) return false;
  all();
  return true;
}

function matches<G>(s: Seen<G>, g: G, same: (a: G, b: G) => boolean, sig?: (g: G) => string): boolean {
  if (s.g !== undefined) return same(s.g, g);
  return !!sig && s.sig !== undefined && s.sig === sig(g);
}

/** The rows left as boxes as the conversation opens, each with its height: none (null) unless it
 *  was opened before (in this page or persisted for this channel), at this width, and enough of
 *  its rows are as they were.
 *  top: where it was left (null: at its end). pane: the height of what is seen, at most. */
export function boxes<G extends { key: string }>(rows: readonly G[], seen: ReadonlyMap<string, Seen<G>>, same: (a: G, b: G) => boolean, top: number | null, pane: number, width = lastW, lead = 0, gap = 0, sig?: (g: G) => string): Map<string, number> | null {
  if (!width || pane <= 0) return null;
  const hs = rows.map((g) => {
    const s = seen.get(g.key);
    return s && Math.abs(s.w - width) <= 0.5 && s.h > 0 && matches(s, g, same, sig) ? s.h : undefined;
  });
  const out = new Map<string, number>();
  if (top === null) {
    // At its end: from the last row up, a row not known counted as nothing (so more is drawn).
    let under = 0;
    for (let i = rows.length - 1; i >= 0; i--) {
      if (hs[i] !== undefined && under > pane * (1 + OVER) && i < rows.length - 2) out.set(rows[i]!.key, hs[i]!);
      under += (hs[i] ?? 0) + gap;
    }
  } else {
    // Left up from its end: where each row is, from the first one down, known as far as the
    // first row that is not. One not known over or in what is drawn at first: every row at once
    // (where the rows are is not known); under it, the rest are under it too, wherever.
    let at = lead, sure = true;
    for (let i = 0; i < rows.length; i++) {
      const h = hs[i];
      const under = at > top + pane * (1 + UNDER);
      if (h === undefined) {
        if (!under) return null;
        sure = false;
        continue;
      }
      if (under || (sure && at + h < top - pane * OVER)) out.set(rows[i]!.key, h);
      at += h + gap;
    }
  }
  return out.size >= MIN ? out : null;
}

/** The rows of a conversation, each in its own box (className), drawn by children. owner: what
 *  the conversation is kept by (its log): the heights are kept with it and go with it. same:
 *  whether a row is what it was when its height was taken.
 *  leaving: a row going, its room given up at once and its content faded where it stood (motion.css
 *  g-depart, the gap over it too). */
export function LazyRows<G extends { key: string }>({ owner, channel, rows, same, sig, estimate, className, leaving, children }: { owner: object; channel?: string; rows: readonly G[]; same: (a: G, b: G) => boolean; sig?: (g: G) => string; estimate?: (g: G, width: number, layout: ReturnType<typeof useChatSizes>) => number | undefined; className?: string; leaving?: (g: G) => boolean; children: (g: G) => ReactNode }) {
  const layout = useChatSizes();
  const lkey = layoutKey(layout);
  let cache = seenOf.get(owner) as Cache<G> | undefined;
  if (!cache) seenOf.set(owner, (cache = { layout, heights: new Map() }));
  const { heights } = cache;
  let persistedW = 0;
  if (!cache.seeded && channel && sig) {
    cache.seeded = true;
    const saved = persistedRowHeights(channel, lkey);
    if (saved) {
      persistedW = saved.w;
      for (const [k, [h, s]] of Object.entries(saved.rows)) {
        if (!heights.has(k)) heights.set(k, { sig: s, h, w: saved.w });
      }
    }
  }
  const expectedW = useRef(lastW || persistedW);
  const [left, setLeft] = useState<Map<string, number> | null>(() => {
    const w = lastW || persistedW;
    if (cache.layout !== layout || !w || typeof window === "undefined" || typeof ResizeObserver === "undefined") return null;
    expectedW.current = w;
    // The column's own: 64px over its first row, 20px between rows (page.tsx). A little off is a
    // row more or less drawn at first, nothing else.
    const first = estimate ? new Map(heights) : heights;
    if (estimate) for (const g of rows) {
      const known = heights.get(g.key);
      if (known && Math.abs(known.w - w) <= 0.5 && matches(known, g, same, sig)) continue;
      const h = estimate(g, w, layout);
      if (h) first.set(g.key, { g, w, h });
    }
    return boxes(rows, first, same, null, window.innerHeight, w, 64, 20, sig);
  });
  const els = useRef(new Map<string, HTMLDivElement>()).current;
  const of = useRef(new WeakMap<Element, string>()).current;
  // What is drawn now, for what is told later (a size, a scroll): as drawn, not as a draw still
  // being made (the rest drawn in a transition) would have it.
  const leftNow = useRef(left);
  const now = useRef(new Map<string, G>()).current;
  const tail = useRef(new Set<string>()).current;
  useLayoutEffect(() => {
    leftNow.current = left;
    now.clear();
    for (const g of rows) now.set(g.key, g);
    tail.clear();
    for (const g of rows.slice(-LIVE)) tail.add(g.key);
  });

  /** What tells which rows are far off (reach), and which near (near). */
  const reach = useRef<IntersectionObserver | null>(null);
  const near = useRef<IntersectionObserver | null>(null);
  const ref = (key: string) => (el: HTMLDivElement | null) => {
    const was = els.get(key);
    if (el === was) return;
    if (was) (ro.current?.unobserve(was), reach.current?.unobserve(was), near.current?.unobserve(was), els.delete(key), outside.delete(key));
    if (!el) return;
    els.set(key, el);
    of.set(el, key);
    ro.current?.observe(el);
    reach.current?.observe(el);
    near.current?.observe(el);
  };
  const refs = useRef(new Map<string, (el: HTMLDivElement | null) => void>()).current;
  const refOf = (key: string) => {
    let f = refs.get(key);
    if (!f) refs.set(key, (f = ref(key)));
    return f;
  };

  // Each row's height as it is drawn, kept for the next time it is come back to.
  const ro = useRef<ResizeObserver | null>(null);
  useLayoutEffect(() => {
    const r = new ResizeObserver((es) => {
      for (const e of es) {
        const key = of.get(e.target);
        const g = key !== undefined ? now.get(key) : undefined;
        const box = e.borderBoxSize?.[0];
        // A box: its height the one given it, nothing of its own to learn.
        if (!g || !box || leftNow.current?.has(key!)) continue;
        // Taken out of the page (the chat left): no size, nothing learnt.
        if (!box.blockSize && !box.inlineSize) continue;
        lastW = box.inlineSize;
        // At high pixel densities the observer can round a row's height down. Use the rect for
        // that rounding gap, but keep the layout height when an ancestor scales the row.
        const real = e.target.getBoundingClientRect().height;
        const h = Math.abs(real - box.blockSize) < 0.02 ? real : box.blockSize;
        const s = sig?.(g);
        heights.set(key!, { g, ...(s !== undefined ? { sig: s } : {}), h, w: box.inlineSize });
        if (channel && s !== undefined) rememberRowHeight(channel, lkey, box.inlineSize, key!, h, s);
        if (outside.has(key!)) boxFar();
      }
    });
    ro.current = r;
    for (const el of els.values()) r.observe(el);
    return () => void (r.disconnect(), (ro.current = null));
  }, [layout, channel, lkey]);
  // The rows gone are forgotten.
  useEffect(() => {
    for (const k of heights.keys()) if (!now.has(k)) heights.delete(k);
    for (const k of refs.keys()) if (!now.has(k)) refs.delete(k);
    if (channel && now.size) pruneRowHeights(channel, new Set(now.keys()));
  });

  // Far from what is seen (FAR panes over or under it), a row measured is a box of its height
  // again, nothing drawn in it (kumo, 2026-12-18: a long channel kept every row it had drawn,
  // 80 000 elements and 1.4 GB in the Mac app after an afternoon); come within a pane, it is drawn
  // again (near). Between the two it stays as it is, so a row at the edge does not come and go.
  // The last rows never: they are the ones written on; nor one going.
  /** The rows beyond FAR now, by key, as reach tells. */
  const outside = useRef(new Set<string>()).current;
  const pending = useRef<(() => void) | null>(null);
  const boxFar = () => {
    if (pending.current) return;
    pending.current = idle(() => {
      pending.current = null;
      const add: [string, number][] = [];
      for (const k of outside) {
        const g = now.get(k), el = els.get(k);
        if (!g || !el || leftNow.current?.has(k) || tail.has(k) || leaving?.(g)) continue;
        // Its height as it is drawn now: what changed in it without changing its size was never
        // told (a row written on as it streamed), and the one kept may be of what it was before.
        const r = el.getBoundingClientRect();
        if (!r.height || !r.width) continue;
        const sg = sig?.(g);
        heights.set(k, { g, ...(sg !== undefined ? { sig: sg } : {}), h: r.height, w: r.width });
        add.push([k, r.height]);
      }
      if (!add.length) return;
      startTransition(() => setLeft((l) => {
        const next = new Map(l ?? []);
        for (const [k, h] of add) if (outside.has(k)) next.set(k, h);
        return next.size ? next : null;
      }));
    });
  };
  useEffect(() => () => pending.current?.(), []);
  /** Draws the boxes keys now, in this frame. */
  const draw = (keys: readonly (string | undefined)[]) => {
    const l = leftNow.current;
    if (!l || !keys.some((k) => k !== undefined && l.has(k))) return;
    flushSync(() =>
      setLeft((x) => {
        if (!x) return x;
        const next = new Map(x);
        for (const k of keys) if (k !== undefined) next.delete(k);
        return next.size ? next : null;
      }),
    );
  };
  useLayoutEffect(() => {
    const scroller = els.values().next().value?.closest('[role="log"]');
    if (!scroller || typeof IntersectionObserver === "undefined") return;
    const o = new IntersectionObserver(
      (es) => {
        for (const e of es) {
          const k = of.get(e.target);
          if (k === undefined) continue;
          if (e.isIntersecting) outside.delete(k);
          else outside.add(k);
        }
        boxFar();
      },
      { root: scroller, rootMargin: `${FAR * 100}% 0px` },
    );
    const n = new IntersectionObserver((es) => draw(es.flatMap((e) => (e.isIntersecting ? [of.get(e.target)] : []))), { root: scroller, rootMargin: "100% 0px" });
    reach.current = o;
    near.current = n;
    for (const el of els.values()) (o.observe(el), n.observe(el));
    waiting.set(scroller, () => flushSync(() => setLeft(null)));
    // Scrolled far at once (the scrollbar, Home, a place gone to): the boxes come near are drawn in
    // the frame of the scroll itself, which is told before it is painted; the observer tells a
    // frame late, and they were seen empty for that frame.
    let previous = scroller.scrollTop;
    const scrolled = () => {
      const delta = Math.abs(scroller.scrollTop - previous);
      previous = scroller.scrollTop;
      if (delta < scroller.clientHeight / 2) return;
      const l = leftNow.current;
      if (!l) return;
      const pane = scroller.getBoundingClientRect();
      const keys: string[] = [];
      for (const k of l.keys()) {
        const q = els.get(k)?.getBoundingClientRect();
        if (q && q.bottom > pane.top - pane.height && q.top < pane.bottom + pane.height) keys.push(k);
      }
      draw(keys);
    };
    scroller.addEventListener("scroll", scrolled, { passive: true });
    return () => {
      o.disconnect();
      n.disconnect();
      reach.current = near.current = null;
      waiting.delete(scroller);
      scroller.removeEventListener("scroll", scrolled);
    };
  }, []);
  // Drawn again though still far (all at once for a place gone to, a row changed): boxed again.
  useLayoutEffect(() => {
    if (outside.size) boxFar();
  });
  // The saved heights belong to the size at which the messages were drawn.
  useLayoutEffect(() => {
    if (cache.layout === layout) return;
    cache.layout = layout;
    heights.clear();
    setLeft(null);
  }, [cache, layout]);
  // A box whose row is another now (written on, changed): drawn, to be measured anew.
  useLayoutEffect(() => {
    const l = leftNow.current;
    if (!l) return;
    const stale: string[] = [];
    for (const k of l.keys()) {
      const s = heights.get(k), g = now.get(k);
      if (g && (tail.has(k) || (s && !matches(s, g, same, sig)))) stale.push(k);
    }
    if (stale.length) draw(stale);
  });

  // Drawn at another width than the heights were taken at: every row at once, before it is seen.
  useLayoutEffect(() => {
    if (!left) return;
    const el = els.values().next().value;
    if (el && Math.abs(el.getBoundingClientRect().width - expectedW.current) > 0.5) setLeft(null);
  }, []);

  return (
    <>
      {rows.map((g) => {
        const h = left?.get(g.key);
        return h !== undefined ? <div key={g.key} data-group={g.key} ref={refOf(g.key)} aria-hidden className={className} style={{ height: h }} /> : leaving?.(g) ? <div key={g.key} data-group={g.key} ref={refOf(g.key)} aria-hidden className={`${className ?? ""} g-depart`}>{children(g)}</div> : <div key={g.key} data-group={g.key} ref={refOf(g.key)} className={className}>{children(g)}</div>;
      })}
    </>
  );
}
