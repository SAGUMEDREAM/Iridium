// 公网访问 (docs/public.md): external access (login by issued links, an optional address that also
// allows passkeys), where the daemon listens (127.0.0.1 or 0.0.0.0), and a Cloudflare tunnel.
import { useQueryClient } from "@tanstack/react-query";
import { AlertCircle, Check, ExternalLink, LoaderCircle } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { Me, PublicState, PublicStep } from "./api/types.gen";
import { useMe } from "./data";
import { t, useLang } from "./i18n";
type TextKey = Parameters<typeof t>[0];
import { ask, inApp } from "./irapp";
import { usePasskeyFlow } from "./passkeyflow";
import { Field, KEY, SureFoot, Unfold } from "./rows";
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
  const [tunnelOpen, setTunnelOpen] = useState(false);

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

  // The tunnel's state, on its line (folded till pressed, kumo #305).
  const tunnelState = cfActive ? t(st.tunnel ? "public.running" : "public.stopped") : cfFlow ? t("public.starting") : t("public.off");

  // One line a setting, its name at the left, its switch or state at the right; no words of
  // explanation (docs/前端设计规范.md "设置": 一行一项, 不分二级类).
  return (
    <>
      <Field label={t("public.enable")}>
        <Switch on={enabled} onChange={toggleEnabled} label={t("public.enable")} disabled={working || (enabled && via)} />
      </Field>
      {enabled && (
        <form onSubmit={saveOrigin}>
          <Field label={t("public.originOptional")}>
            <input
              id="public-origin-input"
              value={address}
              onChange={(e) => setOriginDraft(e.target.value)}
              placeholder={t("public.originPlaceholder")}
              aria-label={t("public.originOptional")}
              className="no-ring h-8 min-w-0 flex-1 rounded-md g-field px-2 text-right font-mono text-sm text-ink select-text placeholder:text-ink-4"
            />
            {originDirty ? (
              <button type="submit" disabled={working} className={KEY}>
                {t("public.save")}
              </button>
            ) : (
              st.origin && <CopyKey text={st.origin} />
            )}
          </Field>
        </form>
      )}
      {enabled && st.canPasskey && me?.login && (
        <Field label={t("passkey.menu")}>
          {bound ? (
            <span className="flex items-center gap-1.5">
              <Check size={14} className="text-run" />
              {t("passkey.bound")}
            </span>
          ) : passkey.waiting ? (
            <span className="flex items-center gap-1.5" role="status">
              <LoaderCircle size={13} className="animate-spin" />
              {t("passkey.wait")}
            </span>
          ) : (
            <>
              {passkey.link && <CopyKey text={passkey.link} />}
              <button type="button" disabled={passkey.busy} onClick={() => void passkey.bind()} className={KEY}>
                {t("public.bindInBrowser")}
              </button>
            </>
          )}
        </Field>
      )}
      <Field label={t("public.listenAll")}>
        {st.listen && <span className="truncate font-mono text-xs text-ink-3 select-text">{st.listen}</span>}
        <Switch on={!!st.listenAll} onChange={(all) => void apply(() => api.publicSet({ origin: "", listenAll: all }))} label={t("public.listenAll")} disabled={working || via} />
      </Field>
      <Field label={t("public.tunnelTitle")} onClick={() => setTunnelOpen((v) => !v)} open={tunnelOpen}>
        {tunnelState}
      </Field>
      <Unfold open={tunnelOpen} bleed>
        {cfActive ? (
          <>
            {st.origin && (
              <Field label={t("public.address")}>
                <span className="truncate font-mono text-xs select-text">{st.origin}</span>
                <CopyKey text={st.origin} />
              </Field>
            )}
            <SureFoot label={t("public.removeTunnel")} sure={t("public.confirmRemoveTunnel")} run={() => void apply(api.publicOff)} disabled={via} />
          </>
        ) : cfFlow ? (
          <>
            {f.steps.map((step) => (
              <div key={step.key}>
                <StepRow step={step} />
                {step.key === "login" && f.link && (
                  <div className="flex items-center justify-end gap-1.5 px-2 pb-1">
                    <CopyKey text={f.link} />
                    {inApp() ? (
                      <button type="button" onClick={() => ask("open", f.link!)} className={KEY}>
                        <ExternalLink size={14} />
                        {t("public.openBrowser")}
                      </button>
                    ) : (
                      <a href={f.link} target="_blank" rel="noreferrer" className={KEY}>
                        <ExternalLink size={14} />
                        {t("public.openBrowser")}
                      </a>
                    )}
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
                      className="no-ring h-8 min-w-0 flex-1 rounded-md g-field px-2 font-mono text-sm text-ink select-text placeholder:text-ink-4"
                    />
                    {f.domain && <span className="shrink-0 font-mono text-xs text-ink-3">.{f.domain}</span>}
                    <button type="submit" disabled={working} className={KEY}>
                      {t("welcome.next")}
                    </button>
                  </form>
                )}
              </div>
            ))}
            {!f.running && !f.done && (
              <div className="flex justify-end px-2 pt-1">
                <button type="button" disabled={working} onClick={() => void apply(api.publicRetry)} className={KEY}>
                  {t("public.retry")}
                </button>
              </div>
            )}
          </>
        ) : (
          <div className="flex justify-end px-2 pt-1">
            <button type="button" disabled={working} onClick={() => void apply(() => api.publicStart({ method: "cloudflare" }))} className={KEY}>
              {t("public.startTunnel")}
            </button>
          </div>
        )}
      </Unfold>
      {(error || passkey.error) && (
        <p role="alert" className="m-0 px-2.5 pt-1 text-xs text-err">
          {error || passkey.error}
        </p>
      )}
    </>
  );
}
