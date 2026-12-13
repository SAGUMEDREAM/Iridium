// Shared mobile permanent bottom dock controls (used by both Home portrait bar and MobileCapsule)
// so Home, Sheet, and FileWindow overlays keep identical geometry, icons, and useful tools.
import { ArrowUp, ChevronUp, Gauge } from "lucide-react";
import type { ReactNode } from "react";
import type { HomeWindow } from "./api/types.gen";
import { t, useLang } from "./i18n";
import { termAhead } from "./tty/open";
import { Bars, cn } from "./ui";
import { usageAhead } from "./usage";

/** Shared quota bar tone matching meters.tsx: red >= 95%, amber >= 80%, neutral ink otherwise. */
const quotaTone = (pct: number) => (pct >= 95 ? "bg-err" : pct >= 80 ? "bg-need" : "bg-ink-3");

/** Collapses all logged-in agents' quota windows into two peak bars (short-term + weekly/long-term)
 *  so the mobile home bar and bottom dock show one compact clickable meter instead of crowding out
 *  Terminal and File Manager. */
export function compactQuotaPeaks(wins: readonly HomeWindow[] | undefined): [number | null, number | null] {
  if (!wins?.length) return [null, null];
  const short: number[] = [];
  const long: number[] = [];
  for (const w of wins) {
    const g = (w.group ?? "").toLowerCase();
    if (g.includes("week") || g.includes("7") || g.includes("month") || g.includes("long")) long.push(w.percent);
    else short.push(w.percent);
  }
  const maxOf = (xs: number[]) => (xs.length ? Math.round(Math.max(...xs)) : null);
  const s = maxOf(short);
  const l = maxOf(long);
  if (s === null && l !== null) return [l, null];
  return [s, l];
}

/** Single compact quota indicator (gauge icon + two tiny summary tracks). */
export function CompactQuota({ wins, small = true }: { wins: readonly HomeWindow[] | undefined; small?: boolean }) {
  const [top, bottom] = compactQuotaPeaks(wins);
  const bars = [top, bottom];
  return (
    <span className="flex items-center gap-1.5">
      <Gauge size={small ? 16 : 18} strokeWidth={1.6} aria-hidden className="shrink-0 text-ink-2 transition-colors duration-(--dur-1) group-hover:text-ink" />
      <span className="flex flex-col justify-center" style={{ width: small ? 20 : 26, gap: 3 }}>
        {bars.map((pct, i) => (
          <span key={i} className="relative block h-[3px] w-full overflow-hidden rounded-full bg-fill-2">
            {pct !== null && (
              <span
                className={cn("absolute inset-y-0 left-0 w-full origin-left rounded-full transition-transform duration-(--dur-3)", quotaTone(pct))}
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

export type DockActive = "sheet" | "usage" | "files" | "term" | null;

const DOCK_KEY = "group g-press relative flex min-h-10 min-w-10 shrink-0 items-center justify-center rounded-full px-2.5 text-ink-2 outline-none transition-colors duration-(--dur-1) hover:text-ink focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:min-h-11 pointer-coarse:min-w-11";

export type MobileDockProps = {
  active?: DockActive;
  homeTint?: boolean;
  quota?: readonly HomeWindow[];
  onList?: () => void;
  onQuota: () => void;
  onFiles?: () => void;
  onFilesAhead?: () => void;
  onTerm?: () => void;
  /** Compact right-hand control (Home's version popover, or return/version chip in overlay dock). */
  right?: ReactNode;
  /** Optional return-to-chat button shown on the right when a window overlays an active chat. */
  returnLabel?: string;
  onReturn?: () => void;
  /** Optional compact version badge when right/onReturn are omitted. */
  version?: string;
  newer?: boolean;
  onVersion?: () => void;
};

/** Single-row permanent mobile bottom dock interior:
 *  [≡ Sessions] | [Compact Quota] [Terminal >_] [File Manager] [Version / Return] */
export function MobileDockBar({
  active = null,
  homeTint = false,
  quota,
  onList,
  onQuota,
  onFiles,
  onFilesAhead,
  onTerm,
  right,
  returnLabel,
  onReturn,
  version,
  newer,
  onVersion,
}: MobileDockProps) {
  useLang();
  const listActive = active === "sheet";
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
            "g-press grid w-14 shrink-0 place-items-center rounded-l-(--phone-dock-radius) outline-none transition-colors duration-(--dur-1) focus-visible:ring-2 focus-visible:ring-ink/30 focus-visible:ring-inset",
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
      <div className="flex min-w-0 flex-1 items-center justify-around gap-0.5 px-1.5">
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
        {right ?? (onReturn ? (
          <button
            type="button"
            data-dock-key="return"
            aria-label={returnLabel ? `${t("nav.back")} ${returnLabel}` : t("nav.back")}
            title={returnLabel || t("nav.back")}
            onClick={onReturn}
            className="g-press g-picked flex min-h-9 max-w-28 min-w-0 shrink items-center gap-1 rounded-full px-2.5 text-xs font-medium text-ink outline-none focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:min-h-10"
          >
            <ChevronUp size={14} aria-hidden className="shrink-0 text-ink-3" />
            <span className="truncate">{returnLabel || t("nav.back")}</span>
          </button>
        ) : version ? (
          <button
            type="button"
            data-dock-key="version"
            aria-label={version}
            title={version}
            onClick={onVersion}
            className="g-press g-picked flex h-7 shrink-0 items-center justify-center gap-0.5 rounded-md px-2 text-[11px] font-semibold text-ink tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-ink/25"
          >
            {newer && <ArrowUp aria-hidden size={11} strokeWidth={2.4} className="-ml-0.5 shrink-0 text-[oklch(0.58_0.12_255)] dark:text-[oklch(0.74_0.1_255)]" />}
            {version}
          </button>
        ) : null)}
      </div>
    </div>
  );
}
