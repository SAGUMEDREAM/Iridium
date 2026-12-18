import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { actorsQ, LocalScriptsBlock, PeerActors } from "../src/actors";
import { queryClient } from "../src/api/client";
import type { ActorList, Me } from "../src/api/types.gen";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const MASTER: Me = { id: "home/k1", name: "kumo", app: "home", node: "home", login: "k1", web: true, master: true, admin: true, bash: true, all: true, public: true, usedToday: 0 };
const ADMIN: Me = { ...MASTER, id: "home/a1", login: "a1", name: "alice", master: false };

const roots: ReturnType<typeof createRoot>[] = [];
async function draw(node: ReactNode): Promise<HTMLDivElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
}

beforeEach(() => {
  queryClient.clear();
  queryClient.setQueryData(["me"], MASTER);
});

afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

test("PeerActors is strictly read-only while LocalScriptsBlock exposes AccessPopover for editable entries", async () => {
  const list: ActorList = {
    node: "peer",
    name: "Otae",
    bots: [{ who: "peer/b1/w", name: "mybot", app: "mybot", enabled: true, all: true }],
    scripts: [{ who: "peer/script:c1:s1", name: "s1", channel: "general", enabled: true, admin: true }],
    crons: [{ who: "peer/script:cron:c1:a:1", name: "nightly", channel: "general", cron: "0 2 * * *", enabled: false }],
  };
  queryClient.setQueryData(actorsQ("peer").queryKey, list);
  const peerEl = await draw(<PeerActors node="peer" />);
  expect(peerEl.textContent).toContain(t("actors.readOnly"));
  expect(peerEl.textContent).toContain("mybot");
  expect(peerEl.textContent).toContain("s1");
  expect(peerEl.textContent).toContain("nightly");
  expect(peerEl.querySelectorAll("button")).toHaveLength(0);

  // Non-Master Member can edit both non-admin and admin local scripts/crons (#612).
  queryClient.setQueryData(["me"], ADMIN);
  queryClient.setQueryData(actorsQ().queryKey, {
    ...list,
    node: "home",
    crons: [{ who: "home/script:cron:c1:a:1", name: "nightly", channel: "general", cron: "0 2 * * *", enabled: true, all: true }],
  });
  const localEl = await draw(<LocalScriptsBlock />);
  const buttons = [...localEl.querySelectorAll("button")];
  expect(buttons.some((b) => b.textContent?.includes(t("access.user")))).toBe(true);
  expect(buttons.some((b) => b.textContent?.includes(t("access.admin")))).toBe(true);
});
