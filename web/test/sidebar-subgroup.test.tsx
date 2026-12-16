// Subgroups (kumo #428, #477): drawn in their parent; the parent folded, the session open here in
// a subgroup still shown under it, as one in a folder is.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, useState } from "react";
import { createRoot } from "react-dom/client";
import { beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Session } from "../src/api/types.gen";
import { setCarried } from "../src/store";
import { Sidebar } from "../src/sidebar";
import { buildTree } from "../src/tree";

const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ses = (id: string, cwd: string, workspace: number) => ({ id, name: id, cwd, updatedAt: 10, agent: "claude", status: "idle", hosted: false, live: false, workspace, channel: true }) as Session;

describe("subgroups", () => {
  beforeEach(() => {
    setCarried("side", undefined);
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "me").mockResolvedValue({ id: "me", app: "home", login: "me", local: true } as never);
    queryClient.setQueryData(["me"], LOCAL_ME);
    queryClient.setQueryData(["favorites"], { channels: [] });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
  });

  test("in its parent; the parent folded, the session open in it still shown", async () => {
    const sessions = [ses("ch-top", "/p", 1), ses("ch-kid", "/k", 2), ses("ch-other", "/k", 2)];
    const tree = buildTree(sessions, [{ id: 1, name: "par", path: "/p" }, { id: 2, name: "kid", path: "/k", parent: 1 }], "未归类", 0);
    setCarried("list", sessions);
    let fold: () => void = () => {};
    function Harness() {
      const [open, setOpen] = useState<Record<string, boolean>>({});
      const expanded = (k: string) => open[k] ?? k !== "archive";
      fold = () => setOpen((o) => ({ ...o, w1: false }));
      return (
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Sidebar tree={tree} expanded={expanded} toggle={() => {}} more={() => 5} showMore={() => {}} foldBack={() => {}} selected="ch-kid" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
          </Tooltip.Provider>
        </QueryClientProvider>
      );
    }
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () => root.render(<Harness />));
    const text = () => host.querySelector('[role="tree"]')!.textContent ?? "";
    const blockOf = (name: string) => [...host.querySelectorAll<HTMLElement>('[role="group"]')].find((g) => g.querySelector('[role="treeitem"]')?.textContent?.includes(name));

    // Open: the subgroup's row and its channels inside its parent's block.
    expect(text()).toContain("kid");
    expect(blockOf("par")!.textContent).toContain("ch-kid");
    expect(blockOf("par")!.textContent).toContain("ch-other");

    // Folded: the one open here still shown, the rest not.
    await act(async () => fold());
    expect(text()).toContain("ch-kid");
    expect(text()).not.toContain("ch-other");
    expect(text()).not.toContain("ch-top");

    await act(async () => root.unmount());
    host.remove();
  });
});
