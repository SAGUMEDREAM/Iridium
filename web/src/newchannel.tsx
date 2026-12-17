// Picking a group to create a new channel directly (kumo, 2026-12-17): shared between the desktop
// sidebar "+" PopSurface and the mobile FileWindow (same dual-platform containers as GroupEdit).
import { Dialog } from "@base-ui/react/dialog";
import { useMemo } from "react";
import type { App, Me } from "./api/types.gen";
import { Marked, useFolderColors } from "./colors";
import { createChannelInGroup } from "./create";
import { canUseAll, canUseHost, useApps, useMachines, useMe } from "./data";
import { hiddenKey, useHiddenGroups } from "./favorites";
import { jeb } from "./fun";
import { FolderMark } from "./groupcard";
import { t, useLang } from "./i18n";
import { isRootFolder, MachineFace, useAway, type Machine } from "./machines";
import { nodeIn } from "./node";
import { NodeGroupMark, NodeGroupState } from "./nodebadge";
import { placeFromKey } from "./places";
import { openChat } from "./route";
import { folderSessions, machineOf, parentKey, type Tree, type WsNode } from "./tree";
import { Avatar, cn, MENU_ITEM, Tip } from "./ui";

export type PickableGroups = {
  top: WsNode[];
  subsOf: Map<string, WsNode[]>;
  count: number;
};

/** Groups in which the current user can create a new channel, preserving sidebar group and
 *  one-level subgroup order while skipping 未归类, hidden groups, and unpaired machines. */
export function pickableGroups(
  tree: Tree | undefined,
  apps: readonly App[] | undefined,
  me: Me | undefined,
  hiddenKeys: readonly string[],
  machines: readonly Machine[],
): PickableGroups {
  if (!tree) return { top: [], subsOf: new Map(), count: 0 };
  const full = canUseHost(me);
  const makes = (w: WsNode) => {
    if (!w.node) return full || (w.id > 0 && !w.machine);
    if (w.id <= 0) return false;
    const grant = apps?.find((a) => a.id === w.node)?.linkGrant;
    if (grant === undefined) return full;
    return canUseAll(grant) || !!grant.guilds?.includes(w.id);
  };
  const gone = (path: string) => !!machineOf(path) && !machines.some((m) => m.id === machineOf(path));
  const isHidden = (w: WsNode) => w.id !== 0 && hiddenKeys.includes(hiddenKey(w.id, w.node));
  const eligible = tree.top.filter((w) => w.id !== 0 && !isHidden(w) && makes(w) && !gone(w.root));
  const keys = new Set(eligible.map((w) => w.key));
  const subsOf = new Map<string, WsNode[]>();
  const top: WsNode[] = [];
  for (const w of eligible) {
    const pk = parentKey(w);
    if (pk && keys.has(pk)) subsOf.set(pk, [...(subsOf.get(pk) ?? []), w]);
    else top.push(w);
  }
  return { top, subsOf, count: eligible.length };
}

/** Reactive wrapper around pickableGroups for PlusKey and App. */
export function usePickableGroups(tree: Tree | undefined): PickableGroups {
  const apps = useApps().data?.apps;
  const me = useMe().data;
  const hiddenKeys = useHiddenGroups();
  const machines = useMachines();
  return useMemo(() => pickableGroups(tree, apps, me, hiddenKeys, machines), [tree, apps, me, hiddenKeys, machines]);
}

function GroupPickRow({
  w,
  sub,
  machines,
  allMachines,
  apps,
  mobile,
  onPick,
}: {
  w: WsNode;
  sub: boolean;
  machines: Machine[];
  allMachines: Machine[];
  apps: readonly App[] | undefined;
  mobile: boolean;
  onPick: (w: WsNode) => void;
}) {
  const folderColors = useFolderColors();
  const machine = machines.find((m) => m.id === w.machine);
  const away = useAway(w.machine, !!w.offline && !w.node);
  const known = w.node ? nodeIn(w.node, apps) : undefined;
  const node = known && w.offline ? { ...known, online: false } : known;
  const wSessions = w.rows.flatMap((r) => (r.kind === "session" ? [r.s] : folderSessions(r.f)));
  const syncing = !!node?.online && (!!w.offline || wSessions.some((s) => !!s.offline));
  const off = (!!node && !node.online) || away;
  const folderGone = !!w.root && !!w.gone;
  const { machine: placeMachine, path } = placeFromKey(w.root);
  const atRoot = !w.node && !!path && isRootFolder(path, allMachines.find((m) => m.id === (placeMachine ?? "")));
  const disabled = off || folderGone || atRoot;
  const color = w.color || (w.root ? folderColors[w.root] : undefined);
  const mark = <FolderMark server={!!w.node} avatar={w.node ? undefined : w.avatar} name={w.name} open={false} remote={!!w.machine} m={machine} color={color} off={away} className="text-ink-2" />;
  const groupAvatar = w.node && w.avatar ? <Avatar src={w.avatar} name={w.name} size={18} className="face-c" /> : undefined;

  return (
    <button
      type="button"
      disabled={disabled}
      onClick={() => !disabled && onPick(w)}
      className={cn(
        mobile
          ? "g-press flex min-h-11 w-full cursor-pointer items-center gap-2.5 rounded-xl px-3 py-2 text-left text-md text-ink hover:g-picked disabled:cursor-default disabled:opacity-45"
          : cn(MENU_ITEM, "w-full cursor-pointer text-left disabled:cursor-default disabled:opacity-45"),
        sub && (mobile ? "pl-8" : "pl-7"),
      )}
    >
      <span className="grid w-[18px] shrink-0 place-items-center">
        <NodeGroupMark node={node} after={groupAvatar}>
          {mark}
        </NodeGroupMark>
      </span>
      <span className="flex min-w-0 flex-1 items-center">
        {w.avatar && !node && color ? (
          <Marked color={color} className="mx-0 font-medium">
            <span className={jeb(w.name)}>{w.name}</span>
          </Marked>
        ) : (
          <span className={cn("truncate font-medium", jeb(w.name))}>{w.name}</span>
        )}
        <NodeGroupState node={node} off={away} syncing={syncing} />
        {folderGone && <span className="ml-2 shrink-0 text-xs font-normal text-ink-4">{t("row.gone")}</span>}
        {machine && (
          <Tip label={machine.name} side="bottom">
            <span className="ml-2 inline-flex shrink-0">
              <MachineFace m={machine} size={16} className={cn("transition-[opacity,filter] duration-(--dur-2)", away && "opacity-50 grayscale")} />
            </span>
          </Tip>
        )}
      </span>
    </button>
  );
}

/** Group picker body for creating a new channel: compact list inside desktop PopSurface, or full
 *  sheet-style list inside mobile FileWindow (matching GroupEdit). */
export function NewChannelPick({
  groups,
  mobile = false,
  done,
  opened = (id) => openChat(id),
}: {
  groups: PickableGroups;
  mobile?: boolean;
  done: () => void;
  opened?: (id: string) => void;
}) {
  useLang();
  const apps = useApps().data?.apps;
  const machines = useMachines();
  const allMachines = useMachines(true);
  const pick = (w: WsNode) => {
    done();
    void createChannelInGroup({ id: w.id, path: w.root, node: w.node }, allMachines, opened);
  };

  const rows = groups.top.flatMap((w) => [
    <GroupPickRow key={w.key} w={w} sub={false} machines={machines} allMachines={allMachines} apps={apps} mobile={mobile} onPick={pick} />,
    ...(groups.subsOf.get(w.key) ?? []).map((s) => (
      <GroupPickRow key={s.key} w={s} sub machines={machines} allMachines={allMachines} apps={apps} mobile={mobile} onPick={pick} />
    )),
  ]);

  if (mobile) {
    return (
      <div data-new-channel-mobile="" className="face-c flex min-h-0 flex-1 flex-col">
        <header className="flex shrink-0 items-center px-4 pt-1 pb-2 pr-12">
          <Dialog.Title className="m-0 text-md font-semibold text-ink">{t("channel.new")}</Dialog.Title>
        </header>
        <div className="no-bar flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto px-2 pb-4" role="list" aria-label={t("channel.new")}>
          {rows}
        </div>
      </div>
    );
  }

  return (
    <div data-new-channel-pop="" className="face-c flex min-w-0 flex-col">
      <div className="px-3 pt-2.5 pb-1.5 text-sm font-semibold text-ink">{t("channel.new")}</div>
      <div className="no-bar flex max-h-[min(calc(380px*var(--s)),60dvh)] flex-col overflow-y-auto px-1.5 pb-1.5" role="list" aria-label={t("channel.new")}>
        {rows}
      </div>
    </div>
  );
}
