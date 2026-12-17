// Picking a group to create a new channel directly (kumo, 2026-12-17): reuses GroupEdit's dual
// containers (Frame inside desktop PopSurface, FileWindow header on mobile) and GroupChip flat
// group pills (same group presentation as LinkGroupPicker).
import { Dialog } from "@base-ui/react/dialog";
import { useMemo } from "react";
import type { App, Me } from "./api/types.gen";
import { Frame } from "./popframe";
import { useFolderColors } from "./colors";
import { createChannelInGroup } from "./create";
import { canUseAll, canUseHost, useApps, useMachines, useMe } from "./data";
import { hiddenKey, useHiddenGroups } from "./favorites";
import { jeb } from "./fun";
import { FolderMark } from "./groupcard";
import { GroupChip } from "./guest";
import { t, useLang } from "./i18n";
import { isRootFolder, MachineFace, useAway, type Machine } from "./machines";
import { nodeIn } from "./node";
import { NodeGroupMark, NodeGroupState } from "./nodebadge";
import { placeFromKey } from "./places";
import { openChat } from "./route";
import { folderSessions, machineOf, parentKey, type Tree, type WsNode } from "./tree";
import { Avatar, cn, Tip } from "./ui";

export type PickableGroups = {
  top: WsNode[];
  subsOf: Map<string, WsNode[]>;
  /** Flat ordered list (top-level groups with any subgroups placed right after their parent). */
  all: WsNode[];
  count: number;
};

/** Groups in which the current user can create a new channel, preserving sidebar order while
 *  skipping 未归类, hidden groups, and unpaired machines. */
export function pickableGroups(
  tree: Tree | undefined,
  apps: readonly App[] | undefined,
  me: Me | undefined,
  hiddenKeys: readonly string[],
  machines: readonly Machine[],
): PickableGroups {
  if (!tree) return { top: [], subsOf: new Map(), all: [], count: 0 };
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
  const all = top.flatMap((w) => [w, ...(subsOf.get(w.key) ?? [])]);
  return { top, subsOf, all, count: eligible.length };
}

/** Reactive wrapper around pickableGroups for PlusKey and App. */
export function usePickableGroups(tree: Tree | undefined): PickableGroups {
  const apps = useApps().data?.apps;
  const me = useMe().data;
  const hiddenKeys = useHiddenGroups();
  const machines = useMachines();
  return useMemo(() => pickableGroups(tree, apps, me, hiddenKeys, machines), [tree, apps, me, hiddenKeys, machines]);
}

function GroupPickChip({
  w,
  machines,
  allMachines,
  apps,
  mobile,
  onPick,
}: {
  w: WsNode;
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
  const mark = (
    <FolderMark
      server={!!w.node}
      avatar={w.node ? undefined : w.avatar}
      name={w.name}
      open={false}
      remote={!!w.machine}
      m={machine}
      color={color}
      off={away}
      className="text-ink-2"
    />
  );
  const groupAvatar = w.node && w.avatar ? <Avatar src={w.avatar} name={w.name} size={18} className="face-c" /> : undefined;

  return (
    <GroupChip
      kind="action"
      on={!disabled}
      disabled={disabled}
      onClick={() => !disabled && onPick(w)}
      className={cn(
        mobile ? "h-10 max-w-full gap-2 px-3.5 text-base" : "h-8.5 max-w-full gap-2 px-3 text-sm pointer-coarse:h-10 pointer-coarse:text-base",
        !disabled && "cursor-pointer",
      )}
      face={
        <span className="grid shrink-0 place-items-center">
          <NodeGroupMark node={node} after={groupAvatar}>
            {mark}
          </NodeGroupMark>
        </span>
      }
      name={
        <span className="inline-flex min-w-0 items-center">
          <span className={cn("truncate", jeb(w.name))}>{w.name}</span>
          <NodeGroupState node={node} off={away} syncing={syncing} />
          {folderGone && <span className="ml-1.5 shrink-0 text-xs font-normal text-ink-4">{t("row.gone")}</span>}
          {machine && (
            <Tip label={machine.name} side="bottom">
              <span className="ml-1.5 inline-flex shrink-0">
                <MachineFace m={machine} size={14} className={cn("transition-[opacity,filter] duration-(--dur-2)", away && "opacity-50 grayscale")} />
              </span>
            </Tip>
          )}
        </span>
      }
    />
  );
}

/** Group picker body for creating a new channel: flat GroupChip pills inside GroupEdit's Frame
 *  (desktop PopSurface) or FileWindow header (mobile). */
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

  const chips = groups.all.map((w) => (
    <GroupPickChip key={w.key} w={w} machines={machines} allMachines={allMachines} apps={apps} mobile={mobile} onPick={pick} />
  ));

  if (mobile) {
    return (
      <div data-new-channel-mobile="" className="face-c flex min-h-0 flex-1 flex-col">
        <header className="flex shrink-0 items-center px-4 pt-1 pb-2 pr-12">
          <Dialog.Title className="m-0 text-md font-semibold text-ink">{t("channel.new")}</Dialog.Title>
        </header>
        <div className="no-bar flex min-h-0 flex-1 flex-wrap content-start gap-2.5 overflow-y-auto px-4 pt-1 pb-4" role="group" aria-label={t("channel.new")}>
          {chips}
        </div>
      </div>
    );
  }

  return (
    <Frame title={t("channel.new")}>
      <div data-new-channel-pop="" className="face-c flex flex-wrap gap-2 pt-1" role="group" aria-label={t("channel.new")}>
        {chips}
      </div>
    </Frame>
  );
}
