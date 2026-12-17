// The sidebar's groups (kumo, 2026-12-01): one level, every group a row at the top, one whose
// folder is in another's too; the folders in a group by their paths, a/b under a. Plus the
// local-only recent (time-ordered, group-free, lazy-loaded) display mode (kumo, 2026-12-17).
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Session, Workspace } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { SIDEBAR_MODE_KEY, sidebarMode } from "../src/sidebarmode";
import { RECENT_STEP, Sidebar } from "../src/sidebar";
import { buildTree, flat, flatRecent, recentList, type Folder, type WsNode } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const S = (id: string, cwd: string, workspace: number, more: Partial<Session> = {}): Session => ({ id, agent: "claude", cwd, status: "idle", hosted: true, live: true, updatedAt: 0, title: id, workspace, channel: !more.subagent, ...more });

/** A group as the tree draws it: its rows, a folder's folders in it. */
const shape = (w: WsNode): string => {
  const f = (x: Folder): string => `${x.name}${x.children.length ? `(${x.children.map(f).join(",")})` : ""}`;
  return `${w.name}{${w.rows.map((r) => (r.kind === "session" ? r.s.id : `[${f(r.f)}]`)).join(",")}}`;
};

describe("the groups", () => {
  const ws: Workspace[] = [
    { id: 1, name: "A", path: "/p/A" },
    { id: 2, name: "B", path: "/p/A/B" },
    { id: 3, name: "Y", path: "/p/A/x/y" },
    { id: 4, name: "R", path: "m:/p/A/r" },
    { id: 5, name: "u", path: "/home/u", only: true },
    { id: 6, name: "proj", path: "/home/u/proj" },
  ];
  const list = [
    S("a", "/p/A", 1),
    S("ax", "/p/A/x", 1),
    S("b", "/p/A/B", 2),
    S("bs", "/p/A/B/s", 2),
    S("bd", "/p/A/B/s/t", 2),
    S("bq", "/p/A/B/q/r", 2),
    S("y", "/p/A/x/y", 3),
    S("r", "/p/A/r", 4, { computer: "m", own: true }),
    S("u", "/home/u", 5),
    S("proj", "/home/u/proj", 6),
  ];
  test("every group at the top, those in another's folder too (kept as they are); the folders in one by their paths", () => {
    const tr = buildTree(list, ws, "未归类", 0, new Map());
    expect(tr.top.map(shape)).toEqual(["A{a,[x]}", "B{b,[s(t)],[q/r]}", "Y{y}", "R{r}", "u{u}", "proj{proj}"]);
    expect(tr.top).toEqual(tr.workspaces);
    // Alt+↑↓ goes as drawn.
    expect(flat(tr).map((s) => s.id)).toEqual(["a", "ax", "b", "bs", "bd", "bq", "y", "r", "u", "proj"]);
  });
});

describe("recent view (time-ordered, local-only, lazy loaded)", () => {
  beforeEach(() => {
    sidebarMode.set("groups");
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "me").mockResolvedValue({ id: "me", host: true, hostAccess: true } as never);
    queryClient.setQueryData(["me"], { id: "me", host: true, hostAccess: true });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
  });
  afterEach(() => {
    vi.restoreAllMocks();
    sidebarMode.set("groups");
    localStorage.removeItem(SIDEBAR_MODE_KEY);
    document.body.innerHTML = "";
  });

  const menuText = () =>
    [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"], [role="menuitemradio"]')]
      .filter((el) => el.textContent)
      .map((el) => `${el.textContent}${el.getAttribute("aria-checked") === "true" ? " ✓" : ""}`);

  test("recentList sorts across groups by updatedAt descending, attaches group/folder labels, and respects skip", () => {
    const ws: Workspace[] = [
      { id: 1, name: "Alpha", path: "/a" },
      { id: 2, name: "Beta", path: "/b" },
      { id: 3, name: "Hidden", path: "/h" },
    ];
    const list = [
      S("old", "/a", 1, { updatedAt: 100 }),
      S("newest", "/b/sub", 2, { updatedAt: 300 }),
      S("mid", "/a/deep/x", 1, { updatedAt: 200 }),
      S("hid", "/h", 3, { updatedAt: 500 }),
      S("arch", "/a", 1, { updatedAt: 999, archived: true }),
    ];
    const tr = buildTree(list, ws, "未归类", 0, new Map());
    const rec = recentList(tr, (w) => w.id === 3);
    expect(rec.sessions.map((s) => s.id)).toEqual(["newest", "mid", "old"]);
    expect(Object.fromEntries(rec.where)).toEqual({ newest: "Beta/sub", mid: "Alpha/deep/x", old: "Alpha" });
    expect(flatRecent(tr, (w) => w.id === 3).map((s) => s.id)).toEqual(["newest", "mid", "old"]);
  });

  test("switches to recent from group context menu locally, and switches back from channel or blank-area menu", async () => {
    const list = [S("a", "/w", 1, { updatedAt: 100, title: "Alpha" }), S("b", "/v", 2, { updatedAt: 200, title: "Beta" })];
    const ws: Workspace[] = [
      { id: 1, name: "projA", path: "/w" },
      { id: 2, name: "projB", path: "/v" },
    ];
    const tree = buildTree(list, ws, "未归类", 0, new Map());
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Sidebar tree={tree} expanded={() => true} toggle={() => {}} more={() => 0} showMore={() => {}} foldBack={() => {}} selected="" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );

    // Group context menu includes Display radio group (Groups / Recent).
    const groupRow = [...host.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((el) => el.textContent?.startsWith("projA"))!;
    await act(async () => void groupRow.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 })));
    expect(menuText().slice(-2)).toEqual([`${t("menu.viewGroups")} ✓`, t("menu.viewRecent")]);

    const recentOpt = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((el) => el.textContent === t("menu.viewRecent"))!;
    await act(async () => recentOpt.click());
    expect(localStorage.getItem(SIDEBAR_MODE_KEY)).toBe("recent");

    // Groups hidden; channels ordered newest-first with group labels.
    const rows = [...host.querySelectorAll<HTMLElement>('[role="treeitem"]')];
    expect(rows.map((r) => r.getAttribute("data-flip"))).toEqual(["s:b", "s:a"]);
    expect(rows[0]!.textContent).toContain("projB");
    expect(rows[1]!.textContent).toContain("projA");

    // Channel right-click menu in recent mode exposes Display options.
    await act(async () => void rows[0]!.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 12, clientY: 12 })));
    expect(menuText().slice(-2)).toEqual([t("menu.viewGroups"), `${t("menu.viewRecent")} ✓`]);
    await act(async () => void document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));

    // Blank-area right-click on the list container switches back to groups.
    const listEl = host.querySelector<HTMLElement>('[role="tree"]')!;
    await act(async () => void listEl.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 20, clientY: 200 })));
    expect(menuText()).toEqual([t("menu.viewGroups"), `${t("menu.viewRecent")} ✓`]);
    const groupsOpt = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((el) => el.textContent === t("menu.viewGroups"))!;
    await act(async () => groupsOpt.click());

    expect(localStorage.getItem(SIDEBAR_MODE_KEY)).toBeNull();
    expect([...host.querySelectorAll<HTMLElement>('[role="treeitem"]')].some((el) => el.textContent?.startsWith("projA"))).toBe(true);
    await act(async () => root.unmount());
  });

  test("recent view renders in batches and loads more on scroll or when selected is deeper", async () => {
    sidebarMode.set("recent");
    const total = RECENT_STEP * 2 + 5;
    const list = Array.from({ length: total }, (_, i) => S(`s${i}`, "/w", 1, { updatedAt: 10_000 - i, title: `Chat ${i}` }));
    const tree = buildTree(list, [{ id: 1, name: "proj", path: "/w" }], "未归类", 0);
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const render = (selected: string) =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Sidebar tree={tree} expanded={() => true} toggle={() => {}} more={() => 0} showMore={() => {}} foldBack={() => {}} selected={selected} onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
          </Tooltip.Provider>
        </QueryClientProvider>,
      );

    await act(async () => render(""));
    expect(host.querySelectorAll('[role="treeitem"]').length).toBe(RECENT_STEP);

    // Scrolling near bottom loads the next batch.
    const listEl = host.querySelector<HTMLElement>('[role="tree"]')!;
    Object.defineProperty(listEl, "scrollHeight", { value: 1000, configurable: true });
    Object.defineProperty(listEl, "clientHeight", { value: 400, configurable: true });
    listEl.scrollTop = 550;
    await act(async () => void listEl.dispatchEvent(new Event("scroll")));
    expect(host.querySelectorAll('[role="treeitem"]').length).toBe(RECENT_STEP * 2);

    // Selecting a session beyond the rendered batches expands to include it immediately.
    await act(async () => render(`s${total - 1}`));
    expect(host.querySelectorAll('[role="treeitem"]').length).toBe(total);

    await act(async () => root.unmount());
  });
});
