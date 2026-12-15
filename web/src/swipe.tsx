// A mobile session row tracks horizontal touch movement. Vertical panning
// and pinch zoom remain native. Only settling after release is animated.
// On a computer in the portrait layout (kumo #277) a mouse dragged across the row moves it as a
// finger does, and a touchpad's two fingers across it (the wheel's deltaX): left reveals, right
// puts back; let go (the fingers lifted, their momentum spent), it settles as a finger's does.
import { useEffect, useRef, useState, type DragEvent as ReactDragEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { t } from "./i18n";
import { reduced } from "./motion";
import { fingersLeft, fingersUp, WHEEL_PAUSE } from "./wheelway";

/** How far (px) a wheel gesture goes before it is taken as across a row or along the list. */
const WHEEL_DECIDE = 8;

export type SwipeTone = "done" | "read" | "pin" | "archive" | "restore";

export type SwipeAction = {
  key: string;
  icon: ReactNode;
  label: string;
  tone: SwipeTone;
  run: () => void;
};

const TONE_BG: Record<SwipeTone, string> = {
  done: "var(--swipe-done)",
  read: "var(--swipe-read)",
  pin: "var(--swipe-pin)",
  archive: "var(--swipe-archive)",
  restore: "var(--swipe-restore)",
};

type SwipeHandle = {
  el: HTMLDivElement;
  close: (instant?: boolean) => void;
};

let active: SwipeHandle | null = null;
let detach: (() => void) | null = null;

function findVerticalScroller(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    if (/(auto|scroll)/.test(getComputedStyle(p).overflowY)) return p;
  }
  return null;
}

function unbind() {
  detach?.();
  detach = null;
}

function claim(handle: SwipeHandle) {
  if (active === handle) return;
  active?.close(true);
  active = handle;
  unbind();
  const onPointerDown = (e: PointerEvent) => {
    if (!active) return;
    if (e.target instanceof Node && active.el.contains(e.target)) return;
    active.close();
  };
  document.addEventListener("pointerdown", onPointerDown, { capture: true, passive: true });
  const scroller = findVerticalScroller(handle.el);
  const startTop = scroller?.scrollTop ?? 0;
  const onListScroll = () => {
    if (!active || !scroller) return;
    if (Math.abs(scroller.scrollTop - startTop) > 4) active.close();
  };
  scroller?.addEventListener("scroll", onListScroll, { passive: true });
  detach = () => {
    document.removeEventListener("pointerdown", onPointerDown, true);
    scroller?.removeEventListener("scroll", onListScroll);
  };
}

function release(handle: SwipeHandle) {
  if (active !== handle) return;
  active = null;
  unbind();
}

/** Close whichever row currently has its swipe actions revealed (before opening a menu or drag). */
export function closeAnySwipe(instant = false) {
  active?.close(instant);
}

/** Reset module-level swipe state (for tests). */
export function resetSwipe() {
  active = null;
  unbind();
}

type Drag = { id: number; x: number; y: number; at: { x: number; y: number }; mouse: boolean; last: number; time: number; speed: number; start: number; width: number; moving: boolean };

/** No words chosen while a mouse drags a row. */
function noSelect(on: boolean) {
  const s = document.documentElement.style;
  s.userSelect = on ? "none" : "";
  s.setProperty("-webkit-user-select", on ? "none" : "");
  if (on) getSelection()?.removeAllRanges();
}

/** Where a row stands now, px moved left (a settling glide caught where it is). */
function offsetOf(track: HTMLElement) {
  const transform = getComputedStyle(track).transform;
  return transform && transform !== "none" ? -new DOMMatrixReadOnly(transform).m41 : 0;
}

export function SwipeRow({
  flip,
  label,
  actions,
  onSwipeStart,
  children,
}: {
  flip?: string;
  label: string;
  actions: readonly SwipeAction[];
  onSwipeStart: () => void;
  children: ReactNode;
}) {
  const boxRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const openRef = useRef(false);
  openRef.current = open;
  const drag = useRef<Drag | null>(null);
  const handle = useRef<SwipeHandle | null>(null);
  const suppress = useRef(false);
  const swipeStart = useRef(onSwipeStart);
  swipeStart.current = onSwipeStart;

  function translate(offset: number, animate = false) {
    const track = contentRef.current;
    if (!track) return;
    track.style.transition = animate && !reduced() ? "transform var(--swipe-settle) var(--ease-out)" : "none";
    track.style.transform = offset ? `translate3d(${-offset}px,0,0)` : "";
  }

  function settle(next: boolean, instant = false) {
    if (drag.current?.mouse && drag.current.moving) noSelect(false);
    drag.current = null;
    const h = handle.current;
    if (h) next ? claim(h) : release(h);
    openRef.current = next;
    setOpen(next);
    translate(next ? panelRef.current?.offsetWidth ?? 0 : 0, !instant);
  }

  useEffect(() => {
    const box = boxRef.current!, panel = panelRef.current!;
    const h = { el: box, close: (instant?: boolean) => settle(false, instant) };
    handle.current = h;
    // A horizontal fling can suppress the next tap even after the panel
    // has settled. Cancel only the swipe we already claimed.
    const moving = (event: TouchEvent) => {
      if (drag.current?.moving && event.cancelable && event.touches.length === 1) event.preventDefault();
    };
    box.addEventListener("touchmove", moving, { passive: false });
    // A touchpad's two fingers across the row (or a wheel turned sideways): the row follows them
    // and settles once they stop. Up or down, the list scrolls as ever: a gesture is the row's
    // only if, over its first few px (a touchpad's first steps are a pixel or two, sideways as
    // often as not), it went clearly more across than up or down (kumo #501: a scroll up taken
    // for a swipe, decided on its first step).
    let spin: { t: number; across: boolean | null; at: number; width: number; dx: number; dy: number } | null = null;
    let stop = 0;
    const wheel = (e: WheelEvent) => {
      if (e.ctrlKey || drag.current) return;
      if (!spin || e.timeStamp - spin.t > WHEEL_PAUSE) spin = { t: e.timeStamp, across: null, at: 0, width: 0, dx: 0, dy: 0 };
      spin.t = e.timeStamp;
      let step = fingersLeft(e);
      if (spin.across === null) {
        spin.dx += step;
        spin.dy += fingersUp(e);
        if (Math.hypot(spin.dx, spin.dy) < WHEEL_DECIDE) return;
        spin.across = Math.abs(spin.dx) > 1.5 * Math.abs(spin.dy);
        if (!spin.across) return;
        spin.width = panel.offsetWidth;
        if (!spin.width) return void (spin.across = false);
        spin.at = offsetOf(contentRef.current!);
        step = spin.dx;
        swipeStart.current();
        if (handle.current) claim(handle.current);
      }
      if (!spin.across) return;
      if (e.cancelable) e.preventDefault();
      spin.at = Math.max(0, Math.min(spin.width, spin.at + step));
      translate(spin.at);
      clearTimeout(stop);
      const s = spin;
      stop = window.setTimeout(() => {
        if (spin === s) spin = null;
        settle(s.at >= s.width / 2);
      }, WHEEL_PAUSE);
    };
    box.addEventListener("wheel", wheel, { passive: false });
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(() => {
      if (openRef.current && !drag.current) translate(panel.offsetWidth);
    });
    observer?.observe(panel);
    return () => {
      observer?.disconnect();
      box.removeEventListener("touchmove", moving);
      box.removeEventListener("wheel", wheel);
      clearTimeout(stop);
      if (drag.current?.mouse && drag.current.moving) noSelect(false);
      release(h);
      handle.current = null;
    };
  }, []);

  function down(e: ReactPointerEvent<HTMLDivElement>) {
    if (!e.isPrimary) return;
    suppress.current = false;
    if (e.button !== 0) return;
    const width = panelRef.current!.offsetWidth;
    if (!width) return;
    const start = offsetOf(contentRef.current!);
    // Interrupt a settling transition at its actual position.
    translate(start);
    const at = { x: e.clientX, y: e.clientY };
    drag.current = { id: e.pointerId, x: e.clientX, y: e.clientY, at, mouse: e.pointerType === "mouse", last: e.clientX, time: e.timeStamp, speed: 0, start, width, moving: false };
  }

  function move(e: ReactPointerEvent<HTMLDivElement>) {
    const d = drag.current;
    if (!d || e.pointerId !== d.id) return;
    const dx = d.x - e.clientX;
    d.at = { x: e.clientX, y: e.clientY };
    if (!d.moving) {
      if (Math.max(Math.abs(dx), Math.abs(d.y - e.clientY)) < 7) return;
      if (Math.abs(dx) <= Math.abs(d.y - e.clientY) || (dx < 0 && !d.start)) return settle(openRef.current);
      // Capture redirects pointerup away from the pressed child, even if
      // the first move was too small to cancel its long press.
      onSwipeStart();
      d.moving = suppress.current = true;
      if (handle.current) claim(handle.current);
      e.currentTarget.setPointerCapture?.(d.id);
      if (d.mouse) noSelect(true);
    }
    const dt = e.timeStamp - d.time;
    if (dt > 0) d.speed = (d.last - e.clientX) / dt;
    d.last = e.clientX;
    d.time = e.timeStamp;
    translate(Math.max(0, Math.min(d.width, d.start + dx)));
  }

  // A row a mouse drags to another place (sidebar.tsx, reorder.ts) starts that drag a few px in:
  // gone more across than down by then, it is this swipe's instead (no row moved, no drop line).
  function dragStart(e: ReactDragEvent<HTMLDivElement>) {
    const d = drag.current;
    if (!d?.mouse) return;
    // Where the pointer is now: Chromium's dragstart tells where it was pressed.
    const dx = d.x - d.at.x;
    if (Math.abs(dx) <= Math.abs(d.y - d.at.y) || (dx < 0 && !d.start)) return void (drag.current = null);
    e.preventDefault();
    e.stopPropagation();
  }

  function end(e: ReactPointerEvent<HTMLDivElement>) {
    const d = drag.current;
    if (!d || e.pointerId !== d.id) return;
    if (!d.moving || e.type === "pointercancel") return settle(openRef.current);
    const speed = e.timeStamp - d.time < 80 ? d.speed : 0;
    settle(Math.abs(speed) > 0.45 ? speed > 0 : d.start + d.x - e.clientX >= d.width / 2);
  }

  return (
    <div
      ref={boxRef}
      data-flip={flip}
      data-swipe-row=""
      data-swipe-open={open || undefined}
      className="swipe-reveal -mx-2"
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={end}
      onPointerCancel={end}
      onDragStartCapture={dragStart}
      onClickCapture={(e) => {
        if (!suppress.current || !e.detail) return;
        suppress.current = false;
        e.preventDefault();
        e.stopPropagation();
      }}
    >
      <div ref={contentRef} className="swipe-track">
        <div
          className="swipe-reveal-content px-2"
          onClickCapture={(e) => {
            if (!openRef.current) return;
            e.preventDefault();
            e.stopPropagation();
            settle(false);
          }}
          onFocus={(e) => {
            if (openRef.current && e.target.matches(":focus-visible")) settle(false);
          }}
        >
          {children}
        </div>
        <div
          ref={panelRef}
          role="group"
          data-swipe-actions=""
          aria-label={t("swipe.actions", { name: label })}
          className="swipe-reveal-panel flex items-stretch py-0.5 pr-2 pl-1"
        >
          <div className="flex items-stretch overflow-hidden rounded-md">
            {actions.map((act) => (
              <button
                key={act.key}
                type="button"
                tabIndex={open ? 0 : -1}
                aria-label={`${act.label}: ${label}`}
                data-swipe-action={act.key}
                onClick={(e) => {
                  e.stopPropagation();
                  settle(false, act.tone === "archive");
                  act.run();
                }}
                style={{ background: TONE_BG[act.tone], color: "var(--swipe-ink)" }}
                className="g-press flex min-w-17.5 shrink-0 cursor-pointer flex-col items-center justify-center gap-1 px-2.5 text-[11px] leading-none font-medium whitespace-nowrap select-none active:brightness-90"
              >
                <span aria-hidden className="grid place-items-center">
                  {act.icon}
                </span>
                <span>{act.label}</span>
              </button>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
