import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Me, MemberCard, Role } from "../src/api/types.gen";
import { PersonCard } from "../src/chat/channel/person";
import { t } from "../src/i18n";
import { linkAccessQ } from "../src/machineroster";
import { SettingsWindow } from "../src/manage";
import { RoleBoard } from "../src/roleboard";
import { showRole } from "../src/rolesopen";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = { id: "home/k1", name: "kumo", app: "home", node: "home", login: "k1", web: true, master: true, admin: true, bash: true, all: true, public: true, usedToday: 0 };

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
  queryClient.setQueryData(["me"], ME);
  queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude", missing: false, modes: [] }]);
  queryClient.setQueryData(["apps"], {
    apps: [{ id: "peer", name: "Otae", type: "iridium", far: true, shares: ["claude"] }],
    logins: [],
    invites: [],
    links: [{ id: "lk1", name: "Otae", app: "peer", url: "https://otae.example", all: true }],
  });
  queryClient.setQueryData(["workspaces"], []);
  showRole("");
});

afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

test("RoleBoard readOnly linked node hides create card, shows read-only detail, and uses no middle dots", async () => {
  const sharedRole: Role = {
    id: "r1",
    name: "Reviewer",
    agent: "claude",
    model: "claude-opus-4-7",
    effort: "high",
    persona: "Keep code minimal.",
    used: 0,
  };
  queryClient.setQueryData(["roles", 0, "at", "peer"], [sharedRole]);
  queryClient.setQueryData(["choices", "claude", "n:peer"], { models: [{ value: "claude-opus-4-7", name: "Opus 4.7", efforts: ["low", "medium", "high"] }], default: "claude-opus-4-7" });

  const el = await draw(<RoleBoard node="peer" readOnly offeredAgents={["claude"]} />);
  expect(el.textContent).toContain("Reviewer");
  expect(el.textContent).not.toContain(t("role.new"));
  expect(el.textContent).not.toContain("·");

  const cardBtn = el.querySelector<HTMLButtonElement>('button[aria-label="Reviewer"]')!;
  await act(async () => cardBtn.click());

  expect(el.textContent).toContain(t("role.readOnly"));
  expect(el.textContent).toContain("Keep code minimal.");
  expect(el.textContent).not.toContain(t("role.delete"));
  expect(el.querySelector("input, textarea")).toBeNull();
});

test("PersonCard shows inline access and slides in-place editor for managed linked user", async () => {
  const card: MemberCard = {
    id: "peer/otae",
    kind: "person",
    name: "otae",
    access: { machine: "link:lk1", admin: false, bash: false, all: true, manage: true },
  };
  queryClient.setQueryData(["card", "peer/otae"], card);
  const setAccess = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "peer/otae", admin: true, bash: false, all: true });

  const el = await draw(<PersonCard user="peer/otae" name="otae" />);
  expect(el.textContent).toContain(t("access.tier"));
  expect(el.textContent).toContain(t("access.user"));
  expect(el.textContent).toContain(t("access.caps"));
  expect(el.textContent).not.toContain("·");

  const editTrigger = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes(t("access.tier")))!;
  await act(async () => editTrigger.click());

  const adminPill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === t("access.admin"))!;
  await act(async () => adminPill.click());

  const saveBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === t("manage.save"))!;
  await act(async () => saveBtn.click());

  expect(setAccess).toHaveBeenCalledWith("link:lk1", "peer/otae", { admin: true, bash: false, all: true });
});

test("Settings Members switches to Link member management and grants discovered peer user in-place", async () => {
  queryClient.setQueryData(["apps"], {
    apps: [{ id: "peer", name: "Otae", type: "iridium", far: true, shares: ["claude"] }],
    logins: [
      { id: "k1", app: "home", name: "kumo", master: true, admin: true, bash: true, all: true, online: true, approvedAt: 1 },
      { id: "otae", app: "peer", name: "otae", online: true, approvedAt: 1 },
      { id: "rin", app: "peer", name: "rin", online: false, approvedAt: 1 },
    ],
    invites: [],
    links: [{ id: "lk1", name: "Otae", app: "peer", url: "https://otae.example", on: true, connected: true, all: true, offered: [{ agent: "claude" }] }],
  });
  queryClient.setQueryData(linkAccessQ("lk1").queryKey, {
    master: "",
    users: [
      { who: "peer/*", admin: false, bash: false, all: true },
      { who: "peer/otae", admin: true, bash: false, all: true },
    ],
  });
  const setAccess = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "peer/rin", admin: true, bash: true, all: true });

  const el = await draw(<SettingsWindow fullPage tab="members" theme="auto" setTheme={() => {}} />);
  const otaePill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === "Otae")!;
  await act(async () => otaePill.click());

  expect(el.textContent).toContain(t("link.defaultRule"));
  expect(el.textContent).toContain(t("link.authorizedMembers"));
  expect(el.textContent).toContain(t("link.otherPeerMembers", { node: "Otae" }));
  expect(el.textContent).toContain("otae");
  expect(el.textContent).toContain("rin");
  expect(el.textContent).not.toContain("·");

  const rinBtn = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes("rin") && b.textContent?.includes(t("link.grantMember")))!;
  await act(async () => rinBtn.click());

  const adminBashPill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === t("access.adminBash"))!;
  await act(async () => adminBashPill.click());

  const saveBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === t("manage.save"))!;
  await act(async () => saveBtn.click());

  expect(setAccess).toHaveBeenCalledWith("link:lk1", "peer/rin", { admin: true, bash: true, all: true });
});
