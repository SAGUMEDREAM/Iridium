// The kinds of agent in the + panel (invite.tsx): one whose models are known names the one a
// press uses and opens them; at another computer whose agent is still being asked for them
// (kumo, 2026-12-01: a Claude there had no model to pick), a press waits for them and opens them,
// never adding it as it is; one that cannot say them, its name alone, a press adds it.
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { AgentChoices } from "../src/api/types.gen";
import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { FileBrowserHandle } from "../src/filebrowser-trigger";
import type { BrowseAt } from "../src/places";
import { clearInviteDirs } from "../src/chat/channel/adding";
import { AgentLocationRow, kindShape, useAdd } from "../src/chat/channel/invite";
import { DraftModels } from "../src/chat/channel/pick";
import { notePickedModel, rememberedModel } from "../src/chat/choices";
import { setCarried } from "../src/store";
import type { Machine } from "../src/machines";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const box = {
  id: "m1",
  name: "box",
  online: true,
  agents: [{ agent: "claude", version: "2" }],
  home: "/home/box",
  sep: "/",
} as unknown as Machine;
const models: AgentChoices = {
  models: [
    {
      value: "default",
      name: "Opus 5.5",
      resolved: "claude-opus-5-5",
      default: true,
      efforts: ["low", "high"],
    },
  ],
  efforts: ["low", "high"],
};

let host: HTMLDivElement;
let root: Root;
beforeEach(() => {
  localStorage.clear();
  queryClient.clear();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

describe("a kind's row", () => {
  test("its shape: known models a menu, asked for a wait, none its name alone", () => {
    expect(kindShape(models, false)).toBe("models");
    expect(kindShape(models, true)).toBe("models");
    expect(kindShape(undefined, true)).toBe("asking");
    expect(kindShape({ models: [], efforts: [] }, true)).toBe("asking");
    expect(kindShape({ models: [], efforts: [] }, false)).toBe("plain");
    expect(kindShape(undefined, false)).toBe("plain");
  });

});

// A channel whose folder is at another computer (a group there): one added from the + panel runs
// at Iridium's own computer, its scratch folder, the server's default for it. The body says
// nothing of where: the old "machine": "host" went with 0.3 (drop-old), and the server refuses a
// body with a field it does not know, so every agent added there failed (kumo, 2026-12-09).
describe("adding one to a channel at another computer", () => {
  test("its body only what the server knows: no machine", async () => {
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);
    let add!: ReturnType<typeof useAdd>["add"];
    function Probe() {
      add = useAdd("c1", "all").add;
      return null;
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Probe />
        </QueryClientProvider>,
      ),
    );
    await act(async () => void (await add("claude", "default", "high", "", undefined, box)));
    expect(sent).toHaveBeenCalledTimes(1);
    const [ch, body] = sent.mock.calls[0]!;
    expect(ch).toBe("c1");
    expect(body).not.toHaveProperty("machine");
    expect(body).toMatchObject({ agent: "claude", model: "default", effort: "high", greet: true });
  });
});

// A generic role card put on a kind's row (Kind's GenericRow): sent as its role, with the kind,
// model and effort, as the empty channel's hand sends it; at another Iridium the same.
describe("a generic card put on a kind", () => {
  test("its body: agent, model, effort and role", async () => {
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);
    let adds!: ReturnType<typeof useAdd>;
    function Probe() {
      adds = useAdd("c1", "all");
      return null;
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Probe />
        </QueryClientProvider>,
      ),
    );
    await act(async () => void (await adds.add("claude", "default", "high", "", undefined, undefined, "", "Writer", undefined, "g1")));
    expect(sent.mock.calls[0]![1]).toMatchObject({ agent: "claude", model: "default", effort: "high", role: "g1" });
    expect(sent.mock.calls[0]![1]).not.toHaveProperty("nick");
    await act(async () => void (await adds.addFar("a1", "claude", "Writer", "default", "high", "", "", undefined, undefined, "g2")));
    expect(sent.mock.calls[1]![1]).toMatchObject({ node: "a1", agent: "claude", model: "default", effort: "high", role: "g2" });
  });
});

describe("AgentLocationRow and cwd override", () => {
  test("displays host:path, opens FileBrowser in pick mode, and forwards cwd on add", async () => {
    clearInviteDirs();
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    setCarried("list", [{ id: "c1", title: "", cwd: "/home/iridium/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);
    vi.spyOn(api, "place").mockImplementation(async (_c, path) => `host@Kumo-2:${path}`);
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);

    const handle = Dialog.createHandle<BrowseAt>();
    const opened: BrowseAt[] = [];
    vi.spyOn(handle, "openWithPayload").mockImplementation((payload) => {
      opened.push(payload);
    });

    let add!: ReturnType<typeof useAdd>["add"];
    function Harness() {
      add = useAdd("c1", "all").add;
      return (
        <FileBrowserHandle.Provider value={handle}>
          <AgentLocationRow channel="c1" />
        </FileBrowserHandle.Provider>
      );
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Harness />
        </QueryClientProvider>,
      ),
    );
    const btn = host.querySelector<HTMLButtonElement>("[data-invite-dir]")!;
    expect(btn).not.toBeNull();
    expect(btn.textContent).toContain("Kumo-2:~/kumo/Iridium");

    act(() => btn.click());
    expect(opened).toHaveLength(1);
    expect(opened[0]!.machine).toBe("");
    expect(opened[0]!.path).toBe("/home/iridium/kumo/Iridium");
    expect(opened[0]!.pick?.lockMachine).toBe(true);

    await act(async () => {
      await opened[0]!.pick!.onPick({ machine: "", path: "/srv/work" });
    });
    expect(host.querySelector("[data-invite-dir]")!.textContent).toContain("Kumo-2:/srv/work");

    await act(async () => void (await add("claude", "default", "high", "", undefined, undefined, "", undefined, "host@Kumo-2:/srv/work")));
    expect(sent).toHaveBeenCalledTimes(1);
    expect(sent.mock.calls[0]![1]).toMatchObject({ agent: "claude", cwd: "host@Kumo-2:/srv/work" });
    clearInviteDirs();
  });
});

describe("DraftModels preferred remembered model", () => {
  test("places remembered model first and ticks it over catalog default", async () => {
    const agy: AgentChoices = {
      models: [
        { value: "gemini-4-neon", name: "Gemini 4 Neon", efforts: ["low", "medium", "high"] },
        { value: "gemini-4-hydrogen", name: "Gemini 4 Hydrogen", default: true, efforts: ["low", "medium", "high"] },
      ],
      efforts: ["low", "medium", "high"],
    };
    queryClient.setQueryData(["agent-choices", "agy", ""], agy);
    notePickedModel("agy", {}, "gemini-4-neon", agy);
    const preferred = rememberedModel("agy", {});
    const picked: string[] = [];
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Menu.Root open>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup>
                  <DraftModels agent="agy" at={{}} model="" preferred={preferred} effort="" attach="" set={(d) => d.model !== undefined && picked.push(d.model)} />
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        </QueryClientProvider>,
      ),
    );
    const items = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')];
    expect(items[0]?.textContent).toContain("Gemini 4 Neon");
    expect(items[0]?.getAttribute("aria-checked")).toBe("true");
    expect(items[1]?.textContent).toContain("Gemini 4 Hydrogen");
    expect(items[1]?.getAttribute("aria-checked")).toBe("false");
    await act(async () => items[1]!.click());
    expect(picked).toEqual(["gemini-4-hydrogen"]);
  });
});
