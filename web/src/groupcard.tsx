// A group's folder mark, and its card (kumo, 2026-12-08; docs/前端设计规范.md "组的卡片"): the small
// folder at the left of a group's row is a key of its own; pressed, its card pops out of it, as a
// face pops its profile card (the same card, profilecard.tsx): the folder large in the group's
// colour (its computer's owner's face on its corner at another computer), its name, where it is
// (that computer, connected or not, its system; 本机 here), its path written as a place
// (电脑名:路径) to copy, how many channels are in it and at work, and 打开文件夹 / 新频道.
import { Popover } from "@base-ui/react/popover";
import { Copy, Folder, FolderOpen, Plus, Server } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";
import type { Color, Session } from "./api/types.gen";
import { systems } from "./apps";
import { channelLamp } from "./chat/channel/lib";
import { CARD_POP, ProfileCard, type CardKey } from "./chat/channel/profilecard";
import { colorVar } from "./colors";
import { useNewHere } from "./create";
import { warmFileBrowser } from "./filebrowser-trigger";
import { t } from "./i18n";
import { LINK_COLOR, MachineFace, OwnerBadge, shownPath, useLink, type Machine } from "./machines";
import type { NodeInfo } from "./node";
import { NodeBadge, oldText } from "./nodebadge";
import { atNode, createAt, formatPlace } from "./places";
import { openChat } from "./route";
import { errText, toast } from "./toast";
import { lazyAhead } from "./prefetch";
import { Avatar, cn, lampOf, PeerFace, PopSurface, Tip } from "./ui";

/** A group's or folder's mark: custom group avatar when set, generic server icon for remote node
 *  groups (kumo, 2026-12-13), or shut/open folder for local groups and sub-folders. Tagged, in its
 *  colour and faintly filled with it. At another computer (remote), its owner's face on its lower
 *  right (OwnerBadge; m: that computer, none when it is no more known), greyed while it is off. */
export function FolderMark({ open, color, remote, m, off, size = 15, className, avatar, name, server }: { avatar?: string; name?: string; server?: boolean; open: boolean; color?: Color; remote?: boolean; m?: Machine; off?: boolean; size?: number; className?: string }) {
  const mark = avatar ? <Avatar src={avatar} name={name} size={18} className="face-c" /> : server ? (
    <span
      className={cn("grid place-items-center transition-colors duration-(--dur-2)", color ? "[&_svg]:[fill:color-mix(in_oklch,currentColor_24%,transparent)]" : (className ?? "text-ink-3"))}
      style={color ? { color: colorVar(color) } : undefined}
      aria-hidden
    >
      <Server size={size} />
    </span>
  ) : (
    <span
      data-on={open || undefined}
      className={cn("g-swap transition-colors duration-(--dur-2)", color ? "[&_svg]:[fill:color-mix(in_oklch,currentColor_24%,transparent)]" : (className ?? "text-ink-3"))}
      style={color ? { color: colorVar(color) } : undefined}
      aria-hidden
    >
      <Folder size={size} />
      <FolderOpen size={size} />
    </span>
  );
  if (!remote) return mark;
  return (
    <span className="relative grid">
      {mark}
      <OwnerBadge m={m} size={9} off={off} />
    </span>
  );
}

/** A group as its card needs it: id, name, its folder as stored (root: "<computer>:<path>" at
 *  another), its computer (m, none here), its linked node (node, none here), its sessions, its folder gone. */
export type CardGroup = { avatar?: string; id: number; name: string; root: string; m?: Machine; host?: Machine; node?: NodeInfo; sessions: Session[]; gone?: boolean; color?: Color; makes: boolean; browses: boolean };

export const GroupEdit = lazyAhead(() => import("./groupedit").then((m) => m.GroupEdit));

/** At work: a channel's own lamp or any of its agents' (sidebar.tsx SessionRow's). */
const BUSY = new Set(["running", "compacting", "starting"]);

/** The group's mark as a key (a real button, its own; the row's press still folds the row): its
 *  card pops out of it (PopSurface, as a face's card). Nothing it shows is fetched: it is all the
 *  list's; what its keys open (the file browser) is warmed as the key is pointed at or pressed. */
export function GroupKey({ g, children }: { g: CardGroup; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const key = useRef<HTMLButtonElement>(null);
  // What its + does (create.tsx), kept here: a channel being made stays so as the card shuts.
  const made = useNewHere({ id: g.id, path: g.root, node: g.node?.id }, (id) => openChat(id), createAt);
  const warm = () => {
    if (g.browses && g.root && !g.node) warmFileBrowser(made.place());
  };
  const close = () => setOpen(false);
  // Its computer's link, watched as long as the row is there (a computer gone a moment is not
  // said gone, machines.tsx useLate): the card says it as it opens. This server's always on.
  const link = useLink(g.m ?? HERE);
  // Its popover is a portal, but React events bubble through it: nothing in it, nor the key's own
  // press, reaches the row (which would fold the group, open its menu or start a drag).
  const stop = (e: { stopPropagation: () => void }) => e.stopPropagation();
  return (
    <span className="grid" onClick={stop} onKeyDown={stop} onPointerDown={stop} onContextMenu={stop} onDoubleClick={stop}>
      <Popover.Root open={open} onOpenChange={setOpen}>
        <Popover.Trigger
          render={
            <button ref={key} type="button" aria-label={t("group.infoOf", { name: g.name })} onPointerEnter={warm} onFocus={warm} onPointerDown={warm} className="g-press -m-1 grid cursor-pointer place-items-center rounded-sm p-1 outline-none hover:g-picked focus-visible:g-picked focus-visible:ring-2 focus-visible:ring-ink/25">
              {children}
            </button>
          }
        />
        <PopSurface anchor={key.current} className={CARD_POP}>
          <GroupCard g={g} made={made} link={link} done={close} />
        </PopSurface>
      </Popover.Root>
    </span>
  );
}

/** The group's card (ProfileCard). */
export function GroupCard({ g, made, link, done }: { g: CardGroup; made: ReturnType<typeof useNewHere>; link: ReturnType<typeof useLink>; done: () => void }) {
  const { busy, here, place } = made;
  const away = g.node ? !g.node.online : link === "away";
  // Each agent's lamp as the row carries it (ChannelAgent.status: lit for this channel alone).
  const working = g.sessions.filter((s) => BUSY.has(channelLamp(lampOf(s), (s.agents ?? []).flatMap((a) => (a.status ? [a.status] : []))))).length;
  const at = g.m ?? g.host;
  // The path as a place is written (places.ts formatPlace): "/@ir/<computer>@<node>/<path>".
  const sp = shownPath(g.root, g.m ? [g.m] : []);
  const path = formatPlace({ machine: g.m?.id, path: sp.real }, (id) => (id && g.m?.name ? atNode(g.m.name) : undefined));
  const copy = () => void navigator.clipboard.writeText(path).then(() => toast(t("toast.copied")), (e: unknown) => toast(t("err.action"), { error: true, description: errText(e) }));
  const keys: CardKey[] = [
    // The file browser at its folder (not kept in it, as 新建子文件夹 is); a channel made there in it.
    ...(g.browses && g.root && !g.node ? [{ key: "open", icon: <FolderOpen size={15} />, label: t("group.openFolder"), run: () => (done(), createAt({ ...place(), within: undefined })), ahead: () => warmFileBrowser(place()) }] : []),
    ...(g.makes ? [{ key: "new", icon: <Plus size={15} />, label: t("group.newChannel"), run: () => (done(), void here()), disabled: busy || away || g.gone, solid: true }] : []),
  ];
  return (
    <ProfileCard
      channel
      face={<GroupFace g={g} off={away} />}
      name={g.name}
      sub={
        g.node ? (
          <span className="inline-flex max-w-full items-center gap-1.5 align-top">
            <span className={cn("inline-flex shrink-0", away && "opacity-50 grayscale")}>
              <PeerFace src={g.node.face} size={14} id={g.node.id} name={g.node.name} />
            </span>
            <span className="truncate">{g.node.name}</span>
          </span>
        ) : g.m ? (
          <span className="inline-flex max-w-full items-center gap-1.5 align-top">
            <MachineFace m={g.m} size={14} className={cn(away && "opacity-50 grayscale")} />
            <span className="truncate">{g.m.name}</span>
          </span>
        ) : (
          t("group.here")
        )
      }
      state={
        g.node ? (
          <>
            <span className="size-1.5 shrink-0 rounded-full" style={{ background: LINK_COLOR[g.node.online ? "on" : "away"] }} aria-hidden />
            <span>{g.node.online ? t("group.connected") : t("status.offline")}</span>
            {g.node.old && <span className="text-err">{oldText(g.node.old)}</span>}
          </>
        ) : (
          <>
            {g.m && (
              <>
                <span className="size-1.5 shrink-0 rounded-full" style={{ background: LINK_COLOR[link] }} aria-hidden />
                <span>{away ? t("status.offline") : g.m.online ? t("group.connected") : t("machine.reconnecting")}</span>
              </>
            )}
            {at?.os && <span className={cn(g.m && "ml-1")}>{systems[at.os] ?? at.os}</span>}
          </>
        )
      }
      more={
        <div className="flex flex-col gap-1 px-2 pt-2">
          {g.root && !g.node && (
            <div className="flex items-start gap-1">
              <p className="m-0 min-w-0 flex-1 font-mono text-xs leading-5 text-ink-2 select-text break-all">
                {path}
                {g.gone && <>{" "}<span className="inline-block font-sans whitespace-nowrap text-ink-4">{t("row.gone")}</span></>}
              </p>
              {/* Quiet copy button kept outside the text line box so pointer-coarse touch targets never stretch wrapped line spacing. */}
              <Tip label={t("menu.copyPath")}>
                <button type="button" aria-label={t("menu.copyPath")} onClick={copy} className="g-press -my-0.5 grid size-5 shrink-0 place-items-center rounded-sm text-ink-4 hover:text-ink-2 pointer-coarse:-my-1 pointer-coarse:size-7">
                  <Copy size={12} />
                </button>
              </Tip>
            </div>
          )}
          <span className="flex gap-3 text-xs leading-5 text-ink-3">
            <span>{t("group.channels", { n: g.sessions.length })}</span>
            {working > 0 && <span>{t("group.working", { n: working })}</span>}
          </span>
        </div>
      }
      keys={keys}
    />
  );
}

const HERE = { id: "", name: "", online: true, os: "", home: "", sep: "/", agents: [], seenAt: 0 } satisfies Machine;

/** The card's face: the group's avatar, generic server icon for remote node groups, or folder for
 *  local groups, in the group's colour, faintly filled (as FolderMark draws a tagged one; untagged,
 *  in ink); at another node or computer its badge on its lower right, ringed in the card's ground. */
function GroupFace({ g, off }: { g: CardGroup; off?: boolean }) {
  const { color, m, node } = g;
  return (
    <span className="relative grid" style={{ color: color ? colorVar(color) : "var(--ink-2)" }}>
      {g.avatar ? (
        <Avatar src={g.avatar} name={g.name} size={44} className="face-c" />
      ) : node ? (
        <Server size={44} strokeWidth={1.5} className="[fill:color-mix(in_oklch,currentColor_18%,transparent)]" aria-hidden />
      ) : (
        <Folder size={44} strokeWidth={1.5} className="[fill:color-mix(in_oklch,currentColor_18%,transparent)]" aria-hidden />
      )}
      {node ? <NodeBadge node={node} size={20} /> : m && <OwnerBadge m={m} size={20} off={off} />}
    </span>
  );
}
