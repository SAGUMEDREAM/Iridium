// Local and read-only cross-node automation rosters (kumo #200, #202, #216).
import { Bot, Clock, FileCode2 } from "lucide-react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { ActorInfo, ActorList, MachineGrant } from "./api/types.gen";
import { useMe } from "./data";
import { AccessPopover, canEditAccess, tierLabel } from "./guest";
import { t } from "./i18n";
import { Disc, ItemRow } from "./itemrow";
import { TIER_KEY } from "./machineroster";
import { Block, PartLabel } from "./rows";

export const actorsQ = (node?: string) => ({
  queryKey: ["actors", node ?? ""] as const,
  queryFn: (): Promise<ActorList | null> => (node ? api.actors(node).catch(() => null) : api.actors()),
  staleTime: 10_000,
  retry: false,
  meta: { inside: true },
});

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
