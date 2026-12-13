// Shared version badge, changelog popover, and full changelog list used by both Home and the
// mobile bottom dock so the version key has one single implementation and behavior everywhere.
import { Dialog } from "@base-ui/react/dialog";
import { Popover } from "@base-ui/react/popover";
import { ArrowUp } from "lucide-react";
import { useState } from "react";
import type { Release } from "../api/types.gen";
import { FileWindow } from "../file-window";
import { t, tIn, useLang, type Lang } from "../i18n";
import { cn, PHONE, PopSurface, useMedia } from "../ui";
import { useChangelog } from "./data";

/** A kind of change, its word's colour: added green, changed blue, fixed amber, removed red. */
const KIND_TONE: Record<string, string> = {
  added: "text-(--run)",
  changed: "text-[oklch(0.58_0.12_255)] dark:text-[oklch(0.74_0.1_255)]",
  fixed: "text-need",
  removed: "text-err",
};

/** A version's first n entries, each with its kind as a small coloured word; big: as large as a
 *  chat's words, spaced wider (the history's window). */
export function LogLines({ r, n, l, one, big }: { r: Release; n?: number; l?: Lang; one?: boolean; big?: boolean }) {
  const ui = useLang();
  const lang = l ?? ui;
  const list = (lang === "en" ? r.en : r.zh).slice(0, n);
  return (
    <ul className={cn("m-0 flex list-none flex-col p-0", big ? "chat-body-text gap-2.5 text-md" : "gap-1.5 text-sm")}>
      {/* Every version's first line (kumo, 2026-12-09): it is still in early testing. Drawn here,
          not written into each version's file. */}
      <li className="flex min-w-0 items-baseline gap-2.5 font-medium text-need">
        <span className={cn("min-w-0 flex-1", one && "truncate")}>{tIn(lang, "home.early")}</span>
      </li>
      {list.map((e, i) => (
        <li key={i} className="flex min-w-0 items-baseline gap-2.5">
          <span className={cn("shrink-0 font-medium", big ? "text-sm" : "text-xs", lang === "en" ? (big ? "w-17" : "w-14") : big ? "w-8" : "w-7", KIND_TONE[e.kind] ?? "text-ink-3")}>
            {tIn(lang, `home.kind.${e.kind}` as "home.kind.added")}
          </span>
          <span className={cn("min-w-0 flex-1", one && "truncate")}>{e.text}</span>
        </li>
      ))}
    </ul>
  );
}

/** Every version, the latest first: its number a heading, its changes a calm list under it. */
export function ChangelogList({ lang }: { lang?: Lang }) {
  const ui = useLang();
  const all = useChangelog();
  return all.length ? (
    <>
      {all.map((r) => (
        <section key={r.version} className="mt-7 first:mt-4">
          <h3 className="m-0 mb-3 text-md font-semibold tabular-nums">{r.version}</h3>
          <LogLines r={r} l={lang ?? ui} big />
        </section>
      ))}
    </>
  ) : (
    <p className="m-0 px-2 py-6 text-center text-sm text-ink-3">{t("home.nothing")}</p>
  );
}

const SEG_LOOK =
  "group g-press relative flex shrink-0 items-center rounded-full py-2 text-[13px] whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ink/20 [&+&]:before:absolute [&+&]:before:inset-y-[25%] [&+&]:before:-left-px [&+&]:before:w-px [&+&]:before:bg-edge [&+&]:before:content-['']";

/** The version badge's segment, the capsule's last (kumo, 2026-12-08): pressed, a small popover
 *  out of it with this version's changes; at its foot 历史, the big window with every version.
 *  When history callback is omitted, owns its own changelog history FileWindow dialog. */
export function VersionKey({ version, phone, big, newer, history }: { version: string; phone?: boolean; big?: boolean; newer?: boolean; history?: () => void }) {
  const isPhone = useMedia(PHONE);
  const logs = useChangelog();
  // A beta (0.2.123-beta) has no changelog of its own (docs/changelog.md): its release's once
  // there, else the newest.
  const r = logs.find((x) => x.version === version.replace(/-.*$/, "")) ?? logs[0];
  const [open, setOpen] = useState(false);
  const [histOpen, setHistOpen] = useState(false);
  const openHistory = () => {
    setOpen(false);
    if (history) history();
    else setHistOpen(true);
  };
  return (
    <>
      <Popover.Root open={open} onOpenChange={setOpen}>
        <Popover.Trigger
          data-dock-key="version"
          aria-label={`${t("home.changelog")} ${version}`}
          title={t("home.changelog")}
          render={<button type="button" className={cn(SEG_LOOK, big && "py-2.5", phone ? "gap-1 px-1 before:hidden!" : big ? "gap-3 px-3" : "gap-2.5 px-2.5")} />}
        >
          {/* A small piece as the sidebar's chosen row is drawn (g-picked: its paper, edge and soft
              shadow; kumo, 2026-12-08), no dot; a newer release known, a small arrow up before the
              number, in the changes' blue. */}
          <b className={cn("g-picked flex min-w-[46px] items-center justify-center gap-0.5 rounded-md font-semibold text-ink tabular-nums transition-[translate,box-shadow] duration-(--dur-2) ease-(--ease-out) group-hover:-translate-y-px group-hover:shadow-[0_0_0_0.5px_var(--edge),0_3px_8px_rgba(0,0,0,0.1)] group-data-popup-open:-translate-y-px", big ? "h-7 px-2.5 text-[12px]" : "h-6 px-2 text-[11px]")}>
            {newer && <ArrowUp aria-hidden size={big ? 12 : 11} strokeWidth={2.4} className="-ml-0.5 shrink-0 text-[oklch(0.58_0.12_255)] dark:text-[oklch(0.74_0.1_255)]" />}
            {version || "—"}
          </b>
        </Popover.Trigger>
        <PopSurface side="top" align="end" sideOffset={10} className="z-60 flex w-[min(calc(340px*var(--s)),calc(100vw-16px))] flex-col p-1.5">
          <div className="px-2.5 pt-1.5 pb-1 text-xs text-ink-3 tabular-nums">{r ? r.version : version}</div>
          <div className="no-bar max-h-[min(calc(320px*var(--s)),50dvh)] overflow-y-auto px-2.5 pb-1.5">{r ? <LogLines r={r} /> : <p className="m-0 py-3 text-sm text-ink-3">{t("home.nothing")}</p>}</div>
          <button type="button" onClick={openHistory} className="g-press mt-0.5 self-end rounded-md px-2.5 py-1.5 text-right text-sm text-ink-2 outline-none hover:g-picked hover:text-ink">
            {t("home.history")}
          </button>
        </PopSurface>
      </Popover.Root>
      {!history && (
        <Dialog.Root open={histOpen} onOpenChange={setHistOpen}>
          <FileWindow size="s" className="@container">
            <div className="flex min-h-0 flex-1 flex-col">
              <div className={cn("px-6 pt-4 pb-1 text-lg font-semibold", isPhone && "pr-13")}>{t("home.history")}</div>
              <div className="no-bar min-h-0 flex-1 overflow-y-auto px-6 pb-8">
                <ChangelogList />
              </div>
            </div>
          </FileWindow>
        </Dialog.Root>
      )}
    </>
  );
}
