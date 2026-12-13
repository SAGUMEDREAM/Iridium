// Shared mobile permanent bottom dock controls and home-dock data hook used by both Home and
// MobileCapsule so Home, Sheet, and FileWindow overlays keep identical geometry, icons, and
// behavior (pinned [≡], horizontally scrollable priority strip: Inbox, Search, Plus, compact
// Quota/Usage, Terminal, File Manager, Settings, and low-priority Game + VersionKey at the tail).
import { Gauge, Search, Settings } from "lucide-react";
import { useCallback, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Agent, HomeWindow } from "./api/types.gen";
import { barRows, quotaTone } from "./chat/meters";
import { useApps, useHostAccess, useMe, useUpdate, versionShown } from "./data";
import { openGame } from "./game/open";
import { useChangelog, useHomeSums } from "./home/data";
import { VersionKey } from "./home/version";
import { t, useLang } from "./i18n";
import { mayShell, termAhead } from "./tty/open";
import { AGENTS, Bars, cn } from "./ui";
import { usageAhead } from "./usage";

/** Shared data hook for the Home capsule and MobileCapsule so shell/guest/version/quota state is
 *  derived in one place. */
export function useHomeDock() {
  const full = useHostAccess();
  const me = useMe().data;
  const shut = !!me && !full;
  const host = useApps().data?.apps.find((a) => a.host);
  const shell = host ? mayShell(host, me) : !!me?.shell;
  const sums = useHomeSums();
  const logs = useChangelog();
  const up = useUpdate().data;
  const version = versionShown(up?.current ?? sums?.version ?? logs[0]?.version ?? "");
  return { full, me, shut, shell, sums, logs, up, version, newer: !!up?.available };
}

/** The windows read by agent, in the agents' order. */
export function quotaByAgent(wins: readonly HomeWindow[] | undefined): [Agent, HomeWindow[]][] {
  const by = new Map<Agent, HomeWindow[]>();
  for (const w of wins ?? []) {
    const l = by.get(w.agent) ?? [];
    if (!l.some((x) => x.group === w.group && (x.model ?? "") === (w.model ?? ""))) l.push(w);
    by.set(w.agent, l);
  }
  return [...by.entries()].sort(([a], [b]) => AGENTS.indexOf(a) - AGENTS.indexOf(b));
}

/** Merges every logged-in agent's windows into two rows via meters.tsx barRows (short-term row 0,
 *  long-term row 1), taking the highest utilization in each row. */
export function compactQuotaBars(wins: readonly HomeWindow[] | undefined): [number | null, number | null] {
  const groups = quotaByAgent(wins);
  if (!groups.length) return [null, null];
  const rows: [number[], number[]] = [[], []];
  for (const [, ws] of groups) {
    const [r0, r1] = barRows(ws);
    if (r0?.length) rows[0].push(...r0.map((w) => w.percent));
    if (r1?.length) rows[1].push(...r1.map((w) => w.percent));
  }
  const peak = (xs: number[]) => (xs.length ? Math.round(Math.max(...xs)) : null);
  return [peak(rows[0]), peak(rows[1])];
}

/** Single compact quota indicator (gauge icon + two summary tracks using meters.tsx barRows/quotaTone). */
export function CompactQuota({ wins, small = true }: { wins: readonly HomeWindow[] | undefined; small?: boolean }) {
  const bars = compactQuotaBars(wins);
  return (
    <span className="flex items-center gap-1.5">
      <Gauge size={small ? 16 : 18} strokeWidth={1.6} aria-hidden className="shrink-0 text-ink-2 transition-colors duration-(--dur-1) group-hover:text-ink" />
      <span className="flex flex-col justify-center" style={{ width: small ? 20 : 26, gap: 3 }}>
        {bars.map((pct, i) => (
          <span key={i} className="relative block h-[3px] w-full overflow-hidden rounded-full bg-fill-2">
            {pct !== null && (
              <span
                className={cn("absolute inset-y-0 left-0 w-full origin-left rounded-full transition-transform duration-(--dur-3)", quotaTone(pct)[0])}
                style={{ transform: `scaleX(${Math.min(100, Math.max(0, pct)) / 100})` }}
              />
            )}
          </span>
        ))}
      </span>
    </span>
  );
}

/** The terminal's picture: a prompt, ">_", drawn to match Folder and Gauge in weight and size. */
export const DockPromptIcon = ({ big }: { big?: boolean }) => (
  <svg viewBox="0 0 24 24" className={cn("fill-none stroke-ink-2 transition-[stroke] duration-(--dur-1) group-hover:stroke-ink", big ? "size-[21px]" : "size-[18px]")} strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="M5 7.5l4.5 4.5L5 16.5M12.5 17h6.5" />
  </svg>
);

/** The file manager's picture: a folder outline matching Prompt and Gauge. */
export const DockFolderIcon = ({ big }: { big?: boolean }) => (
  <svg viewBox="0 0 24 24" className={cn("fill-none stroke-ink-2 transition-[stroke] duration-(--dur-1) group-hover:stroke-ink", big ? "size-[21px]" : "size-[18px]")} strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="M4 7h6l2 2h8v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z" />
  </svg>
);

/** The game's segment's picture: a small handheld pad drawn in ink, a cross on the left and two
 *  round buttons on the right; pointed at, its buttons light softly in the line's colour. */
export const DockPadIcon = ({ small, big }: { small?: boolean; big?: boolean }) => {
  const w = small ? 22 : big ? 30 : 26;
  return (
    <svg viewBox="0 0 26 16" width={w} height={(w * 16) / 26} className="shrink-0" aria-hidden>
      <path d="M7 1.5h12a6 6 0 0 1 5.6 8.2l-1 2.6a2.8 2.8 0 0 1-4.6.9L16.6 11H9.4l-2.4 2.2a2.8 2.8 0 0 1-4.6-.9l-1-2.6A6 6 0 0 1 7 1.5z" fill="none" strokeWidth={1.4} strokeLinejoin="round" className="stroke-ink-2 transition-[stroke] duration-(--dur-1) group-hover:stroke-ink" />
      <path d="M7 4.8v4.4M4.8 7h4.4" strokeWidth={1.4} strokeLinecap="round" className="stroke-ink-2 transition-[stroke] duration-(--dur-1) group-hover:stroke-ink" />
      {[[17.6, 7.8], [20.2, 5.4]].map(([cx, cy]) => (
        <circle key={cx} cx={cx} cy={cy} r={1.25} className="fill-ink-2 transition-[fill,opacity] duration-300 ease-out group-hover:fill-(--wave-a) group-focus-visible:fill-(--wave-a)" />
      ))}
    </svg>
  );
};

export type DockActive = "sheet" | "usage" | "files" | "term" | null;

const DOCK_KEY =
  "group g-press relative flex min-h-10 min-w-9 shrink-0 items-center justify-center rounded-full px-2 text-ink-2 outline-none transition-colors duration-(--dur-1) hover:text-ink focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:min-h-11 pointer-coarse:min-w-10";

/** Sheet/header tools unified into the horizontally scrollable mobile bottom dock. */
export type DockExtras = {
  inbox?: ReactNode;
  plus?: ReactNode;
  searching?: boolean;
  onSearch?: () => void;
  onSettings?: () => void;
  onSettingsAhead?: () => void;
};

export type MobileDockProps = DockExtras & {
  active?: DockActive;
  homeTint?: boolean;
  quota?: readonly HomeWindow[];
  onList?: () => void;
  onQuota: () => void;
  onFiles?: () => void;
  onFilesAhead?: () => void;
  onTerm?: () => void;
  onGame?: () => void;
  version: string;
  newer?: boolean;
  onHistory?: () => void;
};

/** Single-row permanent mobile bottom dock interior:
 *  Pinned [≡ Sessions] | horizontally scrollable priority strip:
 *  [Inbox] [Search] [Plus] [Compact Quota/Usage] [Terminal >_] [File Manager] [Settings] [Game] [VersionKey] */
export function MobileDockBar({
  active = null,
  homeTint = false,
  quota,
  inbox,
  plus,
  searching = false,
  onSearch,
  onSettings,
  onSettingsAhead,
  onList,
  onQuota,
  onFiles,
  onFilesAhead,
  onTerm,
  onGame = openGame,
  version,
  newer,
  onHistory,
}: MobileDockProps) {
  useLang();
  const listActive = active === "sheet";
  const railRef = useRef<HTMLDivElement | null>(null);
  const [ends, setEnds] = useState({ back: false, on: false });
  const syncEdges = useCallback(() => {
    const r = railRef.current;
    if (!r) return;
    const back = r.scrollLeft > 1;
    const on = r.scrollLeft < r.scrollWidth - r.clientWidth - 1;
    setEnds((e) => (e.back === back && e.on === on ? e : { back, on }));
  }, []);
  useLayoutEffect(() => {
    const r = railRef.current;
    if (!r) return;
    syncEdges();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(syncEdges);
    ro.observe(r);
    for (const c of r.children) ro.observe(c);
    return () => ro.disconnect();
  }, [syncEdges, !!inbox, !!plus, !!onSearch, !!onSettings, !!onTerm, !!onFiles, version]);
  const fade = (side: string, on: boolean) => (on ? `linear-gradient(to ${side}, transparent, #000 18px)` : "linear-gradient(#000,#000)");
  const mask = ends.back || ends.on ? `${fade("right", ends.back)}, ${fade("left", ends.on)}` : undefined;

  return (
    <div data-mobile-dock="" className="flex min-w-0 flex-1 items-stretch">
      {onList && (
        <button
          type="button"
          data-dock-key="sheet"
          aria-label={t("nav.sidebar")}
          aria-pressed={listActive}
          title={t("nav.sidebar")}
          onClick={onList}
          className={cn(
            "g-press grid w-13 shrink-0 place-items-center rounded-l-(--phone-dock-radius) outline-none transition-colors duration-(--dur-1) focus-visible:ring-2 focus-visible:ring-ink/30 focus-visible:ring-inset",
            homeTint
              ? "bg-(--wave-deep) text-[#fff]"
              : listActive
                ? "bg-ink text-on-ink"
                : "border-r border-edge text-ink-2 hover:g-picked hover:text-ink",
          )}
        >
          <Bars size={20} />
        </button>
      )}
      <div
        ref={railRef}
        data-dock-rail=""
        onScroll={syncEdges}
        onWheel={(e) => {
          const r = railRef.current;
          if (r && Math.abs(e.deltaY) > Math.abs(e.deltaX)) r.scrollLeft += e.deltaY;
        }}
        style={mask ? { maskImage: mask, WebkitMaskImage: mask, maskComposite: "intersect" } : undefined}
        className="no-bar flex min-w-0 flex-1 items-center justify-between gap-0.5 overflow-x-auto overflow-y-hidden px-1 touch-pan-x"
      >
        {inbox}
        {onSearch && (
          <button
            type="button"
            data-dock-key="search"
            data-search-key=""
            aria-label={t("nav.search")}
            aria-pressed={searching}
            title={t("nav.search")}
            onClick={onSearch}
            className={cn(DOCK_KEY, searching && "g-picked text-ink")}
          >
            <Search size={17} strokeWidth={1.7} aria-hidden="true" />
          </button>
        )}
        {plus}
        <button
          type="button"
          data-dock-key="quota"
          aria-label={t("home.quota")}
          aria-pressed={active === "usage"}
          title={t("home.quota")}
          onClick={onQuota}
          onPointerEnter={() => usageAhead()}
          onPointerDown={() => usageAhead()}
          onFocus={() => usageAhead()}
          className={cn(DOCK_KEY, active === "usage" && "g-picked text-ink")}
        >
          <CompactQuota wins={quota} small />
        </button>
        {onTerm && (
          <button
            type="button"
            data-dock-key="term"
            aria-label={t("tty.title")}
            aria-pressed={active === "term"}
            title={t("tty.title")}
            onClick={onTerm}
            onPointerEnter={termAhead}
            onPointerDown={termAhead}
            onFocus={termAhead}
            className={cn(DOCK_KEY, active === "term" && "g-picked text-ink")}
          >
            <DockPromptIcon />
          </button>
        )}
        {onFiles && (
          <button
            type="button"
            data-dock-key="files"
            aria-label={t("home.files")}
            aria-pressed={active === "files"}
            title={t("home.files")}
            onClick={onFiles}
            onPointerEnter={onFilesAhead}
            onPointerDown={onFilesAhead}
            onFocus={onFilesAhead}
            className={cn(DOCK_KEY, active === "files" && "g-picked text-ink")}
          >
            <DockFolderIcon />
          </button>
        )}
        {onSettings && (
          <button
            type="button"
            data-dock-key="settings"
            aria-label={t("nav.me")}
            title={t("nav.me")}
            onClick={onSettings}
            onPointerEnter={onSettingsAhead}
            onPointerDown={onSettingsAhead}
            onFocus={onSettingsAhead}
            className={DOCK_KEY}
          >
            <Settings size={17} strokeWidth={1.7} aria-hidden="true" />
          </button>
        )}
        <button
          type="button"
          data-dock-key="game"
          aria-label={t("game.open")}
          title={t("game.open")}
          onClick={onGame}
          className={DOCK_KEY}
        >
          <DockPadIcon small />
        </button>
        <VersionKey version={version} phone big={false} newer={newer} onHistory={onHistory} />
      </div>
    </div>
  );
}
