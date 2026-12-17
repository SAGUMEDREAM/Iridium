// Server-driven onboarding (kumo, 2026-12-07 & 2026-12-17): newly created logins (via local/LAN
// browser, desktop app, or public invite) walk through up to two clean pages over the window:
//  1. Passkey (only when public origin is on and this browser/app can bind one)
//  2. GitHub (when not yet bound)
// Pages slide in (g-page); StepLine at the foot marks progress. No explanatory prose under titles.
import { Check, KeyRound, LoaderCircle } from "lucide-react";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { api, queryClient } from "./api/client";
import { useQuery } from "./api/query";
import type { GitHubList, Me } from "./api/types.gen";
import { Choice, StepLine, type ChoiceKey } from "./choice";
import { useMe } from "./data";
import { githubQ, GitHubMark, useGitHubBind } from "./github";
import { t, useLang } from "./i18n";
import { inApp } from "./irapp";
import { motion } from "./motion";
import { usePasskeyFlow } from "./passkeyflow";
import { cn, CopyKey } from "./ui";

type Step = "passkey" | "github";

/** gone: it has faded out (the mount takes it away). */
export default function Welcome({ gone }: { gone: () => void }) {
  useLang();
  const me = useMe().data;
  const gh = useQuery<GitHubList>(githubQ);

  // Steps are locked once initial data is known so nothing shifts.
  const [steps, setSteps] = useState<Step[] | null>(null);
  const [at, setAt] = useState(0);
  const [leaving, setLeaving] = useState(false);

  const complete = useCallback((immediate: boolean) => {
    setLeaving((prev) => {
      if (prev) return prev;
      queryClient.setQueryData<Me | undefined>(["me"], (cur) => (cur ? { ...cur, welcome: false } : cur));
      void api.finishWelcome().catch(() => {});
      if (immediate) gone();
      else setTimeout(gone, motion.fade() + 50);
      return true;
    });
  }, [gone]);

  useEffect(() => {
    if (steps !== null || !me || gh.isPending) return;
    const s: Step[] = [];
    if (me.canBindPasskey && (inApp() || window.PublicKeyCredential)) s.push("passkey");
    if (!gh.data?.bindings.some((b) => b.member === me.id)) s.push("github");
    setSteps(s);
    if (s.length === 0) complete(true);
  }, [steps, me, gh.isPending, gh.data, complete]);

  if (!me || !steps || steps.length === 0) return null;
  const next = () => (at + 1 < steps.length ? setAt(at + 1) : complete(false));
  const step = steps[at];

  return (
    <div
      role="dialog"
      aria-modal
      aria-label={t("welcome.title")}
      className={cn("fixed inset-0 z-[60] flex flex-col bg-paper text-ink transition-opacity duration-(--dur-3)", leaving && "pointer-events-none opacity-0")}
    >
      <div className="no-bar flex min-h-0 flex-1 items-center justify-center overflow-y-auto px-6 py-10">
        {step && (
          <div key={step} className="g-page flex w-full max-w-96 flex-col items-center text-center">
            {step === "passkey" && <PasskeyPage login={me.login || me.id} next={next} />}
            {step === "github" && <GitHubPage next={next} />}
          </div>
        )}
      </div>
      {steps.length > 1 && (
        <div className="flex shrink-0 justify-center pb-[max(2rem,env(safe-area-inset-bottom))]">
          <StepLine n={steps.length} at={at} />
        </div>
      )}
    </div>
  );
}

/** A page's head: its mark on a lifted card, its title, and an optional action hint (iOS menu path). */
function Head({ mark, title, line }: { mark: ReactNode; title: string; line?: string }) {
  return (
    <>
      <div className="g-picked mb-7 grid size-16 place-items-center rounded-2xl text-ink">{mark}</div>
      <h1 className="m-0 text-[20px] font-semibold tracking-tight">{title}</h1>
      {line && <p className="m-0 mt-2 text-md text-ink-3">{line}</p>}
    </>
  );
}

/** The keys at a page's foot: 跳过 and its action (or 继续 alone once it is done); `also`, a second
 *  way, in small words under them. */
function Keys({ go, also, next, done }: { go?: ChoiceKey; also?: ReactNode; next: () => void; done?: boolean }) {
  return (
    <div className="mt-5 flex w-full flex-col items-center gap-3">
      {done ? <Choice go={{ children: t("welcome.next"), onClick: next }} /> : <Choice no={{ children: t("welcome.skip"), onClick: next }} go={go} />}
      {!done && also}
    </div>
  );
}

/** What a page says under its keys: done, or what went wrong; its height kept either way. */
function Said({ ok, err, wait }: { ok?: string; err?: string; wait?: string }) {
  return (
    <p className={cn("m-0 mt-4 flex min-h-5 items-center justify-center gap-1.5 text-sm", err ? "text-err" : ok ? "text-ink-2" : "text-ink-3")}>
      {ok ? <Check size={15} className="text-run" /> : !err && wait && <LoaderCircle size={13} className="animate-spin" />}
      {ok || err || wait}
    </p>
  );
}

function PasskeyPage({ login, next }: { login: string; next: () => void }) {
  const [done, setDone] = useState(false);
  const flow = usePasskeyFlow(login, () => setDone(true));
  return (
    <>
      <Head mark={<KeyRound size={30} strokeWidth={1.6} />} title={t("welcome.passkey")} />
      <Said ok={done ? t("passkey.bound") : undefined} err={done ? "" : flow.error} wait={flow.waiting ? t("passkey.wait") : undefined} />
      <Keys
        next={next}
        done={done}
        go={{ children: t(flow.waiting ? "passkey.reopen" : "welcome.passkeyKey"), onClick: () => void flow.bind(), busy: flow.busy }}
      />
    </>
  );
}

function GitHubPage({ next }: { next: () => void }) {
  const [done, setDone] = useState(false);
  const [paste, setPaste] = useState(false);
  const [token, setToken] = useState("");
  const g = useGitHubBind(() => setDone(true));
  return (
    <>
      <Head mark={<GitHubMark size={30} />} title={t("welcome.github")} />
      {g.flow && !done ? (
        <div className="mt-6 flex items-center gap-2">
          <code className="font-mono text-2xl font-semibold tracking-widest select-all">{g.flow.code}</code>
          <CopyKey text={g.flow.code} />
        </div>
      ) : paste && !done ? (
        <form
          className="mt-6 w-full"
          onSubmit={(e) => {
            e.preventDefault();
            g.put(token);
          }}
        >
          <input
            type="password"
            autoComplete="off"
            value={token}
            placeholder={t("github.token")}
            aria-label={t("github.token")}
            onChange={(e) => setToken(e.target.value)}
            className="no-ring h-11 w-full rounded-xl g-field px-3.5 font-mono text-sm select-text"
          />
        </form>
      ) : null}
      <Said ok={done ? t("welcome.githubDone") : undefined} err={done ? "" : g.said} wait={g.flow ? t("github.waiting") : undefined} />
      <Keys
        next={next}
        done={done}
        go={
          g.flow
            ? { children: t("welcome.githubOpen"), href: g.flow.uri, external: true, onClick: () => void navigator.clipboard?.writeText(g.flow!.code).catch(() => {}) }
            : paste
              ? { children: t("github.bindKey"), onClick: () => g.put(token), disabled: !token.trim(), busy: g.busy }
              : { children: t("welcome.githubKey"), onClick: g.begin, busy: g.busy }
        }
        also={
          !g.flow &&
          !paste && (
            <button type="button" onClick={() => (setPaste(true), g.clear())} className="g-press rounded-md px-2 py-1 text-sm text-ink-3 hover:text-ink-2">
              {t("github.usePaste")}
            </button>
          )
        }
      />
    </>
  );
}
