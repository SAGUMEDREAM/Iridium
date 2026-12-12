// Mobile bottom dynamic capsule (PHONE layout only): sits in the bottom safe-area slot while any
// FileWindow is open, reusing .glass.thick.float and compositor-only transform/opacity spring
// transitions (respecting prefers-reduced-motion).
//
// Three coordinated capabilities:
//   State A: Live channel pulse (working agent stage + step count) or pending approval jump,
//            falling back to a calm return bar when idle.
//   State B: AgentsBoard mobile multi-select takeover with SureKey-equivalent two-step in-place
//            archive confirmation (eliminating the redundant internal 64px footer on PHONE).
//   State C: Damped 1:1 vertical swipe-up (>= 36px) to smoothly dismiss the active FileWindow.
import { Archive, ArchiveRestore, ChevronUp } from "lucide-react";
import { useCallback, useEffect, useRef, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import type { Need, Status } from "./api/types.gen";
import { closeAllWindows, useActiveWindows, type ActiveWindow } from "./file-window";
import { t, useLang } from "./i18n";
import { needTab, useRoute, type Route } from "./route";
import { useConfirms, useList } from "./store";
import { agentName, cn, Lamp, lampOf, PHONE, sessionStatusText, titleOf, useMedia, usePresence, useSure } from "./ui";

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
          ? "g-pop flex min-w-0 flex-1 items-center gap-1.5"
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

export function MobileCapsule({ under, onConfirm }: { under: Route; onConfirm: (c: Need) => void }) {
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
  const presence = usePresence(!!topOpen);

  const r = useRoute();
  const list = useList();
  const confirms = useConfirms();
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
    if (!win) return;
    dragCleanup.current?.();

    const startX = e.clientX;
    const startY = e.clientY;
    const pointerId = e.pointerId;
    let moved = false;
    let up = 0;

    const resetInline = (clearTransform: boolean) => {
      const popup = win.popup;
      const backdrop = win.backdrop;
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
        // Lock only to upward vertical swipes; horizontal or downward gestures abort cleanly.
        if (Math.abs(dx) > Math.abs(dy) || dy >= 0) {
          off();
          return;
        }
        moved = true;
      }
      if (ev.cancelable) ev.preventDefault();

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
        cap.style.transform = `translateY(${-Math.min(12, lift * 0.25)}px)`;
      }
    };

    const finish = (ev: PointerEvent) => {
      if (ev.pointerId !== pointerId) return;
      off();
      if (!moved) return;

      const cap = capsuleEl.current;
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

  if (!phone || !presence.shown || !hostWin?.host) return null;

  // Resolve State A priority: 1) Pending approval/ask -> 2) Active channel work pulse -> 3) Idle return.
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

  const renderStateA = () => {
    const closeTop = () => winRef.current?.close();
    if (pulse?.asks) {
      const { count, who, label, jump } = pulse.asks;
      const summary = count > 1 ? t("side.asks", { n: count }) : `${who} · ${label || t("bar.need")}`;
      return (
        <button
          key="ask-local"
          type="button"
          data-capsule-state="approval"
          onClick={() => (closeTop(), jump?.())}
          className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2.5 rounded-full px-1.5 text-left outline-none"
        >
          <Lamp status="waiting" />
          <span className="min-w-0 flex-1 truncate font-medium text-ink">{summary}</span>
          <span className="g-picked shrink-0 rounded-full px-2.5 py-1 text-xs font-medium text-ink">{t("home.confirm")}</span>
        </button>
      );
    }

    const activeNeed = localNeed ?? globalNeed;
    if (activeNeed || waitingSession) {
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
          className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2.5 rounded-full px-1.5 text-left outline-none"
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

    if (work) {
      const detail = [work.stage, work.steps ? t("bar.steps", { n: work.steps }) : ""].filter(Boolean).join(" · ");
      return (
        <button
          key="work"
          type="button"
          data-capsule-state="pulse"
          onClick={() => (closeTop(), work.jump?.())}
          className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded-full px-1.5 text-left outline-none"
        >
          <Lamp status={work.status} />
          <span className="max-w-[42%] shrink-0 truncate font-medium text-ink">{work.who}</span>
          {!!work.more && <span className="g-tag shrink-0 rounded-full px-1.5 py-0.5 text-[11px] text-ink-3 tabular-nums">+{work.more}</span>}
          <span className="min-w-0 flex-1 truncate text-ink-2">{detail}</span>
          <ChevronUp size={16} aria-hidden className="shrink-0 text-ink-3" />
        </button>
      );
    }

    const backText = under.name === "chat" ? (session ? titleOf(session) : t("chat.log")) : t("nav.home");
    return (
      <button
        key="idle"
        type="button"
        data-capsule-state="idle"
        onClick={closeTop}
        className="g-pop g-press flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded-full px-1.5 text-left outline-none"
      >
        <ChevronUp size={16} aria-hidden className="shrink-0 text-ink-3" />
        {under.name === "chat" && <span className="shrink-0 text-ink-3">{t("nav.back")}</span>}
        <span className={cn("min-w-0 flex-1 truncate font-medium", under.name === "chat" ? "text-ink" : "text-ink-2")}>{backText}</span>
      </button>
    );
  };

  return createPortal(
    <div
      ref={setRefs}
      {...presence.attrs}
      data-mobile-capsule=""
      inert={!topOpen || undefined}
      onPointerDown={onPointerDown}
      className="mobile-capsule glass thick float fixed z-55 flex min-h-12 items-center gap-2 rounded-[calc(20px*var(--s))] px-2.5 py-1 text-sm text-ink select-none touch-pan-x [-webkit-touch-callout:none]"
    >
      {batch ? <AgentBatchActions key="batch" batch={batch} capsule /> : renderStateA()}
    </div>,
    hostWin.host,
  );
}
