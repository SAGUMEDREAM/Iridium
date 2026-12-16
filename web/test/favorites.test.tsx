import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, useState } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Session } from "../src/api/types.gen";
import { favoriteAt, keepFavoriteRows, put, useFavorites } from "../src/favorites";
import { t } from "../src/i18n";
import { Sidebar } from "../src/sidebar";
import { setCarried } from "../src/store";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, usedToday: 0 };

describe("favorites", () => {
  beforeEach(() => {
    localStorage.clear();
    setCarried("list", undefined);
    setCarried("side", undefined);
    window.dispatchEvent(new CustomEvent("ir-app", { detail: { side: { self: "", servers: [] } } }));
    queryClient.removeQueries({ queryKey: ["favorites"] });
  });

  afterEach(() => vi.restoreAllMocks());

  // kumo, 2026-11-26: reloaded, the block came a moment after the list, the groups pushed down.
  test("reloaded: the list kept on the device drawn at once, then asked again", async () => {
    localStorage.setItem("favorites", JSON.stringify({ channels: ["A", "B"] }));
    const got = vi.spyOn(api, "favorites").mockResolvedValue({ channels: ["B"] });
    const seen: string[][] = [];
    function Probe() {
      seen.push(useFavorites());
      return null;
    }
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () => root.render(<Probe />));
    await act(async () => void (await new Promise((r) => setTimeout(r, 10))));
    expect(seen[0]).toEqual(["A", "B"]);
    expect(got).toHaveBeenCalled();
    expect(seen.at(-1)).toEqual(["B"]);
    expect(JSON.parse(localStorage.getItem("favorites")!)).toEqual({ channels: ["B"] });
    await act(async () => root.unmount());
    host.remove();
  });

  test("a favourite moved, or one from elsewhere put, at a row's edge", () => {
    expect(favoriteAt(["a", "b", "c"], "c", "a", "top")).toEqual(["c", "a", "b"]);
    expect(favoriteAt(["a", "b", "c"], "a", "c", "bottom")).toEqual(["b", "c", "a"]);
    expect(favoriteAt(["a", "b"], "x", "b", "top")).toEqual(["a", "x", "b"]);
    expect(favoriteAt(["a", "b"], "x", "gone", "top")).toEqual(["a", "b", "x"]);
  });

  test("empty local and cross-server favorites omit FavHead; folded with no visible rows omits empty group", async () => {
    const s = { id: "c1", title: "chat", cwd: "/w", updatedAt: 9, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    setCarried("list", [s]);
    queryClient.setQueryData(["me"], LOCAL_ME);
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
    const tree = buildTree([s], [{ id: 1, name: "proj", path: "/w" }], "未归类", 0);
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const render = async (favOpen: boolean) =>
      act(async () =>
        root.render(
          <QueryClientProvider client={queryClient}>
            <Tooltip.Provider>
              <Sidebar tree={tree} expanded={(k) => k !== "fav" || favOpen} toggle={() => {}} more={() => 0} showMore={() => {}} foldBack={() => {}} selected="" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
            </Tooltip.Provider>
          </QueryClientProvider>,
        ),
      );

    await render(true);
    expect(host.querySelector(`[data-flip="fav"]`)).toBeNull();

    queryClient.setQueryData(["favorites"], { channels: ["c1"] });
    await render(false);
    expect(host.querySelector(`[data-flip="fav"]`)).not.toBeNull();
    expect(host.querySelector(`[role="group"][aria-label="${t("nav.favorites")}"]`)).toBeNull();

    await act(async () => root.unmount());
    host.remove();
  });

  test("reloaded before list/noderows arrive: draws cached favorite rows on frame 0 and prunes once live list arrives", async () => {
    const s1 = { id: "c1", name: "PinnedLocal", cwd: "/w", updatedAt: 9, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    const s2 = { id: "n1/c2", name: "PinnedRemote", cwd: "/r", updatedAt: 9, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    localStorage.setItem("favorites", JSON.stringify({ channels: ["c1", "n1/c2"] }));
    keepFavoriteRows([s1, s2]);
    queryClient.setQueryData(["me"], LOCAL_ME);
    // Keep api.favorites pending so frame 0 relies strictly on localStorage cache.
    vi.spyOn(api, "favorites").mockReturnValue(new Promise(() => {}));
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
    const emptyTree = buildTree([], [], "未归类", 0);
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const render = async () =>
      act(async () =>
        root.render(
          <QueryClientProvider client={queryClient}>
            <Tooltip.Provider>
              <Sidebar tree={emptyTree} expanded={() => true} toggle={() => {}} more={() => 0} showMore={() => {}} foldBack={() => {}} selected="" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
            </Tooltip.Provider>
          </QueryClientProvider>,
        ),
      );

    // Frame 0 with no list and no noderows yet: Favorites block and both cached rows render immediately.
    await render();
    expect(host.querySelector(`[data-flip="fav"]`)).not.toBeNull();
    expect(host.querySelector(`[data-flip="fav:c1"]`)).not.toBeNull();
    expect(host.querySelector(`[data-flip="fav:n1/c2"]`)).not.toBeNull();

    // Once live local list arrives without c1 (deleted/archived on server), c1 is pruned while n1/c2 stays until noderows arrives.
    setCarried("list", []);
    await render();
    expect(host.querySelector(`[data-flip="fav:c1"]`)).toBeNull();
    expect(host.querySelector(`[data-flip="fav:n1/c2"]`)).not.toBeNull();

    await act(async () => root.unmount());
    host.remove();
  });

  test("put persists favorites optimistically before network completes", async () => {
    let finish!: (v: { channels: string[] }) => void;
    const req = vi.spyOn(api, "putFavorites").mockImplementation(() => new Promise((r) => (finish = r)));
    put(["ch-a", "ch-b"]);
    expect(JSON.parse(localStorage.getItem("favorites")!).channels).toEqual(["ch-a", "ch-b"]);
    await Promise.resolve();
    expect(req).toHaveBeenCalledWith(["ch-a", "ch-b"]);
    finish({ channels: ["ch-a", "ch-b"] });
    await act(async () => void (await new Promise((r) => setTimeout(r, 0))));
  });

  test("clicking a favorite row does not peek its collapsed group or trigger scrollIntoView", async () => {
    const c1 = { id: "c1", title: "FavChan", cwd: "/w", updatedAt: 10, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    const c2 = { id: "c2", title: "OtherChan", cwd: "/w", updatedAt: 9, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    setCarried("list", [c1, c2]);
    queryClient.setQueryData(["me"], LOCAL_ME);
    queryClient.setQueryData(["favorites"], { channels: ["c1"] });
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: ["c1"] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
    const tree = buildTree([c1, c2], [{ id: 1, name: "proj", path: "/w" }], "未归类", 0);
    const scrollSpy = vi.fn();
    const origScroll = HTMLElement.prototype.scrollIntoView;
    HTMLElement.prototype.scrollIntoView = scrollSpy;
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    function Harness() {
      const [selected, setSelected] = useState("c2");
      return (
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Sidebar
              tree={tree}
              expanded={(k) => k === "fav"}
              toggle={() => {}}
              more={() => 0}
              showMore={() => {}}
              foldBack={() => {}}
              selected={selected}
              onSelect={setSelected}
              phone={false}
              searching={false}
              search={null}
              onSearch={() => {}}
              confirms={[]}
              onConfirm={() => {}}
              wsPlus={(_w, el) => el}
              me={null}
              chatCode={() => {}}
              panelsCode={() => {}}
            />
          </Tooltip.Provider>
        </QueryClientProvider>
      );
    }
    try {
      await act(async () => root.render(<Harness />));
      scrollSpy.mockClear();
      const favBtn = host.querySelector<HTMLElement>('[data-flip="fav:c1"] [role="treeitem"], [data-flip="fav:c1"]')!;
      expect(favBtn).toBeTruthy();
      await act(async () => favBtn.click());
      await act(async () => void (await new Promise((r) => requestAnimationFrame(() => r(undefined)))));
      expect(scrollSpy).not.toHaveBeenCalled();
      expect(host.querySelector('[data-flip="s:c1"]')).toBeNull();
    } finally {
      HTMLElement.prototype.scrollIntoView = origScroll;
      await act(async () => root.unmount());
      host.remove();
    }
  });

  test("external navigation clears pickedSlot and clicking an already-selected row does not swallow later external scroll", async () => {
    const c1 = { id: "c1", title: "FavChan", cwd: "/w", updatedAt: 10, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    const c2 = { id: "c2", title: "OtherChan", cwd: "/w", updatedAt: 9, agent: "claude", status: "idle", hosted: false, live: false, workspace: 1, channel: true } as Session;
    setCarried("list", [c1, c2]);
    queryClient.setQueryData(["me"], LOCAL_ME);
    queryClient.setQueryData(["favorites"], { channels: ["c1"] });
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: ["c1"] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
    const tree = buildTree([c1, c2], [{ id: 1, name: "proj", path: "/w" }], "未归类", 0);
    let jump!: (id: string) => void;
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    function Harness() {
      const [selected, setSelected] = useState("c2");
      jump = setSelected;
      return (
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Sidebar
              tree={tree}
              expanded={(k) => k === "fav"}
              toggle={() => {}}
              more={() => 0}
              showMore={() => {}}
              foldBack={() => {}}
              selected={selected}
              onSelect={setSelected}
              phone={false}
              searching={false}
              search={null}
              onSearch={() => {}}
              confirms={[]}
              onConfirm={() => {}}
              wsPlus={(_w, el) => el}
              me={null}
              chatCode={() => {}}
              panelsCode={() => {}}
            />
          </Tooltip.Provider>
        </QueryClientProvider>
      );
    }
    try {
      await act(async () => root.render(<Harness />));
      const favBtn = host.querySelector<HTMLElement>('[data-flip="fav:c1"]')!;
      // Click favorite c1 -> group copy stays hidden; clicking c1 again while selected must not leave stale click ref.
      await act(async () => favBtn.click());
      expect(host.querySelector('[data-flip="s:c1"]')).toBeNull();
      await act(async () => favBtn.click());
      // External navigation to c2, then external navigation back to c1: pickedSlot must have cleared so group copy peeks again.
      await act(async () => jump("c2"));
      await act(async () => jump("c1"));
      expect(host.querySelector('[data-flip="s:c1"]')).not.toBeNull();
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });
});
