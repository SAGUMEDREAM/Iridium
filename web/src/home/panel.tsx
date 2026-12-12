// A home block's panel (kumo, 2026-12-07): the file browser's window (file-window.tsx), a search
// line at its top, all of the block under it, scrolling. Its data is the block's, there before it
// opens (the home page drew from it).
import { useState, type ReactNode } from "react";
import { useQuery } from "../api/query";
import { agentsQ, useApps, useMachines, useUpdate, isComputer } from "../data";
import { t, useLang, type Lang } from "../i18n";
import { QuotaDetail } from "../chat/meters";
import { quotaRead, useQuota } from "../quota";
import { openChat, openSettings, needTab } from "../route";
import { PublicLine } from "../publicaccess";
import { agentName, Avatar, cn, Logo, PHONE, useMedia } from "../ui";
import { MachineFace } from "../machines";
import { useChangelog, useRunning } from "./data";
import { LogLines, RunRow } from "./home";

export type Kind = "run" | "status" | "quota" | "log";

const NAME = { run: "home.running", status: "home.status", quota: "home.quota", log: "home.changelog" } as const;

/** A row of a panel: pressed, where it leads. */
const ROW = "g-press flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:g-picked";
const HEAD = "mt-3 mb-1 flex items-center justify-between px-2 text-xs text-ink-3 first:mt-0";

export function HomePanel({ kind, done }: { kind: Kind; done: () => void }) {
  const ui = useLang();
  const phone = useMedia(PHONE);
  const [q, setQ] = useState("");
  const has = (...s: (string | undefined)[]) => !q.trim() || s.join(" ").toLowerCase().includes(q.trim().toLowerCase());
  // The history (kumo, 2026-12-08): no search, no language keys; the page's language, large.
  if (kind === "log")
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        <div className={cn("px-6 pt-4 pb-1 text-lg font-semibold", phone && "pr-13")}>{t("home.history")}</div>
        <div className="no-bar min-h-0 flex-1 overflow-y-auto px-6 pb-8">
          <Logs lang={ui} />
        </div>
      </div>
    );
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className={cn("flex items-center gap-2 px-4 pt-3.5 pb-2", phone && "pr-13")}>
        <span className="min-w-0 flex-1 truncate font-semibold">{t(NAME[kind])}</span>
      </div>
      <input aria-label={t("home.search")} value={q} onChange={(e) => setQ(e.target.value)} className="no-ring mx-4 mb-2 h-8 rounded-lg g-field px-3 text-sm outline-none" />
      <div className="no-bar min-h-0 flex-1 overflow-y-auto px-2 pb-4">
        {kind === "run" && <Runs has={has} done={done} />}
        {kind === "status" && <Status has={has} done={done} />}
        {kind === "quota" && <Quotas has={has} />}
      </div>
    </div>
  );
}

type Has = (...s: (string | undefined)[]) => boolean;

function Runs({ has, done }: { has: Has; done: () => void }) {
  const rows = useRunning().filter((r) => has(r.s?.name, r.s?.agent, r.channel?.name, r.channel?.title, r.s?.last?.text, r.need?.name, r.need?.asker));
  return rows.length ? (
    <>
      {rows.map((r) => (
        <button key={r.need?.id ?? r.s?.id} type="button" className={ROW} onClick={() => (done(), r.channel ? openChat(r.channel.id) : r.s ? openChat(r.s.id) : r.need && openSettings(needTab(r.need.kind)))}>
          <RunRow r={r} />
        </button>
      ))}
    </>
  ) : (
    <None />
  );
}

function Status({ has, done }: { has: Has; done: () => void }) {
  const d = useApps().data;
  const machines = useMachines(true).filter((m) => has(m.name, m.os));
  const logins = (d?.logins ?? []).filter((l) => (l.approvedAt ?? 1) > 0 && has(l.name));
  const apps = (d?.apps ?? []).filter((a) => !a.web && !a.host && !isComputer(a) && !a.far && has(a.name));
  const agents = (useQuery(agentsQ).data ?? []).filter((a) => has(a.name, a.agent));
  const up = useUpdate().data;
  const go = (tab: Parameters<typeof openSettings>[0]) => () => (done(), openSettings(tab));
  const section = (name: string, rows: ReactNode[]) => rows.length > 0 && (
    <>
      <div className={HEAD}>{name}</div>
      {rows}
    </>
  );
  return (
    <>
      {section(t("home.stat.computers"), machines.map((m) => (
        <button key={m.id || "ir"} type="button" className={ROW} onClick={go("computers")}>
          <MachineFace m={m} size={18} />
          <span className="min-w-0 flex-1 truncate">{m.id ? m.name : "Iridium"}</span>
          <span className="shrink-0 text-xs text-ink-3">{m.online || !m.id ? t("home.isOnline") : t("home.isOffline")}</span>
        </button>
      )))}
      {section(t("home.stat.logins"), logins.map((l) => (
        <button key={`${l.app}/${l.id}`} type="button" className={ROW} onClick={go("members")}>
          <Avatar src={l.avatar} name={l.name} size={18} />
          <span className="min-w-0 flex-1 truncate">{l.name}</span>
          <span className="shrink-0 text-xs text-ink-3">{[l.passkeys ? `Passkey ${l.passkeys}` : "", l.online ? t("home.isOnline") : ""].filter(Boolean).join("  ")}</span>
        </button>
      )))}
      {section(t("home.stat.apps"), apps.map((a) => (
        <button key={a.id} type="button" className={ROW} onClick={go("apps")}>
          <Avatar src={a.avatar} name={a.name} size={18} />
          <span className="min-w-0 flex-1 truncate">{a.name}</span>
          <span className="shrink-0 text-xs text-ink-3">{a.online ? t("home.isOnline") : ""}</span>
        </button>
      )))}
      {section("Agent", agents.map((a) => (
        <button key={a.agent} type="button" className={ROW} onClick={go("agents")}>
          <Logo agent={a.agent} size={18} />
          <span className="min-w-0 flex-1 truncate">{a.name || agentName(a.agent)}</span>
          <span className="shrink-0 text-xs text-ink-3">{a.missing ? t("home.notInstalled") : t("home.installed")}</span>
        </button>
      )))}
      {has(t("home.stat.public"), t("home.stat.version")) && (
        <>
          <div className={HEAD}>{t("home.access")}</div>
          <div className={cn(ROW, "hover:bg-transparent")}>
            <span className="min-w-0 flex-1">{t("home.stat.public")}</span>
            <span className="flex min-w-0 items-center gap-2 text-xs text-ink-3">
              <PublicLine />
            </span>
          </div>
          <div className={cn(ROW, "hover:bg-transparent")}>
            <span className="min-w-0 flex-1">{t("home.stat.version")}</span>
            <span className="shrink-0 text-xs text-ink-3 tabular-nums">{[up?.current, up?.available && up.latest ? `→ ${up.latest}` : ""].filter(Boolean).join(" ")}</span>
          </div>
        </>
      )}
    </>
  );
}

function Quotas({ has }: { has: Has }) {
  const qs = quotaRead(useQuota()).filter((q) => has(agentName(q.agent), q.account, q.plan));
  return qs.length ? (
    <>
      {qs.map((q) => (
        <div key={`${q.agent}:${q.account ?? ""}`} className="mb-3 px-2">
          <div className={cn(HEAD, "px-0")}>
            <span className="flex items-center gap-1.5">
              <Logo agent={q.agent} size={14} />
              {[agentName(q.agent), q.account].filter(Boolean).join("  ")}
            </span>
          </div>
          <QuotaDetail q={q} windows={q.windows} live />
        </div>
      ))}
    </>
  ) : (
    <None />
  );
}

/** Every version, the latest first: its number a heading, its changes a calm list under it. */
function Logs({ lang }: { lang: Lang }) {
  const all = useChangelog();
  return all.length ? (
    <>
      {all.map((r) => (
        <section key={r.version} className="mt-7 first:mt-4">
          <h3 className="m-0 mb-3 text-md font-semibold tabular-nums">{r.version}</h3>
          <LogLines r={r} l={lang} big />
        </section>
      ))}
    </>
  ) : (
    <None />
  );
}

function None() {
  return <p className="m-0 px-2 py-6 text-center text-sm text-ink-3">{t("home.nothing")}</p>;
}
