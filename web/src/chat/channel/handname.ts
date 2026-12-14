// Pure helpers for the empty channel's names (hand.tsx): the name a card is given as it is picked,
// and the names it may take in hand, from the pool (ir utils names: the built-in names and the
// ones added). A name held by an agent now, or reserved by another role card, is none of them.
import type { Color, NamePool, NamePoolEntry, Role } from "../../api/types.gen";
import { COLORS } from "../../tagcolor";

const norm = (s?: string) => (s ?? "").trim().toLowerCase();

/** name is held by an agent now. */
export const nameHeld = (pool: NamePool | undefined, name?: string) => !!name && !!pool?.entries.some((e) => e.active && norm(e.name) === norm(name));

/** The names free for a card: none held, none another card reserves (own: the card's own
 *  reserved name, its), none taken by another card picked. */
function freeNames(pool: NamePool | undefined, own: string | undefined, taken: ReadonlySet<string>): NamePoolEntry[] {
  return (pool?.entries ?? []).filter((e) => !e.active && (!e.reserved || norm(e.name) === norm(own)) && !taken.has(norm(e.name)));
}

function pickFreePreset(takenColors: ReadonlySet<string>): Color {
  const free = COLORS.filter((c) => !takenColors.has(c.toLowerCase()));
  const list = free.length ? free : COLORS;
  return list[Math.floor(Math.random() * list.length)]!;
}

/** A card's name and colour as it is picked: its role's reserved name while no agent holds it and
 *  no other card picked has it, else a free name drawn at random; its colour the role's, else a
 *  preset none of the others picked has. */
export function drawHandIdentity(pool: NamePool | undefined, role: Role | undefined, otherPicked: readonly { nick?: string; color?: Color }[]): { nick?: string; color?: Color } {
  const taken = new Set(otherPicked.map((p) => norm(p.nick)).filter(Boolean));
  const takenColors = new Set(otherPicked.map((p) => norm(p.color)).filter(Boolean));
  const color = role?.color || pickFreePreset(takenColors);
  const own = role?.agentName?.trim();
  if (own && !taken.has(norm(own)) && !nameHeld(pool, own)) return { nick: own, color };
  const free = freeNames(pool, undefined, taken);
  if (!free.length) return role?.color ? { color: role.color } : {};
  return { nick: free[Math.floor(Math.random() * free.length)]!.name, color };
}

/** A string's hash, seeded: the order a draw of names is shown in. */
function hash(s: string, seed: number): number {
  let h = 2166136261 ^ seed;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return h >>> 0;
}

/** The names a card may take in hand, at most most: its name now first (current), then the ones
 *  added, then built-in ones in an order seed gives (another seed, another draw). own: the card's
 *  own reserved name; taken: the other picked cards' names (any case). */
export function handNameCandidates(pool: NamePool | undefined, own: string | undefined, taken: ReadonlySet<string>, current?: string, most = 24, seed = 0): NamePoolEntry[] {
  const free = freeNames(pool, own, taken);
  const now = free.filter((e) => norm(e.name) === norm(current));
  const rest = free.filter((e) => !now.includes(e));
  const added = rest.filter((e) => !e.builtin);
  const builtin = rest.filter((e) => e.builtin).sort((a, b) => hash(a.name, seed) - hash(b.name, seed));
  return [...now, ...added, ...builtin].slice(0, most);
}

/** More free names there are than most: another draw of them may be asked for. */
export const moreNames = (pool: NamePool | undefined, own: string | undefined, taken: ReadonlySet<string>, most = 24) => freeNames(pool, own, taken).length > most;
