// The list's changes made here (docs/前端设计规范.md "侧栏状态与变更", kumo, 2026-11-26): drawn at
// once, and kept over every list the stream brings till that list has them: one the server made
// before the change (on its way as it was sent) does not draw the row back as it was, then
// changed again. Undone, and said, only if the server refused it. A row being made (the "+")
// stands in its place at once, under the id it will have once the server has made it.
import { api } from "./api/client";
import type { NodeRows, Session, SessionPatch } from "./api/types.gen";
import { sortList } from "./reorder";
import { isFar } from "./node";
import { getCarried, setCarried } from "./store";

type Change = {
  /** The rows changed, and how. */
  ids: Set<string>;
  patch: Partial<Session>;
  /** A row standing in for one being made, till the list has it; before: the rows listed as it
   *  began (a row of its folder not among them, listed before its id is known, is it). */
  add?: Session;
  before?: Set<string>;
  /** Sent and taken by the server: dropped once a list has it (or after LATE). */
  done: boolean;
};

/** How long a change taken by the server is drawn over lists that do not have it yet, at most. */
export const LATE = 10_000;
/** The id a row being made stands under till the server says its own. */
export const MAKING = "making:";

const changes = new Set<Change>();
const listeners = new Set<() => void>();
let version = 0;
/** The list as the server last gave it. */
let server: Session[] | undefined;
/** The remote node rows as the server last gave them over the stream. */
let serverNodes: NodeRows | undefined;

/** Subscribe to pending change updates (used by fallback remote-row readers). */
export function onPending(fn: () => void): () => void {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}

/** Monotonic counter bumped on every pending overlay mutation. */
export const pendingVersion = () => version;

/** list with the changes made here over it. */
function over(list: Session[]): Session[] {
  if (!changes.size) return list;
  let out = list;
  let moved = false;
  for (const c of changes) {
    if (c.add && !out.some((s) => s.id === c.add!.id || isIt(c, s))) (out = [c.add, ...out]), (moved = true);
    if (c.ids.size) out = out.map((s) => (c.ids.has(s.id) ? { ...s, ...c.patch } : s));
    if ("order" in c.patch || "pinned" in c.patch) moved = true;
  }
  // Sorted again as the server sorts it, where a row moved or came.
  return moved ? sortList(out) : out;
}

/** Remote node rows with the remote channel changes made here drawn over them. */
export function overNodeRows(nr: NodeRows): NodeRows {
  if (!changes.size || !nr.channels.length) return nr;
  let touched = false;
  let channels = nr.channels;
  for (const c of changes) {
    if (!c.ids.size) continue;
    let hit = false;
    for (const s of channels) {
      if (c.ids.has(s.id)) {
        hit = true;
        break;
      }
    }
    if (!hit) continue;
    touched = true;
    channels = channels.map((s) => (c.ids.has(s.id) ? { ...s, ...c.patch } : s));
  }
  return touched ? { ...nr, channels } : nr;
}

/** Whether s is the row c stands in for, listed (the list may come before the answer that names
 *  it): new since c began, a channel, in its folder. */
const isIt = (c: Change, s: Session) => !!c.before && c.add!.id.startsWith(MAKING) && !c.before.has(s.id) && !!s.channel && (!c.add!.cwd && c.add!.workspace ? s.workspace === c.add!.workspace : s.cwd === c.add!.cwd) && (s.computer ?? "") === (c.add!.computer ?? "");

/** Whether list has the patched state for every id in ids (or the row is gone, e.g. archived). */
function hasIds(list: Session[], ids: string[], patch: Partial<Session>): boolean {
  return ids.every((id) => {
    const s = list.find((x) => x.id === id);
    return !s || Object.entries(patch).every(([k, v]) => none(s[k as keyof Session]) === none(v));
  });
}

/** Whether c has landed in the latest server snapshot(s) covering its target rows. */
function settledIn(c: Change): boolean {
  if (c.add) return !!server && server.some((s) => s.id === c.add!.id);
  const localIds: string[] = [];
  const farIds: string[] = [];
  for (const id of c.ids) (isFar(id) ? farIds : localIds).push(id);
  if (localIds.length && (!server || !hasIds(server, localIds, c.patch))) return false;
  if (farIds.length && (!serverNodes || !hasIds(serverNodes.channels, farIds, c.patch))) return false;
  return localIds.length > 0 || farIds.length > 0;
}

/** A field's value as the server says it: "", false and nothing are all its absence. */
const none = (v: unknown) => (v === "" || v === false || v == null ? undefined : v);

const baseList = () => server ?? getCarried<Session[]>("list")?.filter((s) => !s.id.startsWith(MAKING));
const baseNodes = () => serverNodes ?? getCarried<NodeRows>("noderows");

const redraw = () => {
  version++;
  const base = baseList();
  if (base) setCarried("list", over(base));
  const nodes = baseNodes();
  if (nodes) setCarried("noderows", overNodeRows(nodes));
  listeners.forEach((f) => f());
};

/** The list the stream brought: the changes it has dropped, the rest drawn over it. */
export function fromServer(list: Session[]): Session[] {
  server = list;
  for (const c of changes) if (c.done && settledIn(c)) changes.delete(c);
  return over(list);
}

/** The remote node rows the stream brought: settled remote changes dropped, pending ones kept over it. */
export function fromServerNodeRows(nr: NodeRows): NodeRows {
  const norm: NodeRows = { guilds: nr.guilds ?? [], channels: nr.channels ?? [] };
  serverNodes = norm;
  for (const c of changes) if (c.done && settledIn(c)) changes.delete(c);
  return overNodeRows(norm);
}

function settle(c: Change) {
  c.done = true;
  if (settledIn(c)) changes.delete(c);
  else setTimeout(() => changes.delete(c) && redraw(), LATE);
  redraw();
}

/** Rows ids changed as patch says, drawn so at once; send tells the server. Refused: drawn back
 *  as they were, and the error thrown on (the caller says it). */
export async function change<T>(ids: string | string[], patch: Partial<Session>, send: () => Promise<T>): Promise<T> {
  const c: Change = { ids: new Set([ids].flat()), patch, done: false };
  changes.add(c);
  redraw();
  try {
    const out = await send();
    settle(c);
    return out;
  } catch (e) {
    changes.delete(c);
    redraw();
    throw e;
  }
}

/** Rows ids patched (archived, restored, pinned, renamed, tagged, moved): drawn so at once, each
 *  told the server (SessionPatch; a channel's by channel.update, a session's by its own route),
 *  as change. */
export const patchSessions = (ids: string | string[], patch: SessionPatch & Partial<Session>) =>
  change(ids, patch as Partial<Session>, () => {
    const rows = server ?? getCarried<Session[]>("list") ?? [];
    // A node's channel (node.ts isFar): channel.update, done there.
    return Promise.all([ids].flat().map((id) => api.patch(id, patch, isFar(id) || !!rows.find((s) => s.id === id)?.channel)));
  });

let made = 0;
let makingActive = 0;
const bornFrom = new Map<string, string>();

/** Whether a new row is currently being created in flight (making). */
export const isMaking = () => makingActive > 0;
/** Previous temporary flip key ("s:making:N") that settled into flip ("s:<id>"), if any. */
export const wasFlip = (flip: string) => bornFrom.get(flip);

/** Allocate a temporary making id and track in-flight creation across both local and remote rows. */
export function beginMaking() {
  const tempId = `${MAKING}${++made}`;
  makingActive++;
  let ended = false;
  return {
    tempId,
    finish(id: string | null) {
      if (ended) return;
      ended = true;
      makingActive = Math.max(0, makingActive - 1);
      if (id) {
        bornFrom.set(`s:${id}`, `s:${tempId}`);
        if (bornFrom.size > 100) bornFrom.delete(bornFrom.keys().next().value!);
      }
    },
  };
}

/** A row being made (row: what it will look like), standing in the list at once; make makes it
 *  and gives its id (null: not made, said already). Made: the row stands under that id till the
 *  list has it. Not made: gone. */
export async function making(row: Omit<Session, "id">, make: () => Promise<string | null>): Promise<string | null> {
  const was = baseList() ?? [];
  const { tempId, finish } = beginMaking();
  const c: Change = { ids: new Set(), patch: {}, add: { ...row, id: tempId } as Session, before: new Set(was.map((s) => s.id)), done: false };
  changes.add(c);
  redraw();
  let id: string | null = null;
  try {
    id = await make();
  } finally {
    finish(id);
    if (id) {
      c.add = { ...c.add!, id };
      settle(c);
    } else {
      changes.delete(c);
      redraw();
    }
  }
  return id;
}

/** For the tests: nothing pending, no list known. */
export function reset() {
  changes.clear();
  makingActive = 0;
  bornFrom.clear();
  server = undefined;
  serverNodes = undefined;
  version = 0;
}
