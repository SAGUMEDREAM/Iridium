// Shared card sizes and navigation for the two independent strips in Settings.
import { ChevronLeft, Plus } from "lucide-react";
import { useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import { t } from "./i18n";
import { showRole } from "./rolesopen";
import { cn, PHONE, useMedia } from "./ui";

/** A card's paper: the hand's, its shadow. */
const SHEET = "relative flex aspect-[152/208] min-w-0 flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink";
export const PAPER = `${SHEET} shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)]`;
/** A card on the strip: a soft shade off its left edge onto the card it lies on; raised a little
 *  as it is pointed at or focused, in place (transform only, still under the card after it). */
export const LIFT = `${SHEET} outline-none select-none transition-[transform,box-shadow] duration-(--dur-2) ease-(--ease-out) shadow-[-5px_0_12px_-4px_rgba(0,0,0,0.14),0_3px_10px_rgba(0,0,0,0.1),0_0_0_0.5px_var(--edge)] hover:-translate-y-1 hover:shadow-[-6px_0_14px_-4px_rgba(0,0,0,0.16),0_10px_24px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)]`;
/** A card that is a key itself, focused: raised, ringed. */
export const LIFT_KEY = "focus-visible:-translate-y-1 focus-visible:ring-2 focus-visible:ring-ink/30";
/** A card whose key is over it (RoleCardKey), that key focused: the same; its words let a pointer
 *  through to that key, but for the effort's chip. */
export const LIFT_UNDER =
  "has-[>button:focus-visible]:-translate-y-1 has-[>button:focus-visible]:ring-2 has-[>button:focus-visible]:ring-ink/30 [&>:not(button)]:pointer-events-none";

export function CardStrip({ label, left, children, target }: { label: string; left: RefObject<number>; children: ReactNode; target?: RefObject<HTMLDivElement | null> }) {
  const local = useRef<HTMLDivElement>(null);
  const ref = target ?? local;
  useLayoutEffect(() => {
    const box = ref.current!;
    box.scrollLeft = left.current;
    const wheel = (e: WheelEvent) => {
      if (e.ctrlKey || e.shiftKey || Math.abs(e.deltaY) <= Math.abs(e.deltaX) || !e.deltaY) return;
      if (box.scrollWidth <= box.clientWidth) return;
      const delta = e.deltaY * (e.deltaMode === 1 ? 20 : e.deltaMode === 2 ? box.clientWidth : 1);
      const before = box.scrollLeft;
      box.scrollLeft += delta;
      if (box.scrollLeft !== before) e.preventDefault();
    };
    box.addEventListener("wheel", wheel, { passive: false });
    return () => box.removeEventListener("wheel", wheel);
  }, [left, ref]);
  return (
    <div
      ref={ref}
      role="region"
      aria-label={label}
      onScroll={(e) => {
        left.current = e.currentTarget.scrollLeft;
      }}
      className="role-strip no-bar flex shrink-0 items-start gap-9 overflow-x-auto overscroll-x-contain scroll-px-4 px-4 pt-1 pb-5 pointer-coarse:snap-x pointer-coarse:snap-proximity @[520px]:scroll-px-6 @[520px]:px-6"
    >
      {children}
    </div>
  );
}

export const stack = "flex w-max items-center [&>*+*]:-ml-(--over)";
export const slot = "h-(--card-h) w-(--card-w) shrink-0 snap-start";
export const stripTitle = "role-heading m-0 flex min-h-8 shrink-0 items-center gap-2 px-4 text-[15px] font-semibold @[520px]:px-6";

export function NewCard({ label, small, onClick }: { label: string; small: boolean; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className={cn(LIFT, LIFT_KEY, slot, "text-ink-3")}>
      <span className="grid flex-1 place-items-center bg-[color-mix(in_srgb,var(--run)_12%,var(--paper))] text-[color-mix(in_srgb,var(--run)_80%,var(--ink))]">
        <Plus size={small ? 34 : 44} strokeWidth={1.3} />
      </span>
      <span className={cn("grid shrink-0 place-items-center whitespace-nowrap", small ? "h-9 text-[12px]" : "h-11 text-[13px]")}>{label}</span>
    </button>
  );
}

/** The page of one role, or of one being made. A computer's: back at the top left, the large card
 *  at the left, what it is at its right, the name its first line. A phone's (kumo, 2026-12-08: the
 *  large card took half the screen, the name twice): head (a small face and the name as a title)
 *  over one column of the lines; the phone's band over the window is back. */
export function Page({ card, head, tail, children }: { card: ReactNode; head: ReactNode; tail?: ReactNode; children: ReactNode }) {
  const phone = useMedia(PHONE);
  if (phone)
    return (
      <div className="no-bar min-h-0 flex-1 overflow-x-hidden overflow-y-auto">
        <div className="page-head sticky top-0 z-10 flex h-12 items-center pr-12 pl-2 pointer-coarse:h-13">
          <button
            type="button"
            onClick={() => showRole("")}
            className="g-press flex h-8 items-center gap-0.5 rounded-md pr-2.5 pl-1 text-[14px] text-ink-3 hover:g-picked hover:text-ink pointer-coarse:h-10"
          >
            <ChevronLeft size={17} />
            {t("role.title")}
          </button>
          {tail}
        </div>
        <div className="flex flex-col px-5 pt-1 pb-8">
          {head}
          {children}
        </div>
      </div>
    );
  return (
    <div className="no-bar min-h-0 flex-1 overflow-x-hidden overflow-y-auto">
      <div className="page-head sticky top-0 z-10 flex min-h-14 items-center px-6">
        <button
          type="button"
          onClick={() => showRole("")}
          className="g-press -ml-2 flex h-8 items-center gap-0.5 rounded-md pr-2.5 pl-1 text-[14px] text-ink-3 hover:g-picked hover:text-ink"
        >
          <ChevronLeft size={17} />
          {t("role.title")}
        </button>
        {tail}
      </div>
      <div className="mx-auto flex max-w-[920px] flex-col items-start gap-8 px-6 pt-2 pb-10 @[680px]:flex-row @[840px]:gap-12 @[840px]:px-10">
        <div className="w-56 shrink-0 @[680px]:sticky @[680px]:top-16 @[840px]:w-60">{card}</div>
        <div className="flex w-full min-w-0 flex-1 flex-col">{children}</div>
      </div>
    </div>
  );
}

/** A line of the page: its name at the left, its value or control at the right; one height. */
export function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 min-w-0 items-center gap-4">
      <span className="shrink-0 text-[15px]">{label}</span>
      <span className="flex min-w-0 flex-1 items-center justify-end gap-2 text-[15px] text-ink-2">{children}</span>
    </div>
  );
}
