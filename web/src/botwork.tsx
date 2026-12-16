// A task belongs to one message. Settings can also grant access without a message.
import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { useQueryClient } from "@tanstack/react-query";
import { Check, Monitor, ShieldCheck } from "lucide-react";
import { createContext, useContext, useState, type ReactNode } from "react";
import { get, queryClient, write } from "./api/client";
import { useQuery } from "./api/query";
import { Choice } from "./choice";
import { Choose } from "./choose";
import { adminBash, useMe } from "./data";
import { FileWindow } from "./file-window";
import { t } from "./i18n";
import { Block, Field, FIELD_LINE, KEY, Unfold } from "./rows";
import { errText, toast } from "./toast";
import { cn, MENU_ITEM, useSure } from "./ui";

const levels = ["read", "write", "shell"] as const;
type Access = typeof levels[number];
const accessName = (a: Access) => t(a === "shell" ? "bot.shell" : a === "write" ? "bot.write" : "bot.read");
type Grant = {
  access: Access;
  id: string; bot: string; by: string; target: string; created: string;
  channel_id?: string; message_id?: string; permanent?: boolean; expires?: string; ended?: string;
};
type Panel = { bots: { id: string; name: string }[]; targets: string[]; grants: Grant[] };
const base = "/v1/internal/bot-work";
const key = ["bot-work"];
const panelQ = (who: string, channel = "") => ({
  queryKey: [...key, who, channel],
  queryFn: () => get<Panel>(base + "?options" + (channel ? "&channel_id=" + encodeURIComponent(channel) : "")),
  staleTime: 5000,
  refetchOnWindowFocus: true,
});
export const botWorkAhead = (who: string) => void queryClient.prefetchQuery(panelQ(who));
const active = (g: Grant) => !g.ended && (!g.expires || Date.parse(g.expires) > Date.now());
const failed = (e: unknown) => toast(errText(e), { error: true });

function GrantRow({ grant, panel }: { grant: Grant; panel: Panel }) {
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const sure = useSure(() => {
    setBusy(true);
    void write("DELETE", base + "/" + encodeURIComponent(grant.id))
      .then(() => qc.invalidateQueries({ queryKey: key })).catch(failed).finally(() => setBusy(false));
  });
  const bot = panel.bots.find((b) => b.id === grant.bot);
  return (
    <div className="flex min-h-12 items-center gap-2 px-2.5 py-1">
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm" title={grant.target}>{grant.target}</div>
        <div className="flex min-w-0 gap-2 text-xs text-ink-3">
          <span className="truncate">{bot?.name ?? grant.bot}</span>
          <span>{accessName(grant.access)}</span>
          <span>{grant.permanent ? t("bot.permanent") : "#" + grant.message_id}</span>
          {grant.ended ? <span>{new Date(grant.ended).toLocaleString()}</span> : grant.expires && <span>{t("bot.until", { time: new Date(grant.expires).toLocaleTimeString() })}</span>}
        </div>
      </div>
      {active(grant) && <button type="button" disabled={busy} className={cn(KEY, sure.armed && "text-err")} onBlur={sure.disarm} onClick={sure.press}>
        {t(sure.armed ? "bot.revokeSure" : "term.revoke")}
      </button>}
    </div>
  );
}

function GrantForm({ panel, channel, seq, close }: { panel: Panel; channel?: string; seq?: number; close: () => void }) {
  const qc = useQueryClient();
  const [draft, setDraft] = useState<{ bot: string; access: Access; selection: string[] }>();
  const [busy, setBusy] = useState(false);
  const bot = panel.bots.find((b) => b.id === draft?.bot) ?? panel.bots[0];
  const current = draft?.bot === bot?.id ? draft : undefined;
  const access = current?.access ?? "read";
  const selection = current?.selection ?? [];
  const already = (target: string) => panel.grants.some((g) => active(g) && g.bot === bot?.id && g.target === target && (channel ? g.message_id === String(seq) : g.permanent));
  const targets = panel.targets.filter((v) => selection.includes(v) && !already(v));
  async function submit() {
    if (!bot || busy || !targets.length) return;
    setBusy(true);
    // Each target is independently revocable. Keep failed selections for retry.
    const results = await Promise.allSettled(targets.map((target) => write("POST", base, {
      bot: bot.id, target, access, ...(channel ? { channel_id: channel, message_id: String(seq) } : { permanent: true }),
    })));
    const fail = results.find((r) => r.status === "rejected");
    setDraft({ bot: bot.id, access, selection: targets.filter((_, i) => results[i].status === "rejected") });
    await qc.invalidateQueries({ queryKey: key });
    setBusy(false);
    if (fail) failed(fail.reason);
    else close();
  }
  if (!bot) return <p className="px-2.5 text-sm text-ink-3">{t(channel ? "bot.noChannel" : "bot.noLogin")}</p>;
  return (
    <>
      <Field label={t("settings.apps")}>
        <Choose value={bot.id} label={t("settings.apps")} disabled={busy} onChange={(id) => setDraft({ bot: id, access: "read", selection: [] })}
          options={panel.bots.map((b) => ({ value: b.id, label: b.name, hint: b.id.split("/").at(-1) }))} />
      </Field>
      <div className="mx-2.5 mt-2 flex flex-wrap gap-1" role="group" aria-label={t("bot.access")}>
        {levels.map((level) => (
          <button type="button" key={level} disabled={busy} aria-pressed={access === level}
            className={cn(KEY, access === level && "g-picked text-ink")}
            onClick={() => setDraft({ bot: bot.id, access: level, selection })}>
            {access === level && <Check size={14} />}{accessName(level)}
          </button>
        ))}
      </div>
      {access === "shell" && <p className="mx-2.5 mt-2 text-xs text-err">{t("bot.shellHint")}</p>}
      <p className="mx-2.5 mt-2 mb-1 text-xs text-ink-3">{t(channel ? "bot.taskHint" : "bot.longHint")}</p>
      {panel.targets.map((target) => {
        const granted = already(target);
        const on = granted || targets.includes(target);
        return (
          <button className={cn(FIELD_LINE, "w-full text-sm")} type="button" key={target} disabled={busy || granted} aria-pressed={on}
            onClick={() => setDraft({ bot: bot.id, access, selection: on ? targets.filter((v) => v !== target) : [...targets, target] })}>
            <Monitor size={16} className="shrink-0 text-ink-3" />
            <span className="min-w-0 flex-1 break-all">{target}</span>
            {granted && <span className="text-xs text-ink-3">{t("bot.granted")}</span>}
            {on && <Check size={16} className="shrink-0 text-run" />}
          </button>
        );
      })}
      <Choice className="mt-3" no={{ children: t("on.cancel"), onClick: close, disabled: busy }}
        go={{ children: t(channel ? "bot.confirm" : "bot.allowLong"), busy, disabled: !targets.length, onClick: () => void submit() }} />
    </>
  );
}

export function BotSettings({ app, who }: { app: string; who: string }) {
  const { data, error } = useQuery({ ...panelQ(who), refetchInterval: 15000 });
  const [adding, add] = useState(false);
  const [history, show] = useState(false);
  if (!data) return <Block title={t("bot.access")}>{error ? errText(error) : t("msg.loading")}</Block>;
  const bots = data.bots.filter((b) => b.id.split("/")[1] === app);
  const grants = data.grants.filter((g) => g.bot.split("/")[1] === app);
  const current = grants.filter(active);
  const past = grants.filter((g) => !active(g));
  return (
    <Block title={t("bot.access")}>
      <Field label={t("bot.tasks")}>{current.filter((g) => !g.permanent).length}</Field>
      {current.map((g) => <GrantRow grant={g} panel={data} key={g.id} />)}
      <Field label={t("bot.allowLong")} onClick={() => add(!adding)} open={adding}>{current.filter((g) => g.permanent).length}</Field>
      <Unfold open={adding}><GrantForm panel={{ ...data, bots }} close={() => add(false)} /></Unfold>
      {!!past.length && <>
        <Field label={t("bot.history")} onClick={() => show(!history)} open={history}>{past.length}</Field>
        <Unfold open={history}>{past.map((g) => <GrantRow grant={g} panel={data} key={g.id} />)}</Unfold>
      </>}
    </Block>
  );
}

const Work = createContext<{ open: (n: number) => void; granted: Set<number> } | null>(null);
export function ChannelWork({ channel, children }: { channel: string; children: ReactNode }) {
  const me = useMe().data;
  const [seq, set] = useState<number>();
  const enabled = !!channel && adminBash(me);
  const { data, error, refetch } = useQuery({ ...panelQ(me?.id ?? "", channel), enabled, refetchInterval: (q) => enabled && (seq || q.state.data?.grants.some(active)) ? 15000 : false });
  if (!enabled) return children;
  const grants = data?.grants.filter(active) ?? [];
  const close = () => set(undefined);
  const open = (n: number) => {
    if (data && !error) {
      set(n);
      return;
    }
    void refetch().then(({ data, error }) => {
      if (error) failed(error);
      else if (data) set(n);
    });
  };
  return (
    <Work.Provider value={{ open, granted: new Set(grants.map((g) => Number(g.message_id))) }}>
      {children}
      <Dialog.Root open={!!seq} onOpenChange={(o) => !o && close()}>
        <FileWindow size="fit">
          <div className="min-h-0 overflow-y-auto p-5">
            <Dialog.Title className="mx-2.5 mt-0 mb-3 text-lg font-semibold">{t("bot.authorize")} <span className="text-ink-3">#{seq}</span></Dialog.Title>
            {data && <>
              {grants.filter((g) => g.message_id === String(seq)).map((g) => <GrantRow key={g.id} grant={g} panel={data} />)}
              <GrantForm key={seq} panel={data} channel={channel} seq={seq} close={close} />
            </>}
          </div>
        </FileWindow>
      </Dialog.Root>
    </Work.Provider>
  );
}

export function BotMenuItem({ seq }: { seq: number }) {
  const work = useContext(Work);
  return work && <Menu.Item className={MENU_ITEM} onClick={() => work.open(seq)}>
    <ShieldCheck size={15} className="text-ink-2" />{t("bot.authorize")}
  </Menu.Item>;
}

export function BotBadge({ seq }: { seq: number }) {
  const work = useContext(Work);
  return work?.granted.has(seq) ? <div className="flex justify-end">
    <button type="button" className={cn(KEY, "gap-1 text-xs text-run")} onClick={() => work.open(seq)}>
      <ShieldCheck size={13} />{t("bot.granted")}
    </button>
  </div> : null;
}
