// Group visibility managed independently of machine permissions (kumo #206), plus local and
// read-only cross-node automation rosters (kumo #200, #202, #216).
import { useQueryClient } from "@tanstack/react-query";
import { Bot, Clock, EyeOff, FileCode2, SquareDashed } from "lucide-react";
import { useState, type ComponentType, type ReactNode } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { ActorInfo, ActorList, GuildVisibility, MachineGrant, VisibilityLink, VisibilityMember, Workspace } from "./api/types.gen";
import { useFolderColors } from "./colors";
import { useMachines, useMe } from "./data";
import { FolderMark } from "./groupcard";
import { AccessPopover, canEditAccess, GroupChip, shownGroup, tierLabel, writeAccess } from "./guest";
import { refreshGroup } from "./guilds";
import { t } from "./i18n";
import { Disc, ItemRow } from "./itemrow";
import { TIER_KEY } from "./machineroster";
import { Block, PartLabel } from "./rows";
import { errText, toast } from "./toast";
import { Avatar, cn, PeerFace, Switch } from "./ui";
import { personPattern } from "./who";

export const guildVisibilityQ = {
  queryKey: ["guildVisibility"] as const,
  queryFn: () => api.guildVisibility(),
  staleTime: 10_000,
  meta: { inside: true },
};

export const actorsQ = (node?: string) => ({
  queryKey: ["actors", node ?? ""] as const,
  queryFn: (): Promise<ActorList | null> => (node ? api.actors(node).catch(() => null) : api.actors()),
  staleTime: 10_000,
  retry: false,
  meta: { inside: true },
});

function GuildIcon({ g }: { g: Workspace }) {
  const colors = useFolderColors();
  const machines = useMachines();
  const s = shownGroup(
    {
      id: g.id,
      name: g.name,
      root: g.path,
      ...(g.avatar ? { avatar: g.avatar } : {}),
      ...(g.color ? { color: g.color } : {}),
      ...(g.computer ? { machine: g.computer } : {}),
      ...(g.offline ? { offline: g.offline } : {}),
    },
    colors,
    machines,
  );
  return (
    <FolderMark
      open={false}
      size={14}
      name={s.name}
      {...(s.avatar ? { avatar: s.avatar } : {})}
      {...(s.color ? { color: s.color } : {})}
      {...(s.remote ? { remote: true } : {})}
      {...(s.m ? { m: s.m } : {})}
      {...(s.off ? { off: true } : {})}
    />
  );
}

function MemberFace({ m }: { m: VisibilityMember }) {
  if (m.kind === "script") {
    return (
      <span className="g-disc grid size-7 shrink-0 place-items-center rounded-full text-ink-2">
        <FileCode2 size={14} aria-hidden />
      </span>
    );
  }
  if (m.kind === "cron") {
    return (
      <span className="g-disc grid size-7 shrink-0 place-items-center rounded-full text-ink-2">
        <Clock size={14} aria-hidden />
      </span>
    );
  }
  return <Avatar {...(m.avatar ? { src: m.avatar } : {})} name={m.name} size={28} pattern={personPattern(m.who)} />;
}

function memberRoleTag(m: VisibilityMember): { label: string; restricted?: boolean } | null {
  if (m.master) return { label: t("access.owner") };
  if (m.admin) return null;
  if (m.kind === "bot") return { label: t("groups.kind.bot") };
  if (m.kind === "script") return { label: t("groups.kind.script") };
  if (m.kind === "cron") return { label: t("groups.kind.cron") };
  return { label: t("access.user"), restricted: true };
}

function GuildChipStrip({
  label,
  guilds,
  all,
  picked,
  declined = [],
  disabled,
  onToggleAll,
  onToggleGuild,
  onRestoreDeclined,
}: {
  label: string;
  guilds: Workspace[];
  all: boolean;
  picked: readonly number[];
  declined?: readonly number[];
  disabled?: boolean;
  onToggleAll?: () => void;
  onToggleGuild?: (id: number) => void;
  onRestoreDeclined?: (id: number) => void;
}) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap items-center gap-1 pt-1">
      <GroupChip
        name={t("groups.all")}
        on={all}
        disabled={disabled}
        {...(onToggleAll ? { onClick: onToggleAll } : {})}
      />
      {guilds.map((g) => {
        if (all) {
          const isDeclined = declined.includes(g.id);
          return (
            <GroupChip
              key={g.id}
              face={<GuildIcon g={g} />}
              name={g.name}
              on={!isDeclined}
              disabled={disabled || !isDeclined}
              {...(isDeclined && onRestoreDeclined ? { onClick: () => onRestoreDeclined(g.id) } : {})}
            />
          );
        }
        return (
          <GroupChip
            key={g.id}
            face={<GuildIcon g={g} />}
            name={g.name}
            on={picked.includes(g.id)}
            disabled={disabled}
            {...(onToggleGuild ? { onClick: () => onToggleGuild(g.id) } : {})}
          />
        );
      })}
    </div>
  );
}

export function GroupsVisibilityPage({ Head }: { Head: ComponentType<{ name: ReactNode }> }) {
  const qc = useQueryClient();
  const { data } = useQuery<GuildVisibility>(guildVisibilityQ);
  const [busy, setBusy] = useState<string | null>(null);

  const run = async (key: string, op: () => Promise<unknown>) => {
    setBusy(key);
    try {
      await op();
    } catch (e) {
      toast(t("guest.failed"), { error: true, description: errText(e) });
    } finally {
      setBusy((cur) => (cur === key ? null : cur));
    }
  };

  const guilds = (data?.guilds ?? []).filter((g) => g.id !== 0);
  const shareable = guilds.filter((g) => !g.masterOnly);
  const members = data?.members ?? [];
  const links = data?.links ?? [];

  const toggleMasterOnly = (g: Workspace) =>
    void run(`g:${g.id}`, async () => {
      await api.patchGuild(g.id, { masterOnly: !g.masterOnly });
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["guildVisibility"] }),
        qc.invalidateQueries({ queryKey: ["workspaces"] }),
        qc.invalidateQueries({ queryKey: ["apps"] }),
        refreshGroup(g.id).catch(() => {}),
      ]);
    });

  const saveMember = (m: VisibilityMember, next: MachineGrant) =>
    void run(`m:${m.who}`, async () => {
      await writeAccess("host", m.who, next);
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["guildVisibility"] }),
        qc.invalidateQueries({ queryKey: ["apps"] }),
        qc.invalidateQueries({ queryKey: ["card"] }),
        qc.invalidateQueries({ queryKey: ["machineAccess", "host"] }),
        qc.invalidateQueries({ queryKey: ["actors"] }),
      ]);
    });

  const saveLink = (l: VisibilityLink, patch: { all?: boolean; groups?: number[]; declined?: number[] }) =>
    void run(`l:${l.id}`, async () => {
      await api.patchLink(l.id, patch);
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["guildVisibility"] }),
        qc.invalidateQueries({ queryKey: ["apps"] }),
      ]);
    });

  return (
    <div className="flex flex-1 flex-col">
      <Head name={t("settings.groups")} />
      <Block title={t("guest.folders")} note={guilds.length || undefined}>
        <div className="px-2.5 pb-1 text-xs text-ink-3">{t("groups.visibilityNote")}</div>
        {guilds.length === 0 ? (
          <div className="px-2.5 py-2 text-sm text-ink-3">{t("groups.empty")}</div>
        ) : (
          guilds.map((g) => (
            <div key={g.id} className="flex min-h-10 items-center gap-2.5 px-2.5 py-1">
              <span className="grid size-5 shrink-0 place-items-center">
                <GuildIcon g={g} />
              </span>
              <span className="min-w-0 flex-1 truncate text-sm text-ink">{g.name}</span>
              {g.masterOnly && (
                <span className="inline-flex shrink-0 items-center gap-1 text-xs text-ink-3">
                  <EyeOff size={12} aria-hidden />
                  {t("groups.hidden")}
                </span>
              )}
              {data?.master && (
                <div className="flex shrink-0 items-center gap-2">
                  <span className="text-xs text-ink-3">{t("groups.masterOnly")}</span>
                  <Switch
                    label={`${g.name} ${t("groups.masterOnly")}`}
                    on={!!g.masterOnly}
                    disabled={busy === `g:${g.id}`}
                    onChange={() => toggleMasterOnly(g)}
                  />
                </div>
              )}
            </div>
          ))
        )}
      </Block>

      <Block title={t("groups.members")} note={members.length || undefined}>
        {members.map((m) => {
          const full = !!m.master || !!m.admin;
          const picked = m.guilds ?? [];
          const editable = m.canEdit && !full;
          const rowBusy = busy === `m:${m.who}`;
          return (
            <div key={m.who} className="flex flex-col px-2.5 py-2">
              <div className="flex min-h-7 items-center gap-2.5">
                <MemberFace m={m} />
                <span className="min-w-0 flex-1 truncate text-sm text-ink">{m.name}</span>
                {(() => {
                  const tag = memberRoleTag(m);
                  if (!tag) return null;
                  if (tag.restricted) {
                    return (
                      <span className="g-tag inline-flex shrink-0 items-center gap-1 rounded-sm px-1.5 py-0.5 text-[11px] leading-4 text-ink-3">
                        <SquareDashed size={11} aria-hidden />
                        {tag.label}
                      </span>
                    );
                  }
                  return <span className="shrink-0 text-xs text-ink-3">{tag.label}</span>;
                })()}
                {full && <span className="shrink-0 text-xs text-ink-3">{t("groups.all")}</span>}
              </div>
              {!full && (
                <div className="pl-9.5">
                  <GuildChipStrip
                    label={m.name}
                    guilds={shareable}
                    all={!!m.all}
                    picked={picked}
                    disabled={rowBusy}
                    {...(editable
                      ? {
                          onToggleAll: () =>
                            saveMember(
                              m,
                              m.all ? { admin: false, bash: false, all: false, guilds: [] } : { admin: false, bash: false, all: true },
                            ),
                          onToggleGuild: (id) =>
                            saveMember(m, {
                              admin: false,
                              bash: false,
                              all: false,
                              guilds: picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id],
                            }),
                        }
                      : {})}
                  />
                </div>
              )}
            </div>
          );
        })}
      </Block>

      {links.length > 0 && (
        <Block title="Link" note={links.length}>
          {links.map((l) => {
            const picked = l.groups ?? [];
            const declined = l.declined ?? [];
            const rowBusy = busy === `l:${l.id}`;
            return (
              <div key={l.id} className={cn("flex flex-col px-2.5 py-2", !l.on && "opacity-55")}>
                <div className="flex min-h-7 items-center gap-2.5">
                  <PeerFace id={l.app || l.id} name={l.name} size={24} />
                  <span className="min-w-0 flex-1 truncate text-sm text-ink">{l.name}</span>
                  {!l.on && <span className="shrink-0 text-xs text-ink-3">{t("manage.off")}</span>}
                </div>
                <div className="pl-8.5">
                  <GuildChipStrip
                    label={l.name}
                    guilds={shareable}
                    all={!!l.all}
                    picked={picked}
                    declined={declined}
                    disabled={rowBusy}
                    {...(l.canEdit
                      ? {
                          onToggleAll: () => saveLink(l, { all: !l.all, groups: [] }),
                          onToggleGuild: (id) =>
                            saveLink(l, {
                              all: false,
                              groups: picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id],
                            }),
                          onRestoreDeclined: (id) =>
                            saveLink(l, { declined: declined.filter((x) => x !== id) }),
                        }
                      : {})}
                  />
                </div>
              </div>
            );
          })}
        </Block>
      )}
    </div>
  );
}

function actorGrant(a: ActorInfo): MachineGrant {
  return {
    admin: !!a.admin,
    bash: !!a.admin,
    all: !!a.all,
    ...(a.guilds?.length ? { guilds: a.guilds } : {}),
  };
}

function actorSub(a: ActorInfo): string {
  const parts: string[] = [];
  if (a.app) parts.push(a.app);
  if (a.channel) parts.push(a.channel);
  if (a.cron) parts.push(a.cron);
  if (!a.enabled) parts.push(t("actors.disabled"));
  return parts.join(" · ");
}

function ActorRow({ a, kind, editable }: { a: ActorInfo; kind: "bot" | "script" | "cron"; editable?: boolean }) {
  const grant = actorGrant(a);
  const icon = kind === "bot" ? <Bot size={16} /> : kind === "script" ? <FileCode2 size={16} /> : <Clock size={16} />;
  const sub = actorSub(a);
  const label = tierLabel(grant);
  return (
    <ItemRow
      id={`actor:${a.who}`}
      faded={!a.enabled}
      face={<Disc>{icon}</Disc>}
      name={<span className="truncate">{a.name}</span>}
      {...(sub ? { line: <span className="truncate">{sub}</span> } : {})}
      end={
        editable ? (
          <AccessPopover machine="host" who={a.who} value={grant} tiers>
            {({ triggerProps }) => (
              <button type="button" {...triggerProps} className={TIER_KEY}>
                {label}
              </button>
            )}
          </AccessPopover>
        ) : (
          <span className="shrink-0 text-xs text-ink-3">{label}</span>
        )
      }
    />
  );
}

/** Local scripts and cron triggers shown alongside Bots so each can be granted host access. */
export function LocalScriptsBlock() {
  const me = useMe().data;
  const { data } = useQuery<ActorList | null>({ ...actorsQ(), enabled: !!me?.admin });
  const scripts = data?.scripts ?? [];
  const crons = data?.crons ?? [];
  if (scripts.length === 0 && crons.length === 0) return null;
  return (
    <Block title={t("actors.scriptsAndCrons")} note={scripts.length + crons.length}>
      {scripts.length > 0 && (
        <>
          <PartLabel label={t("actors.scripts")} note={scripts.length} />
          {scripts.map((a) => (
            <ActorRow key={a.who} a={a} kind="script" editable={canEditAccess(me, a.who, { admin: !!a.admin, bash: !!a.admin })} />
          ))}
        </>
      )}
      {crons.length > 0 && (
        <>
          <PartLabel label={t("actors.crons")} note={crons.length} />
          {crons.map((a) => (
            <ActorRow key={a.who} a={a} kind="cron" editable={canEditAccess(me, a.who, { admin: !!a.admin, bash: !!a.admin })} />
          ))}
        </>
      )}
    </Block>
  );
}

/** Strictly read-only view of a linked node's bots, scripts, and cron triggers (kumo #202, #216). */
export function PeerActors({ node, enabled = true }: { node: string; enabled?: boolean }) {
  const me = useMe().data;
  const { data } = useQuery<ActorList | null>({ ...actorsQ(node), enabled: enabled && !!me?.admin });
  const bots = data?.bots ?? [];
  const scripts = data?.scripts ?? [];
  const crons = data?.crons ?? [];
  const total = bots.length + scripts.length + crons.length;
  if (!data || total === 0) return null;
  return (
    <Block title={t("actors.title")} note={t("actors.readOnly")}>
      {bots.length > 0 && (
        <>
          <PartLabel label={t("groups.kind.bot")} note={bots.length} />
          {bots.map((a) => (
            <ActorRow key={a.who} a={a} kind="bot" />
          ))}
        </>
      )}
      {scripts.length > 0 && (
        <>
          <PartLabel label={t("actors.scripts")} note={scripts.length} />
          {scripts.map((a) => (
            <ActorRow key={a.who} a={a} kind="script" />
          ))}
        </>
      )}
      {crons.length > 0 && (
        <>
          <PartLabel label={t("actors.crons")} note={crons.length} />
          {crons.map((a) => (
            <ActorRow key={a.who} a={a} kind="cron" />
          ))}
        </>
      )}
    </Block>
  );
}
