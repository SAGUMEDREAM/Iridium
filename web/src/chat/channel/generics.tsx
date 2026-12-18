// The generic role cards (no agent) as chips, put on a kind's row: a kind's model menu in the +
// panel (invite.tsx Kind), browsed by their folders (GenericFolders; rolefolders.ts).
import { Check, ChevronLeft, ChevronRight, Contact, Folder, Palette, RefreshCw, X } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import type { NamePool, Role } from "../../api/types.gen";
import { t } from "../../i18n";
import { cardsIn, folderName, folderOf, parentOf, subfolders, within } from "../../rolefolders";
import { isDecor, roleCalled, RoleFace, roleTitle } from "../../roles";
import { cn, MENU_ITEM } from "../../ui";
import { drawDecorCards, nameHeld } from "./handname";

/** A chip under the hand (HandNameBar, HandDrillBar) and of the generic cards: paper, a hairline
 *  edge, a small shadow; the one picked filled ink, white words, no outline; back the same paper
 *  as the rest (kumo, 2026-12-15: no grey fill). */
const chip = (room: string, look: string) =>
  `g-press flex h-8 shrink-0 cursor-pointer items-center rounded-full border text-[12.5px] font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:h-9 ${room} ${look}`;
const PAPER = "border-edge bg-paper/90 shadow-[0_1px_4px_rgba(0,0,0,0.06)] hover:border-ink/20 hover:bg-paper hover:text-ink";
export const DRILL_CHIP = chip("gap-1.5 px-3", `${PAPER} text-ink-2`);
export const DRILL_ON = chip("gap-1.5 px-3", "border-ink bg-ink text-paper shadow-[0_1px_5px_rgba(0,0,0,0.18)]");
export const DRILL_BACK = chip("gap-1 pr-3 pl-2.5", `${PAPER} text-ink`);

/** A generic role card whose reserved name an agent holds now (pool), or another card picked has
 *  (taken, lower case): it cannot be put on. Cosmetic decor cards are never blocked as 已占用 —
 *  the server atomically suffixes "-2", "-3", ... on active-name collisions (kumo #191, #197). */
export const genericHeld = (g: Role, pool: NamePool | undefined, taken: ReadonlySet<string> = new Set()) => {
  if (isDecor(g)) return false;
  const own = g.agentName?.trim();
  return !!own && (nameHeld(pool, own) || taken.has(own.toLowerCase()));
};

/** The generic cards, a chip each: its reserved name (else its label, else 通用), its label after
 *  it, faint, so cards of one label tell apart (kumo, 2026-12-15); the one on (on) pressed,
 *  ticked; pressed, put (pressed again, taken off). One whose reserved name is held (held):
 *  已占用 in place of its label, not pressed. */
export function GenericChips({ generics, on, held, put }: { generics: readonly Role[]; on?: string; held: (g: Role) => boolean; put: (g: Role) => void }) {
  return generics.map((g) => {
    const taken = on !== g.id && held(g);
    const own = g.agentName?.trim() ?? "";
    const label = g.name.trim();
    const sub = own ? label : "";
    return (
      <button
        key={g.id}
        type="button"
        data-generic={g.id}
        aria-pressed={on === g.id}
        disabled={taken}
        title={roleCalled(g)}
        onClick={() => put(g)}
        className={cn(DRILL_CHIP, "pl-1.5 disabled:cursor-default disabled:opacity-40", on === g.id && "border-ink/25 bg-paper text-ink shadow-[0_1px_5px_rgba(0,0,0,0.1)]")}
      >
        <RoleFace role={g} size={20} />
        <span data-generic-name="" dir="auto" className="max-w-32 truncate">
          {own || label || (g.kind === "decor" ? t("role.decor") : t("role.generic"))}
        </span>
        {taken ? (
          <span data-generic-held="" className="max-w-24 truncate font-normal text-ink-3">
            {t("channel.nickTaken")}
          </span>
        ) : (
          sub && (
            <span data-generic-label="" dir="auto" className="max-w-24 truncate font-normal text-ink-3">
              {sub}
            </span>
          )
        )}
        {on === g.id && <Check size={13} strokeWidth={2.5} className="shrink-0" aria-hidden />}
      </button>
    );
  });
}

/** The generic cards by their folders, as the roles page has them: a folder's subfolders (a chip
 *  each, pressed: opened) then its cards (GenericChips); in a folder, back (up) first. */
export function GenericFolders({ generics, on, held, put }: { generics: readonly Role[]; on?: string; held: (g: Role) => boolean; put: (g: Role) => void }) {
  const [folder, setFolder] = useState("");
  return (
    <>
      {folder && (
        <button type="button" data-generic-up="" onClick={() => setFolder(parentOf(folder))} className={cn(DRILL_CHIP, "pl-2")}>
          <ChevronLeft size={13} className="shrink-0" aria-hidden />
          <span dir="auto" className="max-w-32 truncate">{folderName(folder)}</span>
        </button>
      )}
      {subfolders(generics, folder).map((f) => (
        <button key={f} type="button" data-generic-folder={f} onClick={() => setFolder(f)} className={DRILL_CHIP}>
          <Folder size={13} className="shrink-0" aria-hidden />
          <span dir="auto" className="max-w-32 truncate">{folderName(f)}</span>
        </button>
      ))}
      <GenericChips generics={cardsIn(generics, folder)} on={on} held={held} put={put} />
    </>
  );
}

const UNGROUPED_FOLDER = "-";
const CARD_PICK_RECOMMENDED = 6;
/** Standard menu row styling for native buttons inside Menu.Popup / Paged (matches newchannel.tsx
 *  and guest.tsx: MENU_ITEM + hover/focus-visible highlight, kumo #193). */
const PICK_ROW = cn(MENU_ITEM, "w-full cursor-pointer text-left hover:g-picked-in focus-visible:g-picked-in");
const MENU_SEP = "mx-2.5 my-1 shrink-0 border-t border-(--edge)";

/** Top trigger row placed above an invite confirmation/model view (kumo #157, #170, #193): shows
 *  the applied decor/generic card (with inline clear) or opens the in-box card picker view. */
export function CardPickTrigger({
  cards,
  current,
  label,
  kind = "decor",
  icon,
  onOpen,
  onClear,
}: {
  cards: readonly Role[];
  current?: Role;
  label: string;
  kind?: "decor" | "card";
  icon?: ReactNode;
  onOpen: () => void;
  onClear: () => void;
}) {
  if (!cards.length) return null;
  const shownName = current ? current.agentName?.trim() || current.name.trim() || roleTitle(current) : label;
  const fallbackIcon = icon ?? (kind === "decor" ? <Palette size={15} className="shrink-0 text-ink-3" aria-hidden /> : <Contact size={15} className="shrink-0 text-ink-3" aria-hidden />);
  return (
    <>
      <div className="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          data-card-pick-trigger=""
          onClick={onOpen}
          className={cn(PICK_ROW, "min-w-0 flex-1")}
        >
          {current ? <RoleFace role={current} size={18} /> : fallbackIcon}
          <span dir="auto" className={cn("min-w-0 flex-1 truncate", current ? "font-medium text-ink" : "text-ink-2")}>
            {shownName}
          </span>
          <ChevronRight size={14} className="shrink-0 text-ink-3" aria-hidden />
        </button>
        {current && (
          <button
            type="button"
            data-card-pick-clear=""
            aria-label={t("hand.clearDecor")}
            title={t("hand.clearDecor")}
            onClick={onClear}
            className="g-press grid size-7 shrink-0 cursor-pointer place-items-center rounded-md text-ink-3 outline-none hover:g-picked-in hover:text-ink focus-visible:g-picked-in pointer-coarse:size-9"
          >
            <X size={14} aria-hidden />
          </button>
        )}
      </div>
      <div role="separator" className={MENU_SEP} />
    </>
  );
}

/** In-box card picker subview for the + invite panel (kumo #157, #170): top "推荐" section with
 *  a Shuffle/Refresh key using the same drawDecorCards logic as the hand, and bottom "文件夹"
 *  section for drilling into folders and picking any decor/generic card. */
export function CardPickView({
  cards,
  current,
  held,
  title,
  onPick,
  onBack,
}: {
  cards: readonly Role[];
  current?: Role;
  held: (r: Role) => boolean;
  title: string;
  onPick: (r: Role | undefined) => void;
  onBack: () => void;
}) {
  const [folder, setFolder] = useState("");
  const [seed, setSeed] = useState(0);
  const roots = useMemo(() => subfolders(cards, ""), [cards]);
  const ungrouped = useMemo(() => cardsIn(cards, ""), [cards]);
  const draw = useMemo(
    () => drawDecorCards(cards, held, current?.id, CARD_PICK_RECOMMENDED, seed),
    [cards, held, current?.id, seed],
  );
  const folderSubs = useMemo(() => (folder && folder !== UNGROUPED_FOLDER ? subfolders(cards, folder) : []), [cards, folder]);
  const folderCards = useMemo(() => {
    if (!folder) return [] as Role[];
    return folder === UNGROUPED_FOLDER ? ungrouped : cardsIn(cards, folder);
  }, [cards, folder, ungrouped]);

  const select = (r: Role) => {
    onPick(current?.id === r.id ? undefined : r);
    onBack();
  };

  const renderCardRow = (r: Role) => {
    const active = current?.id === r.id;
    const taken = !active && held(r);
    const own = r.agentName?.trim() ?? "";
    const label = r.name.trim();
    const dir = folderOf(r);
    const sub = taken ? t("channel.nickTaken") : folder ? (own ? label : "") : dir ? dir.split("/").join(" / ") : own ? label : "";
    return (
      <button
        key={r.id}
        type="button"
        data-card-pick-item={r.id}
        aria-pressed={active}
        disabled={taken}
        onClick={() => select(r)}
        className={cn(PICK_ROW, "disabled:cursor-default disabled:opacity-40", active && "g-picked-in")}
      >
        <RoleFace role={r} size={20} />
        <span dir="auto" className="min-w-0 flex-1 truncate font-medium text-ink">
          {own || label || roleTitle(r)}
        </span>
        {sub && (
          <span dir="auto" className="max-w-28 shrink-0 truncate text-xs text-ink-3">
            {sub}
          </span>
        )}
        {active && <Check size={14} strokeWidth={2.5} className="shrink-0 text-ink" aria-hidden />}
      </button>
    );
  };

  const headerTitle = !folder ? title : folder === UNGROUPED_FOLDER ? t("role.folderUngrouped") : folderName(folder);

  return (
    <div data-card-pick-view="" className="g-slide flex min-h-0 flex-1 flex-col">
      <div className="flex shrink-0 items-center gap-1">
        <button
          type="button"
          data-card-pick-back=""
          aria-label={t("hand.back")}
          onClick={() => (folder ? setFolder(folder === UNGROUPED_FOLDER ? "" : parentOf(folder)) : onBack())}
          className="g-press grid size-7 shrink-0 cursor-pointer place-items-center rounded-md text-ink-2 outline-none hover:g-picked-in hover:text-ink focus-visible:g-picked-in pointer-coarse:size-9"
        >
          <ChevronLeft size={16} aria-hidden />
        </button>
        <span dir="auto" className="min-w-0 flex-1 truncate text-sm font-semibold text-ink">
          {headerTitle}
        </span>
      </div>
      <div role="separator" className={MENU_SEP} />
      <div className="no-bar flex max-h-[min(360px,56dvh)] min-h-0 flex-1 flex-col overflow-y-auto overscroll-contain">
        {!folder ? (
          <>
            <div data-card-pick-recommended="" className="flex flex-col">
              <div className="flex items-center justify-between px-2.5 pt-1 pb-0.5">
                <span className="text-xs font-medium text-ink-3 select-none">{t("hand.recommended")}</span>
                {cards.length > 1 && (
                  <button
                    type="button"
                    data-card-pick-refresh=""
                    onClick={() => setSeed((s) => s + 1)}
                    className="g-press flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-xs text-ink-3 outline-none hover:g-picked-in hover:text-ink focus-visible:g-picked-in"
                  >
                    <RefreshCw size={11} aria-hidden />
                    <span>{t("hand.moreNames")}</span>
                  </button>
                )}
              </div>
              {draw.items.map(renderCardRow)}
            </div>
            {roots.length > 0 && (
              <>
                <div role="separator" className={MENU_SEP} />
                <div data-card-pick-folders="" className="flex flex-col">
                  <div className="px-2.5 pt-0.5 pb-0.5 text-xs font-medium text-ink-3 select-none">{t("invite.folders")}</div>
                  {roots.map((f) => {
                    const count = cards.filter((c) => within(folderOf(c), f)).length;
                    return (
                      <button
                        key={f}
                        type="button"
                        data-card-pick-folder={f}
                        onClick={() => setFolder(f)}
                        className={PICK_ROW}
                      >
                        <Folder size={15} className="shrink-0 text-ink-3" aria-hidden />
                        <span dir="auto" className="min-w-0 flex-1 truncate">{folderName(f)}</span>
                        <span className="shrink-0 text-xs text-ink-3 tabular-nums">{count}</span>
                        <ChevronRight size={14} className="shrink-0 text-ink-3" aria-hidden />
                      </button>
                    );
                  })}
                  {ungrouped.length > 0 && (
                    <button
                      type="button"
                      data-card-pick-folder={UNGROUPED_FOLDER}
                      onClick={() => setFolder(UNGROUPED_FOLDER)}
                      className={PICK_ROW}
                    >
                      <Folder size={15} className="shrink-0 text-ink-3" aria-hidden />
                      <span className="min-w-0 flex-1 truncate">{t("role.folderUngrouped")}</span>
                      <span className="shrink-0 text-xs text-ink-3 tabular-nums">{ungrouped.length}</span>
                      <ChevronRight size={14} className="shrink-0 text-ink-3" aria-hidden />
                    </button>
                  )}
                </div>
              </>
            )}
          </>
        ) : (
          <div data-card-pick-folder-list="" className="flex flex-col">
            {folderSubs.map((f) => {
              const count = cards.filter((c) => within(folderOf(c), f)).length;
              return (
                <button
                  key={f}
                  type="button"
                  data-card-pick-folder={f}
                  onClick={() => setFolder(f)}
                  className={PICK_ROW}
                >
                  <Folder size={15} className="shrink-0 text-ink-3" aria-hidden />
                  <span dir="auto" className="min-w-0 flex-1 truncate">{folderName(f)}</span>
                  <span className="shrink-0 text-xs text-ink-3 tabular-nums">{count}</span>
                  <ChevronRight size={14} className="shrink-0 text-ink-3" aria-hidden />
                </button>
              );
            })}
            {folderCards.map(renderCardRow)}
          </div>
        )}
      </div>
    </div>
  );
}
