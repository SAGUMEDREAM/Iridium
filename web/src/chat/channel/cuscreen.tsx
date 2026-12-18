// Top-right low-FPS live ICU mini-screen and enlarged view (FileWindow).
// Renders binary dirty-tile JPEG frames directly onto a <canvas> (zero Base64,
// single-producer fan-out on the host, auto-pauses when hidden or collapsed).
import { Dialog } from "@base-ui/react/dialog";
import { Maximize2, Minimize2, Monitor, Pause, Play } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { api } from "../../api/client";
import type { CUAction, CUHostInfo, CULiveState } from "../../api/types.gen";
import { useHostAccess } from "../../data";
import { FileWindow } from "../../file-window";
import { t, useLang } from "../../i18n";
import { isFar } from "../../node";
import { useCarried } from "../../store";
import { cn, PHONE, Tip, useMedia } from "../../ui";
import { CUFrameDecoder, formatBytesCompact, isCUScreenShown, paintCUPacket, setCUScreenMode, useCUScreenAuto, useCUScreenMode } from "./custream";

type StreamStatus = "connecting" | "live" | "idle" | "paused" | "error";

interface StreamStats {
  status: StreamStatus;
  fps: number;
  lastBytes: number;
  target: string;
  host: string;
  os: string;
  error: string;
  hasFrame: boolean;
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
  opts: { enabled: boolean; computer?: string; channel?: string; windowId?: number; tier: "mini" | "large" },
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
      }, 3500);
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
          // Do not spin-retry permanent permission or unsupported-host responses.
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

function formatActionTime(ts: number): string {
  if (!ts) return "";
  const d = new Date(ts);
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  const ss = String(d.getSeconds()).padStart(2, "0");
  return `${hh}:${mm}:${ss}`;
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

/** Floating top-right mini-screen card and enlarged live view inside ChannelPage. */
export function CUScreenOverlay({ id }: { id: string }) {
  useLang();
  const full = useHostAccess();
  const phone = useMedia(PHONE);
  const live = useCarried<CULiveState>(`cu:${id}`);
  const mode = useCUScreenMode(id);
  const autoOn = useCUScreenAuto();

  const [expanded, setExpanded] = useState(false);
  const [paused, setPaused] = useState(false);
  const [pickedHost, setPickedHost] = useState<string>("");
  const [hosts, setHosts] = useState<CUHostInfo[]>([]);

  const miniCanvas = useRef<HTMLCanvasElement>(null);
  const largeCanvas = useRef<HTMLCanvasElement>(null);

  const visible = full && !isFar(id) && isCUScreenShown(mode, autoOn, !!live?.active);

  // Fetch available hosts once when the screen is opened so the enlarged view can switch hosts.
  useEffect(() => {
    if (!visible && !expanded) return;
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
  }, [visible, expanded]);

  // Reset per-channel modal state when switching channels.
  useEffect(() => {
    setExpanded(false);
    setPickedHost("");
  }, [id]);

  const effectiveHost = pickedHost || live?.host || hosts.find((h) => h.supported)?.host || "";
  const effectiveWindow = pickedHost && pickedHost !== live?.host ? 0 : (live?.windowId ?? 0);

  // Only one stream runs at a time per tab: mini runs when collapsed; large runs when expanded.
  const miniStats = useCUStream(miniCanvas, {
    enabled: visible && !expanded && !paused,
    computer: effectiveHost,
    channel: pickedHost ? undefined : id,
    windowId: effectiveWindow,
    tier: "mini",
  });
  const largeStats = useCUStream(largeCanvas, {
    enabled: visible && expanded && !paused,
    computer: effectiveHost,
    channel: pickedHost ? undefined : id,
    windowId: effectiveWindow,
    tier: "large",
  });

  if (!visible) return null;

  const actions: CUAction[] = live?.actions ?? [];
  const lastAction = actions.length > 0 ? actions[actions.length - 1] : undefined;
  const recentPt = lastAction?.hasPt && Date.now() - lastAction.at < 8000 ? { x: lastAction.x ?? 0, y: lastAction.y ?? 0 } : null;

  const activeStats = expanded ? largeStats : miniStats;
  const hostName = hostShort(activeStats.host || effectiveHost);
  const targetName = activeStats.target || live?.target || t("cu.desktop");
  const titleText = hostName ? `${hostName} ${targetName}` : targetName;

  return (
    <>
      {!expanded && (
        <aside
          aria-label={t("cu.screen")}
          className={cn(
            "g-fade glass absolute top-14 right-3 z-15 flex flex-col overflow-hidden rounded-xl border border-[var(--edge)] shadow-md select-none",
            phone ? "w-42" : "w-62",
          )}
        >
          <div className="flex h-7 items-center gap-1.5 px-2 text-xs text-ink-2">
            <span className={cn("size-1.5 shrink-0 rounded-full", statusDotClass(miniStats.status))} />
            <span className="min-w-0 flex-1 truncate font-medium text-ink">{titleText}</span>
            <Tip label={paused ? t("cu.resume") : t("cu.pause")} side="bottom">
              <button
                type="button"
                aria-label={paused ? t("cu.resume") : t("cu.pause")}
                onClick={() => setPaused((p) => !p)}
                className="g-press grid size-5 shrink-0 place-items-center rounded text-ink-3 hover:g-picked hover:text-ink"
              >
                {paused ? <Play size={11} /> : <Pause size={11} />}
              </button>
            </Tip>
            <Tip label={t("cu.minimize")} side="bottom">
              <button
                type="button"
                aria-label={t("cu.minimize")}
                onClick={() => setCUScreenMode(id, "hidden")}
                className="g-press grid size-5 shrink-0 place-items-center rounded text-ink-3 hover:g-picked hover:text-ink"
              >
                <Minimize2 size={11} />
              </button>
            </Tip>
          </div>

          <button
            type="button"
            aria-label={t("cu.expand")}
            onClick={() => setExpanded(true)}
            className="group relative aspect-16/10 w-full cursor-pointer overflow-hidden bg-black/90 text-left focus-visible:outline-none"
          >
            <canvas ref={miniCanvas} className="h-full w-full object-contain" />
            {!miniStats.hasFrame && (
              <span className="absolute inset-0 grid place-items-center px-2 text-center text-[11px] text-white/75">
                {miniStats.status === "error" ? miniStats.error || t("cu.offline") : statusLabel(miniStats.status)}
              </span>
            )}
            {recentPt && (
              <span
                aria-hidden
                className="pointer-events-none absolute size-3 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-emerald-400"
                style={{ left: `${Math.max(2, Math.min(98, recentPt.x * 100))}%`, top: `${Math.max(2, Math.min(98, recentPt.y * 100))}%` }}
              />
            )}
            <span className="pointer-events-none absolute right-1.5 bottom-1.5 grid size-6 place-items-center rounded-md bg-black/55 text-white opacity-0 transition-opacity group-hover:opacity-100">
              <Maximize2 size={12} />
            </span>
          </button>

          {lastAction && (
            <div className="flex items-center gap-1.5 px-2 py-1 text-[11px] leading-4 text-ink-2">
              {lastAction.agent && <span className="shrink-0 font-medium text-ink">{lastAction.agent}</span>}
              <span className={cn("min-w-0 flex-1 truncate", !lastAction.ok && "text-rose-600 dark:text-rose-400")}>
                {lastAction.summary}
              </span>
            </div>
          )}
        </aside>
      )}

      <Dialog.Root open={expanded} onOpenChange={(o) => !o && setExpanded(false)}>
        <FileWindow size="m">
          <Dialog.Title className="sr-only">{t("cu.screen")}</Dialog.Title>
          <div className="flex h-full min-h-0 flex-col bg-paper">
          <div className={cn("flex shrink-0 flex-wrap items-center gap-2 px-4 py-3", phone && "pr-12")}>
            <span className={cn("size-2 shrink-0 rounded-full", statusDotClass(largeStats.status))} />
            <span className="min-w-0 truncate text-sm font-semibold text-ink">{titleText}</span>
            <span className="text-xs text-ink-3 tabular-nums">
              {statusLabel(largeStats.status)}
              {largeStats.status === "live" && largeStats.fps > 0 ? `  ${largeStats.fps.toFixed(1)} fps` : ""}
              {largeStats.lastBytes > 0 ? `  ${formatBytesCompact(largeStats.lastBytes)}` : ""}
            </span>
            <div className="ml-auto flex items-center gap-1">
              {hosts.length > 1 && (
                <div className="flex items-center gap-1">
                  {hosts.map((h) => {
                    const picked = h.host === effectiveHost;
                    return (
                      <button
                        key={h.host}
                        type="button"
                        disabled={!h.supported}
                        onClick={() => setPickedHost(h.host)}
                        className={cn(
                          "g-press rounded-md px-2 py-1 text-xs text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40",
                          picked && "g-picked font-medium text-ink",
                        )}
                      >
                        {h.name}
                      </button>
                    );
                  })}
                </div>
              )}
              <button
                type="button"
                onClick={() => setPaused((p) => !p)}
                className="g-press flex h-7 items-center gap-1 rounded-md px-2 text-xs text-ink-2 hover:g-picked hover:text-ink"
              >
                {paused ? <Play size={13} /> : <Pause size={13} />}
                <span>{paused ? t("cu.resume") : t("cu.pause")}</span>
              </button>
            </div>
          </div>

          <div className={cn("flex min-h-0 flex-1 gap-3 px-4 pb-4", phone ? "flex-col" : "flex-row")}>
            <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-xl border border-[var(--edge)] bg-black/92">
              <div className="relative flex max-h-full max-w-full items-center justify-center">
                <canvas ref={largeCanvas} className="block max-h-full max-w-full object-contain" />
                {recentPt && largeStats.hasFrame && (
                  <span
                    aria-hidden
                    className="pointer-events-none absolute size-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-emerald-400"
                    style={{ left: `${Math.max(2, Math.min(98, recentPt.x * 100))}%`, top: `${Math.max(2, Math.min(98, recentPt.y * 100))}%` }}
                  />
                )}
              </div>
              {!largeStats.hasFrame && (
                <span className="absolute inset-0 grid place-items-center px-4 text-center text-sm text-white/75">
                  {largeStats.status === "error" ? largeStats.error || t("cu.offline") : statusLabel(largeStats.status)}
                </span>
              )}
            </div>

            <div className={cn("flex min-h-0 flex-col", phone ? "max-h-44 shrink-0" : "w-64 shrink-0")}>
              <div className="pb-2 text-xs font-semibold text-ink-2">{t("cu.actions")}</div>
              <div className="no-bar flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto">
                {actions.length === 0 ? (
                  <div className="py-4 text-xs text-ink-3">{t("cu.noActions")}</div>
                ) : (
                  [...actions].reverse().map((act) => (
                    <div key={act.seq} className="flex flex-col gap-0.5 rounded-lg px-2 py-1.5 hover:g-picked">
                      <div className="flex items-center gap-1.5 text-[11px] text-ink-3">
                        {act.agent && <span className="truncate font-medium text-ink-2">{act.agent}</span>}
                        <span className="ml-auto shrink-0 tabular-nums">{formatActionTime(act.at)}</span>
                      </div>
                      <div className={cn("truncate text-xs", act.ok ? "text-ink" : "text-rose-600 dark:text-rose-400")}>
                        {act.summary}
                      </div>
                      {act.error && <div className="truncate text-[11px] text-rose-600 dark:text-rose-400">{act.error}</div>}
                    </div>
                  ))
                )}
              </div>
            </div>
          </div>
          </div>
        </FileWindow>
      </Dialog.Root>
    </>
  );
}
