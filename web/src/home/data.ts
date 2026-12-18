// What the home page's blocks show (home.tsx; kumo, 2026-12-07), each worked out once here so the
// card and its panel (panel.tsx) say the same.
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useQuery } from "../api/query";
import { api } from "../api/client";
import type { Home, Need, Release, Session } from "../api/types.gen";
import { adminBash, keptQuery, useApps, useMachines, useMe, useUpdate, versionShown } from "../data";
import { usePublic } from "../publicaccess";
import { useCarried, useConfirms, useList } from "../store";
import { t } from "../i18n";
import { isComputer } from "../data";

/** The changelog built in (docs/changelog.md), the latest first: it changes only with Iridium. */
export const changelogQ = { queryKey: ["changelog"], queryFn: () => api.changelog(), staleTime: Infinity, retry: false } as const;
export const useChangelog = (): Release[] => useQuery(changelogQ).data ?? [];

/** The home page's numbers (GET /v1/internal/home): sums, and who is online, a guest's too
 *  (kumo, 2026-12-07). Asked again every 20 s (one coming online walks in on the line soon; no
 *  state carries who is online), as a computer or login comes or goes (the carried "terminals"),
 *  and as a turn ends (home.tsx). */
export const homeQ = {
  queryKey: ["home"],
  staleTime: 15_000,
  refetchInterval: () => (typeof document !== "undefined" && document.hidden ? false : 20_000),
  refetchIntervalInBackground: false,
  ...keptQuery("home", api.home),
} as const;
/** The terminals' count of changes last acted on (useHomeSums). */
let homeSeen: number | undefined;
export function useHomeSums(): Home | undefined {
  const me = useMe().data;
  const changed = useCarried<number>("terminals");
  const qc = useQueryClient();
  const [visible, setVisible] = useState(() => typeof document === "undefined" || !document.hidden);
  useEffect(() => {
    if (typeof document === "undefined") return;
    const onVis = () => setVisible(!document.hidden);
    document.addEventListener("visibilitychange", onVis);
    return () => document.removeEventListener("visibilitychange", onVis);
  }, []);
  useEffect(() => {
    if (changed === undefined || changed === homeSeen) return;
    const first = homeSeen === undefined;
    homeSeen = changed;
    if (!first) void qc.invalidateQueries({ queryKey: homeQ.queryKey });
  }, [changed, qc]);
  return useQuery({ ...homeQ, enabled: !!me, refetchInterval: visible ? 20_000 : false }).data ?? undefined;
}

/** Sessions at work, a confirm awaited first; and the confirms that are no session's. */
export type Running = { s?: Session; need?: Need; channel?: Session };
const WORKS = new Set(["running", "compacting", "starting", "waiting"]);
export function useRunning(): Running[] {
  const list = useList() ?? [];
  const needs = useConfirms();
  const byId = new Map(list.map((s) => [s.id, s]));
  const at = list.filter((s) => !s.archived && !s.channel && WORKS.has(s.status));
  const rows: Running[] = at.map((s) => ({ s, channel: s.in?.map((c) => byId.get(c)).find(Boolean) }));
  const theirs = new Set(at.map((s) => s.id));
  const loose = needs.filter((n) => !n.session || !theirs.has(n.session)).map((need) => ({ need, s: need.session ? byId.get(need.session) : undefined }));
  const waits = (r: Running) => !!r.need || r.s?.status === "waiting";
  return [...loose, ...rows].sort((a, b) => Number(waits(b)) - Number(waits(a)) || (b.s?.updatedAt ?? 0) - (a.s?.updatedAt ?? 0));
}

/** The six numbers of 状态: computers, logins, passkeys, apps, the public address, the version. */
export type Stat = { key: "computers" | "logins" | "passkeys" | "apps" | "public" | "version"; n: string; sub: string };
export function useStats(): Stat[] {
  const d = useApps().data;
  const machines = useMachines(true);
  const pub = usePublic();
  const up = useUpdate().data;
  const newer = adminBash(useMe().data) && !!up?.available;
  const logins = (d?.logins ?? []).filter((l) => (l.approvedAt ?? 1) > 0);
  const passkeys = logins.reduce((n, l) => n + (l.passkeys ?? 0), 0);
  const apps = (d?.apps ?? []).filter((a) => !a.web && !a.host && !isComputer(a) && !a.far);
  const host = (origin: string) => origin.replace(/^https?:\/\//, "").replace(/\/$/, "");
  return [
    { key: "computers", n: String(machines.length), sub: t("home.online", { n: machines.filter((m) => m.online || !m.id).length }) },
    { key: "logins", n: String(logins.length), sub: t("home.online", { n: logins.filter((l) => l.online).length }) },
    { key: "passkeys", n: String(passkeys), sub: passkeys ? "" : t("home.none") },
    { key: "apps", n: String(apps.length), sub: apps[0]?.name ?? "" },
    { key: "public", n: pub?.origin ? t("home.on") : t("home.off"), sub: pub?.origin ? host(pub.origin) : "" },
    { key: "version", n: versionShown(up?.current ?? "") || "—", sub: newer ? t("home.newer") : up?.current ? t("home.latest") : "" },
  ];
}
