import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { NamePool, Role } from "../src/api/types.gen";
import { Hand, type Card } from "../src/chat/channel/hand";
import { drawHandIdentity, handNameCandidates, handNameGroups } from "../src/chat/channel/handname";
import { HandPickChips } from "../src/chat/channel/handpicks";
import { dropPicks, takePicks, toggle, usePicks } from "../src/chat/channel/picks";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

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

function stubRO(width = 960) {
  const RO = globalThis.ResizeObserver;
  globalThis.ResizeObserver = class {
    cb: ResizeObserverCallback;
    constructor(cb: ResizeObserverCallback) {
      this.cb = cb;
    }
    observe(el: Element) {
      Object.defineProperty(el, "clientWidth", { configurable: true, get: () => width });
      this.cb([], this as unknown as ResizeObserver);
    }
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  return () => {
    globalThis.ResizeObserver = RO;
  };
}

test("drawHandIdentity respects role.agentName, scope priority, pick/off exclusion, color dedup, and suffix fallback", () => {
  const pool: NamePool = {
    total: 6,
    active: 1,
    free: 5,
    groups: [
      { name: "", mode: "auto" },
      { name: "干员", mode: "pick" },
      { name: "停用", mode: "off" },
      { name: "重名", mode: "auto" },
    ],
    entries: [
      { random: true, name: "PickOnly", group: "干员", color: "#c8393e" },
      { random: true, name: "OffOnly", group: "停用", color: "#2d7ad8" },
      { random: true, name: "ModelExact", group: "", color: "#1a8f5e", scopes: ["claude/opus*"] },
      { random: true, name: "AgentMatch", group: "", color: "#b4690e", scopes: ["claude"] },
      { random: true, name: "Universal", group: "", color: "#7c4dff" },
      { random: true, name: "Clone", group: "重名", color: "#0088a3", active: true },
    ],
  };

  // 1. Role preferred agentName wins when free.
  const pref = drawHandIdentity(
    pool,
    { agent: "claude", model: "opus-4", role: { id: "r1", name: "指挥", agent: "claude", agentName: "PickOnly" } as Role },
    [],
  );
  expect(pref).toEqual({ nick: "PickOnly", color: "#c8393e" });

  // 2. Scope priority: model-specific beats agent-specific and universal; pick/off excluded.
  const tier0 = drawHandIdentity(pool, { agent: "claude", model: "opus-4" }, []);
  expect(tier0).toEqual({ nick: "ModelExact", color: "#1a8f5e" });

  // 3. Avoids already-picked names and falls through to agent-specific tier.
  const tier1 = drawHandIdentity(pool, { agent: "claude", model: "opus-4" }, [{ nick: "ModelExact", color: "#1a8f5e" }]);
  expect(tier1).toEqual({ nick: "AgentMatch", color: "#b4690e" });

  // Once all eligible bases are taken, model priority applies to repeats.
  const suffix = drawHandIdentity(
    pool,
    { agent: "claude", model: "opus-4" },
    [
      { nick: "ModelExact", color: "#1a8f5e" },
      { nick: "AgentMatch", color: "#b4690e" },
      { nick: "Universal", color: "#7c4dff" },
    ],
  );
  expect(suffix).toEqual({ nick: "ModelExact", color: "#1a8f5e" });
  const chosen=drawHandIdentity(pool,{agent:"claude",role:{id:"explicit",name:"Pick",agent:"claude",agentName:"ModelExact"}},[{nick:"ModelExact"}]);
  expect(chosen.nick).toBe("ModelExact");
  pool.entries[2]!.random=false;
  expect(drawHandIdentity(pool, {agent:"claude",model:"opus-4"},[]).nick).toBe("AgentMatch");
});

test("handNameGroups and handNameCandidates order pick pools before auto pools and exclude off groups", () => {
  const simple: NamePool = {
    total: 1,
    active: 0,
    free: 1,
    groups: [{ name: "", mode: "auto" }],
    entries: [{ random: true, name: "Mina", group: "" }],
  };
  expect(handNameGroups(simple).hasCustom).toBe(false);

  const rich: NamePool = {
    total: 5,
    active: 1,
    free: 4,
    groups: [
      { name: "", mode: "auto" },
      { name: "干员", mode: "pick" },
      { name: "停用", mode: "off" },
      { name: "副本", mode: "auto" },
    ],
    entries: [
      { random: true, name: "Mina", group: "" },
      { random: true, name: "Aki", group: "干员", color: "#c8393e" },
      { random: true, name: "Hidden", group: "停用" },
      { random: true, name: "Twin", group: "副本", active: true },
      { random: true, name: "Taken", group: "干员" },
    ],
  };

  const meta = handNameGroups(rich);
  expect(meta.hasCustom).toBe(true);
  expect(meta.groups.map((g) => g.name)).toEqual(["干员", "副本", ""]);

  const all = handNameCandidates(rich, "__all__", new Set(["taken"]));
  expect(all.map((c) => [c.entry.name, c.taken])).toEqual([
    ["Aki", false],
    ["Taken", true],
    ["Mina", false],
    ["Twin", true],
  ]);
});

test("deleting a role card from a full 8-card hand re-syncs transforms for all remaining and replacement cards with exit ghost", async () => {
  const restoreRO = stubRO(960);
  try {
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
    queryClient.setQueryData(
      ["roles", 0],
      Array.from({ length: 9 }, (_, i) => ({ id: `r${i + 1}`, name: `Role${i + 1}`, agent: "claude", used: 100 - i })),
    );
    setCarried("list", [{ id: "ch-del", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);

    const del = vi.spyOn(api, "deleteRole").mockResolvedValue({ ok: true });

    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch-del" show />
        </QueryClientProvider>,
      );
    });

    const slotDivs = () => [...host.querySelectorAll<HTMLDivElement>(".will-change-transform")];
    // 8 visible cards + MoreCard = 9 slots, all transformed on the wheel.
    expect(slotDivs()).toHaveLength(9);
    for (const s of slotDivs()) {
      expect(s.style.transform).toMatch(/^translate3d\(.+\) rotate\(.+deg\)$/);
    }

    // Right-click Role1 and confirm two-step deletion.
    const firstPick = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Role1"]')!;
    act(() => {
      firstPick.parentElement!.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 120, clientY: 160 }));
    });
    const deleteItem = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent?.includes(t("role.delete")))!;
    act(() => deleteItem.click());
    const confirmItem = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent?.includes(t("role.deleteSure")))!;
    await act(async () => confirmItem.click());

    expect(del).toHaveBeenCalledWith("r1");
    // Exit ghost renders at the removed card's position.
    expect(host.querySelector("[data-card-exiting]")).not.toBeNull();
    // Role1 is gone and Role9 entered the 8-card hand.
    const labels = [...host.querySelectorAll<HTMLButtonElement>("[data-card-pick]")].map((b) => b.getAttribute("aria-label"));
    expect(labels).not.toContain("Role1");
    expect(labels).toContain("Role9");

    // Critical bug fix assertion: EVERY slot (including the newly mounted Role9) has a valid wheel transform.
    expect(slotDivs()).toHaveLength(9);
    for (const s of slotDivs()) {
      expect(s.style.transform).toMatch(/^translate3d\(.+\) rotate\(.+deg\)$/);
    }
  } finally {
    dropPicks("ch-del");
    restoreRO();
  }
});

test("picking a card locks name and color immediately, and clicking name pill swaps in-hand without moving the card", async () => {
  const restoreRO = stubRO(960);
  try {
    dropPicks("ch-name");
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    queryClient.setQueryData(["agents"], [
      { agent: "claude", name: "Claude" },
      { agent: "codex", name: "Codex" },
    ]);
    queryClient.setQueryData(["roles", 0], [
      { id: "r1", name: "Opus", agent: "claude", used: 30 },
      { id: "r2", name: "Fable", agent: "codex", used: 20 },
      { id: "r3", name: "Sonnet", agent: "claude", used: 10 },
    ]);
    queryClient.setQueryData<NamePool>(["namepool", ""], {
      total: 5,
      active: 0,
      free: 5,
      groups: [
        { name: "", mode: "auto" },
        { name: "干员", mode: "pick" },
        { name: "停用", mode: "off" },
      ],
      entries: [
        { random: true, name: "Aki", group: "干员", color: "#c8393e" },
        { random: true, name: "Sora", group: "干员", color: "#2d7ad8" },
        { random: true, name: "Mina", group: "", color: "#1a8f5e" },
        { random: true, name: "Yuki", group: "", color: "#b4690e" },
        { random: true, name: "Ghost", group: "停用", color: "#666666" },
      ],
    });
    setCarried("list", [{ id: "ch-name", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);

    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch-name" show />
        </QueryClientProvider>,
      );
    });

    // Pick Opus -> immediately locks Mina or Yuki (auto mix pool only, never "随机" or pick group).
    const opusPick = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Opus"]')!;
    act(() => opusPick.click());
    const firstPill = opusPick.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
    expect(firstPill).not.toBeNull();
    expect(["Mina", "Yuki"]).toContain(firstPill.textContent?.trim());

    // Pick Fable -> locks the other free auto name without colliding.
    const fablePick = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Fable"]')!;
    act(() => fablePick.click());
    const secondPill = fablePick.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
    expect(["Mina", "Yuki"]).toContain(secondPill.textContent?.trim());
    expect(secondPill.textContent?.trim()).not.toBe(firstPill.textContent?.trim());
    const fableNick = secondPill.textContent!.trim();

    // Capture Opus's slot transform before entering naming mode.
    const opusSlot = opusPick.closest<HTMLDivElement>(".will-change-transform")!;
    const beforeTransform = opusSlot.style.transform;
    expect(beforeTransform).toMatch(/^translate3d\(.+\) rotate\(.+deg\)$/);

    // Click Opus's name pill -> Opus stays pixel-locked, cards behind become name candidates (pick first, then auto).
    act(() => firstPill.click());
    expect(opusSlot.style.transform).toBe(beforeTransform);

    // Candidate order: Aki, Sora (pick group) before Mina/Yuki (auto group); Ghost (off) absent; Fable's name still selectable.
    const candButtons = () => [...host.querySelectorAll<HTMLButtonElement>("[data-name-card]")];
    const candNames = candButtons().map((b) => b.getAttribute("data-name-card"));
    expect(candNames.slice(0, 2)).toEqual(["Aki", "Sora"]);
    expect(candNames).not.toContain("Ghost");
    const takenBtn = host.querySelector<HTMLButtonElement>(`[data-name-card="${fableNick}"]`)!;
    expect(takenBtn.disabled).toBe(false);

    // Bottom bar morphed to group/mix bar with 返回, 点名 + 混池, and group pills.
    expect(host.querySelector("[data-hand-name-bar]")).not.toBeNull();
    const pickGroupBtn = host.querySelector<HTMLButtonElement>('[data-name-group="干员"]')!;
    act(() => pickGroupBtn.click());
    expect(candButtons().map((b) => b.getAttribute("data-name-card"))).toEqual(["Aki", "Sora"]);

    // Select Aki -> updates Opus's locked name and color and exits naming mode.
    act(() => host.querySelector<HTMLButtonElement>('[data-name-card="Aki"]')!.click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const picks = takePicks("ch-name");
    const opusPicked = picks.find((p) => p.name === "Opus")!;
    expect(opusPicked.body.nick).toBe("Aki");
    expect(opusPicked.body.color).toBe("#c8393e");
  } finally {
    dropPicks("ch-name");
    restoreRO();
  }
});

test("HandNameBar shows all names when no custom groups exist", async () => {
  const restoreRO = stubRO(960);
  try {
    dropPicks("ch-simple");
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
    queryClient.setQueryData(["roles", 0], [{ id: "r1", name: "Opus", agent: "claude", used: 30 }]);
    queryClient.setQueryData<NamePool>(["namepool", ""], {
      total: 2,
      active: 0,
      free: 2,
      groups: [{ name: "", mode: "auto" }],
      entries: [
        { random: true, name: "Mina", group: "" },
        { random: true, name: "Yuki", group: "" },
      ],
    });
    setCarried("list", [{ id: "ch-simple", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);

    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch-simple" show />
        </QueryClientProvider>,
      );
    });

    const opusPick = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Opus"]')!;
    act(() => opusPick.click());
    act(() => opusPick.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!.click());

    const bar = host.querySelector("[data-hand-name-bar]")!;
    expect(bar.textContent).toContain(t("hand.mixAll"));
  } finally {
    dropPicks("ch-simple");
    restoreRO();
  }
});

test("HandPickChips supports inline rename and shared ColorDots recoloring", async () => {
  const ch = "ch-chips";
  dropPicks(ch);
  const card: Card = {
    key: "r:1",
    name: "Opus",
    agent: "claude",
    body: { agent: "claude", role: "r1", nick: "Mina", color: "green" },
  };
  toggle(ch, card);

  function Harness() {
    const cards = usePicks(ch);
    return <HandPickChips channel={ch} cards={cards} />;
  }

  try {
    await act(async () => {
      root.render(<Harness />);
    });

    // Click name -> inline input -> rename to Kuro.
    const nameBtn = host.querySelector<HTMLButtonElement>("[data-hand-chip-name]")!;
    expect(nameBtn.textContent).toBe("Mina");
    act(() => nameBtn.click());
    const input = host.querySelector<HTMLInputElement>("[data-hand-chip-input]")!;
    expect(input).not.toBeNull();
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!;
      setter.call(input, "Kuro");
      input.dispatchEvent(new Event("input", { bubbles: true }));
    });
    act(() => {
      input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    });
    expect(host.querySelector("[data-hand-chip-name]")?.textContent).toBe("Kuro");

    // Click color dot -> open shared ColorDots popover -> pick blue.
    const colorBtn = host.querySelector<HTMLButtonElement>("[data-hand-chip-color]")!;
    await act(async () => colorBtn.click());
    const blueBtn = document.querySelector<HTMLButtonElement>(`button[title="${t("color.blue")}"]`)!;
    expect(blueBtn).not.toBeNull();
    await act(async () => blueBtn.click());

    const finalPicks = takePicks(ch);
    expect(finalPicks).toHaveLength(1);
    expect(finalPicks[0]!.body.nick).toBe("Kuro");
    expect(finalPicks[0]!.body.color).toBe("blue");
  } finally {
    dropPicks(ch);
  }
});
