// The generic role cards (no agent) as chips, put on a kind's row: a kind's model menu in the +
// panel (invite.tsx Kind), browsed by their folders (GenericFolders; rolefolders.ts).
import { Check, ChevronLeft, Folder } from "lucide-react";
import { useState } from "react";
import type { NamePool, Role } from "../../api/types.gen";
import { t } from "../../i18n";
import { cardsIn, folderName, parentOf, subfolders } from "../../rolefolders";
import { roleCalled, RoleFace } from "../../roles";
import { cn } from "../../ui";
import { nameHeld } from "./handname";

/** A chip under the hand (HandNameBar, HandDrillBar) and of the generic cards: paper, a hairline
 *  edge, a small shadow; the one picked filled ink, white words, no outline; back the same paper
 *  as the rest (kumo, 2026-12-15: no grey fill). */
const chip = (room: string, look: string) =>
  `g-press flex h-8 shrink-0 cursor-pointer items-center rounded-full border text-[12.5px] font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:h-9 ${room} ${look}`;
const PAPER = "border-edge bg-paper/90 shadow-[0_1px_4px_rgba(0,0,0,0.06)] hover:border-ink/20 hover:bg-paper hover:text-ink";
export const DRILL_CHIP = chip("gap-1.5 px-3", `${PAPER} text-ink-2`);
export const DRILL_ON = chip("gap-1.5 px-3", "border-ink bg-ink text-paper shadow-[0_1px_5px_rgba(0,0,0,0.18)]");
export const DRILL_BACK = chip("gap-1 pr-3 pl-2.5", `${PAPER} text-ink`);

/** A generic card whose reserved name an agent holds now (pool), or another card picked has
 *  (taken, lower case): it cannot be put on. */
export const genericHeld = (g: Role, pool: NamePool | undefined, taken: ReadonlySet<string> = new Set()) => {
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
