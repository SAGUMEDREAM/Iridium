// The empty channel's hand of cards (kumo, 2026-12-07; docs/前端设计规范.md "空频道"): with no
// agent in it and nothing said, one line over a hand of this Iridium's roles (roles.tsx), fanned
// out (fanOf), on a strip that scrolls sideways where it does not fit (a phone's, a narrow pane's;
// a phone's sways slowly at rest). A card pressed is picked: pulled straight up out of the hand
// along its own tilt, in its place and its order (nothing ever stacked anew: kumo, 2026-12-08),
// its top whole above its neighbours, drawn in its full colour, ticked; several may be; let go, it
// slides back down the same way. On a strip, the one pressed is scrolled toward the middle. The
// composer's send takes them (takePicks): with words, one message.create that brings them in first
// (docs/satori.md "_data.members"); with none, each invited as the + panel does (inviteOnly). The
// last card is the + panel's (its top, pressAdd) and the roles' page (its foot: the card last
// pointed at, or while any is picked the one picked last). The cards (kumo, 2026-12-07): the
// roles, the one this person used last first (Role.used, their own), then one for each kind of
// agent detected, the one they started last first, its default model, laid out only, kept
// nowhere; at most eight (five on a phone), the rest in the + panel. Fewer than three: a kind
// shown again with another model till there are three (handOf). Each says its model and the
// effort it starts at.
// A card's colour is a role's own (Role.color), else its face's: a picture's main colour, an
// agent's mark's (hues.ts BRAND), else one its key gives; only nudged apart from one alike
// (CARD_GAP; kumo, 2026-12-08). Pressed with a pointer, the composer keeps the keys: Enter sends the cards picked.
import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { keepPicBitmap } from "../../piccache";
import { keepPreviousData, useQueryClient } from "@tanstack/react-query";
import { useQueries, useQuery } from "../../api/query";
import { Camera, Check, ChevronLeft, Folder, Pencil, Plus, RefreshCw, Server, Shuffle, Trash2 } from "lucide-react";
import { useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from "react";
import { api } from "../../api/client";
import type { Agent, AgentChoices, ChannelMembers, Color, KindUse, Model, NamePool, NamePoolEntry, NewMember, Role, Session } from "../../api/types.gen";
import { queryClient } from "../../api/client";
import { colorVar } from "../../colors";
import { agentsAt, canUseAll, canUseHost, manages, useApps, useAppsAt, useHostAccess, useMe } from "../../data";
import { asDataURL, shrink } from "../../facepick";
import { FileBrowserHandle } from "../../filebrowser-trigger";
import { farNode, isFar, nodeIn } from "../../node";
import { namePoolQ } from "../../namepoolopen";
import { nodeArg } from "../../places";
import { Crop } from "../../profile";
import { BRAND, CARD_GAP, cardTint, useHueNumbers } from "../../hues";
import { t, useLang } from "../../i18n";
import { effortName, KindLine, localRoleLists, farKindsUsedQ, farRolesQ, recentKindLists, recentKindsQ, roleModel, rolesBoardAhead, RoleFace, roleTitle, useRoles } from "../../roles";
import { cardsIn, folderName, parentOf, subfolders } from "../../rolefolders";
import { openRoles } from "../../rolesopen";
import { errText, toast } from "../../toast";
import { useCarried, useList, useListRow, useSession } from "../../store";
import { MenuItems, type MenuItem } from "../../sidebar";
import { agentName, AGENTS, cn, DialogPortal, fine, Logo, MenuPortal, PeerFace, PHONE, tilde, useLongPress, useMedia, useMenuAt, usePointAnchor } from "../../ui";
import { type At, choicesQ, draftDefault, draftEffort, HERE, knownModel, notePicked, pickedEffort } from "../choices";
import { CardEffortLine, CardRunsLine, featKeys, nextPick, pickedKey, presetName, startKeys } from "../meters";
import { addingAt, pressAdd } from "./adding";
import { DRILL_CHIP, genericHeld } from "./generics";
import { anyOf, drawHandIdentity, handNameCandidates, hasIdentity, moreNames, nameHeld, seeded } from "./handname";
import { farAt, farKind, farShared, wakeOn } from "./invite";
import { defaultFirst } from "./pick";
import { joining } from "./joining";
import { repick, toggle, undeal, useDealt, usePicks } from "./picks";
import { memberError } from "./key";

/** A card: what it shows, and who it brings in (a role, or a kind with its default model or, model
 *  set, with that one: its name). generic: a picked card's generic role card put on it (its
 *  reserved name, label, face, colour and persona; body.role its id; a bound role's card says its
 *  agent, model, preset and key itself then). */
export type Card = { key: string; name: string; agent: Agent; avatar?: string; role?: Role; generic?: Role; model?: string; sub?: string; node?: { id: string; name: string }; body: NewMember };

/** An online linked node's roles and shared kinds offered to the empty channel's hand (by the IDs the channel's node gives it). */
export type FarNodeHand = { id: string; name: string; roles: readonly Role[]; kinds: readonly Agent[] };

/** Extra recency and linked-node inputs for handOf. */
export type HandMore = {
  used?: ReadonlyMap<Agent, number>;
  far?: readonly FarNodeHand[];
  farKindsUsed?: Readonly<Record<string, number>>;
  recent?: readonly KindUse[];
  /** Optional model catalog lookup for resolving default/alias models on local ("") or linked nodes. */
  choices?: (k: Agent, node?: string) => AgentChoices | undefined;
};

/** What wakes card i of those brought in at once, as the + panel has it: the channel's first
 *  agent, the words of the one bringing it in; another, its @ alone. */
const onOf = (ch: string, i: number) => {
  const ms = queryClient.getQueryData<ChannelMembers>(["members", ch]);
  const first = i === 0 && !(ms?.members ?? []).some((m) => m.session);
  return wakeOn(first ? "self" : "at", ms?.me);
};

/** Cards picked, sent with no words: each invited as the + panel adds one (greeted, its
 *  正在邀请 line till it is in, joining.tsx), one after another. */
export function inviteOnly(ch: string, cards: Card[]) {
  const ons = cards.map((_, i) => onOf(ch, i));
  let chain: Promise<unknown> = Promise.resolve();
  const all: Promise<string | null>[] = [];
  cards.forEach((c, i) => {
    const p = chain.then(() =>
      api.addMember(ch, { ...c.body, on: ons[i], greet: true }).then(
        (ms) => (queryClient.setQueryData<ChannelMembers>(["members", ch], ms), void queryClient.invalidateQueries({ queryKey: ["roles"] }), ""),
        (e) => (toast(memberError(e), { error: true, description: errText(e) }), null),
      ),
    );
    chain = p;
    all.push(p);
    joining(ch, c.name, p);
  });
  void Promise.all(all).then((r) => r.every((x) => x === null) && undeal(ch));
}

/** Cards brought in by words being sent (sent: that send): each said as being invited till it is
 *  in (joining.tsx); the send refused, they go. */
export function sentWith(ch: string, cards: Card[], sent: Promise<unknown>) {
  for (const c of cards) joining(ch, c.name, sent.then(() => "", () => null));
  void sent.then(
    () => (void queryClient.invalidateQueries({ queryKey: ["members", ch] }), void queryClient.invalidateQueries({ queryKey: ["roles"] })),
    () => undeal(ch),
  );
}

/** The fewest cards a hand has, as far as the agents and their models go. */
const LEAST = 3;
/** The most a hand has on a computer (kumo, 2026-12-07) and on a phone (kumo, 2026-12-08), the +
 *  card besides; the rest in the + panel. */
export const MOST = 8;
export const MOST_PHONE = 5;

export { knownModel };

/** When me last started a session of each kind (ms): those it opened (Session.opener), no
 *  channel, no subagent. Exported for its test. */
export function kindsUsed(list: readonly Session[] | undefined, me: string | undefined): Map<Agent, number> {
  const out = new Map<Agent, number>();
  if (!me) return out;
  for (const x of list ?? []) {
    if (x.opener !== me || x.channel || x.subagent) continue;
    const at = x.createdAt || x.updatedAt;
    if (at > (out.get(x.agent) ?? 0)) out.set(x.agent, at);
  }
  return out;
}

/** The models a kind may be shown again with, the likeliest first: those it ran or was given an
 *  effort for, then as its agent lists them (its newest, strongest first); not its default, nor
 *  one a role of it runs (taken: those values). */
function othersOf(asked: AgentChoices | undefined, taken: Set<string>): Model[] {
  if (!asked) return [];
  const def = draftDefault(asked).def;
  const find = (v: string) => asked.models.find((m) => m.value === v) ?? asked.models.find((m) => m.resolved === v);
  const used = [asked.ran ?? "", ...Object.keys(asked.picked ?? {})].map((v) => (v ? find(v) : undefined));
  const out: Model[] = [];
  for (const m of [...used, ...asked.models]) {
    if (!m || m === def || !knownModel(m.value) || taken.has(m.value) || out.includes(m)) continue;
    out.push(m);
  }
  return out;
}

/** The hand: the roles, the most recently used first, then a card for each kind detected (kinds,
 *  in the kinds' order; named by name); fewer than LEAST, a kind again with another of its models
 *  (othersOf; asked: a kind's choices), each kind in turn, till there are LEAST; at most most
 *  (MOST, a phone's MOST_PHONE). Exported for its test. */
export function handOf(roles: Role[], kinds: Agent[], asked: (k: Agent) => AgentChoices | undefined, name: (k: Agent) => string, most = MOST, extra?: HandMore): Card[] {
  type Entry = { card: Card; used: number; isRole: boolean; isFar: boolean; order: number };
  const choicesFor = (k: Agent, node = "") => extra?.choices?.(k, node || undefined) ?? (!node ? asked(k) : undefined);
  const normModel = (v?: string) => {
    const s = (v ?? "").trim();
    return s === "default" ? "" : s;
  };
  const canonicalModel = (k: Agent, node: string, v?: string) => {
    const raw = normModel(v);
    const ch = choicesFor(k, node);
    if (ch) {
      if (!raw) return draftDefault(ch).def?.value ?? "";
      const m = ch.models.find((x) => x.value === raw || x.resolved === raw || x.name === raw);
      if (m) return m.value;
    }
    return raw;
  };
  const modelSlotKey = (node: string, k: Agent, v?: string) => `${node}\0${k}\0${canonicalModel(k, node, v)}`;
  const rawSlotKey = (node: string, k: Agent, v?: string) => `${node}\0${k}\0${normModel(v)}`;

  const activeRecent: KindUse[] = [];
  const hiddenRoles = new Map<string, number>();
  const hiddenModels = new Map<string, number>();
  const markHidden = (map: Map<string, number>, key: string, at: number) => {
    const prev = map.get(key);
    if (prev === undefined || at > prev) map.set(key, at);
  };
  for (const u of extra?.recent ?? []) {
    if (!u.hidden) {
      activeRecent.push(u);
      continue;
    }
    const at = u.used ?? 0;
    const node = u.node ?? "";
    if (u.role) {
      markHidden(hiddenRoles, `${node}\0${u.role}`, at);
    } else if (u.agent) {
      markHidden(hiddenModels, modelSlotKey(node, u.agent, u.model), at);
      markHidden(hiddenModels, rawSlotKey(node, u.agent, u.model), at);
    }
  }
  const isHiddenRole = (node: string, roleId: string, used: number) => {
    const at = hiddenRoles.get(`${node}\0${roleId}`);
    return at !== undefined && at >= used;
  };
  const isHiddenModel = (node: string, k: Agent, model: string, used: number) => {
    const cAt = hiddenModels.get(modelSlotKey(node, k, model));
    if (cAt !== undefined && cAt >= used) return true;
    const rAt = hiddenModels.get(rawSlotKey(node, k, model));
    return rAt !== undefined && rAt >= used;
  };

  const entries: Entry[] = [];
  // Persona-less roles differ from a plain model only by name/avatar; prefer the role card and
  // suppress the duplicate plain model card for the same (node, agent, model) (kumo, 2026-12-14).
  const plainRoleByModel = new Map<string, Entry>();
  const registerPlainRole = (node: string, r: Role, entry: Entry) => {
    if (r.persona?.trim()) return;
    const key = modelSlotKey(node, r.agent, r.model);
    const prev = plainRoleByModel.get(key);
    if (!prev || entry.used > prev.used) plainRoleByModel.set(key, entry);
  };
  let order = 0;
  // A generic card (no agent) is no card of the hand: it is put on a kind's card as it is named.
  for (const r of roles) {
    if (!r.agent) continue;
    const entry: Entry = {
      card: { key: `role:${r.id}`, name: roleTitle(r, name), agent: r.agent, avatar: r.avatar, role: r, body: { role: r.id } },
      used: r.used ?? 0,
      isRole: true,
      isFar: false,
      order: order++,
    };
    entries.push(entry);
    registerPlainRole("", r, entry);
  }
  for (const n of extra?.far ?? []) {
    const shared = new Set(n.kinds);
    for (const r of n.roles) {
      if (!shared.has(r.agent)) continue;
      if (isHiddenRole(n.id, r.id, r.used ?? 0)) continue;
      const entry: Entry = {
        card: {
          key: `far:${n.id}:role:${r.id}`,
          name: roleTitle(r, name),
          agent: r.agent,
          avatar: r.avatar,
          role: r,
          node: { id: n.id, name: n.name },
          body: { node: n.id, agent: r.agent, role: r.id },
        },
        used: r.used ?? 0,
        isRole: true,
        isFar: true,
        order: order++,
      };
      entries.push(entry);
      registerPlainRole(n.id, r, entry);
    }
  }
  // Restore exact recent non-role launch configs (model, effort, preset, start key, avatar) per
  // (node, agent, model) instead of collapsing them into a bare default-model agent card.
  const localKindSet = new Set(kinds);
  const farById = new Map((extra?.far ?? []).map((f) => [f.id, { node: f, shared: new Set(f.kinds) }]));
  const seenKeys = new Set<string>();
  const recentScoped = new Set<string>();
  for (const u of activeRecent) {
    const isFar = !!u.node;
    const nodeId = u.node ?? "";
    let nodeInfo: { id: string; name: string } | undefined;
    if (isFar) {
      const f = farById.get(nodeId);
      if (!f || !f.shared.has(u.agent)) continue;
      nodeInfo = { id: f.node.id, name: f.node.name };
    } else if (!localKindSet.has(u.agent)) {
      continue;
    }
    const model = u.model && knownModel(u.model) ? u.model : "";
    const used = u.used ?? 0;
    if (isHiddenModel(nodeId, u.agent, model, used)) continue;
    const plainRole = plainRoleByModel.get(modelSlotKey(nodeId, u.agent, model));
    if (plainRole) {
      plainRole.used = Math.max(plainRole.used, used);
      recentScoped.add(`${nodeId}/${u.agent}`);
      continue;
    }
    const key = isFar
      ? model
        ? `far:${u.node}:kind:${u.agent}:${model}`
        : `far:${u.node}:kind:${u.agent}`
      : model
        ? `kind:${u.agent}:${model}`
        : `kind:${u.agent}`;
    if (seenKeys.has(key)) continue;
    seenKeys.add(key);
    recentScoped.add(`${nodeId}/${u.agent}`);
    entries.push({
      card: {
        key,
        name: model || name(u.agent),
        agent: u.agent,
        avatar: u.avatar || undefined,
        model: model || undefined,
        node: nodeInfo,
        body: {
          ...(nodeInfo ? { node: nodeInfo.id } : {}),
          agent: u.agent,
          ...(model ? { model } : {}),
          ...(u.effort ? { effort: u.effort } : {}),
          ...(u.preset ? { preset: u.preset } : {}),
          ...(u.attach ? { attach: u.attach } : {}),
        },
      },
      used,
      isRole: false,
      isFar,
      order: order++,
    });
  }
  for (const k of kinds) {
    const key = `kind:${k}`;
    if (seenKeys.has(key)) continue;
    // If a specific recent model config was restored for this kind, keep the bare default card
    // at the unused tail so it does not compete with the restored model card.
    const used = recentScoped.has(`/${k}`) ? 0 : (extra?.used?.get(k) ?? 0);
    if (isHiddenModel("", k, "", used)) continue;
    const plainRole = plainRoleByModel.get(modelSlotKey("", k, ""));
    if (plainRole) {
      plainRole.used = Math.max(plainRole.used, used);
      continue;
    }
    entries.push({
      card: { key, name: name(k), agent: k, body: { agent: k } },
      used,
      isRole: false,
      isFar: false,
      order: order++,
    });
  }
  for (const n of extra?.far ?? []) {
    for (const k of n.kinds) {
      const key = `far:${n.id}:kind:${k}`;
      if (seenKeys.has(key)) continue;
      const used = recentScoped.has(`${n.id}/${k}`) ? 0 : (extra?.farKindsUsed?.[`${n.id}/${k}`] ?? 0);
      if (isHiddenModel(n.id, k, "", used)) continue;
      const plainRole = plainRoleByModel.get(modelSlotKey(n.id, k, ""));
      if (plainRole) {
        plainRole.used = Math.max(plainRole.used, used);
        continue;
      }
      entries.push({
        card: {
          key,
          name: name(k),
          agent: k,
          node: { id: n.id, name: n.name },
          body: { node: n.id, agent: k },
        },
        used,
        isRole: false,
        isFar: true,
        order: order++,
      });
    }
  }
  // Any recently used candidate (local or Link, role or bare kind) is mixed in descending order of
  // last use first; unused candidates keep roles before bare kinds and local before Link.
  entries.sort((a, b) => {
    if (a.used > 0 || b.used > 0) {
      if (b.used !== a.used) return b.used - a.used;
    }
    if (a.isRole !== b.isRole) return a.isRole ? -1 : 1;
    if (a.isFar !== b.isFar) return a.isFar ? 1 : -1;
    return a.order - b.order;
  });
  const out: Card[] = entries.map((e) => e.card);
  const more = kinds.map((k) => {
    const taken = new Set<string>();
    for (const r of roles) {
      if (r.agent !== k) continue;
      const raw = normModel(r.model);
      if (raw) taken.add(raw);
      const canon = canonicalModel(k, "", r.model);
      if (canon) taken.add(canon);
    }
    for (const c of out) {
      if (c.node || c.role || c.agent !== k || !c.body.model) continue;
      taken.add(c.body.model);
      const canon = canonicalModel(k, "", c.body.model);
      if (canon) taken.add(canon);
    }
    return othersOf(choicesFor(k), taken).filter((m) => !isHiddenModel("", k, m.value, 0));
  });
  for (let i = 0; out.length < LEAST && more.some((m) => i < m.length); i++)
    kinds.forEach((k, n) => {
      const m = more[n]![i];
      if (m && out.length < LEAST) out.push({ key: `kind:${k}:${m.value}`, name: name(k), agent: k, model: m.name, body: { agent: k, model: m.value } });
    });
  return out.slice(0, most);
}

/** Drill-down path controlled by the bottom ribbon under the fan wheel (kumo, 2026-12-13):
 *  - recommended: default mixed recommendation hand (existing behavior);
 *  - server: all role cards of the selected server (local host "" or a linked node id);
 *  - agent: all selectable model cards of the selected agent kind on that server. */
export type HandDrill =
  | { level: "recommended" }
  | { level: "server"; node: string }
  | { level: "agent"; node: string; agent: Agent };

export type ServerChip = { id: string; name: string; avatar?: string; kinds: readonly Agent[]; roles: readonly Role[] };

/** Build the role-card deck for a selected server (all its roles sorted by recency; falls back to
 *  its available agent kinds when the server has no roles yet so the wheel is never empty). */
export function serverRoleCards(server: ServerChip, name: (k: Agent) => string): Card[] {
  const shared = new Set(server.kinds);
  const isNode = server.id !== "";
  const nodeInfo = isNode ? { id: server.id, name: server.name } : undefined;
  const roles = [...server.roles]
    .filter((r) => (isNode ? shared.has(r.agent) : !!r.agent))
    .sort((a, b) => (b.used ?? 0) - (a.used ?? 0));
  if (roles.length > 0) {
    return roles.map((r) => ({
      key: isNode ? `far:${server.id}:role:${r.id}` : `role:${r.id}`,
      name: roleTitle(r, name),
      agent: r.agent,
      avatar: r.avatar,
      role: r,
      node: nodeInfo,
      body: isNode ? { node: server.id, agent: r.agent, role: r.id } : { role: r.id },
    }));
  }
  return server.kinds.map((k) => ({
    key: isNode ? `far:${server.id}:kind:${k}` : `kind:${k}`,
    name: name(k),
    agent: k,
    node: nodeInfo,
    body: isNode ? { node: server.id, agent: k } : { agent: k },
  }));
}

/** Build the selectable model-card deck for a chosen agent kind on a server. Each model becomes a
 *  first-class card with its own effort slider and working directory picker. */
export function agentModelCards(
  agent: Agent,
  asked: AgentChoices | undefined,
  name: (k: Agent) => string,
  nodeInfo?: { id: string; name: string },
  opts?: { preset?: string; attach?: string },
): Card[] {
  const ordered = defaultFirst(asked?.models ?? [], draftDefault(asked).def).filter((m) => knownModel(m.value));
  const extra = {
    ...(opts?.preset ? { preset: opts.preset } : {}),
    ...(opts?.attach ? { attach: opts.attach } : {}),
  };
  if (ordered.length === 0) {
    return [
      {
        key: nodeInfo ? `far:${nodeInfo.id}:kind:${agent}` : `kind:${agent}`,
        name: name(agent),
        agent,
        node: nodeInfo,
        body: { ...(nodeInfo ? { node: nodeInfo.id } : {}), agent, ...extra },
      },
    ];
  }
  return ordered.map((m) => ({
    key: nodeInfo
      ? m.default
        ? `far:${nodeInfo.id}:kind:${agent}`
        : `far:${nodeInfo.id}:kind:${agent}:${m.value}`
      : m.default
        ? `kind:${agent}`
        : `kind:${agent}:${m.value}`,
    name: m.name,
    agent,
    avatar: m.avatar || undefined,
    model: m.name,
    sub: m.group || (m.default ? t("effort.default") : ""),
    node: nodeInfo,
    body: {
      ...(nodeInfo ? { node: nodeInfo.id } : {}),
      agent,
      model: m.value,
      ...extra,
    },
  }));
}

/** The cards and drill-down server/agent metadata for the empty channel's hand: drawn as the
 *  channel's own node draws it (kumo, 2026-12-15), every read through the channel as the + panel
 *  reads there (docs/link.md "对方 agent 的操作" rule one): that node's roles and kinds, the online
 *  Iridiums it links with their roles and shared kinds, this person's recent uses as it keeps them;
 *  node IDs as it names them. */
function useHandData(phone: boolean, channel: string, at: At, drill: HandDrill, preset: string, attach: string) {
  // The channel the reads go through: another node's (its own reads answered there), else none.
  const via = isFar(channel) ? channel : undefined;
  const me = useMe().data;
  // Who is offered the linked Iridiums and the recent uses: as the + panel has its tabs there (a
  // node's channel: one with this host's use); here, a manager.
  const full = via ? canUseHost(me) : manages(me);
  const rolesVer = useCarried<number>("roles") ?? 0;
  const roles = useRoles(farNode(channel));
  const bound = roles.filter((r) => r.agent);
  const info = useQuery(agentsAt(channel)).data;
  // The kinds detected, the one this person started last first: of this Iridium's own sessions;
  // a node's channel's come with its recent uses.
  const list = useList();
  const used = kindsUsed(via ? undefined : list, me?.id);
  const kinds = AGENTS.filter((k) => (info ?? []).some((a) => a.agent === k && !a.missing)).sort((a, b) => (used.get(b) ?? 0) - (used.get(a) ?? 0));
  const kindName = (k: Agent) => (info ?? []).find((a) => a.agent === k)?.name || agentName(k);
  // The channel's node's apps (the + panel's): the online linked Iridiums it offers, mixed in.
  const here = useApps().data;
  const appsData = useAppsAt(channel).data;
  const ownName = via ? nodeIn(farNode(channel)!, here?.apps).name : here?.ownName || here?.apps?.find((a) => a.host)?.name || t("group.here");
  const farNodes = full ? (appsData?.apps ?? []).filter((a) => a.type === "iridium" && a.online && a.far) : [];
  const farRoleResults = useQueries({
    queries: farNodes.map((a) => ({ ...farRolesQ(a.id, via, rolesVer), placeholderData: keepPreviousData })),
  });
  const farKindsUsed = useQuery({ ...farKindsUsedQ(rolesVer, via), placeholderData: keepPreviousData, enabled: farNodes.length > 0 }).data;
  const recent = useQuery({ ...recentKindsQ(rolesVer, via), placeholderData: keepPreviousData, enabled: full }).data;
  const logins = appsData?.logins ?? [];
  const farHand: FarNodeHand[] = farNodes.map((a, i) => ({
    id: a.id,
    name: a.name,
    roles: farRoleResults[i]?.data ?? [],
    kinds: farShared(a, logins).map(farKind).filter((k): k is Agent => !!k),
  }));
  const servers: ServerChip[] = [];
  if (bound.length > 0 || kinds.length > 0) {
    servers.push({ id: "", name: ownName, kinds, roles });
  }
  for (let i = 0; i < farNodes.length; i++) {
    const a = farNodes[i]!;
    const f = farHand[i]!;
    const shared = new Set(f.kinds);
    if (f.kinds.length > 0 || f.roles.some((r) => shared.has(r.agent))) {
      servers.push({ id: a.id, name: a.name, avatar: a.avatar, kinds: f.kinds, roles: f.roles });
    }
  }
  const farCount = farHand.reduce((n, f) => {
    const shared = new Set(f.kinds);
    return n + f.kinds.length + f.roles.filter((r) => shared.has(r.agent)).length;
  }, 0);
  const few = bound.length + kinds.length + farCount < LEAST;
  // One query a kind, the kinds a fixed list: as many hooks at each draw.
  const asked = AGENTS.map((k) => useQuery({ ...choicesQ(k, at), enabled: few && kinds.includes(k) }).data);
  // Also read model catalogs for (node, agent) pairs that have a persona-less role or hidden card
  // so default/alias models resolve cleanly when deduplicating or filtering in handOf.
  const catalogKeys: { node: string; agent: Agent }[] = [];
  const seenCatalog = new Set<string>();
  const addCatalog = (node: string, agent: Agent) => {
    const k = `${node}\0${agent}`;
    if (seenCatalog.has(k)) return;
    seenCatalog.add(k);
    catalogKeys.push({ node, agent });
  };
  for (const r of bound) if (!r.persona?.trim()) addCatalog("", r.agent);
  for (const f of farHand) {
    const shared = new Set(f.kinds);
    for (const r of f.roles) if (shared.has(r.agent) && !r.persona?.trim()) addCatalog(f.id, r.agent);
  }
  for (const u of recent ?? []) if (u.hidden && !u.role && u.agent) addCatalog(u.node ?? "", u.agent);
  const catalogResults = useQueries({
    queries: catalogKeys.map(({ node, agent }) => ({
      ...choicesQ(agent, node ? farAt(node, agent, via) : at),
      placeholderData: keepPreviousData,
    })),
  });
  const catalogByKey = new Map<string, AgentChoices>();
  catalogKeys.forEach(({ node, agent }, i) => {
    const data = catalogResults[i]?.data;
    if (data) catalogByKey.set(`${node}\0${agent}`, data);
  });
  const drillAt: At = drill.level === "agent" && drill.node ? farAt(drill.node, drill.agent, via) : at;
  const drillChoices = useQuery({
    ...choicesQ(drill.level === "agent" ? drill.agent : "claude", drillAt),
    enabled: drill.level === "agent",
  }).data;

  const recommended = handOf(
    roles,
    kinds,
    (k) => (few ? asked[AGENTS.indexOf(k)] : undefined),
    kindName,
    phone ? MOST_PHONE : MOST,
    {
      used,
      far: farHand,
      farKindsUsed,
      recent,
      choices: (k, node) => catalogByKey.get(`${node ?? ""}\0${k}`) ?? (!node && few ? asked[AGENTS.indexOf(k)] : undefined),
    },
  );

  let cards: Card[] = recommended;
  const activeServer = drill.level === "recommended" ? undefined : servers.find((s) => s.id === drill.node);
  if (drill.level === "server" && activeServer) {
    cards = serverRoleCards(activeServer, kindName);
  } else if (drill.level === "agent") {
    const nodeInfo = drill.node && activeServer ? { id: activeServer.id, name: activeServer.name } : undefined;
    cards = agentModelCards(drill.agent, drillChoices, kindName, nodeInfo, { preset, attach });
  }

  return { cards, roles, servers, kindName, activeServer, drillChoices };
}

/** Wheel geometry for a card centered at cx when the viewport center is at vx along a large
 *  fan-shaped wheel of radius R: returns live tilt angle (deg) and circular-arc drop (px). */
export function wheelArc(cx: number, vx: number, radius: number, maxDeg = 12) {
  const dx = cx - vx;
  const r = Math.max(-maxDeg, Math.min(maxDeg, (dx / radius) * (180 / Math.PI)));
  const rad = (r * Math.PI) / 180;
  const y = radius * (1 - Math.cos(rad));
  return { r, y };
}

/** The fan-wheel layout of all cards (the + card last), cw wide each, in a viewport w wide
 *  (kumo, 2026-12-13): keeps at least 86% of each card uncovered (> 80% visible area even with
 *  tilt). When all cards fit in w, centers the fan; when they overflow, starts from the left
 *  (rest = 0) so the extra cards curve off the right edge and rotate upright into center as the
 *  user scrolls horizontally. Exported for its test. */
export function fanOf(all: number, w: number, cw: number) {
  const narrow = w < 520;
  const pad = narrow ? 20 : 32;
  const n = Math.max(1, all - 1);
  const minPitch = cw * 0.86;
  const maxPitch = cw * 0.94;
  const pitch = all > 1 ? Math.min(maxPitch, Math.max(minPitch, (w - 2 * pad - cw) / n)) : 0;
  const span = pitch * (all - 1) + cw;
  const overflow = span + 2 * pad > w;
  const track = Math.max(w, span + 2 * pad);
  const x0 = overflow ? pad : (track - span) / 2;
  const radius = Math.max(narrow ? 1100 : 1800, narrow ? w * 2.8 : w * 2.4);
  const maxDeg = narrow ? 11 : 12;
  const slot = (i: number, scrollLeft = 0) => {
    const x = x0 + i * pitch;
    const vx = overflow ? scrollLeft + w / 2 : track / 2;
    const { r, y } = wheelArc(x + cw / 2, vx, radius, maxDeg);
    return { x, r, y };
  };
  return { track, rest: 0, pitch, radius, maxDeg, overflow, slot };
}

/** The room over the composer (h), and what 30vh is (top: a phone's hand starts there), at a
 *  window w wide. */
export type Room = { h: number; top: number; w: number };

/** The room the hand is laid out in, as it is now (now), or, while a touch screen's keyboard may be
 *  up (keys), never less than it was (held) at the same width: the keyboard (Android's, which
 *  shrinks the page: index.html interactive-widget=resizes-content) and the composer it brings up
 *  move the hand as a whole, never resize it (kumo, 2026-12-09). Exported for its test. */
export function steadyRoom(held: Room | null, now: Room, keys: boolean): Room {
  return keys && held && held.w === now.w && now.h < held.h ? held : now;
}

// The room last had with no keyboard up: a hand drawn while one is (a new channel opened from the
// composer) laid out in it too.
let lastRoom: Room | null = null;

/** A field the keyboard is for is focused. */
const typing = () => {
  const el = document.activeElement as HTMLElement | null;
  return !!el && (el.isContentEditable || el.tagName === "TEXTAREA" || (el.tagName === "INPUT" && !["button", "checkbox", "radio", "range", "submit"].includes((el as HTMLInputElement).type)));
};

/** The room under el (an element over the composer, 30vh tall its first child) as the hand is laid
 *  out in it (steadyRoom): its keyboard may be up on a touch screen (not fine) while a field is
 *  focused, and for a second after, till the room is back. On iOS the page is not shrunk (the
 *  keyboard covers it, the page panned up): the room is as it was anyway. */
function useSteadyRoom(el: RefObject<HTMLDivElement | null>, there: boolean): Room | null {
  const [room, setRoom] = useState<Room | null>(null);
  useLayoutEffect(() => {
    const box = el.current;
    if (!box) return;
    let held = lastRoom;
    let grace = 0;
    let timer = 0;
    const read = () => {
      const now = { h: box.clientHeight, top: (box.firstElementChild as HTMLElement | null)?.offsetHeight ?? 0, w: innerWidth };
      const keys = !fine() && (typing() || performance.now() < grace);
      held = steadyRoom(held, now, keys);
      // As it is, no field focused: the keyboard down.
      if (held === now && !typing()) (grace = 0), (lastRoom = now);
      setRoom((r) => (r && r.h === held!.h && r.top === held!.top && r.w === held!.w ? r : held));
    };
    // Focus gone, the keyboard goes down after it: held till the room is back, or a second on.
    const out = () => {
      grace = performance.now() + 1000;
      clearTimeout(timer);
      timer = window.setTimeout(read, 1050);
    };
    const ro = new ResizeObserver(read);
    ro.observe(box);
    document.addEventListener("focusin", read);
    document.addEventListener("focusout", out);
    read();
    return () => {
      ro.disconnect();
      document.removeEventListener("focusin", read);
      document.removeEventListener("focusout", out);
      clearTimeout(timer);
    };
  }, [there]);
  return room;
}

/** Resting composer clearance (one line + dock bottom inset): expanding the composer with
 *  multiline drafts, attachments, or quotes never shifts or resizes the empty-channel hand. */
const HAND_BOTTOM = "calc(var(--phone-dock-bottom) + var(--phone-dock-h))";

/** The most names shown in hand at once (another draw: HandNameBar's 换一批), and of them the most
 *  generic cards. */
const NAMES = 24;
const GENERICS = 8;
/** The naming panel's tab of the generic cards in no folder (未分组). */
const UNGROUPED = "\0";

type NamingState = {
  cardKey: string;
  targetIdx: number;
  node?: string;
  /** The draw shown under 随机 (handNameCandidates' seed, the generic cards' order). */
  seed: number;
  /** The tab: "" 随机; a folder's path; UNGROUPED. */
  tab: string;
  prefixSlots: { x: number; y: number; r: number }[];
  anchorScrollLeft: number;
};

/** A card the naming panel shows in hand: a generic role card, or a name of the pool. */
type NameItem = { key: string; generic?: Role; entry?: NamePoolEntry };

/** p, picked of the hand's card c, with generic card g put on (its reserved name, face and colour;
 *  its label and persona the start's, as body.role; a bound role's card says its own agent, model,
 *  preset and key with it, its effort as picked: the generic card with an agent, as the server
 *  starts one), or, g none, with none on: id its name and colour where given. A generic card with
 *  no reserved name keeps the name it has unless that was another's reserved one (fresh: another). */
export function wear(c: Card, p: Card, g: Role | undefined, id: { nick?: string; color?: Color }, fresh?: () => string | undefined): Card {
  const { role: _, ...rest } = p.body;
  let body: NewMember = rest;
  if (c.role) {
    const { agent: _a, model: _m, preset: _p, attach: _k, ...own } = rest;
    const r = c.role;
    body = g
      ? { ...own, agent: r.agent, ...(r.model ? { model: r.model } : {}), ...(r.preset ? { preset: r.preset } : {}), ...(r.attach ? { attach: r.attach } : {}) }
      : { ...own, role: r.id };
  }
  if (g) body.role = g.id;
  const reserved = [p.generic?.agentName, c.role?.agentName].map((n) => n?.trim().toLowerCase()).filter(Boolean);
  const kept = body.nick && !reserved.includes(body.nick.toLowerCase()) ? body.nick : fresh?.();
  const nick = g ? g.agentName?.trim() || kept : (id.nick ?? body.nick);
  const color = (g ? g.color : id.color) || body.color;
  return {
    ...p,
    generic: g,
    name: g?.agentName?.trim() || c.name,
    body: { ...body, ...(nick ? { nick } : {}), ...(color ? { color } : {}) },
  };
}

type ExitingCard = {
  key: string;
  card: Card;
  hue: number;
  transform: string;
  zIndex: number;
};

/** The hand, anchored over the resting composer height, while show; it fades as it goes. */
export function Hand({ channel, show: blank }: { channel: string; show: boolean }) {
  const lang = useLang();
  const qc = useQueryClient();
  const phone = useMedia(PHONE);
  const far = isFar(channel);
  const me = useMe().data;
  const canReadPool = canUseAll(me);
  const where: At = far ? { channel } : HERE;
  const [drill, setDrill] = useState<HandDrill>({ level: "recommended" });
  const [drillPreset, setDrillPreset] = useState("");
  const [drillAttach, setDrillAttach] = useState("");
  const [naming, setNaming] = useState<NamingState | null>(null);
  const [exiting, setExiting] = useState<ExitingCard | null>(null);
  const exitTimer = useRef(0);
  const { cards, roles, servers, kindName, activeServer, drillChoices } = useHandData(phone, channel, where, drill, drillPreset, drillAttach);
  // If a previously selected server goes offline/disappears, gracefully return to recommended.
  if (drill.level !== "recommended" && !activeServer) {
    setDrill({ level: "recommended" });
  }
  const drillKey = drill.level === "recommended" ? "rec" : drill.level === "server" ? `srv:${drill.node}` : `agt:${drill.node}:${drill.agent}`;
  const exitNaming = useCallback(() => setNaming(null), []);
  const enterServer = (node: string) => {
    setNaming(null);
    setDrillPreset("");
    setDrillAttach("");
    setDrill({ level: "server", node });
  };
  const enterAgent = (node: string, agent: Agent) => {
    setNaming(null);
    setDrillPreset("");
    setDrillAttach("");
    setDrill({ level: "agent", node, agent });
  };
  const backToRecommended = () => {
    setNaming(null);
    setDrillPreset("");
    setDrillAttach("");
    setDrill({ level: "recommended" });
  };
  const picked = usePicks(channel);
  const dealtHere = useDealt(channel);
  // None in a channel made at another Iridium's folder (addingAt): its agents are that node's,
  // added through the + on its tab, not this one's roles (2026-12-08).
  const show = blank && !dealtHere && !addingAt(channel);
  const [there, setThere] = useState(show);
  if (show && !there) setThere(true);

  // The names held: the channel's own node's pool, and each far node's with a card in the hand or
  // drilled into or being named, read as the hand shows (a card's 已占用 right at its first draw).
  const basePoolNode = far ? farNode(channel) : undefined;
  const localPool = useQuery({ ...namePoolQ(basePoolNode), enabled: there && (far || canReadPool), placeholderData: keepPreviousData }).data;
  const activeFarPoolNode = naming?.node || (drill.level !== "recommended" && drill.node ? drill.node : undefined);
  const farPoolNodes = [...new Set([activeFarPoolNode, ...cards.map((c) => c.node?.id)])].filter((n): n is string => !!n && n !== basePoolNode);
  const farPools = useQueries({ queries: farPoolNodes.map((n) => ({ ...namePoolQ(n), enabled: there && canReadPool, placeholderData: keepPreviousData })) });
  const poolFor = (node?: string): NamePool | undefined => (!node || node === basePoolNode ? localPool : (farPools[farPoolNodes.indexOf(node)]?.data as NamePool | undefined));

  // If the card being named was unpicked or vanished, leave naming mode cleanly.
  const namingTarget = naming ? cards.find((c) => c.key === naming.cardKey) : undefined;
  const namingPicked = naming ? picked.find((p) => p.key === naming.cardKey) : undefined;
  if (naming && (!namingTarget || !namingPicked)) {
    setNaming(null);
  }

  useEffect(() => {
    if (!naming) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        setNaming(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [naming]);

  useEffect(() => () => clearTimeout(exitTimer.current), []);

  // Each card its face's colour, a mark's its agent's (BRAND), only nudged apart from one alike.
  const hues = useHueNumbers(cards.map((c) => [c.key, c.avatar, BRAND[c.agent]]), CARD_GAP);
  // The card last pointed at or pressed: the + card's foot is it, small, to edit; while any is
  // picked, the one picked last, whatever is pointed at (kumo, 2026-12-07).
  const [pointed, setNear] = useState<Card | null>(null);
  const pickedLocal = picked.filter((c) => !c.node);
  const near = pickedLocal.length ? pickedLocal[pickedLocal.length - 1]! : pointed && !pointed.node ? pointed : null;
  // The fan's room: the pane's width, read as it changes (the cards closer as it narrows).
  const box = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setW(el.clientWidth));
    ro.observe(el);
    setW(el.clientWidth);
    return () => ro.disconnect();
  }, [there]);
  // The room it is laid out in, steady as a keyboard comes up (useSteadyRoom): the hand as tall as
  // the room had, its foot on the composer, so the keyboard and the composer push it up whole.
  const roomRef = useRef<HTMLDivElement>(null);
  const room = useSteadyRoom(roomRef, there);
  const cw = phone ? 140 : 164;
  const ch = phone ? 180 : 212;
  const n = cards.length;
  const showMore = drill.level !== "agent" && !naming;
  const totalSlots = showMore ? n + 1 : n;
  const fan = useMemo(() => fanOf(totalSlots, w, cw), [totalSlots, w, cw]);

  // Naming: the free names (its own first, then the ones added, then a draw of the built-in ones).
  const namingPool = naming ? poolFor(naming.node) : undefined;
  const otherTakenNames = useMemo(() => {
    const s = new Set<string>();
    if (!naming) return s;
    for (const p of picked) {
      if (p.key !== naming.cardKey && p.body.nick) s.add(p.body.nick.trim().toLowerCase());
    }
    return s;
  }, [naming, picked]);
  // The card's own reserved name: its role's (a generic card's is said by its own card).
  const namingOwn = namingTarget?.role?.agentName;
  const namingNick = namingPicked?.body.nick;
  // The generic role cards of where a card starts, to put on it.
  const genericsOf = (c: Card) => (c.node ? (servers.find((x) => x.id === c.node!.id)?.roles ?? []) : roles).filter((r) => !r.agent);
  const namingGenerics = useMemo(() => (namingTarget ? genericsOf(namingTarget) : []), [namingTarget, servers, roles]);
  const namingHeld = useCallback((g: Role) => genericHeld(g, namingPool, otherTakenNames), [namingPool, otherTakenNames]);
  // What the panel shows in hand: under 随机 a draw of the generic cards (the one on first; one
  // held 已占用) and of the free names; under a folder (or 未分组), its generic cards.
  const naming_ = useMemo(() => {
    if (!naming) return { items: [] as NameItem[], more: false };
    if (naming.tab) {
      const gs = cardsIn(namingGenerics, naming.tab === UNGROUPED ? "" : naming.tab);
      return { items: gs.map((g): NameItem => ({ key: `gen:${g.id}`, generic: g })), more: false };
    }
    const on = namingPicked?.generic;
    const rest = namingGenerics.filter((g) => g.id !== on?.id);
    const gs = [...(on ? [on] : []), ...seeded(rest, (g) => g.id, naming.seed)].slice(0, GENERICS);
    const room = NAMES - gs.length;
    const names = handNameCandidates(namingPool, namingOwn, otherTakenNames, on ? undefined : namingNick, room, naming.seed);
    return {
      items: [...gs.map((g): NameItem => ({ key: `gen:${g.id}`, generic: g })), ...names.map((e): NameItem => ({ key: `name:${e.name}`, entry: e }))],
      more: namingGenerics.length > GENERICS || moreNames(namingPool, namingOwn, otherTakenNames, room),
    };
  }, [naming, namingGenerics, namingPicked, namingPool, namingOwn, otherTakenNames, namingNick]);
  const namingItems = naming_.items;
  const prefixCards = naming ? cards.slice(0, Math.min(cards.length, naming.targetIdx + 1)) : cards;

  // Track width expands behind the anchored card during naming mode without shifting its x.
  const namingLayout = useMemo(() => {
    if (!naming) return null;
    const lastPrefix = naming.prefixSlots[naming.prefixSlots.length - 1] ?? { x: 24, y: 0, r: 0 };
    const pitch = fan.pitch || Math.round(cw * 0.9);
    const gap = phone ? 12 : 16;
    const startX = lastPrefix.x + pitch + gap;
    const pad = w < 520 ? 20 : 32;
    const endX = namingItems.length > 0 ? startX + (namingItems.length - 1) * pitch + cw + pad : lastPrefix.x + cw + pad;
    const track = Math.max(w, fan.track, endX);
    return { pitch, startX, track, overflow: track > w };
  }, [naming, namingItems.length, fan.pitch, fan.track, cw, w, phone]);

  const activeTrack = namingLayout ? namingLayout.track : fan.track;
  const activeOverflow = namingLayout ? namingLayout.overflow : fan.overflow;

  const strip = useRef<HTMLDivElement>(null);
  // Key-indexed slot map prevents unmount/reorder ref collisions that previously left replacement
  // cards stranded upright at (0, 0) after deleting a card from a full hand.
  const slots = useRef(new Map<string, HTMLDivElement>());
  const setSlotRef = useCallback((key: string, el: HTMLDivElement | null) => {
    if (el) slots.current.set(key, el);
    else slots.current.delete(key);
  }, []);
  const wheelRaf = useRef(0);
  const glideTimer = useRef(0);
  const scrollingUntil = useRef(0);
  const prevKeysRef = useRef("");
  const prevDrillRef = useRef(drillKey);
  const prevNamingKeyRef = useRef<string | null>(null);

  const orderedKeys = useMemo(() => {
    if (naming) {
      return [...prefixCards.map((c) => c.key), ...namingItems.map((e) => e.key)];
    }
    return showMore ? [...cards.map((c) => c.key), "__more__"] : cards.map((c) => c.key);
  }, [naming, prefixCards, namingItems, cards, showMore]);
  const slotKeysStr = orderedKeys.join("\0");

  const clearGlide = useCallback(() => {
    if (glideTimer.current) {
      clearTimeout(glideTimer.current);
      glideTimer.current = 0;
    }
    for (const node of slots.current.values()) {
      if (node.style.transition) node.style.transition = "";
    }
  }, []);

  // Apply each card's live GPU transform directly to its slot element (never via React inline
  // style) so re-renders never overwrite or fight live wheel rotation during momentum scrolls.
  const syncWheel = useCallback(
    (animateMoved = false) => {
      const el = strip.current;
      if (!el || !w) return;
      const sl = el.scrollLeft;
      if (animateMoved) {
        clearGlide();
      }
      let animated = false;
      if (naming && namingLayout) {
        const vx = namingLayout.overflow ? sl + w / 2 : namingLayout.track / 2;
        for (let i = 0; i < prefixCards.length; i++) {
          const key = prefixCards[i]!.key;
          const node = slots.current.get(key);
          if (!node) continue;
          const p = naming.prefixSlots[i] ?? fan.slot(i, sl);
          node.style.transform = `translate3d(${p.x.toFixed(1)}px, ${p.y.toFixed(1)}px, 0) rotate(${p.r.toFixed(2)}deg)`;
        }
        for (let j = 0; j < namingItems.length; j++) {
          const key = namingItems[j]!.key;
          const node = slots.current.get(key);
          if (!node) continue;
          const x = namingLayout.startX + j * namingLayout.pitch;
          const { r, y } = wheelArc(x + cw / 2, vx, fan.radius, fan.maxDeg);
          node.style.transform = `translate3d(${x.toFixed(1)}px, ${y.toFixed(1)}px, 0) rotate(${r.toFixed(2)}deg)`;
        }
        return;
      }
      for (let i = 0; i < orderedKeys.length; i++) {
        const key = orderedKeys[i]!;
        const node = slots.current.get(key);
        if (!node) continue;
        const p = fan.slot(i, sl);
        const nextTransform = `translate3d(${p.x.toFixed(1)}px, ${p.y.toFixed(1)}px, 0) rotate(${p.r.toFixed(2)}deg)`;
        if (animateMoved && node.style.transform && node.style.transform !== nextTransform) {
          node.style.transition = "transform var(--dur-3) var(--ease-spring)";
          animated = true;
        }
        node.style.transform = nextTransform;
      }
      if (animated) {
        glideTimer.current = window.setTimeout(clearGlide, 250);
      }
    },
    [fan, w, naming, namingLayout, prefixCards, namingItems, orderedKeys, cw, clearGlide],
  );

  const onStripScroll = useCallback(() => {
    clearGlide();
    scrollingUntil.current = performance.now() + 140;
    if (wheelRaf.current) return;
    wheelRaf.current = requestAnimationFrame(() => {
      wheelRaf.current = 0;
      syncWheel(false);
    });
  }, [syncWheel, clearGlide]);

  useEffect(
    () => () => {
      if (wheelRaf.current) cancelAnimationFrame(wheelRaf.current);
      clearGlide();
    },
    [clearGlide],
  );

  // Non-passive wheel listener: lets macOS trackpad horizontal swipes (deltaX) run natively at
  // 120Hz with full momentum, while cleanly turning pure vertical mouse/trackpad scroll into
  // horizontal wheel rotation without vertical overscroll bounce.
  useEffect(() => {
    const el = strip.current;
    if (!el || !there) return;
    const onWheel = (e: WheelEvent) => {
      if (activeTrack <= w) return;
      const scale = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? w : 1;
      const dx = e.deltaX * scale;
      const dy = e.deltaY * scale;
      // Native horizontal scroll (Mac trackpad two-finger swipe, tilt wheel, diagonal swipe).
      if (Math.abs(dx) > 0 && Math.abs(dy) <= Math.abs(dx) * 2.5) return;
      if (dy === 0) return;
      const max = el.scrollWidth - el.clientWidth;
      if (max <= 0) return;
      if ((dy < 0 && el.scrollLeft <= 0) || (dy > 0 && el.scrollLeft >= max - 1)) return;
      e.preventDefault();
      el.scrollLeft += dy;
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [activeTrack, w, there]);

  // Reset scroll position ONLY on initial mount, viewport width change, or explicit drill-down
  // transition — never on hover/pick re-renders or naming-mode pixel-locked entries.
  useLayoutEffect(() => {
    const el = strip.current;
    if (!el || !w || naming) return;
    el.scrollTo({ left: fan.rest, behavior: "instant" });
  }, [fan.rest, w, there, drillKey]);

  // Keep wheel angles aligned synchronously after layout/card-count/card-list/drill/naming updates.
  useLayoutEffect(() => {
    const el = strip.current;
    const enteringNaming = naming && prevNamingKeyRef.current !== naming.cardKey;
    if (enteringNaming && el) {
      el.scrollLeft = naming.anchorScrollLeft;
    }
    const keysChanged = prevKeysRef.current !== "" && prevKeysRef.current !== slotKeysStr;
    const sameDrill = prevDrillRef.current === drillKey;
    const shouldGlide = keysChanged && sameDrill && !naming && prevNamingKeyRef.current === null && performance.now() >= scrollingUntil.current;
    prevKeysRef.current = slotKeysStr;
    prevDrillRef.current = drillKey;
    prevNamingKeyRef.current = naming?.cardKey ?? null;
    syncWheel(shouldGlide);
  }, [syncWheel, there, drillKey, slotKeysStr, naming]);

  /** Card i pressed on a strip that scrolls: spin it smoothly toward the center of the wheel. */
  const toward = (i: number) => strip.current?.scrollTo({ left: Math.max(0, Math.min(fan.track - w, fan.slot(i).x + cw / 2 - w / 2)), behavior: "smooth" });

  const openNamingFor = (c: Card, idx: number) => {
    if (naming?.cardKey === c.key) {
      setNaming(null);
      return;
    }
    const sl = strip.current?.scrollLeft ?? 0;
    const prefixSlots = Array.from({ length: idx + 1 }, (_, i) => fan.slot(i, sl));
    const node = c.node?.id ?? basePoolNode;
    if (node && canReadPool) void qc.prefetchQuery(namePoolQ(node));
    setNaming({
      cardKey: c.key,
      targetIdx: idx,
      node,
      seed: 0,
      tab: "",
      prefixSlots,
      anchorScrollLeft: sl,
    });
  };

  /** The names the cards picked other than c have (lower case), and those and their colours. */
  const othersOf = (c: Card) => picked.filter((p) => p.key !== c.key).map((p) => ({ nick: p.body.nick, color: p.body.color }));
  const takenBy = (c: Card) => new Set(othersOf(c).map((o) => o.nick?.trim().toLowerCase()).filter((n): n is string => !!n));

  /** A name from the pool put on the card being named (a generic card on it taken off). */
  const pickNameCandidate = (e: NamePoolEntry) => {
    if (!naming || !namingPicked || !namingTarget) return;
    repick(channel, wear(namingTarget, namingPicked, undefined, { nick: e.name }));
    setNaming(null);
  };

  /** A generic role card put on the card being named (one whose reserved name is held is not put
   *  on: GenericHandCard). */
  const putGeneric = (g: Role) => {
    if (!naming || !namingPicked || !namingTarget) return;
    if (namingPicked.generic?.id !== g.id) repick(channel, wear(namingTarget, namingPicked, g, {}, () => drawHandIdentity(namingPool, undefined, othersOf(namingTarget)).nick));
    setNaming(null);
  };

  /** ↻ on picked card c: another identity at once, nothing opened (kumo, 2026-12-15): a generic
   *  card of where it starts with one of its own (its reserved name free) at random, another than
   *  the one on where there is another; else a free name and a free colour from the pool. */
  const reroll = (c: Card) => {
    const p = picked.find((x) => x.key === c.key);
    if (!p) return;
    const pool = poolFor(c.node?.id ?? basePoolNode);
    const taken = takenBy(c);
    const fits = genericsOf(c).filter((g) => hasIdentity(g) && !genericHeld(g, pool, taken));
    const g = anyOf(fits.filter((x) => x.id !== p.generic?.id)) ?? anyOf(fits);
    const draw = () => drawHandIdentity(pool, undefined, [...othersOf(c), { nick: p.body.nick, color: p.body.color }]);
    repick(channel, g ? wear(c, p, g, {}, () => draw().nick) : wear(c, p, undefined, draw()));
  };

  /** The tab of the naming panel shown (another draw under 随机 when it is pressed again). */
  const namingTab = (tab: string) => setNaming((cur) => (cur ? { ...cur, tab } : null));

  const pressCard = (as: Card, pointer: boolean, idx: number) => {
    if (!show) return;
    if (naming) {
      if (naming.cardKey === as.key) {
        setNaming(null);
      } else if (picked.some((x) => x.key === as.key)) {
        openNamingFor(as, idx);
      } else {
        setNaming(null);
      }
      return;
    }
    const alreadyOn = picked.some((x) => x.key === as.key);
    if (alreadyOn) {
      toggle(channel, as);
    } else {
      const nodePool = poolFor(as.node?.id ?? basePoolNode);
      const other = picked.map((p) => ({ nick: p.body.nick, color: p.body.color }));
      const drawn = drawHandIdentity(nodePool, as.role, other);
      const locked: Card = {
        ...as,
        body: {
          ...as.body,
          ...(drawn.nick && !as.body.nick ? { nick: drawn.nick } : {}),
          ...(drawn.color && !as.body.color ? { color: drawn.color } : {}),
        },
      };
      setNear(as.node ? null : locked);
      toggle(channel, locked);
      toward(idx);
    }
    if (pointer) keysToComposer(channel);
  };

  const startRemoveAnim = (c: Card) => {
    if (naming?.cardKey === c.key) setNaming(null);
    const el = slots.current.get(c.key);
    if (!el || !el.style.transform) return;
    clearTimeout(exitTimer.current);
    setExiting({
      key: c.key,
      card: c,
      hue: hues.get(c.key) ?? 250,
      transform: el.style.transform,
      zIndex: Number(el.style.zIndex || 1),
    });
    exitTimer.current = window.setTimeout(() => setExiting(null), 220);
  };

  if (!there) return null;
  // Keep enough vertical room under the wheel arc so cards curving into view at viewport edges
  // never clip their lower corners.
  const edge = wheelArc(w, w / 2, fan.radius, fan.maxDeg);
  const low = Math.max(
    edge.y + (cw / 2) * Math.sin((Math.abs(edge.r) * Math.PI) / 180),
    ...Array.from({ length: totalSlots }, (_, i) => fan.slot(i)).map((p) => p.y + (cw / 2) * Math.sin((Math.abs(p.r) * Math.PI) / 180)),
  );
  const foot = (phone ? 10 : 18) + Math.min(low, phone ? 36 : 48);
  // React owns only static positioning on the slot; transform is updated exclusively by syncWheel.
  const slotBox = (i: number): CSSProperties => ({ position: "absolute", left: 0, bottom: foot, zIndex: i + 1 });
  const hoverCard = (c: Card) => {
    if (performance.now() < scrollingUntil.current) return;
    setNear((prev) => (c.node ? (prev === null ? prev : null) : prev?.key === c.key ? prev : c));
  };
  const edgeMask: CSSProperties | undefined =
    naming && activeOverflow
      ? {
          WebkitMaskImage: "linear-gradient(to right, transparent 0, #000 24px, #000 calc(100% - 24px), transparent 100%)",
          maskImage: "linear-gradient(to right, transparent 0, #000 24px, #000 calc(100% - 24px), transparent 100%)",
        }
      : undefined;
  return (
    <>
    {/* The room over the resting composer, measured (its child: what 30vh is now). */}
    <div ref={roomRef} aria-hidden className="pointer-events-none invisible absolute inset-x-0 top-0" style={{ bottom: HAND_BOTTOM }}>
      <i className="absolute block h-[30vh] w-0" />
    </div>
    <div
      ref={box}
      onTransitionEnd={(e) => e.target === e.currentTarget && !show && setThere(false)}
      className={cn("pointer-events-none absolute inset-x-0 z-1 flex flex-col items-center justify-center transition-opacity duration-(--dur-3) ease-(--ease-out)", !room && "top-0", phone ? (room ? "" : "pt-[20vh]") : "pt-[2vh]", !show && "opacity-0")}
      style={room ? { bottom: HAND_BOTTOM, height: room.h, paddingTop: phone ? Math.round(room.top * 0.65) : undefined } : { bottom: HAND_BOTTOM }}
    >
      {/* Only the I and the r in the page's ink (kumo, 2026-12-07: in every language as written). */}
      <p className={cn("m-0 px-4 text-center tracking-[0.01em] text-ink-4", phone ? "mb-2 text-[calc(19px*var(--s))]" : "mb-8 text-[calc(26px*var(--s))]")}>
        <b className="font-bold text-ink">I</b>nvite any harness, <b className="font-bold text-ink">r</b>un anywhere.
      </p>
      {/* A large fan-shaped wheel strip that scrolls sideways where the fan does not fit (native
          Mac horizontal trackpad, vertical mouse wheel, touch swipe); cards curve smoothly along
          the wheel arc without mutating scrollWidth. */}
      <div
        ref={strip}
        onScroll={onStripScroll}
        className="no-bar pointer-events-auto w-full shrink-0 touch-pan-x overflow-x-auto overflow-y-hidden overscroll-x-contain"
        style={{ height: ch + foot + (phone ? 18 : 26), marginTop: phone ? 0 : 8, ...edgeMask }}
      >
        <div key={drillKey} className={cn("g-fade relative h-full overflow-hidden", phone && !activeOverflow && !naming && "g-drift")} style={{ width: activeTrack, "--drift-amp": "6px" } as CSSProperties}>
          {exiting && (
            <div
              aria-hidden
              data-card-exiting=""
              style={{ position: "absolute", left: 0, bottom: foot, zIndex: exiting.zIndex, transform: exiting.transform }}
              className="pointer-events-none"
            >
              <div
                style={{
                  "--tint": cardTint(exiting.hue, exiting.card.body.color || exiting.card.role?.color),
                  "--pop-from": "scale(0.88) translateY(10px)",
                  animation: "g-pop-out var(--dur-2) var(--ease-out) forwards",
                } as CSSProperties}
                className={cn(
                  "relative flex shrink-0 flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)]",
                  phone ? "h-45 w-35 p-3" : "h-53 w-41 p-3.5",
                )}
              >
                <span className={cn("absolute inset-x-0 top-0 bg-[color-mix(in_srgb,var(--tint)_22%,var(--paper))]", phone ? "h-12.5" : "h-[34%]")} />
                <span className={cn("relative mb-auto grid place-items-center overflow-hidden rounded-face bg-paper text-ink shadow-[0_0_0_0.5px_var(--edge)]", phone ? "size-11" : "size-13")}>
                  {exiting.card.avatar ? <img src={exiting.card.avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={exiting.card.agent} size={phone ? 24 : 28} />}
                </span>
                <span className={cn("relative block shrink-0 truncate font-semibold", phone ? "text-[14px] leading-4.5" : "text-[15px] leading-5")}>{exiting.card.name}</span>
              </div>
            </div>
          )}
          {prefixCards.map((c, i) => {
            const pCard = picked.find((x) => x.key === c.key);
            const isEditingName = naming?.cardKey === c.key;
            const dimBefore = !!naming && !pCard && i < naming.targetIdx;
            return (
              <div
                key={c.key}
                ref={(el) => setSlotRef(c.key, el)}
                style={{ ...slotBox(i), zIndex: isEditingName ? 20 : i + 1 }}
                className={cn("group", WHEEL_SLOT, dimBefore && "opacity-40 transition-opacity duration-(--dur-2)")}
              >
                <CardKey
                  c={c}
                  pickedCard={pCard}
                  naming={isEditingName}
                  channel={channel}
                  at={where}
                  hue={hues.get(c.key) ?? 250}
                  on={!!pCard}
                  phone={phone}
                  inRecommended={drill.level === "recommended"}
                  held={!!c.role?.agentName && nameHeld(poolFor(c.node?.id ?? basePoolNode), c.role.agentName)}
                  near={() => hoverCard(c)}
                  press={(as, pointer) => pressCard(as, pointer, i)}
                  retune={(as) => repick(channel, as)}
                  onPickName={() => openNamingFor(c, i)}
                  onReroll={() => reroll(c)}
                  onBeforeRemove={() => startRemoveAnim(c)}
                />
              </div>
            );
          })}
          {naming &&
            namingItems.map((e, j) => (
              <div key={e.key} ref={(el) => setSlotRef(e.key, el)} style={slotBox(prefixCards.length + j)} className={cn("g-fade", WHEEL_SLOT)}>
                {e.generic ? (
                  <GenericHandCard role={e.generic} current={namingPicked?.generic?.id === e.generic.id} held={namingPicked?.generic?.id !== e.generic.id && namingHeld(e.generic)} phone={phone} onPick={() => putGeneric(e.generic!)} />
                ) : (
                  <NameHandCard
                    entry={e.entry!}
                    current={!namingPicked?.generic && !!namingNick && namingNick.toLowerCase() === e.entry!.name.toLowerCase()}
                    phone={phone}
                    onPick={() => pickNameCandidate(e.entry!)}
                  />
                )}
              </div>
            ))}
          {showMore && (
            <div ref={(el) => setSlotRef("__more__", el)} style={slotBox(n)} className={WHEEL_SLOT}>
              <MoreCard phone={phone} channel={channel} near={near && !near.node && cards.some((c) => c.key === near.key) ? near : null} hue={near ? (hues.get(near.key) ?? 250) : 250} />
            </div>
          )}
        </div>
      </div>
      {naming ? (
        <HandNameBar
          tab={naming.tab}
          generics={namingGenerics}
          onBack={exitNaming}
          onTab={namingTab}
          onMore={naming_.more ? () => setNaming((cur) => (cur ? { ...cur, seed: cur.seed + 1 } : null)) : undefined}
        />
      ) : (
        <HandDrillBar
          drill={drill}
          servers={servers}
          activeServer={activeServer}
          kindName={kindName}
          choices={drillChoices}
          preset={drillPreset}
          attach={drillAttach}
          lang={lang}
          onRecommended={backToRecommended}
          onServer={enterServer}
          onAgent={enterAgent}
          onPrefetchAgent={(node, agent) => void qc.prefetchQuery(choicesQ(agent, node ? farAt(node, agent, where.channel) : where))}
          onPreset={setDrillPreset}
          onAttach={setDrillAttach}
        />
      )}
    </div>
    </>
  );
}

/** After a pointer's press on a card (computer): the keys the composer's of channel ch if they
 *  were nowhere, so Enter sends the cards picked. */
function keysToComposer(ch: string) {
  if (!fine() || (document.activeElement && document.activeElement !== document.body)) return;
  document.querySelector<HTMLElement>(`[data-keep="composer:${CSS.escape(ch)}"]`)?.focus({ preventScroll: true });
}

/** A card's live GPU-composited slot on the fan wheel (transform written via rAF in syncWheel). */
const WHEEL_SLOT = "will-change-transform";
/** Where a picked card's name pill may be (desktop, phone): right of the face (the card's padding
 *  and the face's size) with a gap, to the card's right edge; the pill hugs its right. */
const PILL_ROOM = ["top-11 right-2.5 left-18", "top-7 right-2 left-[61px]"] as const;
/** Smooth visual feedback transitions (color, shadow, ring) without vertical movement. */
const CARD_TRANS = "transition-[background-color,box-shadow,color] duration-(--dur-2) ease-(--ease-out)";


/** A role's card (or a kind's): face, name, what runs it, its working host/folder (clickable to
 *  open the file browser and change where this card starts), and its persona's first line, on the
 *  paper under a band of its colour. Picked: the band deepens (its colour whole, gone over to it
 *  as an animation, no gradient once there), raised a little, ticked; the rest as it was (kumo,
 *  2026-12-07). Exported for its test. */
export function CardKey({
  c,
  pickedCard,
  naming = false,
  channel,
  at,
  hue,
  on,
  phone,
  inRecommended = false,
  held = false,
  near,
  press,
  retune,
  onPickName,
  onReroll,
  onBeforeRemove,
}: {
  c: Card;
  pickedCard?: Card;
  naming?: boolean;
  channel: string;
  at: At;
  hue: number;
  on: boolean;
  phone: boolean;
  inRecommended?: boolean;
  /** Its role's reserved name is held by an agent now: 已占用, faint, not picked. */
  held?: boolean;
  near: () => void;
  press: (as: Card, pointer: boolean) => void;
  retune: (as: Card) => void;
  /** The name pill pressed: the naming panel. */
  onPickName?: () => void;
  /** The pill's ↻ pressed: another identity at once. */
  onReroll?: () => void;
  onBeforeRemove?: () => void;
}) {
  const lang = useLang();
  const qc = useQueryClient();
  const appsData = useApps().data;
  const full = useHostAccess();
  const filesHandle = useContext(FileBrowserHandle);
  const channelRow = useListRow(channel);
  const channelState = useSession(channel);
  const channelSession = channelRow ?? channelState;
  // Per-card working directory picked from the file browser (kumo, 2026-12-13).
  const [pickedDir, setPickedDir] = useState<{ display: string; place: string } | null>(null);
  // Per-card avatar overridden directly from the avatar disc (kumo, 2026-12-14).
  const [pickedAvatar, setPickedAvatar] = useState<string | undefined>(undefined);
  const [cropSrc, setCropSrc] = useState<string | null>(null);
  const avatarInput = useRef<HTMLInputElement>(null);
  const closeCrop = useCallback(() => {
    setCropSrc((prev) => {
      if (prev) URL.revokeObjectURL(prev);
      return null;
    });
  }, []);
  useEffect(() => () => { if (cropSrc) URL.revokeObjectURL(cropSrc); }, [cropSrc]);
  const cardAt = c.node ? farAt(c.node.id, c.agent, at.channel) : at;
  const models = useQuery(choicesQ(c.agent, cardAt)).data;
  // What runs it, a line each: the agent, its model, its effort; no "·" between (kumo,
  // 2026-12-07). A model not known (pi's "unknown/unknown"): none said.
  const def = draftDefault(models).def;
  const value = c.role?.model ?? c.body.model ?? "";
  const entry = value ? models?.models.find((m) => m.value === value || m.resolved === value || m.name === value) : def;
  const model = c.role
    ? roleModel(c.role, models?.models)
    : entry && knownModel(entry.value)
      ? entry.name
      : (c.model ?? (def && knownModel(def.value) ? def.name : ""));
  // A generic card put on it: its reserved name the title, its label and face (a picture uploaded
  // on the card still over it; none, the model's). A role's or generic card's label (职位) under
  // the title (KindLine). A role's reserved name another name took the place of: titled as a role
  // with none (its kind's name).
  const generic = pickedCard?.generic;
  const own = generic ?? c.role;
  const label = own?.name.trim() ?? "";
  const nickNow = pickedCard?.body.nick?.trim().toLowerCase();
  const renamed = !generic && !!c.role?.agentName?.trim() && !!nickNow && nickNow !== c.role.agentName.trim().toLowerCase();
  const titled = !!own?.agentName?.trim() && !renamed;
  const kindTitle = agentName(c.agent);
  const title = generic
    ? generic.agentName?.trim() || (c.role ? kindTitle : c.name)
    : renamed
      ? kindTitle
      : !c.role && c.body.model && entry && knownModel(entry.value)
        ? entry.name
        : c.name;
  const avatar = pickedAvatar || pickedCard?.body.avatar || (generic ? generic.avatar || entry?.avatar : c.avatar || entry?.avatar);
  // The effort it starts at: the one set on this card, else its role's, else the level last picked
  // for its model, else its last start's, else the agent's default.
  const [mine, setMine] = useState("");
  const effort = draftEffort(models, value, mine || c.role?.effort || pickedEffort(models, value) || c.body.effort || "");
  const withState = (level: string, cwdPlace?: string, nextAvatar?: string): Card => {
    const pickedModel = !c.role && entry && knownModel(entry.value) ? entry.value : c.body.model;
    const av = nextAvatar ?? pickedAvatar ?? pickedCard?.body.avatar ?? c.body.avatar;
    const body: NewMember = {
      ...c.body,
      ...(pickedCard?.body.nick ? { nick: pickedCard.body.nick } : {}),
      ...(pickedCard?.body.color ? { color: pickedCard.body.color } : {}),
      ...(generic && c.role
        ? { agent: c.role.agent, ...(c.role.model ? { model: c.role.model } : {}), ...(c.role.preset ? { preset: c.role.preset } : {}), ...(c.role.attach ? { attach: c.role.attach } : {}) }
        : {}),
      ...(generic ? { role: generic.id } : {}),
      ...(av ? { avatar: av } : {}),
      ...(pickedModel ? { model: pickedModel } : {}),
      ...(level ? { effort: level } : {}),
      ...(cwdPlace ? { cwd: cwdPlace } : {}),
    };
    return { ...c, generic, name: title, avatar: nextAvatar ?? avatar, body };
  };
  const setEffort = (level: string) => {
    setMine(level);
    notePicked(qc, c.agent, value, level, models);
    if (on) retune(withState(level, pickedDir?.place));
  };
  const farChannel = isFar(channel);
  const localHost = appsData?.ownName || appsData?.apps?.find((a) => a.host)?.name || t("group.here");
  const hostName = c.node
    ? c.node.name
    : farChannel
      ? nodeIn(farNode(channel)!, appsData?.apps).name
      : localHost;
  const defaultDir = c.node
    ? (addingAt(channel)?.node === c.node.id ? addingAt(channel)!.cwd : "")
    : farChannel
      ? (channelSession?.cwd ?? "")
      : (channelSession && !channelSession.computer && !channelSession.node && channelSession.cwd) || "~/Iridium";
  const rawDir = pickedDir?.display ?? defaultDir;
  const locationText = rawDir ? `${hostName}:${tilde(rawDir)}` : hostName;
  const fullLocation = rawDir ? `${hostName}:${rawDir}` : hostName;
  const nodeApp = c.node ? appsData?.apps?.find((a) => a.id === c.node!.id) : undefined;
  const canPickDir =
    full &&
    !!filesHandle &&
    (c.node ? !!nodeApp && nodeApp.online && (!nodeApp.linkGrant || nodeApp.linkGrant.bash) : !farChannel);
  const openDirPicker = () => {
    if (!canPickDir || !filesHandle) return;
    filesHandle.openWithPayload({
      machine: c.node?.id ?? "",
      path: rawDir,
      pick: {
        lockMachine: true,
        label: `${c.name} · ${t("group.cwd")}`,
        onPick: async ({ path: nextPath }) => {
          const place = c.node ? nodeArg(c.node.id, nextPath) : await api.place(undefined, nextPath);
          setPickedDir({ display: nextPath, place });
          if (on) retune(withState(effort, place));
        },
      },
    });
  };
  const [menuAt, setMenuAt] = useMenuAt();
  const anchor = usePointAnchor(menuAt);
  const removeRole = async () => {
    if (!c.role) return;
    const roleId = c.role.id;
    const prev = qc.getQueriesData<Role[]>(localRoleLists);
    onBeforeRemove?.();
    if (on) toggle(channel, c);
    qc.setQueriesData<Role[]>(localRoleLists, (old) => old?.filter((r) => r.id !== roleId));
    try {
      await api.deleteRole(roleId);
    } catch (e) {
      for (const [key, data] of prev) qc.setQueryData(key, data);
      toast(t("err.action"), { error: true, description: errText(e) });
    }
  };
  const dismissCard = async () => {
    const node = c.node?.id;
    const roleId = c.role?.id;
    const modelVal = roleId ? undefined : (c.body.model || undefined);
    onBeforeRemove?.();
    if (on) toggle(channel, c);
    qc.setQueriesData<KindUse[]>(recentKindLists, (old) => {
      let maxUsed = Math.max(Date.now(), (c.role?.used ?? 0) + 1);
      for (const u of old ?? []) {
        if (u.used && u.used >= maxUsed) maxUsed = u.used + 1;
      }
      const base = (old ?? []).filter((u) => {
        if (roleId) return !(u.hidden && (u.node ?? "") === (node ?? "") && u.role === roleId);
        return !((u.node ?? "") === (node ?? "") && u.agent === c.agent && (u.model ?? "") === (modelVal ?? ""));
      });
      return [
        ...base,
        {
          ...(node ? { node } : {}),
          agent: c.agent,
          ...(modelVal ? { model: modelVal } : {}),
          ...(roleId ? { role: roleId } : {}),
          hidden: true,
          used: maxUsed,
        },
      ];
    });
    try {
      await api.deleteKindUse({ node, agent: c.agent, model: modelVal, role: roleId });
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
      void qc.invalidateQueries({ queryKey: ["roles"] });
    }
  };
  const canDismiss = full && !farChannel && inRecommended && (!!c.node || !c.role);
  const menuItems: MenuItem[] = [
    ...(canPickDir ? [{ icon: <Folder size={15} />, label: t("group.rebind"), run: openDirPicker }] : []),
    ...(full && !farChannel && !c.node && c.role
      ? [
          { icon: <Pencil size={15} />, label: t("hand.edit"), ahead: rolesBoardAhead, run: () => openRoles(c.role!.id) },
          { icon: <Trash2 size={15} />, label: t("role.delete"), sure: t("role.deleteSure"), run: () => void removeRole() },
        ]
      : []),
    ...(full && !farChannel && !c.node && !c.role
      ? [{ icon: <Plus size={15} />, label: t("role.new"), ahead: rolesBoardAhead, run: () => openRoles(`new:${c.agent}`) }]
      : []),
    ...(canDismiss ? [{ icon: <Trash2 size={15} />, label: t("hand.delete"), run: () => void dismissCard() }] : []),
  ];
  const lp = useLongPress((pt) => { if (menuItems.length > 0) setMenuAt(pt); }, { suppressTouchClick: true });
  // A role's (or model card's) dsh mode and start key (UltraCode), beside its model and effort.
  const preset = c.role?.preset ?? c.body.preset ?? "";
  const mode = preset ? presetName(preset, models?.presets?.presets.find((p) => p.id === preset)) : "";
  const key = pickedKey(models?.attached, lang, c.role?.attach ?? c.body.attach ?? "", preset || models?.presets?.default || "");
  const runsText =
    c.sub !== undefined
      ? c.sub
      : !c.role && c.body.model && title === model
        ? (entry?.group ?? "")
        : model && knownModel(model)
          ? model
          : "";
  // Its own colour (picked colour, else Role.color), else its hue's. Mixed in sRGB: in OKLCH
  // the paper's hue (0) would pull the wash toward red.
  const activeColor = pickedCard?.body.color || c.role?.color;
  const tint = cardTint(hue, activeColor);
  const lockedNick = pickedCard?.body.nick?.trim() || "";
  const dotBg = activeColor ? colorVar(activeColor) : tint;
  return (
    // The card's press is a key over the whole of it, under its words (which let a pointer through
    // to it), so the avatar disc, name pill, effort chip, and working-directory button sit cleanly above it.
    <>
    <div
      {...(menuItems.length > 0 ? lp : {})}
      onContextMenu={
        menuItems.length > 0
          ? (e) => {
              if (lp.onContextMenu(e)) return;
              e.preventDefault();
              setMenuAt({ x: e.clientX, y: e.clientY });
            }
          : undefined
      }
      onPointerEnter={(e) => e.pointerType === "mouse" && near()}
      style={{ "--tint": tint } as CSSProperties}
      className={cn(
        "relative flex shrink-0 flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink select-none has-[>[data-card-pick]:focus-visible]:ring-2 has-[>[data-card-pick]:focus-visible]:ring-ink/30 [&>:not(button)]:pointer-events-none",
        phone ? "h-45 w-35 p-3" : "h-53 w-41 p-3.5",
        CARD_TRANS,
        naming && "ring-2 ring-ink/35",
        held && !on && "opacity-40",
        on
          ? "shadow-[0_6px_16px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)]"
          : "shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] group-hover:shadow-[0_6px_16px_rgba(0,0,0,0.14),0_0_0_0.5px_var(--edge)]",
      )}
    >
      <button
        type="button"
        data-card-pick=""
        aria-pressed={on}
        aria-label={label ? `${title} · ${label}` : title}
        disabled={held && !on}
        onFocus={near}
        // A pointer's press leaves the keys where they were (the composer: Enter sends the cards),
        // and gives them to the composer if they were nowhere; a key's (Space, Enter) picks.
        onMouseDown={(e) => fine() && e.preventDefault()}
        onClick={(e) => press(withState(effort, pickedDir?.place), e.detail > 0)}
        className="absolute inset-0 rounded-[16px] outline-none"
      />
      {/* The band ends above the name: the face may cross its edge, the words never (kumo, 2026-12-08).
          Hover brightens the band softly; picking deepens it solid and shows the check badge without
          lifting, glowing, or tinting the border (kumo, 2026-12-13). */}
      <span
        aria-hidden
        className={cn(
          "absolute inset-x-0 top-0 transition-[background-color] duration-(--dur-2) ease-(--ease-out)",
          phone ? "h-12.5" : "h-[34%]",
          on ? "bg-(--tint)" : "bg-[color-mix(in_srgb,var(--tint)_22%,var(--paper))] group-hover:bg-[color-mix(in_srgb,var(--tint)_36%,var(--paper))]",
        )}
      />
      <span
        className={cn(
          "absolute grid place-items-center rounded-full bg-[#fff] text-[#111] shadow-sm transition-[opacity,transform] duration-(--dur-2) ease-(--ease-out)",
          phone ? "top-2 right-2 size-5" : "top-3 right-3 size-5.5",
          on ? "scale-100 opacity-100" : "scale-75 opacity-0",
        )}
      >
        <Check size={phone ? 11 : 13} strokeWidth={3} />
      </span>
      {/* The name pill, the name alone (kumo, 2026-12-15 #212 #226): its dot a ↻ in the card's
          colour (another identity at once), the rest the naming panel. It sits right of the face
          with a gap, never over it: the room between (PILL_ROOM) caps it, the name cut short. */}
      {on && (
        <div data-card-pill="" className={cn("absolute z-10 flex justify-end", PILL_ROOM[phone ? 1 : 0])}>
          <div
            className={cn(
              "pointer-events-auto flex min-w-0 items-center rounded-full bg-paper/92 text-ink shadow-[0_1px_4px_rgba(0,0,0,0.14),0_0_0_0.5px_var(--edge)] backdrop-blur-xs transition-[background-color,box-shadow] duration-(--dur-1) hover:bg-paper has-focus-visible:ring-2 has-focus-visible:ring-ink/30",
              phone ? "h-5 text-[10.5px]" : "h-6 text-[11px]",
              naming && "bg-paper ring-1.5 ring-ink/45",
            )}
          >
            <button
              type="button"
              data-card-reroll=""
              aria-label={t("hand.another")}
              title={t("hand.another")}
              onMouseDown={(e) => e.stopPropagation()}
              onClick={(e) => {
                e.stopPropagation();
                onReroll?.();
              }}
              style={{ color: dotBg }}
              className={cn("g-press grid h-full shrink-0 place-items-center rounded-full outline-none", phone ? "pr-0.5 pl-1.5" : "pr-1 pl-2")}
            >
              <RefreshCw size={phone ? 9 : 10} strokeWidth={3} aria-hidden />
            </button>
            <button
              type="button"
              data-card-name=""
              aria-pressed={naming}
              aria-label={lockedNick ? `${t("hand.pickName")} · ${lockedNick}` : t("hand.pickName")}
              title={lockedNick ? `${t("hand.pickName")} · ${lockedNick}` : t("hand.pickName")}
              onMouseDown={(e) => e.stopPropagation()}
              onClick={(e) => {
                e.stopPropagation();
                onPickName?.();
              }}
              className={cn("g-press flex h-full min-w-0 items-center rounded-full outline-none", phone ? "pr-1.5" : "pr-2")}
            >
              <span dir="auto" className="min-w-0 truncate font-medium">
                {lockedNick || t("hand.pickName")}
              </span>
            </button>
          </div>
        </div>
      )}
      {held && !on && (
        <span
          data-card-held=""
          className={cn(
            "absolute z-10 ml-auto flex w-fit max-w-full items-center rounded-full bg-paper/92 text-ink-3 shadow-[0_1px_4px_rgba(0,0,0,0.14),0_0_0_0.5px_var(--edge)]",
            PILL_ROOM[phone ? 1 : 0],
            phone ? "h-5 px-1.5 text-[10.5px]" : "h-6 px-2 text-[11px]",
          )}
        >
          <span dir="auto" className="min-w-0 truncate">
            {t("hand.held", { name: c.role!.agentName! })}
          </span>
        </span>
      )}
      <button
        type="button"
        data-card-avatar=""
        aria-label={`${title} · ${t("hand.changeAvatar")}`}
        title={t("hand.changeAvatar")}
        onMouseDown={(e) => e.stopPropagation()}
        onClick={(e) => {
          e.stopPropagation();
          avatarInput.current?.click();
        }}
        className={cn(
          "group/av g-press relative mb-auto grid cursor-pointer place-items-center overflow-hidden rounded-face bg-paper text-ink shadow-[0_0_0_0.5px_var(--edge)] outline-none focus-visible:ring-2 focus-visible:ring-ink/35",
          phone ? "size-11" : "size-13",
        )}
      >
        {avatar ? <img src={avatar} alt="" draggable={false} onLoad={(e) => keepPicBitmap(e.currentTarget, avatar, phone ? 44 : 52)} className="size-full object-cover" /> : <Logo agent={c.agent} size={phone ? 24 : 28} />}
        <span aria-hidden className="absolute inset-0 grid place-items-center bg-black/38 text-white opacity-0 transition-opacity duration-(--dur-1) group-hover/av:opacity-100 group-focus-visible/av:opacity-100">
          <Camera size={phone ? 14 : 16} />
        </span>
      </button>
      <span className={cn("relative block shrink-0 truncate font-semibold", phone ? "text-[14px] leading-4.5" : "text-[15px] leading-5")}>{title}</span>
      <KindLine agent={c.agent} kind={agentName(c.agent)} label={label} titled={titled} logo={11} className="mt-0.5 text-[11.5px] leading-4 text-ink-3" />
      <CardRunsLine text={runsText} more={mode} className="min-h-4 text-[11.5px] leading-4 text-ink-3" />
      <CardEffortLine level={effort} levels={entry?.efforts ?? models?.efforts} name={(l) => effortName(l, entry)} set={setEffort} mark={key} small={phone} className="min-h-4 text-[11.5px] leading-4 text-ink-3" />
      {canPickDir ? (
        <button
          type="button"
          data-card-dir=""
          aria-label={`${t("group.cwd")} · ${locationText}`}
          title={`${t("group.cwd")} · ${fullLocation}`}
          onMouseDown={(e) => e.stopPropagation()}
          onClick={(e) => {
            e.stopPropagation();
            openDirPicker();
          }}
          className="g-press relative mt-0.5 -mx-1 flex max-w-[calc(100%+0.5rem)] min-w-0 cursor-pointer items-center gap-1 rounded-md px-1 py-0.5 text-left text-[11px] leading-4 text-ink-3 outline-none hover:g-picked hover:text-ink focus-visible:ring-1 focus-visible:ring-ink/30"
        >
          <Folder size={11} className="shrink-0" aria-hidden />
          <span dir="auto" className="min-w-0 truncate">{locationText}</span>
        </button>
      ) : (
        <small
          data-card-dir=""
          title={fullLocation}
          className="relative mt-0.5 flex min-w-0 items-center gap-1 py-0.5 text-[11px] leading-4 text-ink-3"
        >
          <Folder size={11} className="shrink-0" aria-hidden />
          <span dir="auto" className="min-w-0 truncate">{locationText}</span>
        </small>
      )}
    </div>
    {menuItems.length > 0 && (
      <Menu.Root open={!!menuAt} onOpenChange={(open) => !open && setMenuAt(null)}>
        <MenuPortal>
          <Menu.Positioner anchor={anchor} side="bottom" align="start" sideOffset={4} collisionPadding={8} className="z-50">
            <MenuItems items={menuItems} label={c.name} />
          </Menu.Positioner>
        </MenuPortal>
      </Menu.Root>
    )}
    <input
      hidden
      ref={avatarInput}
      type="file"
      accept="image/png,image/jpeg,image/webp"
      onChange={(e) => {
        const f = e.target.files?.[0];
        e.target.value = "";
        if (!f) return;
        setCropSrc((prev) => {
          if (prev) URL.revokeObjectURL(prev);
          return URL.createObjectURL(f);
        });
      }}
    />
    <Dialog.Root open={!!cropSrc} onOpenChange={(open) => !open && closeCrop()}>
      <DialogPortal>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-paper/70 backdrop-blur-sm transition-opacity duration-(--dur-2) data-ending-style:opacity-0 data-starting-style:opacity-0" />
        <Dialog.Popup className="g-pop glass float fixed top-1/2 left-1/2 z-50 w-[min(92vw,20rem)] -translate-x-1/2 -translate-y-1/2 rounded-2xl p-4 outline-none">
          {cropSrc && (
            <Crop
              src={cropSrc}
              onCancel={closeCrop}
              onDone={(blob) =>
                void shrink(blob, 256).then(asDataURL).then(
                  (dataUrl) => {
                    setPickedAvatar(dataUrl);
                    if (on) retune(withState(effort, pickedDir?.place, dataUrl));
                    closeCrop();
                  },
                  (e) => toast(t("me.avatar"), { error: true, description: memberError(e) }),
                )
              }
            />
          )}
        </Dialog.Popup>
      </DialogPortal>
    </Dialog.Root>
    </>
  );
}

/** The last card: most of it the + panel's key (as the bar's +), washed in the green of an agent
 *  at work; its foot the roles' page: 编辑角色卡, or, once a card was pointed at or pressed, that
 *  card small (its face and name in its colour), to edit (kumo, 2026-12-07). */
function MoreCard({ phone, channel, near, hue }: { phone: boolean; channel: string; near: Card | null; hue: number }) {
  return (
    <div className={cn("relative flex shrink-0 flex-col overflow-hidden rounded-[16px] bg-paper text-ink-3 shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)]", phone ? "h-45 w-35" : "h-53 w-41", CARD_TRANS)}>
      <button type="button" aria-label={t("hand.add")} onClick={() => pressAdd(channel)} className="g-press grid flex-1 place-items-center bg-[color-mix(in_srgb,var(--run)_16%,var(--paper))] text-[color-mix(in_srgb,var(--run)_80%,var(--ink))] outline-none transition-[background-color] duration-(--dur-2) hover:bg-[color-mix(in_srgb,var(--run)_26%,var(--paper))]">
        <Plus size={phone ? 44 : 56} strokeWidth={1.2} />
      </button>
      {/* A node's roles are its own, not edited here. */}
      {!isFar(channel) && <button type="button" aria-label={t("hand.edit")} onPointerEnter={rolesBoardAhead} onPointerDown={rolesBoardAhead} onFocus={rolesBoardAhead} onClick={() => openRoles(near?.role?.id)} className="g-press relative h-11 shrink-0 border-t border-edge text-[12px] whitespace-nowrap outline-none hover:text-ink">
        <span className={cn("absolute inset-0 grid place-items-center transition-opacity duration-(--dur-2)", near ? "opacity-0" : "opacity-100")}>{t("hand.edit")}</span>
        <span className={cn("absolute inset-1.5 flex items-center gap-1.5 overflow-hidden rounded-[9px] px-1.5 text-ink transition-[opacity,background-color] duration-(--dur-2)", near ? "opacity-100" : "opacity-0")} style={{ backgroundColor: `color-mix(in srgb, ${cardTint(hue, near?.role?.color)} 22%, var(--paper))` }}>
          {near && (
            <>
              <span className="grid size-5 shrink-0 place-items-center overflow-hidden rounded-face bg-paper shadow-[0_0_0_0.5px_var(--edge)]">
                {near.avatar ? <img src={near.avatar} alt="" draggable={false} onLoad={(e) => keepPicBitmap(e.currentTarget, near.avatar!, 20)} className="size-full object-cover" /> : <Logo agent={near.agent} size={11} />}
              </span>
              <span className="min-w-0 flex-1 truncate text-left text-[11.5px] font-semibold">{near.name}</span>
              <Pencil size={11} className="shrink-0 text-ink-3" />
            </>
          )}
        </span>
      </button>}
    </div>
  );
}

const DRILL_BACK = "g-press flex h-8 shrink-0 cursor-pointer items-center gap-1 rounded-full bg-fill-2 px-2.5 text-[12.5px] font-medium text-ink outline-none transition-colors hover:bg-fill-3 focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:h-9";

function nameHue(name: string): number {
  let h = 2166136261;
  for (let i = 0; i < name.length; i++) {
    h ^= name.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return (h >>> 0) % 360;
}

/** A name the card being named may take, a card behind it: the name on a band of the colour its
 *  letters give; 自定 under a name added (not built in); 当前 on the one it has. */
function NameHandCard({ entry, current, phone, onPick }: { entry: NamePoolEntry; current: boolean; phone: boolean; onPick: () => void }) {
  const tint = cardTint(nameHue(entry.name));
  const monogram = Array.from(entry.name.trim()).slice(0, 2).join("");
  return (
    <button
      type="button"
      data-name-card={entry.name}
      aria-pressed={current}
      onClick={onPick}
      style={{ "--tint": tint } as CSSProperties}
      className={cn(
        "group/nc g-press relative flex shrink-0 cursor-pointer flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink outline-none select-none focus-visible:ring-2 focus-visible:ring-ink/30",
        phone ? "h-45 w-35 p-3" : "h-53 w-41 p-3.5",
        CARD_TRANS,
        current
          ? "shadow-[0_6px_16px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)]"
          : "shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] hover:shadow-[0_6px_16px_rgba(0,0,0,0.15),0_0_0_0.5px_var(--edge)]",
      )}
    >
      <span
        aria-hidden
        className={cn(
          "absolute inset-x-0 top-0 transition-[background-color] duration-(--dur-2) ease-(--ease-out)",
          phone ? "h-12.5" : "h-[34%]",
          current ? "bg-(--tint)" : "bg-[color-mix(in_srgb,var(--tint)_24%,var(--paper))] group-hover/nc:bg-[color-mix(in_srgb,var(--tint)_38%,var(--paper))]",
        )}
      />
      <span
        className={cn(
          "absolute grid place-items-center rounded-full bg-[#fff] text-[#111] shadow-sm transition-[opacity,transform] duration-(--dur-2) ease-(--ease-out)",
          phone ? "top-2 right-2 size-5" : "top-3 right-3 size-5.5",
          current ? "scale-100 opacity-100" : "scale-75 opacity-0",
        )}
      >
        <Check size={phone ? 11 : 13} strokeWidth={3} />
      </span>
      <span className={cn("relative mb-auto grid place-items-center overflow-hidden rounded-face bg-paper font-semibold text-ink shadow-[0_0_0_0.5px_var(--edge)]", phone ? "size-11 text-[15px]" : "size-13 text-[17px]")}>
        {monogram}
      </span>
      <span className={cn("relative block shrink-0 truncate font-semibold", phone ? "text-[14px] leading-4.5" : "text-[15px] leading-5")}>{entry.name}</span>
      <span className="relative mt-2 flex min-h-5 items-center gap-1">
        {current && <span className="rounded-full bg-fill-2 px-1.5 py-0.5 text-[10.5px] font-medium text-ink">{t("hand.current")}</span>}
      </span>
    </button>
  );
}

/** A generic role card the card being named may wear, a card behind it: its face, its reserved
 *  name (none: its label, else 通用), its label under it; on a band of its colour (none: the one
 *  its id gives). 当前 on the one on; one whose reserved name is held: 已占用, not put on. */
function GenericHandCard({ role, current, held, phone, onPick }: { role: Role; current: boolean; held: boolean; phone: boolean; onPick: () => void }) {
  const tint = cardTint(nameHue(role.id), role.color);
  const own = role.agentName?.trim() ?? "";
  const label = role.name.trim();
  return (
    <button
      type="button"
      data-generic={role.id}
      aria-pressed={current}
      disabled={held}
      onClick={onPick}
      title={own && label ? `${own} · ${label}` : own || label || t("role.generic")}
      style={{ "--tint": tint } as CSSProperties}
      className={cn(
        "group/nc g-press relative flex shrink-0 cursor-pointer flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink outline-none select-none focus-visible:ring-2 focus-visible:ring-ink/30 disabled:cursor-default",
        phone ? "h-45 w-35 p-3" : "h-53 w-41 p-3.5",
        CARD_TRANS,
        held && "opacity-50",
        current
          ? "shadow-[0_6px_16px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)]"
          : "shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] enabled:hover:shadow-[0_6px_16px_rgba(0,0,0,0.15),0_0_0_0.5px_var(--edge)]",
      )}
    >
      <span
        aria-hidden
        className={cn(
          "absolute inset-x-0 top-0 transition-[background-color] duration-(--dur-2) ease-(--ease-out)",
          phone ? "h-12.5" : "h-[34%]",
          current ? "bg-(--tint)" : "bg-[color-mix(in_srgb,var(--tint)_24%,var(--paper))] group-hover/nc:bg-[color-mix(in_srgb,var(--tint)_38%,var(--paper))]",
        )}
      />
      <span
        className={cn(
          "absolute grid place-items-center rounded-full bg-[#fff] text-[#111] shadow-sm transition-[opacity,transform] duration-(--dur-2) ease-(--ease-out)",
          phone ? "top-2 right-2 size-5" : "top-3 right-3 size-5.5",
          current ? "scale-100 opacity-100" : "scale-75 opacity-0",
        )}
      >
        <Check size={phone ? 11 : 13} strokeWidth={3} />
      </span>
      <RoleFace role={role} size={phone ? 44 : 52} className="mb-auto bg-paper shadow-[0_0_0_0.5px_var(--edge)]" />
      <span data-generic-name="" dir="auto" className={cn("relative block shrink-0 truncate font-semibold", phone ? "text-[14px] leading-4.5" : "text-[15px] leading-5")}>
        {own || label || t("role.generic")}
      </span>
      <span className="relative mt-0.5 block min-h-4 truncate text-[11.5px] leading-4 text-ink-3">
        {held ? <span data-generic-held="">{t("channel.nickTaken")}</span> : own && label ? <span data-generic-label="" dir="auto">{label}</span> : null}
      </span>
      <span className="relative mt-1.5 flex min-h-5 items-center gap-1">
        {current && <span className="rounded-full bg-fill-2 px-1.5 py-0.5 text-[10.5px] font-medium text-ink">{t("hand.current")}</span>}
      </span>
    </button>
  );
}

/** Under the hand while a card is named (kumo, 2026-12-15): back (the panel closed), then tabs:
 *  随机 (a draw of the generic cards and the free names; 换一批 another), the generic cards' folders,
 *  and 未分组 (those in none) where there are folders. In a folder: back (up), the folder, its
 *  subfolders; its cards in hand. */
function HandNameBar({ tab, generics, onBack, onTab, onMore }: { tab: string; generics: readonly Role[]; onBack: () => void; onTab: (tab: string) => void; onMore?: () => void }) {
  const top = tab && tab !== UNGROUPED ? tab.split("/")[0]! : "";
  const tabKey = (key: string, label: string, icon?: ReactNode) => (
    <button key={key || "-"} type="button" data-name-tab={key === UNGROUPED ? "-" : key} aria-pressed={tab === key} onClick={() => onTab(key)} className={cn(DRILL_CHIP, tab === key && "border-ink/25 bg-paper text-ink shadow-[0_1px_5px_rgba(0,0,0,0.1)]")}>
      {icon}
      <span dir="auto" className="max-w-32 truncate">{label}</span>
    </button>
  );
  const folderIcon = <Folder size={13} className="shrink-0" aria-hidden />;
  const roots = subfolders(generics, "");
  return (
    <div data-hand-name-bar="" className="no-bar pointer-events-auto mt-3 flex max-w-full shrink-0 items-center gap-1.5 overflow-x-auto px-4 py-1">
      {top ? (
        <>
          <button type="button" data-name-up="" aria-label={t("hand.back")} onClick={() => onTab(parentOf(tab))} className={DRILL_BACK}>
            <ChevronLeft size={14} className="shrink-0" aria-hidden />
          </button>
          {tabKey(top, top, folderIcon)}
          {subfolders(generics, top).map((f) => tabKey(f, folderName(f), folderIcon))}
        </>
      ) : (
        <>
          <button type="button" data-name-back="" onClick={onBack} className={DRILL_BACK}>
            <ChevronLeft size={14} className="shrink-0" aria-hidden />
            <span>{t("hand.back")}</span>
          </button>
          {tabKey("", t("hand.random"), <Shuffle size={13} className="shrink-0" aria-hidden />)}
          {roots.map((f) => tabKey(f, f, folderIcon))}
          {roots.length > 0 && cardsIn(generics, "").length > 0 && tabKey(UNGROUPED, t("role.folderUngrouped"))}
          {!tab && onMore && (
            <button type="button" data-name-more="" onClick={onMore} className={DRILL_CHIP}>
              <RefreshCw size={12} className="shrink-0" aria-hidden />
              <span>{t("hand.moreNames")}</span>
            </button>
          )}
        </>
      )}
    </div>
  );
}

/** Dynamic drill-down path bar placed right underneath the fan wheel (kumo, 2026-12-13):
 *  - Level 0 (recommended): server chips (local host + online linked nodes);
 *  - Level 1 (server): back chip to recommended + available agent kinds on that server;
 *  - Level 2 (agent): breadcrumb back to recommended / server + optional preset & start-key pills. */
function HandDrillBar({
  drill,
  servers,
  activeServer,
  kindName,
  choices,
  preset,
  attach,
  lang,
  onRecommended,
  onServer,
  onAgent,
  onPrefetchAgent,
  onPreset,
  onAttach,
}: {
  drill: HandDrill;
  servers: readonly ServerChip[];
  activeServer?: ServerChip;
  kindName: (k: Agent) => string;
  choices?: AgentChoices;
  preset: string;
  attach: string;
  lang: string;
  onRecommended: () => void;
  onServer: (node: string) => void;
  onAgent: (node: string, agent: Agent) => void;
  onPrefetchAgent: (node: string, agent: Agent) => void;
  onPreset: (p: string) => void;
  onAttach: (a: string) => void;
}) {
  const presets = choices?.presets?.presets ?? [];
  const activePreset = preset || choices?.presets?.default || presets[0]?.id || "";
  const start = startKeys(choices?.attached, "effort", lang, attach, activePreset, (id) => id);
  const { feat, featKey, featTag } = featKeys(start.keys, () => {
    const next = nextPick(start.keys);
    if (next !== undefined) onAttach(next);
  });

  // A server's kinds, a chip each: pressed, that kind's models there.
  const kindChips = (server: ServerChip) =>
    server.kinds.map((k) => (
      <button
        key={k}
        type="button"
        data-drill-agent={k}
        onPointerEnter={() => onPrefetchAgent(server.id, k)}
        onPointerDown={() => onPrefetchAgent(server.id, k)}
        onClick={() => onAgent(server.id, k)}
        className={DRILL_CHIP}
      >
        <Logo agent={k} size={14} className="shrink-0" />
        <span className="truncate">{kindName(k)}</span>
      </button>
    ));
  // One server alone: its kinds straight away, no row of servers (none to choose among).
  const only = servers.length === 1 ? servers[0] : undefined;
  // Hide only if there are literally no servers or agents to browse.
  if (servers.length === 0 || (only && only.kinds.length === 0)) return null;

  return (
    <nav
      aria-label={t("hand.recommended")}
      data-hand-drill={drill.level}
      className="pointer-events-auto mt-1 flex h-11 w-full shrink-0 items-center justify-center px-3"
    >
      <div className="no-bar flex max-w-full items-center gap-1.5 overflow-x-auto overscroll-x-contain px-1 py-1">
        {drill.level === "recommended" &&
          (only
            ? kindChips(only)
            : servers.map((s) => (
                <button
                  key={s.id || "local"}
                  type="button"
                  data-drill-server={s.id || "local"}
                  onClick={() => onServer(s.id)}
                  className={DRILL_CHIP}
                >
                  {s.id ? (
                    <PeerFace src={s.avatar} size={16} id={s.id} name={s.name} />
                  ) : (
                    <Server size={13} className="shrink-0 text-ink-3" aria-hidden />
                  )}
                  <span className="max-w-32 truncate">{s.name}</span>
                </button>
              )))}

        {drill.level === "server" && activeServer && (
          <>
            <button type="button" data-drill-back="recommended" onClick={onRecommended} className={DRILL_BACK}>
              <ChevronLeft size={14} className="shrink-0 text-ink-3" aria-hidden />
              {activeServer.id ? (
                <PeerFace src={activeServer.avatar} size={16} id={activeServer.id} name={activeServer.name} />
              ) : (
                <Server size={13} className="shrink-0 text-ink-3" aria-hidden />
              )}
              <span className="max-w-28 truncate">{activeServer.name}</span>
            </button>
            {activeServer.kinds.length > 0 && <span aria-hidden className="mx-0.5 h-4 w-px shrink-0 bg-edge" />}
            {kindChips(activeServer)}
          </>
        )}

        {drill.level === "agent" && (
          <>
            <button type="button" data-drill-back="recommended" onClick={onRecommended} className={DRILL_BACK}>
              <ChevronLeft size={14} className="shrink-0 text-ink-3" aria-hidden />
              <span>{t("hand.recommended")}</span>
            </button>
            {activeServer && !only && (
              <button type="button" data-drill-back="server" onClick={() => onServer(activeServer.id)} className={DRILL_BACK}>
                {activeServer.id ? (
                  <PeerFace src={activeServer.avatar} size={16} id={activeServer.id} name={activeServer.name} />
                ) : (
                  <Server size={13} className="shrink-0 text-ink-3" aria-hidden />
                )}
                <span className="max-w-24 truncate">{activeServer.name}</span>
              </button>
            )}
            <span className="flex h-8 shrink-0 items-center gap-1.5 rounded-full border border-ink/15 bg-paper px-3 text-[12.5px] font-semibold text-ink pointer-coarse:h-9">
              <Logo agent={drill.agent} size={14} className="shrink-0" />
              <span className="truncate">{kindName(drill.agent)}</span>
            </span>
            {presets.length > 1 && (
              <>
                <span aria-hidden className="mx-0.5 h-4 w-px shrink-0 bg-edge" />
                {presets.map((pr) => {
                  const on = pr.id === activePreset;
                  return (
                    <button
                      key={pr.id}
                      type="button"
                      aria-pressed={on}
                      onClick={() => {
                        const next = pr.id === choices?.presets?.default ? "" : pr.id;
                        onPreset(next);
                        if (attach && !startKeys(choices?.attached, "effort", lang, attach, pr.id, (id) => id).fits) onAttach("");
                      }}
                      className={cn(DRILL_CHIP, on && "border-ink/25 bg-fill-2 text-ink")}
                    >
                      {presetName(pr.id, pr)}
                    </button>
                  );
                })}
              </>
            )}
            {feat && featKey && (
              <span className="flex shrink-0 items-center gap-1 pl-0.5">
                {featKey}
                {featTag}
              </span>
            )}
          </>
        )}
      </div>
    </nav>
  );
}
