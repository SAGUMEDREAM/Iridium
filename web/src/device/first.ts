// The first screen from this device (docs/plan.md "本机缓存"; kumo, 2026-11-23: the faces came
// late at each start of the app, the cache there but unused): the carried states the sidebar is
// drawn from, kept here as the stream brings them and put back before the first frame, so a start
// draws the rows with their faces at once (their versions known, the pictures the cache's), not
// after the stream's four round trips. The stream's own replace them as they come. The sessions
// ("list", "guilds") only while chats are kept (the 缓存 page); the faces' versions always.
import { getCarried, onCarried, setCarried } from "../store";

const KEY = "ir-first";
const CHATS = "ir-first-chats";
const FACES = ["faces", "avatars"];
const ROWS = ["list", "guilds", "noderows"];

const chatsKept = () => {
  try {
    return localStorage.getItem(CHATS) !== "0";
  } catch {
    return false;
  }
};

// The list and remote node rows as put back, till the stream's own take their place.
let restored: unknown;
let restoredNodeRows: unknown;
/** Whether the sessions' list is still this device's, not yet the server's: what reads a turn
 *  ending from it (unread, turns' ends, chats let go) waits for the server's. */
export const listFromDevice = () => restored !== undefined && getCarried("list") === restored;
/** Whether carried "noderows" is still this device's restored copy, not yet from the server stream. */
export const nodeRowsFromDevice = () => restoredNodeRows !== undefined && getCarried("noderows") === restoredNodeRows;

/** Puts back what was kept, before the page is first drawn; a state already there is left. */
export function restore() {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw !== null) lastSaved = raw;
    const kept = JSON.parse(raw ?? "null") as Record<string, unknown> | null;
    if (!kept) return;
    for (const k of chatsKept() ? [...FACES, ...ROWS] : FACES) if (kept[k] !== undefined && getCarried(k) === undefined) setCarried(k, kept[k]);
    if (getCarried("list") === kept.list) restored = kept.list;
    if (getCarried("noderows") === kept.noderows) restoredNodeRows = kept.noderows;
  } catch {
    // Not readable (private mode, a broken entry): drawn from the stream as before.
  }
}

/** How long to wait before persisting sidebar state (docs/plan.md "本机缓存": 2s after changes,
 *  and immediately on pagehide / beforeunload / visibilitychange). */
export const SAVE_DELAY = 2_000;
/** Sidebar rows truncate last.text to a single line: cap the stored preview so hundreds of
 *  sessions with long prompts never overflow localStorage's 5 MB quota and drop faces/rows. */
const MAX_LAST_TEXT = 200;

function slimList(list: unknown): unknown {
  if (!Array.isArray(list)) return list;
  let trimmed = false;
  const next = list.map((item) => {
    if (!item || typeof item !== "object") return item;
    const last = (item as { last?: { text?: unknown } }).last;
    if (!last || typeof last.text !== "string" || last.text.length <= MAX_LAST_TEXT) return item;
    trimmed = true;
    return { ...item, last: { ...last, text: last.text.slice(0, MAX_LAST_TEXT) } };
  });
  return trimmed ? next : list;
}

function slimNodeRows(nr: unknown): unknown {
  if (!nr || typeof nr !== "object") return nr;
  const channels = (nr as { channels?: unknown }).channels;
  const slim = slimList(channels);
  return slim === channels ? nr : { ...(nr as Record<string, unknown>), channels: slim };
}

let due: ReturnType<typeof setTimeout> | undefined;
let lastSaved: string | undefined;
// Let go (forgetFirst): nothing written again till the page is loaded anew.
let gone = false;
export function flushFirst() {
  if (due !== undefined) {
    clearTimeout(due);
    due = undefined;
  }
  save();
}
function save() {
  due = undefined;
  if (gone) return;
  const keepRows = chatsKept();
  const out: Record<string, unknown> = {};
  for (const k of keepRows ? [...FACES, ...ROWS] : FACES) {
    const v = getCarried(k);
    if (v !== undefined) out[k] = k === "list" ? slimList(v) : k === "noderows" ? slimNodeRows(v) : v;
  }
  let raw: string;
  try {
    raw = JSON.stringify(out);
  } catch {
    return;
  }
  if (raw === lastSaved) return;
  try {
    localStorage.setItem(KEY, raw);
    lastSaved = raw;
  } catch {
    // Quota tight: still persist faces and guilds so sidebar avatars and group order never drop.
    if (!keepRows || (out.list === undefined && out.noderows === undefined)) return;
    try {
      const { list: _list, noderows: _nr, ...essential } = out;
      const fallback = JSON.stringify(essential);
      localStorage.setItem(KEY, fallback);
      lastSaved = fallback;
    } catch {}
  }
}

/** Keeps them as they change: written 2s after (not at each of a turn's many), and as the
 *  page hides or unloads. */
export function watch() {
  const keys = new Set([...FACES, ...ROWS]);
  onCarried((k) => {
    if (keys.has(k) && due === undefined) due = setTimeout(save, SAVE_DELAY);
  });
  addEventListener("pagehide", () => due !== undefined && flushFirst());
  addEventListener("beforeunload", () => due !== undefined && flushFirst());
  document.addEventListener("visibilitychange", () => document.visibilityState === "hidden" && due !== undefined && flushFirst());
}

/** Whether the sessions are kept too (the 缓存 page's 在本机保存会话内容); off, they are let go. */
export function keepChats(on: boolean) {
  try {
    localStorage.setItem(CHATS, on ? "1" : "0");
  } catch {}
  save();
}

/** All of it let go (the login ended). */
export function forgetFirst() {
  gone = true;
  lastSaved = undefined;
  if (due !== undefined) clearTimeout(due), (due = undefined);
  try {
    localStorage.removeItem(KEY);
  } catch {}
}
