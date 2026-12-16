// 公网访问 (docs/public.md): external access (login by issued links, an optional address that also
// allows passkeys), where the daemon listens (127.0.0.1 or 0.0.0.0), and a Cloudflare tunnel.
import { useQueryClient } from "@tanstack/react-query";
import { AlertCircle, Check, ChevronRight, Cloud, ExternalLink, KeyRound, LoaderCircle, Network, Shield } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { Me, PublicState, PublicStep } from "./api/types.gen";
import { useMe } from "./data";
import { t, useLang } from "./i18n";
type TextKey = Parameters<typeof t>[0];
import { ask, inApp } from "./irapp";
import { usePasskeyFlow } from "./passkeyflow";
import { Field, SureFoot } from "./rows";
import { useCarried } from "./store";
import { errText } from "./toast";
import { cn, CopyKey, Switch } from "./ui";

export const publicQ = { queryKey: ["public"] as const, queryFn: api.publicState, staleTime: 60_000 };

/** Who sees 公网访问: an admin by this machine's own way in, the host's Master (kumo #60: "Master
 *  可以处理"), and an Admin[Bash], whose rights are the Master's (docs/access.md), by any way in. */
export const seesPublic = (me?: Me | null) => !!me && ((!!me.local && !!me.admin) || !!me.master || (!!me.admin && !!me.bash));

/** The public address's state, for those who see it (seesPublic). */
export function usePublic(): PublicState | undefined {
  const me = useMe().data;
  const may = seesPublic(me);
  const carried = useCarried<PublicState>(may ? "public" : null);
  const q = useQuery({ ...publicQ, enabled: may && carried === undefined });
  return may ? (carried ?? q.data ?? undefined) : undefined;
}

/** Compact status shown on the 公网访问 row in 设置 › Iridium (copy=false) and the home info panel. */
export function PublicLine({ copy = true }: { copy?: boolean }) {
  useLang();
  const st = usePublic();
  if (!st) return null;
  if (st.enabled || st.origin) {
    const cf = st.method === "cloudflare";
    const up = !cf || !!st.tunnel;
    const label = cf ? t("public.cloudflare") : st.origin ? t("public.url") : t("public.on");
    return (
      <>
        <span className="truncate">{label}</span>
        <span className="flex shrink-0 items-center gap-1.5 text-ink-3">
          <span className={cn("size-1.5 rounded-full", up ? "bg-run" : "bg-ink-4")} />
          {cf ? t(up ? "public.running" : "public.stopped") : t("public.on")}
        </span>
        {copy && st.origin && <CopyKey text={st.origin} />}
      </>
    );
  }
  const begun = !!st.flow?.running || !!st.flow?.steps.some((s) => s.state !== "wait");
  return <>{t(begun ? "public.starting" : "public.off")}</>;
}

const STEP_LABELS: Record<string, TextKey> = {
  cloudflared: "public.step.cloudflared",
  login: "public.step.login",
  host: "public.step.host",
  tunnel: "public.step.tunnel",
  check: "public.step.check",
};

const NOTE_LABELS: Record<string, TextKey> = {
  running: "public.note.running",
  download_failed: "public.note.download_failed",
  unauthorized: "public.note.unauthorized",
  no_domain: "public.note.no_domain",
  dns_taken: "public.note.dns_taken",
  bad_name: "public.note.bad_name",
  not_address: "public.note.not_address",
  not_https: "public.note.not_https",
  timeout: "public.note.timeout",
  not_this: "public.note.not_this",
  not_outside: "public.note.not_outside",
  forwarded_unmarked: "public.note.forwarded_unmarked",
  error: "public.note.error",
};

function stepNote(note?: string): string {
  if (!note) return "";
  if (note.startsWith("checking ")) return t("public.note.checking", { n: note.slice(9) });
  if (note.startsWith("unreachable ")) return t("public.note.unreachable", { n: note.slice(12) });
  const key = NOTE_LABELS[note];
  return key ? t(key) : note;
}

function StepRow({ step }: { step: PublicStep }) {
  const labelKey = STEP_LABELS[step.key];
  const note = stepNote(step.note);
  return (
    <div className="flex min-h-10 items-center gap-2.5 px-2 text-sm">
      <span className="grid size-4 shrink-0 place-items-center">
        {step.state === "done" ? (
          <Check size={14} className="text-run" />
        ) : step.state === "run" ? (
          <LoaderCircle size={14} className="animate-spin text-ink-2" />
        ) : step.state === "fail" ? (
          <AlertCircle size={14} className="text-err" />
        ) : (
          <span className={cn("size-1.5 rounded-full", step.state === "ask" ? "bg-ink" : "bg-ink-4")} />
        )}
      </span>
      <span className={cn("min-w-0 flex-1 truncate", step.state === "wait" ? "text-ink-3" : "text-ink")}>{labelKey ? t(labelKey) : step.key}</span>
      {note && <span className={cn("shrink-0 text-xs tabular-nums", step.state === "fail" ? "text-err" : "text-ink-3")}>{note}</span>}
    </div>
  );
}

const KEY = "g-press inline-flex h-8 shrink-0 items-center gap-1.5 rounded-md px-2.5 text-sm text-ink-2 hover:g-picked hover:text-ink disabled:opacity-50";
const PRIMARY_KEY = "g-press g-picked inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-lg px-3.5 text-sm font-medium text-ink disabled:opacity-50";

/** Interactive 公网访问 configuration view inside 设置 › Iridium › 公网访问. */
export function PublicAccessView() {
  useLang();
  const qc = useQueryClient();
  const me = useMe().data;
  const st = usePublic();
  const [originDraft, setOriginDraft] = useState<string | undefined>();
  const [host, setHost] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [bound, setBound] = useState(false);

  const passkey = usePasskeyFlow(me?.login ?? "", () => {
    setBound(true);
    void qc.invalidateQueries({ queryKey: ["apps"] });
  }, { publicOrigin: st?.origin });

  const apply = async (fn: () => Promise<PublicState>) => {
    if (working) return;
    setWorking(true);
    setError("");
    try {
      const next = await fn();
      qc.setQueryData(publicQ.queryKey, next);
      void qc.invalidateQueries({ queryKey: ["me"] });
      setOriginDraft(undefined);
      if (!next.enabled && !next.origin) {
        setHost("");
        setBound(false);
      }
    } catch (e) {
      setError(errText(e));
    } finally {
      setWorking(false);
    }
  };

  if (!st) return null;
  const enabled = !!st.enabled || !!st.origin;
  // Through the public address: nothing that may cut this very way in (kumo #297).
  const via = !!me?.viaPublic;
  const f = st.flow;
  const cfActive = st.method === "cloudflare" && !!st.origin;
  const cfFlow = f?.method === "cloudflare" && !cfActive;
  const address = originDraft ?? st.origin ?? "";
  const originDirty = originDraft !== undefined && originDraft.trim() !== (st.origin ?? "");

  const toggleEnabled = (on: boolean) => {
    if (!on && cfActive) {
      void apply(api.publicOff);
      return;
    }
    void apply(() => api.publicSet({ enabled: on, origin: on ? st.origin ?? "" : "" }));
  };

  const saveOrigin = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = address.trim();
    if (!trimmed) {
      void apply(() => api.publicSet({ enabled: true, origin: "" }));
      return;
    }
    let normalized = trimmed;
    try {
      const u = new URL(trimmed);
      if ((u.protocol !== "https:" && u.protocol !== "http:") || !u.hostname || u.username || u.password || u.pathname !== "/" || u.search || u.hash) {
        throw new Error();
      }
      normalized = `${u.protocol}//${u.host}`;
    } catch {
      setError(t("public.badAddress"));
      return;
    }
    void apply(() => api.publicSet({ enabled: true, origin: normalized }));
  };

  return (
    <div className="flex flex-col gap-3 pt-1">
      {/* External access: login by issued links, any address */}
      <div className="flex flex-col gap-2">
        <div className="flex items-start justify-between gap-3 px-2 py-1">
          <div className="flex min-w-0 items-start gap-2.5">
            <Shield size={16} className="mt-0.5 shrink-0 text-ink-2" />
            <div className="flex min-w-0 flex-col gap-0.5">
              <span className="text-sm font-medium text-ink">{t("public.enable")}</span>
              <span className="text-xs leading-relaxed text-ink-3">{t("public.enableNote")}</span>
            </div>
          </div>
          <Switch
            on={enabled}
            onChange={toggleEnabled}
            label={t("public.enable")}
            disabled={working || (enabled && via)}
          />
        </div>

        {enabled && (
          <div className="flex flex-col gap-2 pl-2">
            <form className="flex flex-col gap-1.5 px-2" onSubmit={saveOrigin}>
              <label htmlFor="public-origin-input" className="text-xs font-medium text-ink-2">
                {t("public.originOptional")}
              </label>
              <div className="flex items-center gap-2">
                <input
                  id="public-origin-input"
                  value={address}
                  onChange={(e) => setOriginDraft(e.target.value)}
                  placeholder={t("public.originPlaceholder")}
                  aria-label={t("public.originOptional")}
                  className="no-ring h-9 min-w-0 flex-1 rounded-lg g-field px-2.5 font-mono text-sm text-ink select-text placeholder:text-ink-3"
                />
                {st.origin && !originDirty && <CopyKey text={st.origin} />}
                <button type="submit" disabled={working || !originDirty} className={PRIMARY_KEY}>
                  {working && <LoaderCircle size={14} className="animate-spin" />}
                  {t("public.save")}
                </button>
              </div>
              <span className="text-xs text-ink-3">{t("public.originHint")}</span>
            </form>

            {st.canPasskey && me?.login && (
              <Field label={t("passkey.menu")}>
                {bound ? (
                  <span className="flex items-center gap-1.5 text-xs text-ink-2">
                    <Check size={14} className="text-run" />
                    {t("passkey.bound")}
                  </span>
                ) : (
                  <div className="flex items-center gap-1">
                    {passkey.link && <CopyKey text={passkey.link} />}
                    <button type="button" disabled={passkey.busy} onClick={() => void passkey.bind()} className={KEY}>
                      {passkey.busy ? <LoaderCircle size={13} className="animate-spin" /> : <KeyRound size={14} />}
                      {t(passkey.waiting ? "passkey.reopen" : "public.bindInBrowser")}
                    </button>
                  </div>
                )}
              </Field>
            )}
            {passkey.waiting && !bound && (
              <div className="flex items-center gap-1.5 px-2.5 text-xs text-ink-3" role="status">
                <LoaderCircle size={12} className="animate-spin" />
                {t("passkey.wait")}
              </div>
            )}
            {passkey.error && (
              <p role="alert" className="m-0 px-2.5 text-xs text-err">
                {passkey.error}
              </p>
            )}
          </div>
        )}
      </div>

      {/* Where the daemon listens, and a Cloudflare tunnel */}
      <div className="flex flex-col gap-2 border-t border-edge/60 pt-3">
        <div className="flex items-center justify-between px-2">
          <span className="flex items-center gap-2 text-xs font-medium text-ink-2">
            <Network size={14} className="text-ink-3" />
            {t("public.listen")}
          </span>
          {st.listen && <span className="font-mono text-xs text-ink-3 select-text">{st.listen}</span>}
        </div>
        <div className="grid grid-cols-2 gap-2 px-2" role="radiogroup" aria-label={t("public.listen")}>
          {([
            { all: false, title: t("public.listenLocal"), hint: t("public.listenLocalHint") },
            { all: true, title: t("public.listenAll"), hint: t("public.listenAllHint") },
          ] as const).map((opt) => {
            const active = !!st.listenAll === opt.all;
            return (
              <button
                key={String(opt.all)}
                type="button"
                role="radio"
                aria-checked={active}
                disabled={working || via}
                onClick={() => !active && void apply(() => api.publicSet({ origin: "", listenAll: opt.all }))}
                className={cn(
                  "g-press flex flex-col items-start gap-1 rounded-lg border px-3 py-2.5 text-left transition-colors disabled:opacity-50",
                  active ? "border-ink/35 g-picked text-ink" : "border-edge/70 text-ink-2 hover:g-picked",
                )}
              >
                <span className="text-xs font-medium text-ink">{opt.title}</span>
                <span className="text-[11px] leading-relaxed text-ink-3">{opt.hint}</span>
              </button>
            );
          })}
        </div>

        {/* Optional Cloudflare Tunnel add-on (always forwards to 127.0.0.1; never requires 0.0.0.0) */}
        <div className="flex flex-col gap-1.5 pt-1">
          {cfActive ? (
            <div className="flex flex-col">
              <Field label={t("public.tunnelTitle")}>
                <span className="flex items-center gap-1.5 text-xs text-ink-2">
                  <span className={cn("size-1.5 rounded-full", st.tunnel ? "bg-run" : "bg-ink-4")} />
                  {t(st.tunnel ? "public.running" : "public.stopped")}
                </span>
                {st.origin && <CopyKey text={st.origin} />}
              </Field>
              <SureFoot
                label={t("public.removeTunnel")}
                sure={t("public.confirmRemoveTunnel")}
                run={() => void apply(api.publicOff)}
                disabled={via}
              />
            </div>
          ) : cfFlow ? (
            <div className="flex flex-col gap-2">
              <Field label={t("public.tunnelTitle")}>
                <span>{t("public.cloudflare")}</span>
              </Field>
              <div className="flex flex-col">
                {f.steps.map((step) => (
                  <div key={step.key}>
                    <StepRow step={step} />
                    {step.key === "login" && f.link && (
                      <div className="flex items-center gap-1.5 px-2 pb-1">
                        {inApp() ? (
                          <button type="button" onClick={() => ask("open", f.link!)} className={PRIMARY_KEY}>
                            <ExternalLink size={14} />
                            {t("public.openBrowser")}
                          </button>
                        ) : (
                          <a href={f.link} target="_blank" rel="noreferrer" className={PRIMARY_KEY}>
                            <ExternalLink size={14} />
                            {t("public.openBrowser")}
                          </a>
                        )}
                        <CopyKey text={f.link} />
                      </div>
                    )}
                    {step.key === "host" && f.ask && (
                      <form
                        className="flex items-center gap-2 px-2 pb-1"
                        onSubmit={(e) => {
                          e.preventDefault();
                          void apply(() => api.publicAnswer({ host: host.trim() || f.ask! }));
                        }}
                      >
                        <input
                          value={host}
                          onChange={(e) => setHost(e.target.value)}
                          placeholder={f.ask}
                          aria-label={t("public.subdomain")}
                          className="no-ring h-9 min-w-0 flex-1 rounded-lg g-field px-2.5 font-mono text-sm text-ink select-text placeholder:text-ink-3"
                        />
                        {f.domain && <span className="shrink-0 font-mono text-xs text-ink-3">.{f.domain}</span>}
                        <button type="submit" disabled={working} className={PRIMARY_KEY}>
                          {t("welcome.next")}
                        </button>
                      </form>
                    )}
                  </div>
                ))}
              </div>
              {!f.running && !f.done && (
                <div className="flex justify-end px-2 pt-1">
                  <button type="button" disabled={working} onClick={() => void apply(api.publicRetry)} className={PRIMARY_KEY}>
                    {t("public.retry")}
                  </button>
                </div>
              )}
            </div>
          ) : (
            <button
              type="button"
              disabled={working}
              onClick={() => void apply(() => api.publicStart({ method: "cloudflare" }))}
              className="g-press flex w-full items-center gap-2.5 rounded-lg px-2 py-2 text-left hover:g-picked disabled:opacity-50"
            >
              <Cloud size={16} className="shrink-0 text-ink-2" />
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="text-sm text-ink">{t("public.tunnelTitle")}</span>
                <span className="text-xs text-ink-3">{t("public.tunnelHint")}</span>
              </span>
              <ChevronRight size={15} className="shrink-0 text-ink-4" />
            </button>
          )}
        </div>
      </div>

      {error && (
        <p role="alert" className="m-0 px-2 text-xs text-err">
          {error}
        </p>
      )}
    </div>
  );
}
