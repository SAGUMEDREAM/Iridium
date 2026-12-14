// The roles' page's parts (roleboard.tsx, namepool.tsx): the strip of cards, its heading and
// filters, the + card, a card's page and its lines.
import { ChevronLeft, LockKeyhole, Plus } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { t } from "./i18n";
import { asDataURL, FacePick, shrink } from "./facepick";
import { Crop } from "./profile";
import { errText, toast } from "./toast";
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

export function CardStrip({ label, left, children }: { label: string; left: RefObject<number>; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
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
      className="role-strip no-bar flex shrink-0 items-start gap-3 overflow-x-auto overscroll-x-contain scroll-px-4 px-4 pt-1 pb-5 pointer-coarse:snap-x pointer-coarse:snap-proximity @[520px]:scroll-px-6 @[520px]:px-6"
    >
      {children}
    </div>
  );
}

export const stack = "flex w-max items-center [&>*+*]:-ml-(--over)";
export const slot = "h-(--card-h) w-(--card-w) shrink-0 snap-start";
/** Categories stay visible while the cards scroll beneath them. */
export function DeckHeading({
  label,
  count,
  filters,
  value,
  onChange,
  actions,
}: {
  label: string;
  count: number;
  filters: { key: string; label: string; icon?: ReactNode }[];
  value: string;
  onChange: (key: string) => void;
  actions?: ReactNode;
}) {
  const nav = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const box = nav.current;
    const active = box?.querySelector<HTMLElement>('[aria-pressed="true"]');
    if (!box || !active) return;
    const r = active.getBoundingClientRect();
    const b = box.getBoundingClientRect();
    if (r.left < b.left) box.scrollLeft += r.left - b.left;
    if (r.right > b.right) box.scrollLeft += r.right - b.right;
  }, [value]);
  return (
    <div className="role-heading flex min-h-10 items-center gap-2 px-4 @[520px]:gap-4 @[520px]:px-6">
      <h3 className="m-0 flex shrink-0 items-center gap-1.5 whitespace-nowrap text-[14px] font-semibold @[520px]:text-[15px]">
        {label}
        <span className="text-xs font-normal text-ink-3 tabular-nums">{count}</span>
      </h3>
      <div
        className="no-bar flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto overscroll-x-contain py-1"
        role="group"
        aria-label={label + " " + t("names.group")}
        ref={nav}
        onWheel={(e) => {
          if (!e.ctrlKey && Math.abs(e.deltaY) > Math.abs(e.deltaX)) e.currentTarget.scrollLeft += e.deltaY;
        }}
      >
        {filters.map((f) => (
          <button
            key={f.key}
            type="button"
            aria-pressed={value === f.key}
            onClick={() => onChange(f.key)}
            className={cn(
              "g-press flex h-7 shrink-0 items-center gap-1.5 rounded-full px-2.5 text-xs whitespace-nowrap outline-offset-[-2px] transition-colors",
              value === f.key ? "g-picked font-medium text-ink" : "text-ink-3 hover:bg-fill hover:text-ink",
            )}
          >
            {f.icon}
            {f.label}
          </button>
        ))}
      </div>
      {actions}
    </div>
  );
}

export function NewCard({ label, small, onClick }: { label: string; small: boolean; onClick?: () => void }) {
  const Icon = onClick ? Plus : LockKeyhole;
  return (
    <button
      type="button"
      disabled={!onClick}
      onClick={onClick}
      className={cn(
        LIFT,
        LIFT_KEY,
        "h-(--card-h) w-[calc(var(--card-w)*0.74)] shrink-0 snap-start items-center justify-center gap-3 bg-[color-mix(in_srgb,var(--run)_8%,var(--paper))] text-[color-mix(in_srgb,var(--run)_64%,var(--ink))] disabled:bg-fill disabled:text-ink-3",
      )}
    >
      <Icon size={small ? 28 : 34} strokeWidth={1.5} />
      <span className="max-w-full px-1 text-center text-xs font-medium">{label}</span>
    </button>
  );
}

/** A card's face: uploaded, cropped, saved. */
export function usePortrait(avatar: string | undefined, fallback: ReactNode, save: (value: string) => Promise<boolean> | void) {
  const file = useRef<HTMLInputElement>(null);
  const [picture, setPicture] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(
    () => () => {
      if (picture) URL.revokeObjectURL(picture);
    },
    [picture],
  );
  const upload = async (f: File) => {
    setBusy(true);
    try {
      setPicture(URL.createObjectURL(await shrink(f)));
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const commit = async (blob: Blob) => {
    setBusy(true);
    try {
      if ((await save(await asDataURL(blob))) !== false) setPicture("");
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const face = { label: t("profile.upload"), run: () => file.current?.click() };
  const editor = (
    <>
      <FacePick
        big
        fileRef={file}
        disabled={busy}
        upload={upload}
        label={t("profile.avatar")}
        set={async (v) => save(v)}
        preview={
          <button
            type="button"
            aria-label={face.label}
            disabled={busy}
            onClick={face.run}
            className="g-press grid size-8 place-items-center overflow-hidden rounded-face bg-paper shadow-[0_0_0_0.5px_var(--edge)]"
          >
            {avatar ? <img src={avatar} alt="" className="size-full object-cover" /> : fallback}
          </button>
        }
      />
      {picture && (
        <div className="flex justify-center py-2">
          <Crop key={picture} src={picture} onCancel={() => setPicture("")} onDone={commit} />
        </div>
      )}
    </>
  );
  return { editor, face, pending: busy || !!picture };
}

/** The page of one role, or of one being made (or the names': no card). A computer's: back at the
 *  top left, the large card at the left, what it is at its right, the name its first line. A phone's (kumo, 2026-12-08: the
 *  large card took half the screen, the name twice): head (a small face and the name as a title)
 *  over one column of the lines; the phone's band over the window is back. */
export function Page({ card, head, tail, children }: { card?: ReactNode; head: ReactNode; tail?: ReactNode; children: ReactNode }) {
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
        {card && <div className="w-56 shrink-0 @[680px]:sticky @[680px]:top-16 @[840px]:w-60">{card}</div>}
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
