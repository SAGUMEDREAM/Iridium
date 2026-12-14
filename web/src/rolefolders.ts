// Role cards' folders (docs/channels.md "角色"; kumo, 2026-12-15): a card's folder is "" (none), "a"
// or "a/b", two levels at most. The roles page (roleboard.tsx) and the hand's naming panel
// (chat/channel/hand.tsx) browse by them.
import type { Role } from "./api/types.gen";
import { validLabel } from "./chat/channel/lib";

/** The deepest a folder goes. */
export const FOLDER_DEPTH = 2;

/** A card's folder ("" none). */
export const folderOf = (r: Role) => r.folder ?? "";

/** A folder's own name: its last segment. */
export const folderName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

/** The folder path is in ("" the root's). */
export const parentOf = (path: string) => (path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "");

/** path inside folder (itself, or deeper). */
export const within = (path: string, folder: string) => !folder || path === folder || path.startsWith(folder + "/");

/** typed as a card keeps it (internal/server/roles.go roleFolder): segments split by "/", each
 *  trimmed, one line, 1 to 32 characters; two at most. "" none; null where it is no folder. */
export function normFolder(typed: string): string | null {
  if (!typed.trim()) return "";
  const segs = typed.split("/").map((s) => s.trim());
  if (segs.length > FOLDER_DEPTH || segs.some((s) => !s || !validLabel(s))) return null;
  return segs.join("/");
}

/** The folders right under folder ("" the root) that the cards are in (or deeper), full paths, in
 *  the cards' order. */
export function subfolders(roles: readonly Role[], folder: string): string[] {
  const out: string[] = [];
  const depth = folder ? folder.split("/").length : 0;
  for (const r of roles) {
    const f = folderOf(r);
    if (!f || f === folder || !within(f, folder)) continue;
    const sub = f.split("/").slice(0, depth + 1).join("/");
    if (!out.includes(sub)) out.push(sub);
  }
  return out;
}

/** The cards right in folder ("" none). */
export const cardsIn = (roles: readonly Role[], folder: string) => roles.filter((r) => folderOf(r) === folder);

/** Every folder the cards have, a parent before its children: what a card may be put in. */
export function allFolders(roles: readonly Role[]): string[] {
  const out: string[] = [];
  for (const top of subfolders(roles, "")) {
    out.push(top, ...subfolders(roles, top));
  }
  return out;
}
