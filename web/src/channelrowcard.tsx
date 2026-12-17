// Clickable channel avatar in the sidebar (kumo, 2026-12-17): mirrors GroupKey (groupcard.tsx)
// so clicking a channel's avatar in either grouped or recent mode pops a ProfileCard showing the
// channel's live status and its group's status without selecting the row or issuing extra queries.
import { Popover } from "@base-ui/react/popover";
import { Bookmark, BookmarkMinus, CheckCheck, ChevronRight, Moon } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";
import type { Agent, Session, Status } from "./api/types.gen";
import { BUSY } from "./agentslist";
import { Face, FaceStack, type StackMember } from "./chat/channel/face";
import { CARD_POP, ProfileCard, type CardKey } from "./chat/channel/profilecard";
import { Marked, useFolderColors } from "./colors";
import { useApps, useMachines } from "./data";
import { isFavorite, setFavorite } from "./favorites";
import { openWindows } from "./file-window";
import { jeb } from "./fun";
import { FolderMark } from "./groupcard";
import { t, useLang } from "./i18n";
import { MachineFace, shownPath, useAway, type Machine } from "./machines";
import { isFar, nodeIn } from "./node";
import { NodeGroupMark, NodeGroupState } from "./nodebadge";
import { folderSessions, type WsNode } from "./tree";
import { agentName, ago, Avatar, cn, Lamp, lampOf, PopSurface, tilde, titleOf, untitled, useMinute } from "./ui";
import { badge, markRead, unreadOf, useAt, useQuiet, useUnread } from "./unread";
import { errText, toast } from "./toast";

export type ChannelFaceProps = {
  s: Session;
  group?: WsNode;
  status: Status;
  statusLabel: string;
  away: boolean;
  whenAt: number;
  selected: boolean;
  disabled?: boolean;
  members?: StackMember[];
  one?: StackMember;
  onOpen: () => void;
  children: ReactNode;
};

/** Wraps a sidebar channel row's face in a standalone button that pops SidebarChannelCard out of
 *  the avatar (never selecting or opening the channel on press). */
export function ChannelFaceKey(p: ChannelFaceProps) {
  const [open, setOpen] = useState(false);
  const key = useRef<HTMLButtonElement>(null);
  if (p.disabled) return <>{p.children}</>;
  const stop = (e: { stopPropagation: () => void }) => e.stopPropagation();
  const title = titleOf(p.s);
  return (
    <span className="grid" onClick={stop} onKeyDown={stop} onPointerDown={stop} onContextMenu={stop} onDoubleClick={stop}>
      <Popover.Root open={open} onOpenChange={(o) => { if (!o && openWindows().length > 0) return; setOpen(o); }}>
        <Popover.Trigger
          render={
            <button
              ref={key}
              type="button"
              data-channel-face=""
              aria-label={t("channel.infoOf", { name: title })}
              className="g-press relative grid cursor-pointer rounded-face outline-none focus-visible:ring-2 focus-visible:ring-ink/25"
            />
          }
        >
          {p.children}
        </Popover.Trigger>
        <PopSurface anchor={key.current} className={CARD_POP}>
          <SidebarChannelCard {...p} done={() => setOpen(false)} />
        </PopSurface>
      </Popover.Root>
    </span>
  );
}

function GroupStatusBlock({ g, machines }: { g?: WsNode; machines: Machine[] }) {
  const apps = useApps().data?.apps;
  const folderColors = useFolderColors();
  const machine = g?.machine ? machines.find((m) => m.id === g.machine) : undefined;
  const away = useAway(g?.machine, !!g?.offline && !g?.node);

  if (!g || g.id === 0) {
    return (
      <div data-card-group="" className="mt-2.5 flex items-center gap-2 text-xs text-ink-3">
        <span className="truncate">{t("nav.unsorted")}</span>
      </div>
    );
  }

  const known = g.node ? nodeIn(g.node, apps) : undefined;
  const node = known && g.offline ? { ...known, online: false } : known;
  const all = g.rows.flatMap((r) => (r.kind === "session" ? [r.s] : folderSessions(r.f)));
  const working = all.filter((x) => BUSY.has(lampOf(x))).length;
  const syncing = !!node?.online && (!!g.offline || all.some((x) => !!x.offline));
  const off = (!!node && !node.online) || away;
  const folderGone = !!g.root && !!g.gone;
  const color = g.color || (g.root ? folderColors[g.root] : undefined);
  const mark = <FolderMark server={!!g.node} avatar={g.node ? undefined : g.avatar} name={g.name} open={false} remote={!!g.machine} m={machine} color={color} off={away} className="text-ink-2" />;
  const groupAvatar = g.node && g.avatar ? <Avatar src={g.avatar} name={g.name} size={18} className="face-c" /> : undefined;

  return (
    <div data-card-group="" className={cn("mt-2.5 flex flex-col gap-1 border-t border-edge pt-2.5 text-xs", off && "opacity-65")}>
      <div className="flex min-w-0 items-center gap-2">
        <span className="grid w-[18px] shrink-0 place-items-center">
          <NodeGroupMark node={node} after={groupAvatar}>
            {mark}
          </NodeGroupMark>
        </span>
        <span className="flex min-w-0 flex-1 items-center">
          {g.avatar && !node && color ? (
            <Marked color={color} className="mx-0 font-medium text-ink">
              <span className={jeb(g.name)}>{g.name}</span>
            </Marked>
          ) : (
            <span className={cn("truncate font-medium text-ink", jeb(g.name))}>{g.name}</span>
          )}
          <NodeGroupState node={node} off={away} syncing={syncing} />
          {folderGone && <span className="ml-1.5 shrink-0 text-ink-4">{t("row.gone")}</span>}
          {machine && (
            <span className="ml-1.5 inline-flex shrink-0 items-center gap-1 text-ink-3">
              <MachineFace m={machine} size={14} className={cn(away && "opacity-50 grayscale")} />
              <span className="truncate">{machine.name}</span>
            </span>
          )}
          {!node && !machine && <span className="ml-1.5 shrink-0 text-ink-3">{t("group.here")}</span>}
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 pl-[26px] text-ink-3">
        <span>{t("group.channels", { n: all.length })}</span>
        {working > 0 && <span className="text-ink-2">{t("group.working", { n: working })}</span>}
      </div>
    </div>
  );
}

function SidebarChannelCard({
  s,
  group,
  status,
  statusLabel,
  away,
  whenAt,
  selected,
  members,
  one,
  onOpen,
  done,
}: ChannelFaceProps & { done: () => void }) {
  useLang();
  const now = useMinute();
  const machines = useMachines();
  const apps = useApps().data?.apps;
  const unread = useUnread(s.id);
  const quiet = useQuiet(s.id);
  const at = useAt(s.id);
  const fav = isFavorite(s.id);
  const title = titleOf(s);
  const far = isFar(s.id);
  const several = (members?.length ?? 0) > 1;
  const agent: Agent = one?.agent ?? s.agent;

  const placeText = s.cwd ? (s.computer ? shownPath(`${s.computer}:${s.cwd}`, machines).label : tilde(s.cwd)) : "";
  const nodeName = far && group?.node ? nodeIn(group.node, apps)?.name : undefined;

  const keys: CardKey[] = [
    ...(!selected
      ? [{ key: "open", icon: <ChevronRight size={15} />, label: t("menu.openHere"), solid: true, run: () => (done(), onOpen()) }]
      : []),
    ...(!s.archived || fav
      ? [
          {
            key: "fav",
            icon: fav ? <BookmarkMinus size={15} /> : <Bookmark size={15} />,
            label: t(fav ? "menu.unfavorite" : "menu.favorite"),
            run: () => (setFavorite(s.id, !fav), done()),
          },
        ]
      : []),
    ...(unreadOf(s.id) > 0 || at
      ? [
          {
            key: "read",
            icon: <CheckCheck size={15} />,
            label: t("menu.markRead"),
            run: () => (
              done(),
              void markRead(s.id).catch((e) => toast(t("err.action"), { error: true, description: errText(e) }))
            ),
          },
        ]
      : []),
  ];

  return (
    <ProfileCard
      channel
      face={
        <span className={cn("grid size-14 place-items-center rounded-face", !several && "g-disc")}>
          <Face
            id={s.id}
            agent={agent}
            size={56}
            logo={30}
            channel={!!s.channel}
            none={
              several && members ? (
                <FaceStack members={members} size={56} />
              ) : one ? (
                <Face id={one.id} agent={one.agent} src={one.src} size={56} logo={30} />
              ) : undefined
            }
          />
        </span>
      }
      name={title}
      color={s.color}
      title={
        <span className="inline-flex min-w-0 items-center gap-1.5">
          <Marked color={s.color} className="mx-0">
            {untitled(s) ? <span className="text-ink-3">{title}</span> : <span className={jeb(title)}>{title}</span>}
          </Marked>
        </span>
      }
      sub={nodeName}
      state={
        <>
          <span className="inline-flex items-center gap-1.5 text-ink-2">
            {away ? (
              <span className="row-lamp" data-s="offline" aria-hidden />
            ) : status !== "idle" ? (
              <Lamp status={status} />
            ) : (
              <span className="size-1.5 rounded-full bg-ink-4" aria-hidden />
            )}
            <span>{away ? t("status.offline") : statusLabel}</span>
          </span>
          {whenAt > 0 && !s.archived && <span className="tabular-nums">{ago(whenAt, now, true)}</span>}
          {unread > 0 && (
            <span className={cn("font-medium", quiet && !at ? "text-ink-3" : "text-err")}>
              {t("status.unreadCount", { n: badge(unread) })}
            </span>
          )}
          {quiet && (
            <span className="inline-flex items-center gap-0.5 text-ink-3">
              <Moon size={11} aria-hidden />
              <span>{t("menu.quiet")}</span>
            </span>
          )}
        </>
      }
      more={
        <div className="px-2 pb-1">
          {s.agents && s.agents.length > 0 && (
            <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-ink-2">
              {s.agents.slice(0, 6).map((a) => (
                <span key={a.session} className="inline-flex min-w-0 items-center gap-1">
                  <Face id={a.session} agent={a.agent ?? s.agent} src={far || a.avatar ? (a.avatar ?? "") : undefined} size={16} logo={12} low />
                  <span className="max-w-28 truncate">{a.nick || agentName(a.agent ?? s.agent)}</span>
                </span>
              ))}
            </div>
          )}
          {placeText && (
            <p className="m-0 mt-1.5 truncate font-mono text-[11px] text-ink-3" title={placeText}>
              {placeText}
              {s.gone ? ` · ${t("row.gone")}` : ""}
            </p>
          )}
          <GroupStatusBlock g={group} machines={machines} />
        </div>
      }
      keys={keys}
    />
  );
}
