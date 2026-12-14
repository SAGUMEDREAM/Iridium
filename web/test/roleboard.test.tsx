// The settings board opens individual role templates and routes their edits to the owning node.
import { Dialog } from "@base-ui/react/dialog";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, ApiError, queryClient } from "../src/api/client";
import type { AgentChoices, AgentInfo, Role } from "../src/api/types.gen";
import { setLang, t } from "../src/i18n";
import { SettingsWindow } from "../src/manage";
import { namePoolQ } from "../src/namepoolopen";
import { RoleBoard } from "../src/roleboard";
import { farKindsUsedQ, farRolesQ, picked } from "../src/roles";
import { openRoles, roleShown, showRole } from "../src/rolesopen";
import { go, openSettings, route } from "../src/route";

/** This machine's own page, logged in as a person (docs/node.md "本机"). */
const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
function draw(node: ReactNode): HTMLDivElement {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
}

const roles: Role[] = [
  { id: "r1", name: "Tester", agent: "claude", persona: "# 测试员\n先跑一遍。" },
  { id: "r2", name: "Reviewer", agent: "claude" },
  { id: "r3", name: "Planner", agent: "codex" },
];
const agents = [
  { agent: "claude", name: "Claude" },
  { agent: "codex", name: "Codex" },
  { agent: "agy", name: "Antigravity", missing: true },
] as AgentInfo[];

beforeEach(() => {
  setLang("zh");
  queryClient.clear();
  queryClient.setQueryData(["me"], LOCAL_ME);
  queryClient.setQueryData(["roles", 0], roles);
  queryClient.setQueryData(["agents"], agents);
  showRole("");
});
afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
  showRole("");
  go({ name: "home" }, true);
});

test("a start as a role: its own effort, unless another is picked or another model", () => {
  const r: Role = { id: "r", name: "Q", agent: "claude", model: "haiku", effort: "low" };
  expect(picked(r).effort).toBe("low");
  expect(picked(r, { effort: "high" }).effort).toBe("high");
  expect(picked(r, { model: "opus" }).effort).toBeUndefined();
});

// The start picker's parts (chat/channel/pick.tsx useDraft), each on the role's page: the model
// menu, the effort slider with the key it starts with at its right (UltraCode), dsh's modes; each
// only where the agent or its model has it.
const claudeChoices: AgentChoices = {
  models: [
    { value: "opus", name: "Opus", default: true, efforts: ["low", "medium", "high"] },
    { value: "haiku", name: "Haiku", noEffort: true },
  ],
  efforts: ["low", "medium", "high"],
  attached: [{ place: "effort", from: "ir", content: { "": '<button id="claude.ultracode" type="action">UltraCode</button>' } }],
};
const dshChoices: AgentChoices = {
  models: [{ value: "flash", name: "Flash", default: true }],
  efforts: [],
  presets: { presets: [{ id: "standard" }, { id: "ptc" }], default: "standard" },
};
function choices() {
  queryClient.setQueryData(["agent-choices", "claude", ""], claudeChoices);
  queryClient.setQueryData(["agent-choices", "dsh", ""], dshChoices);
  vi.spyOn(api, "agentChoices").mockImplementation(async (a) => (a === "dsh" ? dshChoices : claudeChoices) as never);
}
const press = (el: Element) => act(() => el.dispatchEvent(new MouseEvent("click", { bubbles: true })));
const shown = (el: Element | null) => !!el && !el.closest("[inert]");

test("a role's page: the start picker's parts, its key pressed saved as the role's", async () => {
  choices();
  const patched = vi.spyOn(api, "patchRole").mockImplementation(async (id, p) => ({ ...roles[0]!, ...p, id }) as Role);
  const host = draw(<RoleBoard />);
  act(() => showRole("r1"));
  expect(host.querySelector(`button[aria-label="${t("composer.model")}"]`)!.textContent).toContain("Opus");
  expect(shown(host.querySelector(".effort-slider"))).toBe(true);
  const key = host.querySelector<HTMLButtonElement>('button[aria-label="UltraCode"]')!;
  expect(key.getAttribute("aria-pressed")).toBe("false");
  // No modes: not dsh.
  expect(host.textContent).not.toContain(t("composer.preset"));
  await act(async () => key.click());
  expect(patched).toHaveBeenCalledWith("r1", { attach: "claude.ultracode" });
});

test("editing a local avatar leaves recent launches and a linked node's role intact", async () => {
  choices();
  const used = farKindsUsedQ(0).queryKey;
  const linked = farRolesQ("other").queryKey;
  queryClient.setQueryData(used, { "other/claude": 123 });
  queryClient.setQueryData(linked, roles);
  queryClient.setQueryData(["roles", 0], [{ ...roles[0]!, avatar: "/old-face" }]);
  const saved = roles[0]!;
  vi.spyOn(api, "patchRole").mockResolvedValue(saved);
  const host = draw(<RoleBoard />);
  act(() => showRole("r1"));
  await act(async () => host.querySelector<HTMLButtonElement>(`button[aria-label="${t("profile.remove")}"]`)!.click());
  expect(queryClient.getQueryData<Role[]>(["roles", 0])?.[0]).toEqual(saved);
  expect(queryClient.getQueryData(linked)).toEqual(roles);
  expect(queryClient.getQueryData(used)).toEqual({ "other/claude": 123 });
});

test("a dsh role: its modes, the default saved as none; no slider, no key", async () => {
  choices();
  queryClient.setQueryData(["roles", 0], [{ id: "d1", name: "Fish", agent: "dsh", preset: "ptc" }]);
  queryClient.setQueryData(["agents"], [{ agent: "dsh", name: "DeepSeek" }]);
  const patched = vi.spyOn(api, "patchRole").mockImplementation(async (id, p) => ({ id, name: "Fish", agent: "dsh", ...p }) as Role);
  const host = draw(<RoleBoard />);
  act(() => showRole("d1"));
  expect(host.querySelector(".effort-slider")).toBeNull();
  expect(host.querySelector('button[aria-label="UltraCode"]')).toBeNull();
  const modes = [...host.querySelectorAll<HTMLButtonElement>("button[aria-pressed]")].filter((b) => /标准|PTC|standard|ptc/i.test(b.textContent ?? ""));
  expect(modes).toHaveLength(2);
  expect(modes[1]!.getAttribute("aria-pressed")).toBe("true");
  await act(async () => modes[0]!.click());
  expect(patched).toHaveBeenCalledWith("d1", { preset: "" });
});

test("a new role: what its parts pick is what it is made with", async () => {
  choices();
  const made = vi.spyOn(api, "newRole").mockImplementation(async (r) => ({ ...r, id: "n1" }) as Role);
  const host = draw(<RoleBoard />);
  act(() => showRole("new:claude"));
  press(host.querySelector('button[aria-label="UltraCode"]')!);
  const create = [...host.querySelectorAll("button")].find((b) => b.textContent === t("role.create"))!;
  await act(async () => create.click());
  expect(made).toHaveBeenCalledWith(expect.objectContaining({ agent: "claude", attach: "claude.ultracode" }));
});

test("all role jumps route to the unified Settings roles tab", () => {
  go({ name: "home" }, true);
  openSettings("roles");
  expect(route()).toEqual({ name: "settings", tab: "roles" });
  expect(roleShown()).toBe("");

  go({ name: "home" }, true);
  openRoles("r1");
  expect(route()).toEqual({ name: "settings", tab: "roles" });
  expect(roleShown()).toBe("r1");

  openRoles("new:claude");
  expect(route()).toEqual({ name: "settings", tab: "roles" });
  expect(roleShown()).toBe("new:claude");

  openRoles();
  expect(route()).toEqual({ name: "settings", tab: "roles" });
  expect(roleShown()).toBe("");
});

test("SettingsWindow embeds the full RoleBoard directly in the roles tab and responds to openRoles", () => {
  choices();
  vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [], links: [], computers: [] } as never);
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
  vi.spyOn(api, "secrets").mockResolvedValue({ secrets: [] } as never);
  vi.spyOn(api, "roles").mockResolvedValue(roles);
  vi.spyOn(api, "agents").mockResolvedValue(agents);
  const host = draw(
    <Dialog.Root open>
      <SettingsWindow fullPage tab="roles" theme="auto" setTheme={() => {}} onClose={() => {}} />
    </Dialog.Root>,
  );
  // Full RoleBoard cards + "+" creation card live directly inside Settings (no separate manage button).
  expect(host.querySelector('button[aria-label="Tester"]')).not.toBeNull();
  expect(host.textContent).toContain(t("role.new"));
  expect(host.textContent).not.toContain("管理角色");

  // Clicking a card opens its editor in place.
  press(host.querySelector('button[aria-label="Tester"]')!);
  expect(roleShown()).toBe("r1");
  expect(host.querySelector(`button[aria-label="${t("composer.model")}"]`)).not.toBeNull();

  // Clicking the Roles tab in the Settings sidebar returns to the cards strip.
  press(host.querySelector('[data-flip="settings:roles"]')!);
  expect(roleShown()).toBe("");
  expect(host.querySelector('button[aria-label="Tester"]')).not.toBeNull();

  // Switching away to Looks and calling openRoles(id) jumps straight back to Roles at that role.
  press(host.querySelector('[data-flip="settings:looks"]')!);
  expect(host.textContent).toContain(t("settings.theme"));
  act(() => openRoles("r2"));
  expect(roleShown()).toBe("r2");
  expect(host.querySelector<HTMLInputElement>(`input[aria-label="${t("role.name")}"]`)?.value).toBe("Reviewer");

  // Leaving the Roles tab resets the selected role sub-view.
  press(host.querySelector('[data-flip="settings:looks"]')!);
  expect(roleShown()).toBe("");
});

test("generic cards: under 通用 alone, said 通用, made with no agent", async () => {
  choices();
  queryClient.setQueryData(["roles", 0], [...roles, { id: "g1", name: "Writer", agent: "" }]);
  const made = vi.spyOn(api, "newRole").mockImplementation(async (r) => ({ ...r, id: "g2" }) as Role);
  const host = draw(<RoleBoard />);
  const cards = () => [...host.querySelectorAll(".role-card > button")].map((b) => b.getAttribute("aria-label"));
  expect(cards()).toEqual(["Tester", "Reviewer", "Planner", "Writer"]);
  press([...host.querySelectorAll("button[aria-pressed]")].find((b) => b.textContent === t("role.generic"))!);
  expect(cards()).toEqual(["Writer"]);
  expect(host.querySelector('button[aria-label="Writer"]')!.parentElement!.textContent).toContain(t("role.generic"));
  // The + under 通用: a generic card, no model nor effort.
  press([...host.querySelectorAll("button")].find((b) => b.textContent === t("role.new"))!);
  expect(roleShown()).toBe("new:");
  expect(host.querySelector(`button[aria-label="${t("role.agent")}"]`)!.textContent).toContain(t("role.unbound"));
  expect(host.querySelector(`button[aria-label="${t("composer.model")}"]`)).toBeNull();
  const name = host.querySelector<HTMLInputElement>(`input[aria-label="${t("role.name")}"]`)!;
  expect(name.value).toBe("");
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(name, "Editor");
    name.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => [...host.querySelectorAll("button")].find((b) => b.textContent === t("role.create"))!.click());
  expect(made).toHaveBeenCalledWith({ name: "Editor", agent: "" });
});

test("a reserved name another card has: said under its field, not a toast", async () => {
  choices();
  vi.spyOn(api, "newRole").mockRejectedValue(new ApiError(409, "agent name taken", { code: "agent_name_taken" }));
  const host = draw(<RoleBoard />);
  act(() => showRole("new:claude"));
  // Empty: a name drawn at each start.
  const hint = () => [...host.querySelectorAll("p")].find((p) => p.textContent === t("role.agentNameEmpty")) ?? null;
  expect(shown(hint())).toBe(true);
  const reserved = host.querySelector<HTMLInputElement>(`input[aria-label="${t("role.agentName")}"]`)!;
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(reserved, "Aki");
    reserved.dispatchEvent(new Event("input", { bubbles: true }));
  });
  expect(shown(hint())).toBe(false);
  await act(async () => [...host.querySelectorAll("button")].find((b) => b.textContent === t("role.create"))!.click());
  expect(host.querySelector('[role="alert"]')?.textContent).toBe(t("role.agentNameTaken"));
});

test("a role card's effort: its own, not the level last picked for its model", () => {
  choices();
  localStorage.setItem("ir:effort:opus", "high");
  queryClient.setQueryData(["roles", 0], [{ id: "q", name: "Quick", agent: "claude", model: "opus", effort: "low" }]);
  try {
    const host = draw(<RoleBoard />);
    const card = host.querySelector('button[aria-label="Quick"]')!.parentElement!;
    expect(card.textContent).toContain(t("effort.low"));
    expect(card.textContent).not.toContain(t("effort.high"));
  } finally {
    localStorage.removeItem("ir:effort:opus");
  }
});

test("the names: one line of counts, its page every name in use and free, to add and take an added one away", async () => {
  const pool = (extra: string[]) => ({
    entries: [{ name: "Aki", builtin: true }, { name: "Sora", builtin: true, active: true }, ...extra.map((name) => ({ name }))],
    total: 2 + extra.length,
    active: 1,
    free: 1 + extra.length,
  });
  queryClient.setQueryData(namePoolQ().queryKey, pool(["Kuro"]));
  const added = vi.spyOn(api, "addNamePool").mockResolvedValue({ added: 1, total: 4, free: 3 } as never);
  const removed = vi.spyOn(api, "removeNamePool").mockResolvedValue({ removed: 1, total: 2, free: 1 } as never);
  vi.spyOn(api, "namePool").mockResolvedValue(pool(["Kuro"]) as never);
  const host = draw(<RoleBoard />);
  const line = [...host.querySelectorAll("button")].find((b) => b.textContent?.startsWith(t("names.pool")))!;
  expect(line.textContent).toContain(`${t("names.builtin")} 2`);
  expect(line.textContent).toContain(`${t("names.custom")} 1`);
  expect(line.textContent).toContain(`${t("names.free")} 2`);
  press(line);
  expect(roleShown()).toBe("names");
  // Every name is listed; only an added one can be taken away.
  expect(host.textContent).toContain("Kuro");
  expect(host.textContent).toContain("Aki");
  expect(host.textContent).toContain("Sora");
  expect(host.querySelector(`button[aria-label="${t("names.remove", { name: "Aki" })}"]`)).toBeNull();
  // 添加 unfolds the field.
  press([...host.querySelectorAll("button")].find((b) => b.getAttribute("aria-expanded") === "false")!);
  const field = host.querySelector<HTMLInputElement>(`input[aria-label="${t("names.add")}"]`)!;
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(field, "Mio, Rin");
    field.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => [...host.querySelectorAll("button")].filter((b) => b.textContent === t("names.add")).at(-1)!.click());
  expect(added).toHaveBeenCalledWith({ names: ["Mio", "Rin"] }, undefined);
  await act(async () => host.querySelector<HTMLButtonElement>(`button[aria-label="${t("names.remove", { name: "Kuro" })}"]`)!.click());
  expect(removed).toHaveBeenCalledWith(["Kuro"], undefined);
});
