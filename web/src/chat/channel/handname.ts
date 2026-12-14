// Pure helpers for empty-channel hand identity locking and in-hand name pool picking.
// Mirrors backend store.PoolTier and group mode/duplicate semantics so picked hand cards
// immediately preview a valid non-colliding agent name and colour before sending.
import type { Agent, Color, NamePool, NamePoolEntry, NamePoolGroup, Role } from "../../api/types.gen";
import { COLORS } from "../../tagcolor";

const norm = (s?: string) => (s ?? "").trim().toLowerCase();

function matchModelPattern(pattern: string, model: string): boolean {
  if (!pattern || pattern === "*" || pattern === model) return true;
  if (/[*?[\]]/.test(pattern)) {
    const escaped = pattern.replace(/[.+^${}()|\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, ".");
    try {
      return new RegExp(`^${escaped}$`, "i").test(model);
    } catch {
      return false;
    }
  }
  return model.includes(pattern);
}

/** Classifies how a name pool entry's scopes match (agent, model):
 *  0 = model-specific, 1 = agent-specific, 2 = universal, -1 = mismatch. */
export function poolTier(scopes: readonly string[] | undefined, agent: string, model = ""): number {
  if (!scopes?.length) return 2;
  const a = norm(agent);
  const m = norm(model);
  let best = -1;
  for (const raw of scopes) {
    const sc = norm(raw);
    if (!sc || sc === "*") {
      if (best < 0 || best > 2) best = 2;
      continue;
    }
    const slash = sc.indexOf("/");
    if (slash >= 0) {
      const sa = sc.slice(0, slash);
      const sm = sc.slice(slash + 1);
      if (a && m && (sa === "*" || sa === a) && matchModelPattern(sm, m)) return 0;
      continue;
    }
    if (a && sc === a && (best < 0 || best > 1)) best = 1;
  }
  return best;
}

export function poolGroupOf(pool: NamePool | undefined, name = ""): NamePoolGroup {
  const found = pool?.groups?.find((g) => (g.name ?? "") === name);
  return found ?? { name, mode: "auto", duplicate: "unique" };
}

function pickFreePreset(takenColors: ReadonlySet<string>): Color {
  const free = COLORS.filter((c) => !takenColors.has(c.toLowerCase()));
  const list = free.length ? free : COLORS;
  return list[Math.floor(Math.random() * list.length)]!;
}

/** Immediately locks an available name and colour when picking a hand card.
 *  Respects role.agentName when free, otherwise draws from enabled auto groups in
 *  scope-priority order (model > agent > universal), avoiding names and colours already
 *  locked by other picked cards in the same hand. */
export function drawHandIdentity(
  pool: NamePool | undefined,
  card: { agent: Agent; model?: string; role?: Role },
  otherPicked: readonly { nick?: string; color?: Color }[],
): { nick?: string; color?: Color } {
  const takenNames = new Set(otherPicked.map((p) => norm(p.nick)).filter(Boolean));
  const takenColors = new Set(otherPicked.map((p) => norm(p.color)).filter(Boolean));
  const entries = pool?.entries ?? [];

  // 1. Role preferred agentName when available (or suffix-allowed).
  const pref = card.role?.agentName?.trim();
  if (pref) {
    const key = norm(pref);
    const match = entries.find((e) => norm(e.name) === key);
    const grp = match ? poolGroupOf(pool, match.group ?? "") : undefined;
    const dup = grp?.duplicate === "suffix";
    const blocked = !dup && (takenNames.has(key) || !!match?.active);
    if (!blocked) {
      return {
        nick: pref,
        color: card.role?.color || match?.color || pickFreePreset(takenColors),
      };
    }
  }

  if (!entries.length) {
    return card.role?.color ? { color: card.role.color } : {};
  }

  // 2. Auto-draw from enabled auto groups by scope tier (0 > 1 > 2).
  const model = card.model || card.role?.model || "";
  const freeTiers: [NamePoolEntry[], NamePoolEntry[], NamePoolEntry[]] = [[], [], []];
  const suffixTiers: [NamePoolEntry[], NamePoolEntry[], NamePoolEntry[]] = [[], [], []];

  for (const e of entries) {
    const grp = poolGroupOf(pool, e.group ?? "");
    if ((grp.mode ?? "auto") !== "auto") continue;
    const tier = poolTier(e.scopes, card.agent, model);
    if (tier < 0 || tier > 2) continue;
    const taken = !!e.active || takenNames.has(norm(e.name));
    if (!taken) freeTiers[tier]!.push(e);
    else if (grp.duplicate === "suffix") suffixTiers[tier]!.push(e);
  }

  let bucket: NamePoolEntry[] = [];
  for (const t of freeTiers) {
    if (t.length) {
      bucket = t;
      break;
    }
  }
  if (!bucket.length) {
    for (const t of suffixTiers) {
      if (t.length) {
        bucket = t;
        break;
      }
    }
  }
  if (!bucket.length) {
    return card.role?.color ? { color: card.role.color } : {};
  }

  const freshColor = bucket.filter((e) => !e.color || !takenColors.has(norm(e.color)));
  const poolChoice = freshColor.length ? freshColor : bucket;
  const chosen = poolChoice[Math.floor(Math.random() * poolChoice.length)]!;
  return {
    nick: chosen.name,
    color: card.role?.color || chosen.color || pickFreePreset(takenColors),
  };
}

export type NameCandidate = {
  entry: NamePoolEntry;
  group: NamePoolGroup;
  taken: boolean;
};

/** Active (non-off) name groups for the bottom deck bar when picking a name in-hand.
 *  When no custom groups exist, hasCustom is false so the bar collapses to 混池（全部）. */
export function handNameGroups(pool: NamePool | undefined): { hasCustom: boolean; groups: NamePoolGroup[] } {
  const groups = (pool?.groups ?? []).filter((g) => (g.mode ?? "auto") !== "off");
  const hasCustom = groups.some((g) => (g.name ?? "") !== "");
  // Order pick groups before auto groups so the bottom pills echo the card priority order.
  const sorted = [...groups].sort((a, b) => {
    const am = (a.mode ?? "auto") === "pick" ? 0 : 1;
    const bm = (b.mode ?? "auto") === "pick" ? 0 : 1;
    if (am !== bm) return am - bm;
    if (!a.name && b.name) return 1;
    if (a.name && !b.name) return -1;
    return a.name.localeCompare(b.name);
  });
  return { hasCustom, groups: sorted };
}

/** Candidate name cards for in-hand swapping behind the locked card:
 *  - "__all__": priority pick pools first, then auto mix pools (excludes off groups).
 *  - specific group name (including "" for default): entries in that group. */
export function handNameCandidates(
  pool: NamePool | undefined,
  groupFilter: string,
  otherTakenNames: ReadonlySet<string>,
  currentNick?: string,
): NameCandidate[] {
  const cur = norm(currentNick);
  const list: NameCandidate[] = [];
  for (const entry of pool?.entries ?? []) {
    const grp = poolGroupOf(pool, entry.group ?? "");
    if ((grp.mode ?? "auto") === "off") continue;
    if (groupFilter !== "__all__" && (entry.group ?? "") !== groupFilter) continue;
    const key = norm(entry.name);
    const isCurrent = !!cur && key === cur;
    const blocked = (grp.duplicate ?? "unique") !== "suffix" && !isCurrent && (!!entry.active || otherTakenNames.has(key));
    list.push({ entry, group: grp, taken: blocked });
  }
  list.sort((a, b) => {
    const am = (a.group.mode ?? "auto") === "pick" ? 0 : 1;
    const bm = (b.group.mode ?? "auto") === "pick" ? 0 : 1;
    if (am !== bm) return am - bm;
    if (a.taken !== b.taken) return a.taken ? 1 : -1;
    return a.entry.name.localeCompare(b.entry.name);
  });
  return list;
}
