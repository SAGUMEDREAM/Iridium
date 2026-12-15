// A row of keys whose keys change as one is pressed (the hand's bars under its cards): the key
// pressed stays where it was on the screen, the others coming and going round it (kumo,
// 2026-12-15: "用户手点完的地方别乱动，别的地方动可以"). A key marks what it stands for with
// data-stay; pressed, where it was is kept, and once the row is drawn again the key with the same
// mark is put there: the row shifted sideways while it fits its place (as far as it can go and
// still fit), else its own scroll moved. With none of that mark, the row is only kept in its place.
import { useLayoutEffect, useRef, type MouseEvent, type RefObject } from "react";

/** Where the row goes: shift, its sideways shift now; dx, how far the key marked must go; left,
 *  right, how far the row may go either way and still fit (from where it is now; one below 0: it is
 *  past that edge, and goes back in). Returns the shift. */
export function stayShift(shift: number, dx: number, left: number, right: number): number {
  return shift + Math.max(-left, Math.min(right, dx));
}

/** The row (a scroller of keys inside a place as wide as it may be): give its onClickCapture to
 *  the row. */
export function useStayPut(row: RefObject<HTMLElement | null>) {
  const was = useRef<{ key: string; x: number } | null>(null);
  const shift = useRef(0);
  useLayoutEffect(() => {
    const el = row.current;
    const room = el?.parentElement;
    if (!el || !room) return;
    const w = was.current;
    was.current = null;
    const k = w ? el.querySelector<HTMLElement>(`[data-stay="${CSS.escape(w.key)}"]`) : null;
    let dx = k && w ? w.x - k.getBoundingClientRect().left : 0;
    if (el.scrollWidth > el.clientWidth + 1) {
      // Wider than its place: no shift (the row is as wide as its place); its scroll moves.
      dx += shift.current;
      shift.current = 0;
      el.style.translate = "";
      if (Math.abs(dx) >= 0.5) el.scrollLeft -= dx;
      return;
    }
    const r = el.getBoundingClientRect();
    const p = room.getBoundingClientRect();
    const cs = getComputedStyle(room);
    const left = r.left - (p.left + (parseFloat(cs.paddingLeft) || 0));
    const right = p.right - (parseFloat(cs.paddingRight) || 0) - r.right;
    const to = stayShift(shift.current, dx, left, right);
    if (Math.abs(to - shift.current) < 0.5) return;
    shift.current = to;
    el.style.translate = to ? `${to}px 0` : "";
  });
  return (e: MouseEvent) => {
    const k = (e.target as HTMLElement).closest<HTMLElement>("[data-stay]");
    if (k && row.current?.contains(k)) was.current = { key: k.dataset.stay!, x: k.getBoundingClientRect().left };
  };
}
