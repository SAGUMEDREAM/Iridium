import { sessionStorage, scoped } from "./serverScope";
// What the page keeps of itself over a load for a new build (upgrade.ts; kumo, 2026-12-07: it
// loads at once, not when nothing would be lost, so nothing may be): written to this tab's
// sessionStorage just before it loads, read back once as it starts, and drawn in place in the
// first frame. Kept: the state parts register (useOver, keepOver: a quote over a composer, the
// jump box and its words, an ask's answers, messages that did not go), the text fields marked
// data-keep (caret, selection, their own scroll, which one had the focus), the boxes marked
// data-keep-scroll (the sidebar's list), and the files waiting in composers (IndexedDB "ir-over":
// files do not fit in sessionStorage). A composer's words are its draft's already (composer.tsx);
// where a chat was left, stick.tsx keeps (localStorage, ir:left1); the route is the address's.
// Popups and menus are not kept: they open shut.
import { useEffect, useRef, useState } from "react";

const KEY = "ir:over";
/** Saved longer ago than this: not for this load (one that never came, an old tab). */
const FRESH = 60_000;
/** What nothing took this long after the page loaded is let go: a chat opened later starts clean. */
const HOLD = 30_000;
/** A box kept scrolled is put back while what it holds comes in, this long at most. */
const SETTLE = 3_000;

export type Field = { v: string; s: number | null; e: number | null; d?: "forward" | "backward" | "none"; top: number; focus?: true };
export type Saved = { at: number; state: Record<string, unknown>; fields: Record<string, Field>; scrolls: Record<string, number>; files?: boolean };
/** A composer's files not sent: its chat, the files, whether they go as they are (原图). */
export type FilesOver = { chat: string; files: File[]; whole: boolean };

type Box = HTMLInputElement | HTMLTextAreaElement;
const isBox = (el: Element | null): el is Box => !!el && (el.tagName === "TEXTAREA" || el.tagName === "INPUT");

/** What root holds of what is kept: each data-keep field's words, caret and scroll (the focused
 *  one marked), each data-keep-scroll box's scroll, and what each saver gives (nothing for
 *  undefined or null). */
export function collect(root: ParentNode, active: Element | null, savers: Iterable<[string, () => unknown]>, now = Date.now()): Saved {
  const fields: Record<string, Field> = {};
  for (const el of root.querySelectorAll<HTMLElement>("[data-keep]")) {
    if (!isBox(el) || (el as HTMLInputElement).type === "file" || (el as HTMLInputElement).type === "password") continue;
    let s: number | null = null, e: number | null = null, d: Field["d"];
    try {
      [s, e, d] = [el.selectionStart, el.selectionEnd, el.selectionDirection ?? undefined];
    } catch {
      // A field with no selection (a number's): its words alone.
    }
    fields[el.dataset.keep!] = { v: el.value, s, e, ...(d && d !== "none" ? { d } : {}), top: el.scrollTop, ...(el === active ? { focus: true as const } : {}) };
  }
  const scrolls: Record<string, number> = {};
  for (const el of root.querySelectorAll<HTMLElement>("[data-keep-scroll]")) if (el.scrollTop > 0) scrolls[el.dataset.keepScroll!] = el.scrollTop;
  const state: Record<string, unknown> = {};
  for (const [k, get] of savers) {
    try {
      const v = get();
      if (v !== undefined && v !== null) state[k] = v;
    } catch {
      // One part that cannot say: the rest kept.
    }
  }
  return { at: now, state, fields, scrolls };
}

/** What was saved for this load, taken out of storage (read once: a load after it starts clean);
 *  null for none, one too old, or storage that cannot be read. */
export function readSaved(storage: Storage, now = Date.now()): Saved | null {
  try {
    const raw = storage.getItem(KEY);
    if (raw === null) return null;
    storage.removeItem(KEY);
    const s = JSON.parse(raw) as Saved;
    return s && typeof s.at === "number" && now - s.at >= 0 && now - s.at < FRESH ? { ...s, state: s.state ?? {}, fields: s.fields ?? {}, scrolls: s.scrolls ?? {} } : null;
  } catch {
    return null;
  }
}

/** Puts f back into el: its caret and selection, its scroll, the focus. The words are the
 *  field's own (its state, a draft); other words than were saved: the caret at most at their end. */
export function applyField(el: Box, f: Field) {
  const n = el.value.length;
  if (f.s !== null && f.e !== null) {
    try {
      el.setSelectionRange(Math.min(f.s, n), Math.min(f.e, n), f.d);
    } catch {
      // A field with no selection.
    }
  }
  if (f.top) el.scrollTop = f.top;
  if (f.focus) el.focus({ preventScroll: true });
}

const savers = new Map<string, () => unknown>();
const fileSavers = new Set<() => FilesOver[]>();

/** Keeps what get gives under key over the next load; the returned function stops it. */
export function keepOver(key: string, get: () => unknown) {
  savers.set(key, get);
  return () => void (savers.get(key) === get && savers.delete(key));
}
/** Keeps the files get gives over the next load (composer.tsx). */
export function keepFilesOver(get: () => FilesOver[]) {
  fileSavers.add(get);
  return () => void fileSavers.delete(get);
}

let got: Saved | null = null;
try {
  got = readSaved(sessionStorage);
} catch {
  // No storage: nothing kept.
}

/** Whether something was saved under key for this load. */
export const hasOver = (key: string) => !!got && key in got.state;
/** What was saved under key for this load. */
export const over = <T>(key: string): T | undefined => (got?.state[key] as T | undefined);
/** What was saved under key, taken: no one else gets it. */
export function takeOver<T>(key: string): T | undefined {
  const v = over<T>(key);
  if (got) delete got.state[key];
  return v;
}

/** useState, kept over a load for a new build under key: its first value the one saved (else
 *  init), taken once it is drawn. */
export function useOver<T>(key: string, init: T | (() => T)) {
  const [v, set] = useState<T>(() => (hasOver(key) ? over<T>(key)! : typeof init === "function" ? (init as () => T)() : init));
  const now = useRef(v);
  now.current = v;
  useEffect(() => {
    if (got) delete got.state[key];
    return keepOver(key, () => now.current);
  }, [key]);
  return [v, set] as const;
}

/** The key of the field that had the focus, while it is still to be put back: a field that takes
 *  the focus as it opens (the composer's) leaves it to that one. */
export const focusOver = () => (got ? Object.keys(got.fields).find((k) => got!.fields[k]!.focus) : undefined);

/** Puts the box el back where key's was, frame after frame while what it holds comes in, till it
 *  is there, a person scrolls, or SETTLE is up. */
function scrollBack(el: HTMLElement, top: number) {
  const until = performance.now() + SETTLE;
  let off = false;
  const stop = () => {
    off = true;
    for (const k of ["wheel", "touchstart", "keydown", "pointerdown"]) el.removeEventListener(k, stop);
  };
  for (const k of ["wheel", "touchstart", "keydown", "pointerdown"]) el.addEventListener(k, stop, { passive: true });
  const step = () => {
    if (off || !el.isConnected) return stop();
    el.scrollTop = top;
    if (Math.abs(el.scrollTop - top) < 1 || performance.now() > until) return stop();
    requestAnimationFrame(step);
  };
  step();
}

/** Puts back what root holds of the saved fields and boxes (each once); whether any is left. */
export function putBack(root: ParentNode, saved: Saved) {
  for (const el of root.querySelectorAll<HTMLElement>("[data-keep]")) {
    const f = saved.fields[el.dataset.keep!];
    if (!f || !isBox(el)) continue;
    delete saved.fields[el.dataset.keep!];
    applyField(el, f);
  }
  for (const el of root.querySelectorAll<HTMLElement>("[data-keep-scroll]")) {
    const top = saved.scrolls[el.dataset.keepScroll!];
    if (top === undefined) continue;
    delete saved.scrolls[el.dataset.keepScroll!];
    scrollBack(el, top);
  }
  return Object.keys(saved.fields).length + Object.keys(saved.scrolls).length > 0;
}

// IndexedDB, for the files: one record, written before the load, read and let go after it.
const FILES_DB = scoped("ir-over");
function filesDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const q = indexedDB.open(FILES_DB, 1);
    q.onupgradeneeded = () => q.result.createObjectStore("files");
    q.onsuccess = () => resolve(q.result);
    q.onerror = () => reject(q.error);
  });
}
async function filesTx(mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest | void): Promise<unknown> {
  const d = await filesDb();
  try {
    return await new Promise((resolve, reject) => {
      const t = d.transaction("files", mode);
      const q = f(t.objectStore("files"));
      t.oncomplete = () => resolve(q ? q.result : undefined);
      t.onerror = t.onabort = () => reject(t.error);
    });
  } finally {
    d.close();
  }
}
const timeout = <T>(p: Promise<T>, ms: number) => Promise.race([p, new Promise<never>((_, no) => setTimeout(() => no(new Error("timeout")), ms))]);

/** The files saved for this load (none if none were), let go from the database as they are read. */
const filesBack: Promise<FilesOver[]> =
  got?.files && typeof indexedDB !== "undefined"
    ? filesTx("readwrite", (s) => {
        const q = s.get("files");
        s.delete("files");
        return q;
      }).then(
        (v) => (Array.isArray(v) ? (v as FilesOver[]) : []),
        () => [],
      )
    : Promise.resolve([]);
/** The files waiting in composers before the load (composer.tsx, as its code comes). */
export const filesOver = () => filesBack;

/** Saves the page for the load to come; false if what is to be kept could not be (files that did
 *  not fit: the page is then not loaded by itself). */
export async function saveOver(): Promise<boolean> {
  const files = [...fileSavers].flatMap((f) => f()).filter((x) => x.files.length);
  try {
    if (files.length) await timeout(filesTx("readwrite", (s) => void s.put(files, "files")), 5_000);
    // Last, in one go with the load: what is typed meanwhile is in it.
    const s = collect(document, document.activeElement, savers);
    if (files.length) s.files = true;
    sessionStorage.setItem(KEY, JSON.stringify(s));
    return true;
  } catch {
    // Not kept: nor the files, should they land after all.
    if (files.length) void filesTx("readwrite", (s) => void s.delete("files")).catch(() => {});
    return false;
  }
}

/** Puts the saved fields and boxes back as they are drawn: each as its element comes into the
 *  page, before the frame it is first painted in (a MutationObserver's turn is before it). */
export function watchOver() {
  const saved = got;
  if (!saved || typeof MutationObserver === "undefined") return;
  if (!Object.keys(saved.fields).length && !Object.keys(saved.scrolls).length) return;
  const mo = new MutationObserver(() => void (putBack(document, saved) || mo.disconnect()));
  mo.observe(document.documentElement, { childList: true, subtree: true });
  setTimeout(() => {
    mo.disconnect();
    got = null;
  }, HOLD);
}
