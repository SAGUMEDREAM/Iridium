import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { ActorList, GuildVisibility, Me } from "../src/api/types.gen";
import { actorsQ, GroupsVisibilityPage, guildVisibilityQ, LocalScriptsBlock, PeerActors } from "../src/groupvisibility";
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

const Head = ({ name }: { name: ReactNode }) => <h1>{name}</h1>;

beforeEach(() => {
  queryClient.clear();
  queryClient.setQueryData(["me"], MASTER);
});

afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

test("Master toggles masterOnly, edits user/link groups, and excludes masterOnly chips from shareables", async () => {
  const data: GuildVisibility = {
    master: true,
    guilds: [
      { id: 1, name: "Public", path: "/pub" },
      { id: 2, name: "Vault", path: "/vault", masterOnly: true },
    ],
    members: [
      { who: "home/k1", name: "kumo", kind: "user", master: true, admin: true, all: true, canEdit: false },
      { who: "home/a1", name: "alice", kind: "user", admin: true, all: true, canEdit: true },
      { who: "home/u1", name: "sora", kind: "user", all: false, guilds: [], canEdit: true },
      { who: "home/script:c1:deploy", name: "deploy", kind: "script", all: true, canEdit: true },
    ],
    links: [{ id: "lk1", app: "peer", name: "Otae", on: true, all: false, groups: [], canEdit: true }],
  };
  queryClient.setQueryData(guildVisibilityQ.queryKey, data);
  const patchGuild = vi.spyOn(api, "patchGuild").mockResolvedValue({ ok: true });
  const setAccess = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "home/u1", admin: false, bash: false, all: false, guilds: [1] });
  const patchLink = vi.spyOn(api, "patchLink").mockResolvedValue({ id: "lk1", name: "Otae", on: true } as never);
  vi.spyOn(api, "guildVisibility").mockResolvedValue(data);

  const el = await draw(<GroupsVisibilityPage Head={Head} />);
  expect(el.textContent).toContain("Vault");
  expect(el.textContent).toContain(t("groups.hidden"));

  // Toggle masterOnly on Public.
  const sw = el.querySelector<HTMLButtonElement>(`button[role="switch"][aria-label="Public ${t("groups.masterOnly")}"]`)!;
  await act(async () => sw.click());
  expect(patchGuild).toHaveBeenCalledWith(1, { masterOnly: true });

  // Vault (masterOnly) is not offered as a chip for non-Master user sora.
  const soraGroup = el.querySelector('[role="group"][aria-label="sora"]')!;
  const soraChips = [...soraGroup.querySelectorAll<HTMLButtonElement>('button[role="checkbox"]')];
  expect(soraChips.map((c) => c.textContent)).toEqual([t("groups.all"), "Public"]);
  await act(async () => soraChips[1]!.click());
  expect(setAccess).toHaveBeenCalledWith("host", "home/u1", { admin: false, bash: false, all: false, guilds: [1] });

  // Toggle Public chip on outgoing Link Otae.
  const linkGroup = el.querySelector('[role="group"][aria-label="Otae"]')!;
  const linkPublic = [...linkGroup.querySelectorAll<HTMLButtonElement>('button[role="checkbox"]')].find((c) => c.textContent === "Public")!;
  await act(async () => linkPublic.click());
  expect(patchLink).toHaveBeenCalledWith("lk1", { all: false, groups: [1] });
});

test("Non-Master sees no masterOnly switch and cannot edit locked rows", async () => {
  queryClient.setQueryData(["me"], ADMIN);
  queryClient.setQueryData(guildVisibilityQ.queryKey, {
    master: false,
    guilds: [{ id: 1, name: "Public", path: "/pub" }],
    members: [{ who: "home/a2", name: "bob", kind: "user", admin: true, all: true, canEdit: false }],
    links: [],
  } satisfies GuildVisibility);
  const el = await draw(<GroupsVisibilityPage Head={Head} />);
  expect(el.querySelector('button[role="switch"]')).toBeNull();
  expect(el.querySelector('button[role="checkbox"]')).toBeNull();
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

  // Non-Master Admin can edit a non-admin local script, not an admin local script.
  queryClient.setQueryData(["me"], ADMIN);
  queryClient.setQueryData(actorsQ().queryKey, {
    ...list,
    node: "home",
    crons: [{ who: "home/script:cron:c1:a:1", name: "nightly", channel: "general", cron: "0 2 * * *", enabled: true, all: true }],
  });
  const localEl = await draw(<LocalScriptsBlock />);
  const buttons = [...localEl.querySelectorAll("button")];
  expect(buttons.some((b) => b.textContent?.includes(t("access.user")))).toBe(true);
  expect(buttons.some((b) => b.textContent?.includes(t("access.admin")))).toBe(false);
});
