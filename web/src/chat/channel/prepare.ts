// Use only messages already held by the normal warmer. A single, inert
// measuring column shares the chat typography, with no links, media or hooks.
import { useEffect } from "react";
import { warmed, type Sent } from "../../chats";
import { msgWords } from "../forward";
import { useChatSizes, type Sizes } from "../size";
import type { Msg } from "./lib";
import { heldLog, keptChannelIds, onChannelLog } from "./log";
import type { Group } from "./rows";

const signatures = new WeakMap<Msg, string>();
export function contentKey(m: Msg) {
  let key = signatures.get(m);
  if (key !== undefined) return key;
  let h = 2166136261;
  const text = m.text + JSON.stringify([m.kind, m.quote, m.files.map((f) => f.ref), m.did, m.author.kind]);
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 16777619);
  key = (h >>> 0).toString(36);
  signatures.set(m, key);
  return key;
}

const measured = new WeakMap<Msg, { width: number; layout: Sizes; height: number }>();

/** Estimates can stand in for distant rows on first visit. The visible screen
 *  always uses real content. Only ResizeObserver writes persistent heights. */
export function preparedHeight(group: Group<Sent>, width: number, layout: Sizes) {
  if (group.author?.kind !== "agent" || group.mark !== undefined) return;
  // The agent head and the gap between consecutive messages in one run.
  const gap = 6 * layout.chat;
  let height = (group.bare ? 0 : Math.round(16 * layout.chat) + gap) + (group.lines.length - 1) * gap;
  for (const line of group.lines) {
    const row = line.m && measured.get(line.m);
    if (!row || row.width !== width || row.layout !== layout) return;
    height += row.height;
  }
  return group.bare ? height : Math.max(height, Math.round(28 * layout.chat));
}

export function usePrepareRows(open: string, column: { current: HTMLElement | null }) {
  const layout = useChatSizes();
  useEffect(() => {
    const pending = new Set<string>();
    const host = document.createElement("div");
    host.inert = true;
    host.className = "chat-scope";
    host.style.cssText = "position:fixed;top:0;left:0;contain:strict;visibility:hidden;pointer-events:none";
    let cancel: (() => void) | undefined;
    const run = () => {
      cancel = undefined;
      const id = pending.values().next().value;
      if (!id) return;
      pending.delete(id);
      if (document.hidden) return;
      const log = heldLog(id);
      const el = column.current?.querySelector<HTMLElement>("[data-column]");
      if (log && el) {
        const style = getComputedStyle(el);
        const width = el.getBoundingClientRect().width - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
        if (width > 0) {
          const batch: [Msg, HTMLElement][] = [];
          for (const msg of log.msgs.slice(-40).reverse()) {
            if (msg.writing || msg.text.length > 2048) continue;
            const prev = measured.get(msg);
            if (prev?.layout === layout && prev.width === width) continue;
            contentKey(msg);
            const { words, forwards } = msgWords(msg);
            if (msg.author.kind !== "agent" || forwards.length || msg.files.length || msg.quote || msg.ask || msg.did || msg.work || !words.trim() || /[\n\x60<*_~#@$\[\]]/.test(words)) continue;
            if (batch.length === 8) {
              pending.add(id);
              break;
            }
            const body = document.createElement("div");
            body.className = "chat-body-text prose-ir";
            body.textContent = words;
            batch.push([msg, body]);
          }
          if (batch.length) {
            // MsgRow face, gap-2.5 and Assistant pr-6.
            host.style.width = `calc(${width - Math.round(28 * layout.chat)}px - 8.5 * var(--spacing))`;
            host.replaceChildren(...batch.map(([, body]) => body));
            document.body.append(host);
            for (const [msg, body] of batch) measured.set(msg, { width, layout, height: body.getBoundingClientRect().height });
            host.remove();
          }
        }
      }
      schedule();
    };
    function schedule() {
      if (cancel || !pending.size) return;
      if (typeof requestIdleCallback === "function") {
        const n = requestIdleCallback(run);
        cancel = () => cancelIdleCallback(n);
      } else {
        const n = setTimeout(run, 80);
        cancel = () => clearTimeout(n);
      }
    }
    const active = () => {
      const recent = keptChannelIds().reverse().filter((id) => id !== open).slice(0, 2);
      return [...new Set([...recent, ...warmed()])].slice(0, 4);
    };
    const enqueue = (id: string) => {
      if (id === open || !active().includes(id)) return;
      pending.add(id);
      schedule();
    };
    active().forEach(enqueue);
    const off = onChannelLog(enqueue);
    return () => { off(); cancel?.(); };
  }, [open, layout, column]);
}
