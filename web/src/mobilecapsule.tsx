// Mobile permanent bottom dock (PHONE layout only): shares the exact geometry tokens of the chat
// composer and home bar (styles.css --phone-dock-*) so opening the sessions Sheet or any
// FileWindow never changes the bottom bar's width, height, position, or corners.
//
// Three coordinated capabilities:
//   State A: Permanent home dock ([≡], compact Quota, Terminal, File Manager, Game, VersionKey)
//            at rest, elevating to live channel pulse or pending approval jump when active.
//   State B: AgentsBoard mobile multi-select takeover with SureKey-equivalent two-step in-place
//            archive confirmation (eliminating the redundant internal 64px footer on PHONE).
//   State C: Damped 1:1 vertical swipe-up (>= 36px) to smoothly dismiss the active FileWindow
//            (or swipe-down on the dock to close the open sessions Sheet).
import { Archive, ArchiveRestore, ChevronUp } from "lucide-react";
import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import type { Need, Status } from "./api/types.gen";
import { beginDockSwap, closeAllWindows, closeWindows, openWindows, useActiveWindows, type ActiveWindow } from "./file-window";
import { warmFileBrowser } from "./filebrowser-trigger";
import { openGame } from "./game/open";
import { t, useLang } from "./i18n";
import { MobileDockBar, useHomeDock, type DockActive, type DockExtras } from "./mobiledock";
import { motion } from "./motion";
import { createAt } from "./places";
import { needTab, openUsage, useRoute, type Route } from "./route";
import { useConfirms, useList } from "./store";
import { cachedTermAt, hideTerm, openTermAt, useShownTerm } from "./tty/open";
import { agentName, cn, Lamp, lampOf, PHONE, sessionStatusText, useMedia, usePresence, useSure } from "./ui";

export const SWIPE_CLOSE_PX = 36;
const DRAG_SLOP_PX = 6;

/** Damped 1:1 upward travel: exact 1:1 up to the 36px threshold, rubber-band damped past it. */
export const dampedUp = (up: number) => (up <= SWIPE_CLOSE_PX ? up : SWIPE_CLOSE_PX + (up - SWIPE_CLOSE_PX) * 0.45);

export type CapsulePulse = {
  asks?: { count: number; who: string; label?: string; jump?: () => void };
  work?: { status: Status; who: string; stage: string; steps?: number; more?: number; jump?: () => void };
};

export type CapsuleBatch = {
  selectionKey: string;
  picked: number;
  affected: number;
  channels: number;
  archived: boolean;
  busy: boolean;
  cancel: () => void;
  apply: () => void;
};

const pulses = new Map<string, CapsulePulse>();
const pulseSubs = new Set<() => void>();
const notifyPulses = () => pulseSubs.forEach((f) => f());
const subscribePulses = (f: () => void) => (pulseSubs.add(f), () => void pulseSubs.delete(f));

export function setCapsulePulse(channel: string, pulse: CapsulePulse | null) {
  if (!pulse || (!pulse.asks && !pulse.work)) {
    if (!pulses.delete(channel)) return;
  } else {
    pulses.set(channel, pulse);
  }
  notifyPulses();
}

const useCapsulePulse = (channel: string | null) =>
  useSyncExternalStore(
    subscribePulses,
    () => (channel ? pulses.get(channel) : undefined),
    () => undefined,
  );

let currentBatch: CapsuleBatch | null = null;
const batchSubs = new Set<() => void>();
const notifyBatch = () => batchSubs.forEach((f) => f());
const subscribeBatch = (f: () => void) => (batchSubs.add(f), () => void batchSubs.delete(f));

export function setCapsuleBatch(batch: CapsuleBatch | null) {
  if (currentBatch === batch) return;
  currentBatch = batch;
  notifyBatch();
}

const useCapsuleBatch = () => useSyncExternalStore(subscribeBatch, () => currentBatch, () => null);

let mountedCount = 0;
const mountSubs = new Set<() => void>();
const notifyMount = () => mountSubs.forEach((f) => f());
const subscribeMount = (f: () => void) => (mountSubs.add(f), () => void mountSubs.delete(f));

/** True while MobileCapsule is mounted in the tree so AgentsBoard can hand off its phone footer. */
export const useCapsuleMounted = () => useSyncExternalStore(subscribeMount, () => mountedCount > 0, () => false);

/** Shared multi-select action bar rendered inline in AgentsBoard on desktop and inside MobileCapsule on PHONE. */
export function AgentBatchActions({ batch, capsule, phone }: { batch: CapsuleBatch; capsule?: boolean; phone?: boolean }) {
  const { armed, disarm, press } = useSure(batch.apply, batch.archived, batch.selectionKey);
  const btn = capsule
    ? "g-press min-h-10 shrink-0 rounded-full px-3 text-sm font-medium"
    : "g-press h-10 shrink-0 rounded-lg px-3 text-[15px] font-medium pointer-coarse:h-11";
  return (
    <div
      data-agent-actions=""
      data-capsule-state={capsule ? "batch" : undefined}
      className={
        capsule
          ? "g-pop flex min-w-0 flex-1 items-center gap-1.5 px-2.5 py-1"
          : "flex min-h-16 shrink-0 flex-wrap items-center gap-x-3 gap-y-2 py-2 text-sm"
      }
    >
      <span aria-live="polite" className={cn("mr-auto min-w-0 truncate text-ink-2 tabular-nums", capsule && "pl-1.5 text-sm font-medium")}>
        {t("managed.picked", { n: batch.picked })}
      </span>
      <button type="button" disabled={batch.busy} onClick={batch.cancel} className={cn(btn, "text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40")}>
        {t("me.cancel")}
      </button>
      <button
        type="button"
        disabled={batch.busy}
        onBlur={disarm}
        onClick={press}
        className={cn(
          btn,
          "g-picked flex items-center justify-center text-ink disabled:opacity-40",
          capsule ? "max-w-[62%] gap-1.5 px-3.5" : cn("gap-2", phone && "w-full"),
          armed && "text-err! hover:text-err!",
        )}
      >
        {batch.archived ? <ArchiveRestore size={capsule ? 15 : 16} aria-hidden className="shrink-0" /> : <Archive size={capsule ? 15 : 16} aria-hidden className="shrink-0" />}
        <span className="truncate">
          {batch.busy
            ? t(batch.archived ? "managed.restoring" : "managed.archiving")
            : batch.archived
              ? t("menu.unarchive")
              : armed
                ? t("managed.confirm", { n: batch.affected })
                : t("managed.archive")}
        </span>
        {armed && batch.channels > 0 && <span className="shrink-0 text-xs font-normal">{t("managed.impact", { n: batch.channels })}</span>}
      </button>
    </div>
  );
}

const prefersReducedMotion = () => typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;

export type MobileCapsuleProps = {
  under: Route;
  onConfirm: (c: Need) => void;
  sheetOpen?: boolean;
  onSheet?: () => void;
  filesOpen?: boolean;
  onOpenFiles?: () => void;
  onCloseFiles?: () => void;
  dockExtras?: DockExtras;
};

export function MobileCapsule({ under, onConfirm, sheetOpen = false, onSheet, filesOpen = false, onOpenFiles, onCloseFiles, dockExtras }: MobileCapsuleProps) {
  useLang();
  const phone = useMedia(PHONE);
  useEffect(() => {
    mountedCount++;
    notifyMount();
    return () => {
      mountedCount = Math.max(0, mountedCount - 1);
      notifyMount();
    };
  }, []);

  const wins = useActiveWindows();
  const topOpen = phone ? [...wins].reverse().find((w) => w.popup && w.host && !w.closing) : undefined;
  const hostWin = topOpen ?? (phone ? [...wins].reverse().find((w) => w.host) : undefined);
  const onHome = under.name === "home";

  // Hold the dock cleanly above Sheet (z-45 over z-40) throughout Sheet's 220ms slide-down on
  // Home so Sheet never slides over Home's z-0 dock, then hand off imperceptibly to Home's dock.
  const [sheetHold, setSheetHold] = useState(false);
  const [holdHue, setHoldHue] = useState<string>("");
  const prevSheetRef = useRef(sheetOpen);
  const sheetHoldTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => {
    const wasOpen = prevSheetRef.current;
    prevSheetRef.current = sheetOpen;
    if (sheetOpen || topOpen || !phone || !onHome) {
      clearTimeout(sheetHoldTimer.current);
      if (sheetHold) setSheetHold(false);
      return;
    }
    if (wasOpen) {
      const h = document.querySelector<HTMLElement>("[data-sky]")?.style.getPropertyValue("--wave-h").trim() ?? "";
      setHoldHue(h);
      setSheetHold(true);
      clearTimeout(sheetHoldTimer.current);
      sheetHoldTimer.current = setTimeout(() => setSheetHold(false), motion.dur(3) + 20);
    }
  }, [sheetOpen, topOpen, phone, onHome]);
  useEffect(() => () => clearTimeout(sheetHoldTimer.current), []);

  // Hold wantOpen across direct dock-to-dock overlay swaps (Sheet <-> Usage <-> Terminal <-> Files)
  // so the dock never dips into data-ending-style or blinks across portal handoffs.
  const [swapHold, setSwapHold] = useState(false);
  const swapHoldTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const startSwap = useCallback(() => {
    beginDockSwap(260);
    setSwapHold(true);
    clearTimeout(swapHoldTimer.current);
    swapHoldTimer.current = setTimeout(() => setSwapHold(false), 220);
  }, []);
  useEffect(() => () => clearTimeout(swapHoldTimer.current), []);

  const wantOpen = !!topOpen || (phone && (sheetOpen || sheetHold || swapHold));
  const presence = usePresence(wantOpen);
  const wasShownRef = useRef(false);
  useEffect(() => {
    wasShownRef.current = presence.shown;
  }, [presence.shown]);
  const steady = onHome || swapHold || sheetHold || (wantOpen && wasShownRef.current);

  const r = useRoute();
  const list = useList();
  const confirms = useConfirms();
  const { shut, shell, sums, version, newer } = useHomeDock();
  const shownTerm = useShownTerm();

  const openId = under.name === "chat" ? under.id : null;
  const session = openId ? list?.find((s) => s.id === openId) : undefined;
  const pulse = useCapsulePulse(openId);
  const batch = useCapsuleBatch();

  const capsuleEl = useRef<HTMLDivElement | null>(null);
  const setRefs = useCallback(
    (el: HTMLDivElement | null) => {
      capsuleEl.current = el;
      presence.ref(el);
    },
    [presence],
  );

  const winRef = useRef<ActiveWindow | undefined>(topOpen);
  winRef.current = topOpen;
  const sheetRef = useRef({ open: sheetOpen, toggle: onSheet });
  sheetRef.current = { open: sheetOpen, toggle: onSheet };

  // Clean up any active drag listeners and post-drag timers if the capsule unmounts.
  const dragCleanup = useRef<(() => void) | null>(null);
  const postCleanups = useRef(new Set<() => void>());
  useEffect(() => () => {
    dragCleanup.current?.();
    for (const fn of postCleanups.current) fn();
    postCleanups.current.clear();
  }, []);

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    const win = winRef.current;
    const sheetDismiss = !win && sheetRef.current.open && !!sheetRef.current.toggle;
    if (!win && !sheetDismiss) return;
    dragCleanup.current?.();

    const startX = e.clientX;
    const startY = e.clientY;
    const pointerId = e.pointerId;
    let moved = false;
    let up = 0;
    let down = 0;

    const resetInline = (clearTransform: boolean) => {
      const popup = win?.popup;
      const backdrop = win?.backdrop;
      const cap = capsuleEl.current;
      popup?.style.removeProperty("transition");
      if (backdrop) backdrop.style.transition = "";
      if (cap) {
        cap.style.transition = "";
        cap.style.transform = "";
      }
      if (clearTransform) {
        if (popup) {
          popup.style.transform = "";
          popup.style.opacity = "";
        }
        if (backdrop) backdrop.style.opacity = "";
      }
    };

    const onMove = (ev: PointerEvent) => {
      if (ev.pointerId !== pointerId) return;
      const dx = ev.clientX - startX;
      const dy = ev.clientY - startY;
      if (!moved) {
        if (Math.hypot(dx, dy) < DRAG_SLOP_PX) return;
        // FileWindow: upward swipe dismisses; Sheet-only dock: downward swipe dismisses Sheet.
        if (Math.abs(dx) > Math.abs(dy) || (win ? dy >= 0 : dy <= 0)) {
          off();
          return;
        }
        moved = true;
      }
      if (ev.cancelable) ev.preventDefault();

      if (!win) {
        down = Math.max(0, dy);
        return;
      }

      up = Math.max(0, -dy);
      const lift = dampedUp(up);
      const calm = prefersReducedMotion();
      const popup = win.popup;
      const backdrop = win.backdrop;
      const cap = capsuleEl.current;
      if (popup) {
        popup.style.setProperty("transition", "none", "important");
        popup.style.opacity = String(Math.max(0.35, 1 - up / 220));
        if (!calm) popup.style.transform = `translateY(${-lift}px) scale(${Math.max(0.95, 1 - up / 1400)})`;
      }
      if (backdrop) {
        backdrop.style.transition = "none";
        backdrop.style.opacity = String(Math.max(0.15, 1 - up / 180));
      }
      if (cap && !calm) {
        cap.style.transition = "none";
        cap.style.transform = `translateY(${-Math.min(8, lift * 0.18)}px)`;
      }
    };

    const finish = (ev: PointerEvent) => {
      if (ev.pointerId !== pointerId) return;
      off();
      if (!moved) return;

      const cap = capsuleEl.current;
      if (!win) {
        if (ev.type !== "pointercancel" && down >= SWIPE_CLOSE_PX) sheetRef.current.toggle?.();
      } else {
        const shouldClose = ev.type !== "pointercancel" && up >= SWIPE_CLOSE_PX;
        if (!shouldClose) {
          resetInline(true);
        } else {
          const calm = prefersReducedMotion();
          const lift = dampedUp(up);
          resetInline(false);
          if (win.popup) {
            if (!calm) win.popup.style.transform = `translateY(${-Math.max(lift + 16, SWIPE_CLOSE_PX)}px) scale(0.96)`;
            win.popup.style.opacity = "0";
          }
          if (win.backdrop) win.backdrop.style.opacity = "0";
          win.close();
          // Safety reset if the dialog's onOpenChange canceled dismissal.
          const clearSafety = () => {
            clearTimeout(safetyId);
            postCleanups.current.delete(clearSafety);
          };
          const safetyId = setTimeout(() => {
            postCleanups.current.delete(clearSafety);
            if (win.popup?.isConnected && !win.closing) resetInline(true);
          }, 260);
          postCleanups.current.add(clearSafety);
        }
      }

      // Swallow any trailing synthetic click originating inside the capsule after a drag.
      const swallow = (ce: MouseEvent) => {
        if (cap && !cap.contains(ce.target as Node)) return;
        ce.preventDefault();
        ce.stopPropagation();
      };
      addEventListener("click", swallow, { capture: true });
      const clearSwallow = () => {
        clearTimeout(swallowId);
        postCleanups.current.delete(clearSwallow);
        if (typeof removeEventListener !== "undefined") removeEventListener("click", swallow, true);
      };
      const swallowId = setTimeout(clearSwallow, 80);
      postCleanups.current.add(clearSwallow);
    };

    const off = () => {
      removeEventListener("pointermove", onMove);
      removeEventListener("pointerup", finish);
      removeEventListener("pointercancel", finish);
      if (dragCleanup.current === off) dragCleanup.current = null;
    };
    dragCleanup.current = off;
    addEventListener("pointermove", onMove, { passive: false });
    addEventListener("pointerup", finish);
    addEventListener("pointercancel", finish);
  };

  const portalTarget = hostWin?.host ?? (presence.shown ? document.body : null);
  const inWindow = !!hostWin?.host;
  if (!phone || !presence.shown || !portalTarget) return null;

  // Resolve State A priority: 1) Pending approval/ask -> 2) Active channel work pulse -> 3) Permanent home dock.
  const localNeed = openId ? confirms.find((c) => c.session === openId) : undefined;
  const globalNeed = confirms.find((c) => {
    if (c.session && list?.some((s) => s.id === c.session)) return true;
    const tab = needTab(c.kind);
    return !(r.name === "settings" && (r.tab ?? "requests") === tab);
  });
  const waitingSession = !pulse?.asks && openId
    ? list?.find((s) => (s.id === openId || s.parent === openId) && lampOf(s) === "waiting")
    : undefined;

  const fallbackWork = !pulse?.work && openId
    ? list?.find((s) => (s.id === openId || s.parent === openId) && (s.status === "running" || s.status === "compacting" || s.status === "starting"))
    : undefined;

  const closeTop = () => winRef.current?.close();
  const activeDock: DockActive = filesOpen
    ? "files"
    : r.name === "usage"
      ? "usage"
      : shownTerm
        ? "term"
        : sheetOpen && !topOpen
          ? "sheet"
          : null;

  const renderStateA = () => {
    if (topOpen && pulse?.asks) {
      const { count, who, label, jump } = pulse.asks;
      const summary = count > 1 ? t("side.asks", { n: count }) : `${who} · ${label || t("bar.need")}`;
      return (
        <button
          key="ask-local"
          type="button"
          data-capsule-state="approval"
          onClick={() => (closeTop(), jump?.())}
          className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2.5 px-3 py-1 text-left outline-none"
        >
          <Lamp status="waiting" />
          <span className="min-w-0 flex-1 truncate font-medium text-ink">{summary}</span>
          <span className="g-picked shrink-0 rounded-full px-2.5 py-1 text-xs font-medium text-ink">{t("home.confirm")}</span>
        </button>
      );
    }

    const activeNeed = localNeed ?? globalNeed;
    if (topOpen && (activeNeed || waitingSession)) {
      const summary = activeNeed
        ? confirms.length > 1
          ? t("side.asks", { n: confirms.length })
          : activeNeed.name || activeNeed.asker || t("status.needs")
        : `${waitingSession!.name || agentName(waitingSession!.agent)} · ${sessionStatusText(waitingSession!)}`;
      const jumpToNeed = () => {
        if (!activeNeed) return closeTop();
        if (activeNeed.session && list?.some((s) => s.id === activeNeed.session)) {
          closeAllWindows();
          onConfirm(activeNeed);
          return;
        }
        if (r.name !== "settings") closeAllWindows();
        onConfirm(activeNeed);
      };
      return (
        <button
          key="ask-need"
          type="button"
          data-capsule-state="approval"
          onClick={jumpToNeed}
          className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2.5 px-3 py-1 text-left outline-none"
        >
          <Lamp status="waiting" />
          <span className="min-w-0 flex-1 truncate font-medium text-ink">{summary}</span>
          <span className="g-picked shrink-0 rounded-full px-2.5 py-1 text-xs font-medium text-ink">{t("home.confirm")}</span>
        </button>
      );
    }

    const work = pulse?.work ?? (fallbackWork
      ? {
          status: lampOf(fallbackWork),
          who: fallbackWork.name || agentName(fallbackWork.agent),
          stage: sessionStatusText(fallbackWork),
        }
      : undefined);

    if (topOpen && work) {
      const detail = [work.stage, work.steps ? t("bar.steps", { n: work.steps }) : ""].filter(Boolean).join(" · ");
      return (
        <button
          key="work"
          type="button"
          data-capsule-state="pulse"
          onClick={() => (closeTop(), work.jump?.())}
          className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2 px-3 py-1 text-left outline-none"
        >
          <Lamp status={work.status} />
          <span className="max-w-[42%] shrink-0 truncate font-medium text-ink">{work.who}</span>
          {!!work.more && <span className="g-tag shrink-0 rounded-full px-1.5 py-0.5 text-[11px] text-ink-3 tabular-nums">+{work.more}</span>}
          <span className="min-w-0 flex-1 truncate text-ink-2">{detail}</span>
          <ChevronUp size={16} aria-hidden className="shrink-0 text-ink-3" />
        </button>
      );
    }

    const showHomeTint = onHome && !topOpen && !sheetOpen && sheetHold;
    return (
      <div key="dock" data-capsule-state="idle" className="flex min-w-0 flex-1 items-stretch">
        <MobileDockBar
          active={activeDock}
          homeTint={showHomeTint}
          quota={sums?.quota}
          inbox={dockExtras?.inbox}
          plus={dockExtras?.plus}
          searching={dockExtras?.searching}
          onSearch={
            dockExtras?.onSearch
              ? () => {
                  if (topOpen) {
                    const prev = openWindows();
                    startSwap();
                    dockExtras.onSearch?.();
                    closeWindows(prev);
                    return;
                  }
                  dockExtras.onSearch?.();
                }
              : undefined
          }
          onSettings={
            dockExtras?.onSettings
              ? () => {
                  if (sheetOpen) onSheet?.();
                  if (topOpen) closeAllWindows();
                  dockExtras.onSettings?.();
                }
              : undefined
          }
          onSettingsAhead={dockExtras?.onSettingsAhead}
          onList={
            onSheet
              ? () => {
                  if (topOpen) {
                    const prev = openWindows();
                    startSwap();
                    onSheet();
                    closeWindows(prev);
                    return;
                  }
                  onSheet();
                }
              : undefined
          }
          onQuota={() => {
            if (r.name === "usage") {
              closeTop();
              return;
            }
            const prev = openWindows();
            startSwap();
            openUsage();
            if (sheetOpen) onSheet?.();
            closeWindows(prev);
          }}
          onTerm={
            shell
              ? () => {
                  if (shownTerm) {
                    hideTerm();
                    return;
                  }
                  const prev = openWindows();
                  const hadSheet = sheetOpen;
                  startSwap();
                  if (cachedTermAt("")) {
                    void openTermAt("");
                    if (hadSheet) onSheet?.();
                    closeWindows(prev);
                  } else {
                    void openTermAt("").then(() => {
                      if (hadSheet && sheetRef.current.open) sheetRef.current.toggle?.();
                      closeWindows(prev);
                    });
                  }
                }
              : undefined
          }
          onFiles={
            !shut
              ? () => {
                  if (filesOpen) {
                    (onCloseFiles ?? closeTop)();
                    return;
                  }
                  const prev = openWindows();
                  startSwap();
                  if (onOpenFiles) onOpenFiles();
                  else createAt({ path: "" });
                  if (sheetOpen) onSheet?.();
                  closeWindows(prev);
                }
              : undefined
          }
          onFilesAhead={() => warmFileBrowser({ machine: session?.computer ?? "", path: session?.cwd ?? "" })}
          onGame={() => {
            if (sheetOpen) onSheet?.();
            if (topOpen) closeAllWindows();
            openGame();
          }}
          version={version}
          newer={newer}
          onHistory={() => {
            if (sheetOpen) onSheet?.();
            if (topOpen) closeAllWindows();
          }}
        />
      </div>
    );
  };

  const dockStyle =
    onHome && !topOpen && !sheetOpen && sheetHold && holdHue
      ? ({ "--wave-h": holdHue, "--wave-deep": `oklch(${document.documentElement.dataset.theme === "dark" ? "0.58" : "0.56"} 0.1 ${holdHue})` } as CSSProperties)
      : undefined;

  return createPortal(
    <>
      {inWindow && (
        <div
          aria-hidden
          {...presence.attrs}
          data-dock-steady={steady ? "" : undefined}
          className="phone-stage-veil z-54"
        />
      )}
      <div
        ref={setRefs}
        {...presence.attrs}
        data-mobile-capsule=""
        data-dock-steady={steady ? "" : undefined}
        inert={!wantOpen || undefined}
        style={dockStyle}
        onPointerDown={onPointerDown}
        className={cn(
          "mobile-capsule glass thick float fixed flex items-stretch overflow-hidden text-sm text-ink select-none touch-pan-x [-webkit-touch-callout:none]",
          inWindow ? "z-55" : "z-45",
        )}
      >
        {batch && topOpen ? <AgentBatchActions key="batch" batch={batch} capsule /> : renderStateA()}
      </div>
    </>,
    portalTarget,
  );
}
