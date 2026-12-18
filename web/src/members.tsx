// 成员 (kumo #733, #736, #752, #755, #760, #766, #772, #897, #930, #971, #974, #994, #1008, #1022):
// one card a member, collapsed by default and unfolding downward on press: 设为管理员, then
// Harness and groups as chips. Both 本机 and Link peers use pure per-person cards with no ceiling
// or wildcard rule cards; Link wire scope auto-syncs on the server as the union of granted members.
import { useQueryClient } from "@tanstack/react-query";
import { useQuery } from "./api/query";
import { useId, useState, type ReactNode } from "react";
import { ChevronRight, Link2, ShieldCheck } from "lucide-react";
import { api } from "./api/client";
import type { Agent, Login, MachineAccess, MachineMember, RunHolder, ServerLink } from "./api/types.gen";
import { useAgents, useApps, useMe, isMaster } from "./data";
import { MainKey, SecondKey } from "./card";
import { GroupChip, GroupMark, useShownGroups, useAccessWrite, type Shown } from "./guest";
import { t } from "./i18n";
import { accessQ, isPersonLogin } from "./machineroster";
import { Unfold } from "./rows";
import { AGENTS, agentName, Avatar, cn, Logo, PeerFace, ServerFace, Switch, useSure } from "./ui";
import { useBinds } from "./who";

const ALL = "*";

/** A member's row as the page edits it (api.MachineGrant with its Harness). */
export type Row = { admin: boolean; all: boolean; guilds: number[]; harness: string[]; shareLink: boolean };

export const rowOf = (m?: MachineMember): Row | undefined =>
  m && { admin: m.admin, all: !!m.all, guilds: m.guilds ?? [], harness: m.harness ?? [], shareLink: !!m.shareLink };

/** Master has every right; an unconfigured login with no host row has no Harness or group grant. */
const MASTER: Row = { admin: true, all: true, guilds: [], harness: [ALL], shareLink: true };
const HOST_DEFAULT: Row = { admin: false, all: false, guilds: [], harness: [], shareLink: false };
const EMPTY_LINK_DEFAULT: Row = { admin: false, all: false, guilds: [], harness: [], shareLink: false };

const uses = (h: string[], k: string) => h.includes(ALL) || h.includes(k);

type Kind = "person" | "peer" | "actor";

/** Live execution badge for a running Bot, channel script, or cron trigger (kumo #1006, #1008). */
export function RunPill({ holder, showChannel }: { holder?: RunHolder | null; showChannel?: boolean }) {
  if (!holder) return null;
  return (
    <span data-run-holder={holder.who} className="inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full pr-2.5 pl-2 text-[11.5px] font-medium" style={{ color: "color-mix(in oklch, var(--run) 82%, var(--ink))", background: "color-mix(in oklch, var(--run) 13%, transparent)", boxShadow: "inset 0 0 0 0.5px color-mix(in oklch, var(--run) 38%, transparent)" }}>
      <span className="size-1.5 shrink-0 g-breathe rounded-full bg-run" aria-hidden />
      <span>{t("actors.running")}</span>
      <span className="opacity-45" aria-hidden>·</span>
      <Avatar src={holder.avatar} name={holder.name} size={15} pattern={holder.who} />
      <span className="max-w-28 truncate">{holder.name}</span>
      {showChannel && holder.channel && <span className="max-w-28 truncate text-ink-3">#{holder.channel}</span>}
    </span>
  );
}

/** The bound sets: each login here with the logins there bound to it, as this node sees them. */
function useBoundSets() {
  const binds = useBinds();
  const sets = new Map<string, string[]>();
  for (const b of binds) {
    if (b.state !== "bound") continue;
    const s = sets.get(b.here) ?? [b.here];
    if (!s.includes(b.there)) s.push(b.there);
    sets.set(b.here, s);
  }
  return [...sets.values()];
}

const HUES = ["var(--tag-blue)", "var(--tag-purple)", "var(--tag-orange)", "var(--tag-green)", "var(--tag-red)", "var(--tag-yellow)"];

/** 已绑定 N: the accounts bound together, one colour a set (kumo #752, #760); pressed, the next of
 *  them shines where it is listed. */
export function BindTag({ who }: { who: string }) {
  const sets = useBoundSets();
  const i = sets.findIndex((s) => s.includes(who));
  if (i < 0) return null;
  const set = sets[i]!;
  const next = set[(set.indexOf(who) + 1) % set.length]!;
  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        const el = document.querySelector<HTMLElement>(`[data-member="${CSS.escape(next)}"]`);
        if (!el) return;
        el.scrollIntoView({ block: "nearest", behavior: "smooth" });
        el.style.setProperty("--flash", HUES[i % HUES.length]!);
        el.classList.remove("member-flash");
        void el.offsetWidth;
        el.classList.add("member-flash");
      }}
      className="g-press flex h-5 shrink-0 items-center gap-1 rounded-full pr-2 pl-1.5 text-[11px] font-medium"
      style={{ color: HUES[i % HUES.length], background: `color-mix(in oklch, ${HUES[i % HUES.length]} 11%, transparent)`, boxShadow: `inset 0 0 0 0.5px color-mix(in oklch, ${HUES[i % HUES.length]} 38%, transparent)` }}
    >
      <Link2 size={11} strokeWidth={2.4} />
      {t("members.bound", { n: set.length })}
    </button>
  );
}

/** The Master's crown: gold, its points round (kumo #752). */
function Crown() {
  const id = useId();
  return (
    <svg viewBox="0 0 20 15" width={19} height={14} aria-hidden className="pointer-events-none absolute -top-[9px] left-1/2 -translate-x-1/2 -rotate-[9deg] drop-shadow-[0_1px_1px_oklch(0.45_0.08_75/0.35)]">
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="oklch(0.92 0.11 90)" />
          <stop offset=".55" stopColor="oklch(0.83 0.14 80)" />
          <stop offset="1" stopColor="oklch(0.72 0.13 70)" />
        </linearGradient>
      </defs>
      <g fill={`url(#${id})`} stroke="oklch(0.62 0.11 75)" strokeWidth=".55" strokeLinejoin="round">
        <path d="M3.2 6.2 6.9 9 10 4.6 13.1 9l3.7-2.8-1.2 6.1a1.1 1.1 0 0 1-1.1.9H5.5a1.1 1.1 0 0 1-1.1-.9Z" />
        <circle cx="3" cy="5.4" r="1.45" />
        <circle cx="10" cy="3.3" r="1.6" />
        <circle cx="17" cy="5.4" r="1.45" />
      </g>
      <path d="M5.3 12h9.4" stroke="oklch(1 0 0/.55)" strokeWidth=".7" strokeLinecap="round" />
    </svg>
  );
}

/** A member's face: the Master's crowned, 管理员 a small shield at its lower right. */
function Face({ face, master, admin }: { face: ReactNode; master?: boolean; admin?: boolean }) {
  return (
    <span className="relative grid shrink-0 place-items-center">
      {face}
      {master ? (
        <Crown />
      ) : (
        admin && (
          <span className="absolute -right-[3px] -bottom-[2px] grid size-[15px] place-items-center rounded-full bg-ink text-paper shadow-[0_0_0_1.5px_var(--paper)]" aria-label={t("members.adminTag")}>
            <ShieldCheck size={9} strokeWidth={2.8} />
          </span>
        )
      )}
    </span>
  );
}

/** A chip of a kind: its mark, its name; not picked, the mark grey (waking on hover). */
export function KindChip({ kind, on, onClick, disabled }: { kind: string; on: boolean; onClick?: () => void; disabled?: boolean }) {
  return (
    <GroupChip
      on={on}
      {...(onClick ? { onClick } : {})}
      {...(disabled ? { disabled } : {})}
      face={
        <span className={cn("grid transition-[filter,opacity] duration-(--dur-2)", !on && "opacity-55 grayscale group-enabled:group-hover:opacity-90 group-enabled:group-hover:grayscale-0")}>
          {kind === ALL ? null : <Logo agent={kind as Agent} size={14} />}
        </span>
      }
      name={kind === ALL ? t("members.all") : agentName(kind as Agent)}
    />
  );
}

/** The chips of a list with 全部: kinds or groups. */
export function Chips<T extends string | number>({ label, options, all, picked, set, chip }: { label: string; options: T[]; all: boolean; picked: T[]; set?: (all: boolean, picked: T[]) => void; chip: (x: T | typeof ALL, on: boolean, onClick?: () => void) => ReactNode }) {
  const every = all || (options.length > 0 && options.every((x) => picked.includes(x)));
  const toggle = (x: T) => set?.(false, every ? options.filter((y) => y !== x) : picked.includes(x) ? picked.filter((y) => y !== x) : [...picked, x]);
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1.5">
      {chip(ALL, every, set && (() => set(!every, [])))}
      {options.map((x) => chip(x, every || picked.includes(x), set && (() => toggle(x))))}
    </div>
  );
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="pt-2">
      <div className="mb-1.5 text-[11px] leading-4 font-medium tracking-[0.02em] text-ink-3">{title}</div>
      {children}
    </div>
  );
}

function SwitchLine({ icon, label, on, set }: { icon: ReactNode; label: string; on: boolean; set?: (on: boolean) => void }) {
  return (
    <div className="flex h-9 items-center gap-2.5">
      <span className="grid w-4 place-items-center text-ink-3">{icon}</span>
      <span className="min-w-0 flex-1 truncate text-sm">{label}</span>
      <Switch label={label} on={on} onChange={(v) => set?.(v)} disabled={!set} />
    </div>
  );
}

/** What a card says folded: 管理员, the kinds' marks, its groups; 默认 where it has no row. */
export function Summary({ row, kinds, groups, deflt, lead, showAdmin }: { row: Row; kinds: string[]; groups: number; deflt?: boolean; lead?: ReactNode; showAdmin?: boolean }) {
  const used = row.harness.includes(ALL) ? kinds : kinds.filter((k) => row.harness.includes(k));
  const parts: ReactNode[] = [];
  if (lead) parts.push(lead);
  else if (showAdmin && row.admin) parts.push(t("members.adminTag"));
  parts.push(
    used.length ? (
      <span className="flex items-center gap-[3px]">
        {used.map((k) => (
          <Logo key={k} agent={k as Agent} size={13} />
        ))}
      </span>
    ) : (
      t("members.noHarness")
    ),
  );
  const gCount = groups > 0 ? Math.min(row.guilds.length, groups) : row.guilds.length;
  parts.push(row.all ? t("members.allGroups") : gCount > 0 ? t("members.groupCount", { n: gCount }) : t("members.noGroups"));
  if (deflt) parts.push(t("members.default"));
  return (
    <span className="no-bar flex h-[18px] items-center gap-2 overflow-x-auto text-[11.5px] whitespace-nowrap text-ink-3">
      {parts.map((p, i) => (
        <span key={i} className="flex shrink-0 items-center">
          {p}
        </span>
      ))}
    </span>
  );
}

/** A card that folds open where its head is pressed (collapsed by default). */
export function FoldCard({
  who,
  head,
  children,
  defaultOpen = false,
  open: controlledOpen,
  onOpenChange,
  ariaLabel,
  faint,
  bodyClass,
  extra,
}: {
  who?: string;
  head: ReactNode;
  children: ReactNode;
  defaultOpen?: boolean;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  ariaLabel?: string;
  faint?: boolean;
  bodyClass?: string;
  extra?: Record<string, unknown>;
}) {
  const [uncontrolled, setUncontrolled] = useState(defaultOpen);
  const open = controlledOpen !== undefined ? controlledOpen : uncontrolled;
  const [shown, setShown] = useState(open);
  if (open && !shown) setShown(true);
  const toggle = () => {
    const next = !open;
    if (controlledOpen === undefined) setUncontrolled(next);
    onOpenChange?.(next);
  };
  return (
    <div data-member={who} aria-label={ariaLabel} className={cn("rounded-xl transition-[background-color,box-shadow,opacity] duration-(--dur-2) hover:g-picked", open && "g-picked", faint && "opacity-60")} {...extra}>
      <div role="button" tabIndex={0} aria-expanded={open} onClick={toggle} onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), toggle())} className="flex min-h-[52px] cursor-pointer items-center gap-2.5 px-2.5 py-[7px] select-none">
        {head}
        <svg viewBox="0 0 24 24" width={14} height={14} fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden className={cn("shrink-0 text-ink-4 transition-transform duration-(--dur-2)", open && "rotate-90")}>
          <path d="m9 6 6 6-6 6" />
        </svg>
      </div>
      <div
        onTransitionEnd={(e) => e.target === e.currentTarget && !open && setShown(false)}
        className={cn("grid transition-[grid-template-rows] duration-(--dur-2)", open ? "grid-rows-[1fr]" : "grid-rows-[0fr]")}
        inert={!open || undefined}
      >
        <div className="min-h-0 overflow-hidden">
          {shown && <div className={cn(bodyClass ?? "pr-3 pb-3 pl-[54px]", "transition-opacity duration-(--dur-2)", open ? "opacity-100" : "opacity-0")}>{children}</div>}
        </div>
      </div>
    </div>
  );
}

/** One member's card. */
export function MemberCard({
  who,
  face,
  name,
  kind,
  master,
  row,
  deflt,
  kinds,
  groups,
  write,
  reset,
  lead,
  detail,
  detailLabel,
  onRemove,
}: {
  who: string;
  face: ReactNode;
  name: ReactNode;
  kind: Kind;
  master?: boolean;
  row: Row | undefined;
  deflt: Row;
  kinds: string[];
  groups: Shown[];
  write?: (next: Row) => void;
  reset?: () => void;
  lead?: ReactNode;
  detail?: () => void;
  detailLabel?: string;
  onRemove?: () => void;
}) {
  const shown = master ? MASTER : (row ?? deflt);
  const set = master ? undefined : write;
  const put = (p: Partial<Row>) => set?.({ ...shown, ...p });
  const groupIds = groups.map((g) => g.id);
  const sureRemove = useSure(() => onRemove?.());
  return (
    <FoldCard
      who={who}
      head={
        <>
          <Face face={face} master={!!master} admin={!master && shown.admin && kind !== "actor"} />
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="truncate text-sm leading-5">{name}</span>
            <Summary row={shown} kinds={kinds} groups={groups.length} deflt={!master && !row && kind === "peer"} lead={lead} showAdmin={!master} />
          </span>
          <BindTag who={who} />
        </>
      }
    >
      <Rights kind={kind} row={shown} put={set && put} kinds={kinds} groups={groups} groupIds={groupIds} />
      <BoundList who={who} />
      {((reset && row) || detail || onRemove) && (
        <div className="mt-2.5 flex items-center justify-between gap-1.5">
          <div className="flex gap-1.5">
            {reset && row && (
              <button type="button" onClick={reset} className="g-press h-7 rounded-full px-3 text-xs text-ink-2 shadow-[inset_0_0_0_1px_var(--edge)] hover:text-ink">
                {t("members.reset")}
              </button>
            )}
            {detail && (
              <button type="button" onClick={detail} className="g-press flex h-7 items-center gap-0.5 rounded-full pr-2 pl-3 text-xs text-ink-2 shadow-[inset_0_0_0_1px_var(--edge)] hover:text-ink">
                {detailLabel ?? t("members.detail")}
                <ChevronRight size={13} />
              </button>
            )}
          </div>
          {onRemove && (
            <button type="button" onClick={sureRemove.press} onBlur={sureRemove.disarm} className={cn("g-press h-7 rounded-md px-2.5 text-xs text-err hover:bg-err/10", sureRemove.armed && "g-picked font-medium")}>
              {sureRemove.armed ? t("term.revokeSure") : t("apps.removeLogin")}
            </button>
          )}
        </div>
      )}
    </FoldCard>
  );
}

/** The accounts bound to who (kumo #862). */
function BoundList({ who }: { who: string }) {
  const sets = useBoundSets();
  const apps = useApps().data;
  const me = useMe().data;
  const binds = useBinds();
  const set = sets.find((s) => s.includes(who));
  if (!set || !me) return null;
  const nameOf = (id: string) => {
    const b = binds.find((x) => x.here === id || x.there === id);
    return (b?.here === id ? b.hereName : b?.thereName) || id.slice(id.indexOf("/") + 1);
  };
  return (
    <>
      <div className="mt-2.5 h-px bg-edge" />
      <Part title={t("members.boundAccounts")}>
        {set
          .filter((id) => id !== who)
          .map((id) => {
            const node = id.slice(0, id.indexOf("/"));
            const peer = apps?.apps.find((a) => a.id === node);
            const here = node === me.node;
            const off = !here && !peer?.online;
            return (
              <div key={id} className="flex h-8 items-center gap-2">
                <span className={cn("inline-flex shrink-0 rounded-full transition-[opacity,filter] duration-(--dur-2)", off && "opacity-50 grayscale")}>
                  {here ? <ServerFace size={18} /> : <PeerFace src={peer?.avatar} id={node} name={peer?.name ?? node} size={18} />}
                </span>
                <span className="shrink-0 text-xs text-ink-3">{here ? apps?.ownName || "Iridium" : (peer?.name ?? node)}</span>
                <span className={cn("min-w-0 truncate text-sm", off && "text-ink-3")}>{nameOf(id)}</span>
              </div>
            );
          })}
      </Part>
    </>
  );
}

/** A row's rights: 设为管理员 switch (ShareLink merged into admin, kumo #975/#994), then Harness and groups. */
function Rights({ kind, row, put, kinds, groups, groupIds }: { kind: Kind; row: Row; put?: (p: Partial<Row>) => void; kinds: string[]; groups: Shown[]; groupIds: number[] }) {
  return (
    <>
      {kind !== "actor" && <SwitchLine icon={<ShieldCheck size={15} />} label={t("members.manage")} on={row.admin} {...(put ? { set: (admin: boolean) => put({ admin }) } : {})} />}
      {kind !== "actor" && <div className="mt-1.5 h-px bg-edge" />}
      <Part title="Harness">
        <Chips
          label="Harness"
          options={kinds}
          all={row.harness.includes(ALL) || (kinds.length > 0 && kinds.every((k) => uses(row.harness, k)))}
          picked={row.harness.filter((k) => k !== ALL)}
          {...(put ? { set: (all: boolean, picked: string[]) => put({ harness: all ? [ALL] : picked }) } : {})}
          chip={(k, on, onClick) => <KindChip key={k} kind={k} on={on} {...(onClick ? { onClick } : { disabled: true })} />}
        />
      </Part>
      <Part title={t("members.groups")}>
        <Chips
          label={t("members.groups")}
          options={groupIds}
          all={row.all}
          picked={row.guilds}
          {...(put ? { set: (all: boolean, picked: number[]) => put({ all, guilds: all ? [] : picked }) } : {})}
          chip={(g, on, onClick) => {
            const w = g === ALL ? undefined : groups.find((x) => x.id === g);
            return <GroupChip key={String(g)} on={on} {...(onClick ? { onClick } : { disabled: true })} {...(w ? { face: <GroupMark w={w} /> } : {})} name={w ? w.name : t("members.all")} />;
          }}
        />
      </Part>
    </>
  );
}

type PendingEdit = { seq: number; member: MachineMember | null };
const pendingEdits = new Map<string, Map<string, PendingEdit>>();
let editSeq = 0;

function applyPending(old: MachineAccess | undefined, edits: Map<string, PendingEdit>): MachineAccess {
  let users = [...(old?.users ?? [])];
  for (const [who, { member }] of edits) {
    users = users.filter((u) => u.who !== who);
    if (member) users.push(member);
  }
  return { master: old?.master ?? "", users };
}

/** Writes rows of machine: overlays pending writes synchronously on click (0ms) and updates the
 *  shared query cache optimistically without waiting for the round-trip (kumo #950). */
function useRows(machine: string) {
  const qc = useQueryClient();
  const key = accessQ(machine).queryKey;
  const { data } = useQuery(accessQ(machine));
  const [, bump] = useState(0);
  const save = useAccessWrite(machine);
  const edits = pendingEdits.get(machine);
  const merged = edits?.size ? applyPending(data, edits).users : (data?.users ?? []);
  const byWho = new Map(merged.map((u) => [u.who, u]));
  const stage = (who: string, member: MachineMember | null, op: () => Promise<unknown>) => {
    const prev = qc.getQueryData<MachineAccess>(key);
    let map = pendingEdits.get(machine);
    if (!map) {
      map = new Map();
      pendingEdits.set(machine, map);
    }
    const seq = ++editSeq;
    map.set(who, { seq, member });
    void qc.cancelQueries({ queryKey: key }, { revert: false, silent: true });
    qc.setQueryData<MachineAccess>(key, (old) => applyPending(old, map!));
    bump((n) => n + 1);
    save.mutate(op, {
      onSuccess: () => {
        if (map!.get(who)?.seq === seq) {
          map!.delete(who);
          bump((n) => n + 1);
        }
      },
      onError: () => {
        if (map!.get(who)?.seq === seq) {
          map!.delete(who);
          if (prev !== undefined) qc.setQueryData(key, applyPending(prev, map!));
          bump((n) => n + 1);
        }
      },
    });
  };
  return {
    get: (who: string) => byWho.get(who),
    put: (who: string, r: Row) => {
      const shareLink = machine === "host" && r.admin;
      return stage(
        who,
        {
          who,
          admin: r.admin,
          bash: machine === "host" ? r.admin || r.harness.length > 0 : r.admin,
          all: r.all,
          guilds: r.all ? [] : r.guilds,
          harness: r.harness,
          shareLink,
        },
        () => api.setAccess(machine, who, { ...r, shareLink }),
      );
    },
    drop: (who: string) => stage(who, null, () => api.revokeAccess(machine, who)),
  };
}

/** Who may change rows here: the Master and 管理员, never their own. */
function useEditor() {
  const me = useMe().data;
  const may = isMaster(me) || !!me?.admin;
  const self = me?.id ?? "";
  return (who: string, master?: boolean) => may && !master && who !== self;
}

/** 本机: pure human members of this node, collapsed by default, with inline removal (kumo #971, #994, #995). */
export function LocalMembers({ logins, onRemove }: { logins: Login[]; onRemove?: (l: Login) => void }) {
  const groups = useShownGroups();
  const rows = useRows("host");
  const may = useEditor();
  const ordered = [...logins.filter((l) => l.master), ...logins.filter((l) => !l.master)];
  return (
    <div className="flex flex-col gap-1">
      {ordered.map((l) => {
        const who = `${l.app}/${l.id}`;
        const editable = may(who, l.master);
        return (
          <MemberCard
            key={who}
            who={who}
            kind="person"
            face={<Avatar src={l.avatar} name={l.name} size={32} />}
            name={l.name}
            master={!!l.master}
            row={rowOf(rows.get(who))}
            deflt={HOST_DEFAULT}
            kinds={AGENTS}
            groups={groups}
            {...(editable ? { write: (r: Row) => rows.put(who, r) } : {})}
            {...(editable && onRemove ? { onRemove: () => onRemove(l) } : {})}
          />
        );
      })}
    </div>
  );
}

/** A Link's kinds as it offers them. */
export const offeredKinds = (l: ServerLink) => [...new Set((l.offered ?? []).map((o) => o.agent).filter((a): a is Agent => !!a))];

/** A Link's member page (kumo #1022): pure per-person cards identical to LocalMembers (no ceiling
 *  or default rule cards; backend auto-syncs the Link's wire scope as the union of member rows),
 *  plus an optional lightweight header batch-set drawer for multi-user peer nodes. */
export function LinkMembers({
  l,
  peerLogins,
  manage = false,
  batchOpen = false,
  onCloseBatch,
}: {
  l: ServerLink;
  peerLogins: Login[];
  manage?: boolean;
  batchOpen?: boolean;
  onCloseBatch?: () => void;
}) {
  const machine = "link:" + l.id;
  const allGroups = useShownGroups();
  const rows = useRows(machine);
  const may = useEditor();
  const agentsInfo = useAgents().data;
  const alreadyOffered = offeredKinds(l);
  const kinds = (AGENTS as string[]).filter((k) => {
    const info = agentsInfo?.find((a) => a.agent === k);
    return !info || info.canLink !== false || alreadyOffered.includes(k as Agent);
  });
  const people = peerLogins.filter((p) => isPersonLogin(l.app ?? "", p.id));
  const wildcardWho = l.app ? `${l.app}/*` : "";
  const rawWild = wildcardWho ? rowOf(rows.get(wildcardWho)) : undefined;

  const [batchRow, setBatchRow] = useState<Row>(EMPTY_LINK_DEFAULT);
  const writePerson = (targetWho: string, nextRow: Row) => {
    if (rawWild && wildcardWho) {
      rows.drop(wildcardWho);
      for (const other of people) {
        const otherWho = `${l.app}/${other.id}`;
        if (otherWho !== targetWho && !rows.get(otherWho)) {
          rows.put(otherWho, { ...rawWild, shareLink: false });
        }
      }
    }
    rows.put(targetWho, { ...nextRow, shareLink: false });
  };
  const applyBatch = () => {
    if (rawWild && wildcardWho) rows.drop(wildcardWho);
    for (const p of people) {
      rows.put(`${l.app}/${p.id}`, { ...batchRow, shareLink: false });
    }
    onCloseBatch?.();
  };

  return (
    <div className="flex flex-col gap-1">
      {manage && people.length > 0 && (
        <Unfold open={batchOpen}>
          <div data-batch-panel="" className="mb-2 rounded-xl bg-paper p-3 shadow-[inset_0_0_0_1px_var(--edge)]">
            <Rights
              kind="peer"
              row={batchRow}
              put={(p) => setBatchRow((prev) => ({ ...prev, ...p }))}
              kinds={kinds}
              groups={allGroups}
              groupIds={allGroups.map((g) => g.id)}
            />
            <div className="mt-3 flex justify-end gap-2">
              {onCloseBatch && <SecondKey onClick={onCloseBatch}>{t("me.cancel")}</SecondKey>}
              <MainKey onClick={applyBatch}>{t("members.batchApply", { n: people.length })}</MainKey>
            </div>
          </div>
        </Unfold>
      )}
      {people.length === 0 ? (
        <p className="m-0 px-2.5 py-2 text-xs text-ink-3">{t("manage.none")}</p>
      ) : (
        people.map((p) => {
          const who = `${l.app}/${p.id}`;
          const row = rowOf(rows.get(who)) ?? rawWild;
          const editable = manage && may(who);
          return (
            <MemberCard
              key={who}
              who={who}
              kind="person"
              face={<Avatar src={p.avatar} name={p.name} size={32} />}
              name={p.name}
              row={row}
              deflt={EMPTY_LINK_DEFAULT}
              kinds={kinds}
              groups={allGroups}
              {...(editable ? { write: (r: Row) => writePerson(who, r) } : {})}
            />
          );
        })
      )}
    </div>
  );
}
