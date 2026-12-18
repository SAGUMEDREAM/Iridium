// Top-of-pane live ICU preview and low-bandwidth interactive remote control (desktop + mobile RDP-style).
// Renders binary dirty-tile JPEG frames onto one persistent <canvas> inside ChannelPage (never portaled
// into the phone bottom dock and never covering the desktop left sidebar).
import {
  ArrowDown,
  ArrowUp,
  Clipboard,
  Gauge,
  Keyboard,
  Maximize2,
  Minimize2,
  Monitor,
  MousePointer,
  MousePointerClick,
  Pause,
  Play,
  X,
  ZoomIn,
} from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, api } from "../../api/client";
import type { CUAction, CUHostInfo, CUInput, CULiveState } from "../../api/types.gen";
import { useHostAccess } from "../../data";
import { t, useLang } from "../../i18n";
import { isFar } from "../../node";
import { useCarried } from "../../store";
import { cn, PHONE, Tip, useMedia } from "../../ui";
import {
  clientToCanvasNorm,
  CUFrameDecoder,
  formatBytesCompact,
  isCUScreenShown,
  mapKeyboardEventToCU,
  paintCUPacket,
  setCUScreenMode,
  useCUScreenAuto,
  useCUScreenMode,
} from "./custream";

type StreamStatus = "connecting" | "live" | "idle" | "paused" | "error";
type StreamTier = "mini" | "large" | "high";
type PhoneTouchMode = "trackpad" | "direct";

interface StreamStats {
  status: StreamStatus;
  fps: number;
  lastBytes: number;
  target: string;
  host: string;
  os: string;
  error: string;
  hasFrame: boolean;
  frameW: number;
  frameH: number;
}

const EMPTY_STATS: StreamStats = {
  status: "connecting",
  fps: 0,
  lastBytes: 0,
  target: "",
  host: "",
  os: "",
  error: "",
  hasFrame: false,
  frameW: 0,
  frameH: 0,
};

function useDocVisible(): boolean {
  const [vis, setVis] = useState(() => (typeof document === "undefined" ? true : document.visibilityState !== "hidden"));
  useEffect(() => {
    const onVis = () => setVis(document.visibilityState !== "hidden");
    document.addEventListener("visibilitychange", onVis);
    return () => document.removeEventListener("visibilitychange", onVis);
  }, []);
  return vis;
}

function useCUStream(
  canvasRef: React.RefObject<HTMLCanvasElement | null>,
  opts: { enabled: boolean; computer?: string; channel?: string; windowId?: number; tier: StreamTier },
): StreamStats {
  const visible = useDocVisible();
  const active = opts.enabled && visible;
  const [stats, setStats] = useState<StreamStats>(() => ({
    ...EMPTY_STATS,
    status: opts.enabled ? "connecting" : "paused",
  }));

  useEffect(() => {
    if (!active) {
      setStats((prev) => ({ ...prev, status: opts.enabled ? "idle" : "paused", fps: 0 }));
      return;
    }

    let cancelled = false;
    let ac = new AbortController();
    let retryTimer: ReturnType<typeof setTimeout> | undefined;
    let idleTimer: ReturnType<typeof setTimeout> | undefined;
    let retryMs = 1000;

    const resetIdle = () => {
      clearTimeout(idleTimer);
      idleTimer = setTimeout(() => {
        if (!cancelled) setStats((prev) => (prev.status === "live" ? { ...prev, status: "idle", fps: 0 } : prev));
      }, 3000);
    };

    const connect = async () => {
      if (cancelled) return;
      ac = new AbortController();
      setStats((prev) => ({ ...prev, status: prev.hasFrame ? prev.status : "connecting", error: "" }));
      const url = api.cuStreamURL({
        computer: opts.computer,
        channel: opts.channel,
        window: opts.windowId,
        tier: opts.tier,
      });

      try {
        const res = await fetch(url, { signal: ac.signal, credentials: "same-origin", cache: "no-store" });
        if (!res.ok) {
          let msg = `${res.status}`;
          try {
            const body = (await res.json()) as { error?: string; message?: string };
            msg = body.error || body.message || msg;
          } catch {
            // Non-JSON error body.
          }
          if (!cancelled) setStats((prev) => ({ ...prev, status: "error", error: msg, fps: 0 }));
          if (res.status === 401 || res.status === 403 || res.status === 501) return;
          throw new Error(msg);
        }
        if (!res.body) throw new Error("empty stream body");

        retryMs = 1000;
        const decoder = new CUFrameDecoder();
        const reader = res.body.getReader();
        while (!cancelled) {
          const { value, done } = await reader.read();
          if (done) break;
          if (!value || value.byteLength === 0) continue;
          const packets = decoder.push(value);
          for (const pkt of packets) {
            if (cancelled) break;
            const h = pkt.header;
            if (h.kind === "keepalive") continue;
            if (h.kind === "error") {
              setStats((prev) => ({ ...prev, status: "error", error: h.error || t("cu.offline"), fps: 0 }));
              continue;
            }
            const canvas = canvasRef.current;
            if (canvas) {
              const painted = await paintCUPacket(canvas, pkt);
              if (painted && !cancelled) {
                resetIdle();
                setStats((prev) => ({
                  status: "live",
                  fps: h.fps ?? prev.fps,
                  lastBytes: h.bytes ?? pkt.wireBytes,
                  target: h.target || prev.target,
                  host: h.host || prev.host,
                  os: h.os || prev.os,
                  error: "",
                  hasFrame: true,
                  frameW: h.w && h.w > 0 ? h.w : prev.frameW,
                  frameH: h.h && h.h > 0 ? h.h : prev.frameH,
                }));
              }
            }
          }
        }
      } catch {
        if (cancelled || ac.signal.aborted) return;
      }

      if (!cancelled) {
        retryTimer = setTimeout(() => void connect(), retryMs);
        retryMs = Math.min(retryMs * 2, 8000);
      }
    };

    void connect();
    return () => {
      cancelled = true;
      clearTimeout(retryTimer);
      clearTimeout(idleTimer);
      ac.abort();
    };
  }, [active, opts.enabled, opts.computer, opts.channel, opts.windowId, opts.tier, canvasRef]);

  return stats;
}

function hostShort(host?: string): string {
  if (!host) return "";
  const at = host.indexOf("@");
  return at >= 0 ? host.slice(at + 1) : host;
}

function statusDotClass(status: StreamStatus): string {
  switch (status) {
    case "live":
      return "bg-emerald-500";
    case "idle":
      return "bg-emerald-500/55";
    case "connecting":
      return "bg-amber-400";
    case "error":
      return "bg-rose-500";
    default:
      return "bg-ink-4";
  }
}

function statusLabel(status: StreamStatus): string {
  switch (status) {
    case "live":
      return t("cu.live");
    case "idle":
      return t("cu.idle");
    case "connecting":
      return t("cu.connecting");
    case "error":
      return t("cu.offline");
    default:
      return t("cu.paused");
  }
}

function buttonNameFromMouse(btn: number): "left" | "right" | "middle" {
  if (btn === 2) return "right";
  if (btn === 1) return "middle";
  return "left";
}

function modsFromEvent(e: { shiftKey: boolean; ctrlKey: boolean; altKey: boolean; metaKey: boolean }): string[] {
  const out: string[] = [];
  if (e.shiftKey) out.push("shift");
  if (e.ctrlKey) out.push("ctrl");
  if (e.altKey) out.push("alt");
  if (e.metaKey) out.push("cmd");
  return out;
}

/** Compact monitor toggle key in the channel top bar (TopRight). */
export function CUScreenKey({ id }: { id: string }) {
  useLang();
  const full = useHostAccess();
  const live = useCarried<CULiveState>(`cu:${id}`);
  const mode = useCUScreenMode(id);
  const autoOn = useCUScreenAuto();
  if (!full || isFar(id)) return null;

  const shown = isCUScreenShown(mode, autoOn, !!live?.active);
  const active = !!live?.active;

  return (
    <Tip label={t("cu.screen")} side="bottom">
      <button
        type="button"
        aria-label={t("cu.screen")}
        aria-pressed={shown}
        onClick={() => setCUScreenMode(id, shown ? "hidden" : "open")}
        className={cn(
          "g-press relative grid size-8 shrink-0 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink pointer-coarse:size-10",
          shown && "g-picked text-ink",
        )}
      >
        <Monitor size={15} />
        {active && (
          <span
            aria-hidden
            className="absolute top-1.5 right-1.5 size-1.5 rounded-full bg-emerald-500"
            style={{ boxShadow: "0 0 0 1.5px var(--paper)" }}
          />
        )}
      </button>
    </Tip>
  );
}

/** Top-of-pane mini-screen, top-anchored expanded preview, and interactive remote control inside ChannelPage. */
export function CUScreenOverlay({ id }: { id: string }) {
  useLang();
  const full = useHostAccess();
  const phone = useMedia(PHONE);
  const live = useCarried<CULiveState>(`cu:${id}`);
  const mode = useCUScreenMode(id);
  const autoOn = useCUScreenAuto();

  const [expanded, setExpanded] = useState(false);
  const [paused, setPaused] = useState(false);
  const [highFps, setHighFps] = useState(false);
  const [controlling, setControlling] = useState(false);
  const [touchMode, setTouchMode] = useState<PhoneTouchMode>("trackpad");
  const [zoom2x, setZoom2x] = useState(false);
  const [rightArmed, setRightArmed] = useState(false);
  const [clipOpen, setClipOpen] = useState(false);
  const [clipText, setClipText] = useState("");
  const [notice, setNotice] = useState("");
  const [cursor, setCursor] = useState<{ x: number; y: number }>({ x: 0.5, y: 0.5 });

  const [pickedHost, setPickedHost] = useState<string>("");
  const [hosts, setHosts] = useState<CUHostInfo[]>([]);

  const canvasRef = useRef<HTMLCanvasElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const mobileInputRef = useRef<HTMLInputElement>(null);
  const noticeTimerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  // Gesture state refs so pointer handlers stay synchronous and allocation-light.
  const lastPreviewTapRef = useRef<{ at: number; x: number; y: number }>({ at: 0, x: 0, y: 0 });
  const lastControlTapRef = useRef<{ at: number; x: number; y: number }>({ at: 0, x: 0, y: 0 });
  const mouseDragRef = useRef<{
    id: number;
    startX: number;
    startY: number;
    startNorm: { x: number; y: number };
    button: "left" | "right" | "middle";
    mods: string[];
    dragging: boolean;
    lastMoveSent: number;
  } | null>(null);
  const touchPointersRef = useRef<Map<number, { x: number; y: number }>>(new Map());
  const touchGestureRef = useRef<{
    id: number;
    startX: number;
    startY: number;
    lastX: number;
    lastY: number;
    startAt: number;
    moved: boolean;
    twoFinger: boolean;
    longFired: boolean;
    longTimer?: ReturnType<typeof setTimeout>;
    directDragging: boolean;
    lastSendAt: number;
    scrollAccX: number;
    scrollAccY: number;
  } | null>(null);
  const wheelAccRef = useRef<{ dx: number; dy: number; x: number; y: number; timer?: ReturnType<typeof setTimeout> }>({
    dx: 0,
    dy: 0,
    x: 0.5,
    y: 0.5,
  });

  const visible = full && !isFar(id) && isCUScreenShown(mode, autoOn, !!live?.active);

  const flashNotice = useCallback((msg: string) => {
    setNotice(msg);
    clearTimeout(noticeTimerRef.current);
    if (msg) {
      noticeTimerRef.current = setTimeout(() => setNotice(""), 2400);
    }
  }, []);

  useEffect(() => () => clearTimeout(noticeTimerRef.current), []);

  // Fetch available hosts when the screen is visible so the expanded header can switch targets.
  useEffect(() => {
    if (!visible) return;
    let alive = true;
    void api.cuHosts().then(
      (list) => {
        if (alive) setHosts(list ?? []);
      },
      () => {},
    );
    return () => {
      alive = false;
    };
  }, [visible]);

  // Reset per-channel transient UI state when switching channels.
  useEffect(() => {
    setExpanded(false);
    setControlling(false);
    setHighFps(false);
    setZoom2x(false);
    setRightArmed(false);
    setClipOpen(false);
    setPickedHost("");
    setNotice("");
  }, [id]);

  const effectiveHost = pickedHost || live?.host || hosts.find((h) => h.supported)?.host || "";
  const effectiveWindow = pickedHost && pickedHost !== live?.host ? 0 : (live?.windowId ?? 0);

  const tier: StreamTier = !expanded ? "mini" : controlling || highFps ? "high" : "large";
  const stats = useCUStream(canvasRef, {
    enabled: visible && !paused,
    computer: effectiveHost,
    channel: pickedHost ? undefined : id,
    windowId: effectiveWindow,
    tier,
  });

  const sendInput = useCallback(
    async (payload: Omit<CUInput, "computer" | "windowId">) => {
      try {
        const res = await api.cuInput({
          computer: effectiveHost || undefined,
          windowId: effectiveWindow || undefined,
          ...payload,
        });
        if (!res.ok && res.error) {
          flashNotice(res.error);
        }
        return res;
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) {
          flashNotice(t("cu.busy"));
        } else if (err instanceof Error) {
          flashNotice(err.message);
        }
        return null;
      }
    },
    [effectiveHost, effectiveWindow, flashNotice],
  );

  const toggleControl = useCallback(
    (next?: boolean) => {
      const on = next ?? !controlling;
      setControlling(on);
      if (on) {
        setExpanded(true);
        setPaused(false);
        requestAnimationFrame(() => stageRef.current?.focus());
      } else {
        setZoom2x(false);
        setRightArmed(false);
      }
    },
    [controlling],
  );

  const normFromClient = useCallback(
    (clientX: number, clientY: number): { x: number; y: number } => {
      const canvas = canvasRef.current;
      if (!canvas) return cursor;
      const rect = canvas.getBoundingClientRect();
      return clientToCanvasNorm(rect, canvas.width || stats.frameW || 16, canvas.height || stats.frameH || 10, clientX, clientY);
    },
    [cursor, stats.frameW, stats.frameH],
  );

  // Preview mode double-tap support for touch browsers where native dblclick can be suppressed.
  const handlePreviewPointerUp = (e: React.PointerEvent) => {
    if (controlling || e.pointerType === "mouse") return;
    const now = Date.now();
    const prev = lastPreviewTapRef.current;
    if (now - prev.at < 300 && Math.hypot(e.clientX - prev.x, e.clientY - prev.y) < 26) {
      lastPreviewTapRef.current = { at: 0, x: 0, y: 0 };
      setExpanded((v) => !v);
    } else {
      lastPreviewTapRef.current = { at: now, x: e.clientX, y: e.clientY };
    }
  };

  // --- Desktop mouse / pointer handlers in Control mode ---
  const onControlPointerDown = (e: React.PointerEvent) => {
    if (!controlling) return;
    stageRef.current?.focus();

    if (phone || e.pointerType === "touch") {
      onTouchControlDown(e);
      return;
    }

    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    const norm = normFromClient(e.clientX, e.clientY);
    setCursor(norm);
    mouseDragRef.current = {
      id: e.pointerId,
      startX: e.clientX,
      startY: e.clientY,
      startNorm: norm,
      button: buttonNameFromMouse(e.button),
      mods: modsFromEvent(e),
      dragging: false,
      lastMoveSent: 0,
    };
  };

  const onControlPointerMove = (e: React.PointerEvent) => {
    if (!controlling) return;
    if (phone || e.pointerType === "touch") {
      onTouchControlMove(e);
      return;
    }
    const st = mouseDragRef.current;
    if (!st || st.id !== e.pointerId) return;
    const dist = Math.hypot(e.clientX - st.startX, e.clientY - st.startY);
    const norm = normFromClient(e.clientX, e.clientY);
    setCursor(norm);
    if (!st.dragging && dist >= 5) {
      st.dragging = true;
      void sendInput({
        kind: "down",
        x: st.startNorm.x,
        y: st.startNorm.y,
        button: st.button,
        mods: st.mods.length ? st.mods : undefined,
      });
    }
    if (st.dragging) {
      const now = Date.now();
      if (now - st.lastMoveSent >= 45) {
        st.lastMoveSent = now;
        void sendInput({ kind: "move", x: norm.x, y: norm.y });
      }
    }
  };

  const onControlPointerUp = (e: React.PointerEvent) => {
    if (!controlling) {
      handlePreviewPointerUp(e);
      return;
    }
    if (phone || e.pointerType === "touch") {
      onTouchControlUp(e);
      return;
    }
    const st = mouseDragRef.current;
    if (!st || st.id !== e.pointerId) return;
    mouseDragRef.current = null;
    const norm = normFromClient(e.clientX, e.clientY);
    setCursor(norm);

    if (st.dragging) {
      void sendInput({ kind: "up", x: norm.x, y: norm.y, button: st.button });
      return;
    }

    const now = Date.now();
    const prev = lastControlTapRef.current;
    const isDouble = st.button === "left" && now - prev.at < 320 && Math.hypot(e.clientX - prev.x, e.clientY - prev.y) < 12;
    lastControlTapRef.current = isDouble ? { at: 0, x: 0, y: 0 } : { at: now, x: e.clientX, y: e.clientY };

    void sendInput({
      kind: "click",
      x: norm.x,
      y: norm.y,
      button: st.button,
      count: isDouble ? 2 : 1,
      mods: st.mods.length ? st.mods : undefined,
    });
  };

  // --- Phone RDP-style Trackpad & Direct Touch handlers ---
  const onTouchControlDown = (e: React.PointerEvent) => {
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    touchPointersRef.current.set(e.pointerId, { x: e.clientX, y: e.clientY });

    if (touchPointersRef.current.size >= 2) {
      if (touchGestureRef.current?.longTimer) clearTimeout(touchGestureRef.current.longTimer);
      if (touchGestureRef.current) touchGestureRef.current.twoFinger = true;
      return;
    }

    const g = {
      id: e.pointerId,
      startX: e.clientX,
      startY: e.clientY,
      lastX: e.clientX,
      lastY: e.clientY,
      startAt: Date.now(),
      moved: false,
      twoFinger: false,
      longFired: false,
      directDragging: false,
      lastSendAt: 0,
      scrollAccX: 0,
      scrollAccY: 0,
      longTimer: undefined as ReturnType<typeof setTimeout> | undefined,
    };

    // Long press (420ms without moving) fires a right-click like Microsoft RD Client.
    g.longTimer = setTimeout(() => {
      if (!g.moved && !g.twoFinger) {
        g.longFired = true;
        const targetPt = touchMode === "trackpad" ? cursor : normFromClient(g.startX, g.startY);
        if (touchMode === "direct") setCursor(targetPt);
        void sendInput({ kind: "click", x: targetPt.x, y: targetPt.y, button: "right", count: 1 });
      }
    }, 420);

    touchGestureRef.current = g;
  };

  const onTouchControlMove = (e: React.PointerEvent) => {
    const prevPt = touchPointersRef.current.get(e.pointerId);
    touchPointersRef.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    const g = touchGestureRef.current;
    if (!g) return;

    // Two-finger pan scrolls the remote view at the current cursor position.
    if (touchPointersRef.current.size >= 2 && prevPt) {
      g.twoFinger = true;
      if (g.longTimer) clearTimeout(g.longTimer);
      g.scrollAccY += e.clientY - prevPt.y;
      g.scrollAccX += e.clientX - prevPt.x;
      const stepPx = 22;
      const ticksY = Math.trunc(g.scrollAccY / stepPx);
      const ticksX = Math.trunc(g.scrollAccX / stepPx);
      if (ticksY !== 0 || ticksX !== 0) {
        g.scrollAccY -= ticksY * stepPx;
        g.scrollAccX -= ticksX * stepPx;
        void sendInput({ kind: "scroll", x: cursor.x, y: cursor.y, dx: ticksX, dy: ticksY });
      }
      return;
    }

    if (g.id !== e.pointerId || g.twoFinger || g.longFired) return;
    const totalDist = Math.hypot(e.clientX - g.startX, e.clientY - g.startY);
    if (totalDist >= 7 && !g.moved) {
      g.moved = true;
      if (g.longTimer) clearTimeout(g.longTimer);
    }
    if (!g.moved) return;

    if (touchMode === "trackpad") {
      const box = stageRef.current?.getBoundingClientRect();
      const w = Math.max(120, box?.width ?? 320);
      const h = Math.max(90, box?.height ?? 200);
      const gain = zoom2x ? 0.65 : 1.35;
      const dx = ((e.clientX - g.lastX) / w) * gain;
      const dy = ((e.clientY - g.lastY) / h) * gain;
      g.lastX = e.clientX;
      g.lastY = e.clientY;
      setCursor((prev) => ({
        x: Math.max(0, Math.min(0.9995, prev.x + dx)),
        y: Math.max(0, Math.min(0.9995, prev.y + dy)),
      }));
    } else {
      const norm = normFromClient(e.clientX, e.clientY);
      setCursor(norm);
      if (!g.directDragging) {
        g.directDragging = true;
        const startNorm = normFromClient(g.startX, g.startY);
        void sendInput({ kind: "down", x: startNorm.x, y: startNorm.y, button: "left" });
      } else if (Date.now() - g.lastSendAt >= 50) {
        g.lastSendAt = Date.now();
        void sendInput({ kind: "move", x: norm.x, y: norm.y });
      }
    }
  };

  const onTouchControlUp = (e: React.PointerEvent) => {
    touchPointersRef.current.delete(e.pointerId);
    const g = touchGestureRef.current;
    if (!g || g.id !== e.pointerId) return;
    if (g.longTimer) clearTimeout(g.longTimer);
    touchGestureRef.current = null;

    if (g.twoFinger || g.longFired) return;

    if (g.directDragging) {
      const norm = normFromClient(e.clientX, e.clientY);
      setCursor(norm);
      void sendInput({ kind: "up", x: norm.x, y: norm.y, button: "left" });
      return;
    }

    if (!g.moved) {
      const targetPt = touchMode === "trackpad" ? cursor : normFromClient(e.clientX, e.clientY);
      if (touchMode === "direct") setCursor(targetPt);
      const btn: "left" | "right" = rightArmed ? "right" : "left";
      if (rightArmed) setRightArmed(false);

      const now = Date.now();
      const prev = lastControlTapRef.current;
      const isDouble = btn === "left" && now - prev.at < 320 && Math.hypot(e.clientX - prev.x, e.clientY - prev.y) < 28;
      lastControlTapRef.current = isDouble ? { at: 0, x: 0, y: 0 } : { at: now, x: e.clientX, y: e.clientY };

      void sendInput({ kind: "click", x: targetPt.x, y: targetPt.y, button: btn, count: isDouble ? 2 : 1 });
    }
  };

  const onControlPointerCancel = (e: React.PointerEvent) => {
    touchPointersRef.current.delete(e.pointerId);
    if (touchGestureRef.current?.id === e.pointerId) {
      if (touchGestureRef.current.longTimer) clearTimeout(touchGestureRef.current.longTimer);
      if (touchGestureRef.current.directDragging) {
        void sendInput({ kind: "up", x: cursor.x, y: cursor.y, button: "left" });
      }
      touchGestureRef.current = null;
    }
    if (mouseDragRef.current?.id === e.pointerId) {
      if (mouseDragRef.current.dragging) {
        void sendInput({ kind: "up", x: cursor.x, y: cursor.y, button: mouseDragRef.current.button });
      }
      mouseDragRef.current = null;
    }
  };

  const onControlWheel = (e: React.WheelEvent) => {
    if (!controlling) return;
    e.preventDefault();
    const norm = normFromClient(e.clientX, e.clientY);
    const acc = wheelAccRef.current;
    acc.x = norm.x;
    acc.y = norm.y;
    // Browser deltaY > 0 means scrolling down -> CU dy < 0.
    acc.dy += -e.deltaY;
    acc.dx += -e.deltaX;
    if (!acc.timer) {
      acc.timer = setTimeout(() => {
        const step = 40;
        let dy = Math.round(acc.dy / step);
        let dx = Math.round(acc.dx / step);
        if (dy === 0 && Math.abs(acc.dy) >= 4) dy = acc.dy > 0 ? 1 : -1;
        if (dx === 0 && Math.abs(acc.dx) >= 4) dx = acc.dx > 0 ? 1 : -1;
        acc.dx = 0;
        acc.dy = 0;
        acc.timer = undefined;
        if (dx !== 0 || dy !== 0) {
          void sendInput({ kind: "scroll", x: acc.x, y: acc.y, dx, dy });
        }
      }, 50);
    }
  };

  const onStageKeyDown = async (e: React.KeyboardEvent) => {
    if (!controlling) return;
    const mapped = mapKeyboardEventToCU(e);
    if (!mapped) return;
    e.preventDefault();
    e.stopPropagation();
    if (mapped.kind === "type") {
      await sendInput({ kind: "type", x: cursor.x, y: cursor.y, text: mapped.text });
    } else {
      const res = await sendInput({ kind: "key", x: cursor.x, y: cursor.y, key: mapped.key });
      if (res?.text && typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
        void navigator.clipboard.writeText(res.text).catch(() => {});
      }
    }
  };

  const onStagePaste = (e: React.ClipboardEvent) => {
    if (!controlling) return;
    const txt = e.clipboardData.getData("text");
    if (!txt) return;
    e.preventDefault();
    void sendInput({ kind: "paste", x: cursor.x, y: cursor.y, text: txt }).then((res) => {
      if (res?.ok) flashNotice(t("cu.pasted"));
    });
  };

  const handleSendPaste = async () => {
    let txt = clipText;
    if (!txt && typeof navigator !== "undefined" && navigator.clipboard?.readText) {
      try {
        txt = await navigator.clipboard.readText();
      } catch {
        // Browser denied clipboard read; user can paste into clipText input directly.
      }
    }
    if (!txt) return;
    const res = await sendInput({ kind: "paste", x: cursor.x, y: cursor.y, text: txt });
    if (res?.ok) {
      setClipText("");
      flashNotice(t("cu.pasted"));
    }
  };

  const handleCopyRemote = async () => {
    const res = await sendInput({ kind: "copy" });
    if (res?.ok) {
      setClipText(res.text ?? "");
      setClipOpen(true);
      if (res.text && typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
        void navigator.clipboard.writeText(res.text).catch(() => {});
      }
      flashNotice(t("cu.copied"));
    }
  };

  if (!visible) return null;

  const actions: CUAction[] = live?.actions ?? [];
  const lastAction = actions.length > 0 ? actions[actions.length - 1] : undefined;
  const recentPt =
    !controlling && lastAction?.hasPt && Date.now() - lastAction.at < 8000 ? { x: lastAction.x ?? 0, y: lastAction.y ?? 0 } : null;

  const hostName = hostShort(stats.host || effectiveHost);
  const targetName = stats.target || live?.target || t("cu.desktop");
  const titleText = hostName ? `${hostName} · ${targetName}` : targetName;

  const rawRatio = stats.frameW > 0 && stats.frameH > 0 ? stats.frameW / stats.frameH : 16 / 10;
  const aspectRatio = !expanded ? Math.max(1.2, Math.min(2.1, rawRatio)) : Math.max(0.55, Math.min(2.6, rawRatio));

  return (
    <aside
      aria-label={t("cu.screen")}
      className={cn(
        "g-fade glass absolute flex flex-col overflow-hidden rounded-xl border border-[var(--edge)] shadow-lg select-none",
        !expanded
          ? cn("top-14 right-3 z-20", phone ? "w-44" : "w-64")
          : phone
            ? "top-13 inset-x-2.5 z-25 max-h-[calc(100%-3.75rem)]"
            : cn("top-13 inset-x-3 z-25 mx-auto max-h-[calc(100%-4rem)]", controlling || highFps ? "max-w-5xl" : "max-w-3xl"),
      )}
    >
      {/* Clean single-layer top toolbar (no FileWindow close-button overlap). */}
      <div className={cn("flex shrink-0 flex-wrap items-center gap-1.5 border-b border-[var(--edge)] text-xs text-ink-2", expanded ? "px-2.5 py-1.5" : "h-7 px-2")}>
        <span className={cn("size-1.5 shrink-0 rounded-full", statusDotClass(stats.status))} />
        <span className={cn("min-w-0 truncate font-medium text-ink", expanded ? "max-w-44 sm:max-w-64" : "flex-1")}>{titleText}</span>

        {expanded && (
          <span className=" truncate text-[11px] text-ink-3 tabular-nums">
            {notice || (
              <>
                {statusLabel(stats.status)}
                {stats.status === "live" && stats.fps > 0 ? ` ${stats.fps.toFixed(1)}fps` : ""}
                {stats.lastBytes > 0 ? ` · ${formatBytesCompact(stats.lastBytes)}` : ""}
              </>
            )}
          </span>
        )}

        <div className="ml-auto flex shrink-0 items-center gap-1">
          {expanded && hosts.length > 1 && (
            phone ? (
              <select
                aria-label={t("cu.screen")}
                value={effectiveHost}
                onChange={(e) => setPickedHost(e.target.value)}
                className="h-6 max-w-28 truncate rounded-md border border-[var(--edge)] bg-paper px-1.5 text-[11px] text-ink outline-none"
              >
                {hosts.map((h) => (
                  <option key={h.host} value={h.host} disabled={!h.supported}>
                    {h.name}
                  </option>
                ))}
              </select>
            ) : (
              <div className="flex items-center gap-0.5">
                {hosts.map((h) => {
                  const picked = h.host === effectiveHost;
                  return (
                    <button
                      key={h.host}
                      type="button"
                      disabled={!h.supported}
                      onClick={() => setPickedHost(h.host)}
                      className={cn(
                        "g-press rounded-md px-1.5 py-0.5 text-[11px] text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40",
                        picked && "g-picked font-medium text-ink",
                      )}
                    >
                      {h.name}
                    </button>
                  );
                })}
              </div>
            )
          )}

          {expanded && !phone && (
            <Tip label={t("cu.highFps")} side="bottom">
              <button
                type="button"
                aria-pressed={highFps || controlling}
                onClick={() => setHighFps((v) => !v)}
                className={cn(
                  "g-press flex h-6 items-center gap-1 rounded-md px-1.5 text-[11px] text-ink-2 hover:g-picked hover:text-ink",
                  (highFps || controlling) && "g-picked font-medium text-ink",
                )}
              >
                <Gauge size={12} />
                <span>{t("cu.highFps")}</span>
              </button>
            </Tip>
          )}

          {expanded ? (
            <button
              type="button"
              aria-pressed={controlling}
              onClick={() => toggleControl()}
              className={cn(
                "g-press flex h-6 items-center gap-1 rounded-md px-2 text-[11px] font-medium transition-colors",
                controlling
                  ? "bg-emerald-500/18 text-emerald-700 ring-1 ring-emerald-500/40 dark:text-emerald-300"
                  : "text-ink-2 hover:g-picked hover:text-ink",
              )}
            >
              <MousePointerClick size={12} />
              <span>{controlling ? t("cu.exitControl") : t("cu.control")}</span>
            </button>
          ) : (
            <Tip label={t("cu.control")} side="bottom">
              <button
                type="button"
                aria-label={t("cu.control")}
                onClick={() => toggleControl(true)}
                className="g-press grid size-5 shrink-0 place-items-center rounded text-ink-3 hover:g-picked hover:text-ink"
              >
                <MousePointerClick size={11} />
              </button>
            </Tip>
          )}

          {expanded && (
            <Tip label={t("cu.clipboard")} side="bottom">
              <button
                type="button"
                aria-label={t("cu.clipboard")}
                aria-pressed={clipOpen}
                onClick={() => setClipOpen((v) => !v)}
                className={cn(
                  "g-press grid size-6 shrink-0 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink",
                  clipOpen && "g-picked text-ink",
                )}
              >
                <Clipboard size={12} />
              </button>
            </Tip>
          )}

          <Tip label={paused ? t("cu.resume") : t("cu.pause")} side="bottom">
            <button
              type="button"
              aria-label={paused ? t("cu.resume") : t("cu.pause")}
              onClick={() => setPaused((p) => !p)}
              className={cn("g-press grid shrink-0 place-items-center rounded text-ink-3 hover:g-picked hover:text-ink", expanded ? "size-6" : "size-5")}
            >
              {paused ? <Play size={expanded ? 12 : 11} /> : <Pause size={expanded ? 12 : 11} />}
            </button>
          </Tip>

          <Tip label={expanded ? t("cu.collapse") : t("cu.expand")} side="bottom">
            <button
              type="button"
              aria-label={expanded ? t("cu.collapse") : t("cu.expand")}
              onClick={() => {
                if (expanded) {
                  setControlling(false);
                  setZoom2x(false);
                  setExpanded(false);
                } else {
                  setExpanded(true);
                }
              }}
              className={cn("g-press grid shrink-0 place-items-center rounded text-ink-3 hover:g-picked hover:text-ink", expanded ? "size-6" : "size-5")}
            >
              {expanded ? <Minimize2 size={12} /> : <Maximize2 size={11} />}
            </button>
          </Tip>

          <Tip label={t("cu.close")} side="bottom">
            <button
              type="button"
              aria-label={t("cu.close")}
              onClick={() => {
                setControlling(false);
                setExpanded(false);
                setCUScreenMode(id, "hidden");
              }}
              className={cn("g-press grid shrink-0 place-items-center rounded text-ink-3 hover:g-picked hover:text-ink", expanded ? "size-6" : "size-5")}
            >
              <X size={expanded ? 13 : 11} />
            </button>
          </Tip>
        </div>
      </div>

      {/* Inline clipboard proxy bar (push text to remote clipboard+paste / pull remote clipboard). */}
      {expanded && clipOpen && (
        <div className="flex shrink-0 items-center gap-1.5 border-b border-[var(--edge)] bg-paper/80 px-2.5 py-1.5 text-xs">
          <input
            type="text"
            value={clipText}
            onChange={(e) => setClipText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void handleSendPaste();
              }
            }}
            placeholder={t("cu.clipboardPlaceholder")}
            className="h-7 min-w-0 flex-1 rounded-md border border-[var(--edge)] bg-paper px-2 text-xs text-ink outline-none select-text"
          />
          <button
            type="button"
            onClick={() => void handleSendPaste()}
            className="g-press h-7 shrink-0 rounded-md border border-[var(--edge)] px-2 text-xs font-medium text-ink hover:g-picked"
          >
            {t("cu.sendPaste")}
          </button>
          <button
            type="button"
            onClick={() => void handleCopyRemote()}
            className="g-press h-7 shrink-0 rounded-md border border-[var(--edge)] px-2 text-xs text-ink-2 hover:g-picked hover:text-ink"
          >
            {t("cu.copyRemote")}
          </button>
        </div>
      )}

      {/* Main screen stage: width-driven aspect ratio, double-click expand/collapse in preview mode, full pointer/key capture in control mode. */}
      <div
        ref={stageRef}
        tabIndex={controlling ? 0 : -1}
        title={!controlling ? t("cu.dblClickHint") : undefined}
        onDoubleClick={() => {
          if (!controlling) setExpanded((v) => !v);
        }}
        onContextMenu={(e) => {
          if (controlling) e.preventDefault();
        }}
        onPointerDown={onControlPointerDown}
        onPointerMove={onControlPointerMove}
        onPointerUp={onControlPointerUp}
        onPointerCancel={onControlPointerCancel}
        onWheel={onControlWheel}
        onKeyDown={(e) => void onStageKeyDown(e)}
        onPaste={onStagePaste}
        style={{ aspectRatio: String(aspectRatio) }}
        className={cn(
          "group relative w-full overflow-hidden bg-black/92 outline-none",
          expanded && (phone ? "max-h-[54dvh]" : "max-h-[calc(100dvh-9.5rem)]"),
          controlling ? "touch-none cursor-crosshair focus-visible:ring-1 focus-visible:ring-emerald-500/60" : "touch-manipulation cursor-pointer",
        )}
      >
        <div
          className="relative h-full w-full transition-transform duration-100 ease-out"
          style={
            controlling && zoom2x
              ? {
                  transform: "scale(2)",
                  transformOrigin: `${(cursor.x * 100).toFixed(2)}% ${(cursor.y * 100).toFixed(2)}%`,
                }
              : undefined
          }
        >
          <canvas ref={canvasRef} className="block h-full w-full object-contain" />

          {/* Recent model click indicator in preview mode. */}
          {recentPt && stats.hasFrame && (
            <span
              aria-hidden
              className={cn(
                "pointer-events-none absolute -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-emerald-400",
                expanded ? "size-4" : "size-3",
              )}
              style={{ left: `${Math.max(2, Math.min(98, recentPt.x * 100))}%`, top: `${Math.max(2, Math.min(98, recentPt.y * 100))}%` }}
            />
          )}

          {/* Virtual RDP trackpad pointer on phone control mode. */}
          {controlling && phone && touchMode === "trackpad" && (
            <span
              aria-hidden
              className="pointer-events-none absolute z-10 -translate-x-0.5 -translate-y-0.5 drop-shadow-[0_1px_2px_rgba(0,0,0,0.85)]"
              style={{ left: `${(cursor.x * 100).toFixed(2)}%`, top: `${(cursor.y * 100).toFixed(2)}%` }}
            >
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none">
                <path
                  d="M4 3L11.5 20.5L14.2 13.8L21 11.2L4 3Z"
                  fill={rightArmed ? "#fb7185" : "#34d399"}
                  stroke="#0f172a"
                  strokeWidth="2"
                  strokeLinejoin="round"
                />
              </svg>
            </span>
          )}
        </div>

        {!stats.hasFrame && (
          <span className="pointer-events-none absolute inset-0 grid place-items-center px-3 text-center text-xs text-white/75">
            {stats.status === "error" ? stats.error || t("cu.offline") : statusLabel(stats.status)}
          </span>
        )}

        {!expanded && (
          <span className="pointer-events-none absolute right-1.5 bottom-1.5 grid size-6 place-items-center rounded-md bg-black/55 text-white opacity-0 transition-opacity group-hover:opacity-100">
            <Maximize2 size={12} />
          </span>
        )}
      </div>

      {/* Mobile RDP-style micro-toolbar & soft-keyboard bridge when controlling on vertical screens. */}
      {expanded && controlling && phone && (
        <div className="flex shrink-0 flex-wrap items-center gap-1 border-t border-[var(--edge)] bg-paper/95 px-2 py-1.5 text-[11px]">
          <button
            type="button"
            onClick={() => setTouchMode((m) => (m === "trackpad" ? "direct" : "trackpad"))}
            className="g-press flex h-7 items-center gap-1 rounded-md border border-[var(--edge)] px-2 font-medium text-ink hover:g-picked"
          >
            <MousePointer size={12} />
            <span>{touchMode === "trackpad" ? t("cu.trackpad") : t("cu.directTouch")}</span>
          </button>

          <button
            type="button"
            aria-pressed={zoom2x}
            onClick={() => setZoom2x((v) => !v)}
            className={cn(
              "g-press flex h-7 items-center gap-0.5 rounded-md border border-[var(--edge)] px-2 text-ink-2 hover:g-picked hover:text-ink",
              zoom2x && "g-picked font-medium text-ink",
            )}
          >
            <ZoomIn size={12} />
            <span>2×</span>
          </button>

          <button
            type="button"
            aria-pressed={rightArmed}
            onClick={() => {
              if (touchMode === "trackpad") {
                void sendInput({ kind: "click", x: cursor.x, y: cursor.y, button: "right", count: 1 });
              } else {
                setRightArmed((v) => !v);
              }
            }}
            className={cn(
              "g-press h-7 rounded-md border border-[var(--edge)] px-2 text-ink-2 hover:g-picked hover:text-ink",
              rightArmed && "bg-rose-500/15 font-medium text-rose-600 dark:text-rose-300",
            )}
          >
            {t("cu.rightClick")}
          </button>

          <button
            type="button"
            aria-label="Scroll up"
            onClick={() => void sendInput({ kind: "scroll", x: cursor.x, y: cursor.y, dy: 5 })}
            className="g-press grid size-7 place-items-center rounded-md border border-[var(--edge)] text-ink-2 hover:g-picked hover:text-ink"
          >
            <ArrowUp size={13} />
          </button>
          <button
            type="button"
            aria-label="Scroll down"
            onClick={() => void sendInput({ kind: "scroll", x: cursor.x, y: cursor.y, dy: -5 })}
            className="g-press grid size-7 place-items-center rounded-md border border-[var(--edge)] text-ink-2 hover:g-picked hover:text-ink"
          >
            <ArrowDown size={13} />
          </button>

          <button
            type="button"
            onClick={() => mobileInputRef.current?.focus()}
            className="g-press flex h-7 items-center gap-1 rounded-md border border-[var(--edge)] px-2 text-ink-2 hover:g-picked hover:text-ink"
          >
            <Keyboard size={12} />
            <span>{t("cu.keyboard")}</span>
          </button>

          <div className="ml-auto flex items-center gap-1">
            {(["esc", "tab", "backspace", "enter"] as const).map((k) => (
              <button
                key={k}
                type="button"
                onClick={() => void sendInput({ kind: "key", x: cursor.x, y: cursor.y, key: k })}
                className="g-press h-7 rounded-md border border-[var(--edge)] px-1.5 text-[10px] text-ink-2 uppercase hover:g-picked hover:text-ink"
              >
                {k === "backspace" ? "⌫" : k === "enter" ? "↵" : k}
              </button>
            ))}
          </div>

          {/* Hidden soft-keyboard input bridge for mobile typing / IME commits. */}
          <input
            ref={mobileInputRef}
            type="text"
            autoCapitalize="off"
            autoCorrect="off"
            autoComplete="off"
            aria-label={t("cu.keyboard")}
            className="sr-only"
            onInput={(e) => {
              const el = e.currentTarget;
              const val = el.value;
              if (val) {
                el.value = "";
                void sendInput({ kind: "type", x: cursor.x, y: cursor.y, text: val });
              }
            }}
            onKeyDown={(e) => {
              if (e.key === "Backspace" || e.key === "Enter" || e.key === "Escape" || e.key === "Tab") {
                e.preventDefault();
                const mapped = mapKeyboardEventToCU(e);
                if (mapped && mapped.kind === "key") {
                  void sendInput({ kind: "key", x: cursor.x, y: cursor.y, key: mapped.key });
                }
              }
            }}
          />
        </div>
      )}

      {/* Compact single-line model action summary in preview mode (no wasted side panel). */}
      {!controlling && lastAction && (
        <div className="flex shrink-0 items-center gap-1.5 border-t border-[var(--edge)] px-2.5 py-1 text-[11px] leading-4 text-ink-2">
          {lastAction.agent && <span className="shrink-0 font-medium text-ink">{lastAction.agent}</span>}
          <span className={cn("min-w-0 flex-1 truncate", !lastAction.ok && "text-rose-600 dark:text-rose-400")}>
            {lastAction.summary}
          </span>
          {lastAction.error && <span className="max-w-44 shrink-0 truncate text-rose-600 dark:text-rose-400">{lastAction.error}</span>}
        </div>
      )}
    </aside>
  );
}
