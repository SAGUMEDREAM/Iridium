// A computer's or a credential's roster (docs/access.md): 使用 and 管理 alone, its first row
// 本机全体成员 (<本机>/*, 使用 alone), never a login named "*".
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Me } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { accessQ, MachineRoster } from "../src/machineroster";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = { id: "home/k1", name: "kumo", app: "home", node: "home", login: "k1", web: true, master: true, admin: true, bash: true, all: true, public: true, usedToday: 0 };
const roots: ReturnType<typeof createRoot>[] = [];

beforeEach(() => {
  queryClient.clear();
  queryClient.setQueryData(["me"], ME);
  queryClient.setQueryData(["workspaces"], []);
  queryClient.setQueryData(["apps"], {
    apps: [],
    logins: [
      { id: "k1", app: "home", name: "kumo", online: true, approvedAt: 1 },
      { id: "u1", app: "home", name: "sora", online: false, approvedAt: 1 },
      { id: "u2", app: "home", name: "rin", online: false, approvedAt: 1 },
    ],
    invites: [],
    links: [],
  });
  queryClient.setQueryData(accessQ("secret:TOKEN").queryKey, {
    master: "home/k1",
    users: [
      { who: "home/*", admin: false, bash: true },
      { who: "home/u1", admin: true, bash: true },
      { who: "home/u2", admin: false, bash: true },
    ],
  });
});
afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

async function draw() {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(<QueryClientProvider client={queryClient}><MachineRoster machine="secret:TOKEN" manage /></QueryClientProvider>));
  return host;
}
const keyOf = (el: HTMLElement, who: string) => [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((r) => r.textContent?.includes(who))!.querySelector<HTMLButtonElement>("button")!;
const radios = () => [...document.body.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]')];

test("rows read 使用 or 管理, 本机全体成员 first, no login named *", async () => {
  const el = await draw();
  const rows = [...el.querySelectorAll<HTMLElement>('[role="treeitem"]')].map((r) => r.textContent ?? "");
  expect(rows[0]).toContain(t("link.localEveryone"));
  expect(keyOf(el, t("link.localEveryone")).textContent).toBe(t("access.use"));
  expect(keyOf(el, "sora").textContent).toBe(t("access.manage"));
  expect(keyOf(el, "rin").textContent).toBe(t("access.use"));
  expect(keyOf(el, "kumo").textContent).toBe(t("access.owner"));
  expect(el.textContent).not.toContain("Admin[Bash]");
  expect(rows.some((r) => r.startsWith("*"))).toBe(false);
});

test("a row's menu: 使用 and 管理; the wildcard's: 使用 alone, and its removal", async () => {
  const set = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "home/u2", admin: true, bash: true });
  const revoke = vi.spyOn(api, "revokeAccess").mockResolvedValue({ ok: true });
  const el = await draw();
  await act(async () => keyOf(el, "rin").click());
  expect(radios().map((b) => b.textContent)).toEqual([t("access.use") + t("access.useCap"), t("access.manage") + t("access.manageCap")]);
  await act(async () => radios()[1]!.click());
  expect(set).toHaveBeenCalledWith("secret:TOKEN", "home/u2", { admin: true, bash: true });

  await act(async () => keyOf(el, t("link.localEveryone")).click());
  expect(radios().map((b) => b.textContent)).toEqual([t("access.use") + t("access.useCap")]);
  await act(async () => [...document.body.querySelectorAll<HTMLButtonElement>('button[role="menuitem"]')].find((b) => b.textContent === t("machines.remove"))!.click());
  expect(revoke).toHaveBeenCalledWith("secret:TOKEN", "home/*");
});

test("the wildcard row, absent, is added with 使用", async () => {
  queryClient.setQueryData(accessQ("secret:TOKEN").queryKey, { master: "home/k1", users: [] });
  const set = vi.spyOn(api, "setAccess").mockResolvedValue({ who: "home/*", admin: false, bash: true });
  const el = await draw();
  expect(keyOf(el, t("link.localEveryone")).textContent).toBe(t("access.none"));
  await act(async () => keyOf(el, t("link.localEveryone")).click());
  await act(async () => radios()[0]!.click());
  expect(set).toHaveBeenCalledWith("secret:TOKEN", "home/*", { admin: false, bash: true });
});

test("its Master gives it to another login from its own row, pressed twice", async () => {
  const give = vi.spyOn(api, "setMaster").mockResolvedValue({ ok: true });
  const el = await draw();
  await act(async () => keyOf(el, "kumo").click());
  const items = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')];
  expect(items().map((b) => b.textContent)).toEqual([t("roster.give", { name: "sora" }), t("roster.give", { name: "rin" })]);
  await act(async () => items()[0]!.click());
  expect(give).not.toHaveBeenCalled();
  await act(async () => items()[0]!.click());
  expect(give).toHaveBeenCalledWith("secret:TOKEN", "home/u1");
});

test("another's row of the Master: no key to give it", async () => {
  queryClient.setQueryData(accessQ("secret:TOKEN").queryKey, { master: "home/u1", users: [] });
  const el = await draw();
  expect(keyOf(el, "sora").disabled).toBe(true);
});
