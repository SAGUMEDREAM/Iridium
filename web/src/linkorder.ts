// Unified display ordering for linked Iridiums (kumo #878, #881):
// persisted in server Settings.linkOrder and applied across settings, invite panels,
// empty-channel hands, role pickers, and the file browser.
import type { QueryClient } from "@tanstack/react-query";
import { api } from "./api/client";
import type { Apps, Settings } from "./api/types.gen";
import { t } from "./i18n";
import type { Edge } from "./reorder";
import { errText, toast } from "./toast";

/** Stable sort of items according to order (unlisted items stay after listed ones in original order). */
export function orderByLink<T>(items: readonly T[], order: readonly string[] | undefined, idOf: (item: T) => string): T[] {
  if (!order?.length || items.length < 2) return [...items];
  const rank = new Map<string, number>();
  order.forEach((id, i) => {
    if (!rank.has(id)) rank.set(id, i);
  });
  return items
    .map((item, idx) => ({ item, idx, r: rank.get(idOf(item)) ?? order.length }))
    .sort((a, b) => a.r - b.r || a.idx - b.idx)
    .map((x) => x.item);
}

/** Moves key to edge ("top" | "bottom") of target in stored+shown order, keeping unseen IDs in place. */
export function placeLink(stored: readonly string[], shown: readonly string[], key: string, target: string, edge: Edge): string[] {
  const all = [...stored, ...shown.filter((id) => !stored.includes(id))].filter((id) => id !== key);
  const at = all.indexOf(target);
  if (at < 0) {
    all.push(key);
    return all;
  }
  all.splice(at + (edge === "bottom" ? 1 : 0), 0, key);
  return all;
}

/** Optimistically reorders linked-Iridium entries in Apps (both apps and links) to match order. */
export function reorderAppsData(data: Apps, order: readonly string[]): Apps {
  if (!order.length) return data;
  const iridiumIdxs: number[] = [];
  const iridiumApps = [];
  for (let i = 0; i < data.apps.length; i++) {
    const a = data.apps[i]!;
    if (a.type === "iridium") {
      iridiumIdxs.push(i);
      iridiumApps.push(a);
    }
  }
  const nextApps = [...data.apps];
  if (iridiumApps.length > 1) {
    const sorted = orderByLink(iridiumApps, order, (a) => a.id);
    for (let i = 0; i < iridiumIdxs.length; i++) nextApps[iridiumIdxs[i]!] = sorted[i]!;
  }
  const nextLinks = data.links ? orderByLink(data.links, order, (l) => l.app || l.id) : data.links;
  return { ...data, apps: nextApps, ...(nextLinks !== undefined ? { links: nextLinks } : {}) };
}

/** Persists Link order via PUT /v1/internal/settings with instant optimistic updates on both
 *  ["settings"] and ["apps"] caches (rolling back cleanly on failure). */
export async function saveLinkOrder(qc: QueryClient, order: string[]): Promise<void> {
  const prevSettings = qc.getQueryData<Settings | null>(["settings"]);
  const prevApps = qc.getQueryData<Apps | null>(["apps"]);
  if (prevSettings) qc.setQueryData<Settings>(["settings"], { ...prevSettings, linkOrder: order });
  if (prevApps) qc.setQueryData<Apps>(["apps"], reorderAppsData(prevApps, order));
  try {
    const next = await api.putSettings({ linkOrder: order });
    qc.setQueryData(["settings"], next);
    void qc.invalidateQueries({ queryKey: ["apps"] });
  } catch (e) {
    if (prevSettings !== undefined) qc.setQueryData(["settings"], prevSettings);
    if (prevApps !== undefined) qc.setQueryData(["apps"], prevApps);
    toast(t("err.action"), { error: true, description: errText(e) });
  }
}
