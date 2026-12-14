import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Me, MemberCard, Role } from "../src/api/types.gen";
import { PersonCard } from "../src/chat/channel/person";
import { t } from "../src/i18n";
import { linkAccessQ, MachineRoster } from "../src/machineroster";
import { SettingsWindow } from "../src/manage";
import { RoleBoard } from "../src/roleboard";
import { showRole } from "../src/rolesopen";
import { setCarried } from "../src/store";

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

  const cardBtn = el.querySelector<HTMLButtonElement>('button[aria-label="Claude · Reviewer"]')!;
  await act(async () => cardBtn.click());

  expect(el.textContent).toContain(t("role.readOnly"));
  expect(el.textContent).toContain("Keep code minimal.");
  expect(el.textContent).not.toContain(t("role.delete"));
  expect(el.querySelector("input, textarea")).toBeNull();
});

test("PersonCard uses shared AccessMenu for immediate apply and revokes when last guild is cleared", async () => {
  queryClient.setQueryData(["workspaces"], [{ id: 10, name: "Alpha", path: "" }, { id: 20, name: "Beta", path: "" }]);
  const card: MemberCard = {
    id: "peer/otae",
    kind: "person",
    name: "otae",
    access: { machine: "link:lk1", admin: false, bash: false, all: false, guilds: [10], manage: true },
  };
  queryClient.setQueryData(["card", "peer/otae"], card);
  const setAccess = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "peer/otae", admin: true, bash: false, all: true });
  const revokeAccess = vi.spyOn(api, "revokeAccess").mockResolvedValue({ ok: true });

  const el = await draw(<PersonCard user="peer/otae" name="otae" />);
  expect(el.textContent).toContain(t("access.tier"));
  expect(el.textContent).toContain(`${t("access.groupsOnly")} 1`);
  expect(el.textContent).toContain(t("access.caps"));
  expect(el.textContent).not.toContain("·");

  // Open AccessMenu -> User[Guild] -> uncheck last guild -> revokes access.
  const editTrigger = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes(t("access.tier")))!;
  await act(async () => editTrigger.click());
  const guildsItem = [...el.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]')].find((b) => b.textContent?.includes(t("access.groupsOnly")))!;
  await act(async () => guildsItem.click());
  const alphaBox = [...el.querySelectorAll<HTMLButtonElement>('button[role="checkbox"]')].find((b) => b.textContent?.includes("Alpha"))!;
  await act(async () => alphaBox.click());
  expect(revokeAccess).toHaveBeenCalledWith("link:lk1", "peer/otae");

  // Reopen AccessMenu and pick Admin directly.
  const editTrigger2 = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes(t("access.tier")))!;
  await act(async () => editTrigger2.click());
  const adminItem = [...el.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]')].find((b) => b.textContent?.includes("Admin") && !b.textContent?.includes("Admin[Bash]"))!;
  await act(async () => adminItem.click());
  expect(setAccess).toHaveBeenCalledWith("link:lk1", "peer/otae", { admin: true, bash: false, all: true });
});

test("Settings Members and LoginDetail use immediate-apply AccessPopover including Master", async () => {
  queryClient.setQueryData(["me"], { ...ME, local: true, login: undefined });
  queryClient.setQueryData(["apps"], {
    apps: [{ id: "peer", name: "Otae", type: "iridium", far: true, shares: ["claude"] }],
    logins: [
      { id: "k1", app: "home", name: "kumo", master: true, admin: true, bash: true, all: true, online: true, approvedAt: 1 },
      { id: "u1", app: "home", name: "sora", admin: false, bash: false, all: true, online: true, approvedAt: 1 },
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
  const setMaster = vi.spyOn(api, "setMaster").mockResolvedValue({ ok: true });

  const el = await draw(<SettingsWindow fullPage tab="members" theme="auto" setTheme={() => {}} />);

  // Local member tier button opens PopSurface and applies immediately with no Save button.
  expect(el.textContent).toContain("Master");
  const soraTierBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === "User")!;
  await act(async () => soraTierBtn.click());
  const localAdminItem = [...document.body.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]')].find((b) => b.textContent?.includes("Admin") && !b.textContent?.includes("Admin[Bash]"))!;
  await act(async () => localAdminItem.click());
  expect(setAccess).toHaveBeenCalledWith("host", "home/u1", { admin: true, bash: false, all: true });

  // Switch to Otae Link tab and grant discovered peer user via popover with no Save button.
  const otaePill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === "Otae")!;
  await act(async () => otaePill.click());

  expect(el.textContent).toContain(t("link.peerEveryone", { node: "Otae" }));
  expect(el.textContent).toContain(t("link.authorizedMembers"));
  expect(el.textContent).toContain(t("link.otherPeerMembers"));
  expect(el.textContent).toContain("otae");
  expect(el.textContent).toContain("rin");
  expect(el.textContent).not.toContain("·");

  const rinBtn = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes("rin") && b.textContent?.includes(t("link.grantMember")))!;
  await act(async () => rinBtn.click());

  const adminBashItem = [...document.body.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]')].find((b) => b.textContent?.includes("Admin[Bash]"))!;
  await act(async () => adminBashItem.click());
  expect(setAccess).toHaveBeenCalledWith("link:lk1", "peer/rin", { admin: true, bash: true, all: true });

  // Switch back to Local, open sora's LoginDetail, and appoint Master directly from AccessPopover.
  const localPill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === t("role.local"))!;
  await act(async () => localPill.click());
  const soraRow = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes("sora"))!;
  await act(async () => soraRow.click());

  const detailTierBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes(t("access.tier")) && b.textContent?.includes("User"))!;
  await act(async () => detailTierBtn.click());
  const masterItem = [...document.body.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]')].find((b) => b.textContent?.includes("Master"))!;
  await act(async () => masterItem.click());
  expect(setMaster).toHaveBeenCalledWith("host", "home/u1");
});

async function pressTrigger(el: HTMLElement, pointerType: "mouse" | "touch") {
  await act(async () => {
    el.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, cancelable: true, pointerType, button: 0, isPrimary: true }));
    el.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true, button: 0 }));
    el.dispatchEvent(new PointerEvent("pointerup", { bubbles: true, cancelable: true, pointerType, button: 0, isPrimary: true }));
    el.dispatchEvent(new MouseEvent("mouseup", { bubbles: true, cancelable: true, button: 0 }));
    el.click();
  });
}

for (const pointerType of ["mouse", "touch"] as const) {
  test(`AccessPopover closes cleanly on second ${pointerType} press without reopening or writing across all triggers`, async () => {
    queryClient.setQueryData(["me"], { ...ME, local: true, login: undefined });
    queryClient.setQueryData(["workspaces"], [{ id: 10, name: "Alpha", path: "" }]);
    setCarried("guilds", { guilds: [{ id: 10, name: "Alpha", path: "" }], folders: [] });
    queryClient.setQueryData(["apps"], {
      apps: [{ id: "peer", name: "Otae", type: "iridium", far: true, shares: ["claude"] }],
      logins: [
        { id: "k1", app: "home", name: "kumo", master: true, admin: true, bash: true, all: true, online: true, approvedAt: 1 },
        { id: "u1", app: "home", name: "sora", admin: false, bash: false, all: true, online: true, approvedAt: 1 },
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
    const setAccess = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "peer/rin", admin: true, bash: false, all: true });
    const revokeAccess = vi.spyOn(api, "revokeAccess").mockResolvedValue({ ok: true });
    const setMaster = vi.spyOn(api, "setMaster").mockResolvedValue({ ok: true });

    const menuOpen = () => !!document.body.querySelector('[role="menu"]');
    const assertToggle = async (trigger: HTMLElement) => {
      expect(menuOpen()).toBe(false);
      await pressTrigger(trigger, pointerType);
      expect(menuOpen()).toBe(true);
      await pressTrigger(trigger, pointerType);
      expect(menuOpen()).toBe(false);
    };

    const el = await draw(<SettingsWindow fullPage tab="members" theme="auto" setTheme={() => {}} />);

    // 1. Local MembersList tier button toggles cleanly without navigating away.
    const soraTierBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === "User")!;
    await assertToggle(soraTierBtn);
    expect(el.textContent).toContain("Master");

    // 2. LinkRoster: discovered peer "单独授权", authorized peer row, and wildcard button.
    const otaePill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === "Otae")!;
    await act(async () => otaePill.click());

    const rinRow = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes("rin") && b.textContent?.includes(t("link.grantMember")))!;
    await assertToggle(rinRow);

    const otaeRow = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes("otae") && b.textContent?.includes("Admin"))!;
    await assertToggle(otaeRow);

    const wildBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === "User")!;
    await assertToggle(wildBtn);

    // 2b. LinkRoster manual add trigger button toggles cleanly.
    const addBtn = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes(t("machines.addUser")))!;
    await act(async () => addBtn.click());
    const loginInput = el.querySelector<HTMLInputElement>(`input[aria-label="${t("machines.login")}"]`)!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(loginInput, "alice");
      loginInput.dispatchEvent(new Event("input", { bubbles: true }));
    });
    const manualGrantBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes(t("link.grantMember")))!;
    await assertToggle(manualGrantBtn);

    // 3. LoginDetail LoginAccess Field toggles cleanly.
    const localPill = [...el.querySelectorAll<HTMLButtonElement>('button[role="radio"]')].find((b) => b.textContent?.trim() === t("role.local"))!;
    await act(async () => localPill.click());
    const soraRow = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((b) => b.textContent?.includes("sora"))!;
    await act(async () => soraRow.click());
    const detailTierBtn = [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes(t("access.tier")) && b.textContent?.includes("User"))!;
    await assertToggle(detailTierBtn);

    // 4. MachineRoster host member row toggles cleanly.
    const hostRoster = await draw(<MachineRoster machine="host" />);
    const hostRowBtn = [...hostRoster.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes("sora") && b.textContent?.includes("User"))!;
    await assertToggle(hostRowBtn);

    expect(setAccess).not.toHaveBeenCalled();
    expect(revokeAccess).not.toHaveBeenCalled();
    expect(setMaster).not.toHaveBeenCalled();
  });
}
