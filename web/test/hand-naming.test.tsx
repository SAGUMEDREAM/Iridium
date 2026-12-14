import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { NamePool, Role } from "../src/api/types.gen";
import { Hand, type Card } from "../src/chat/channel/hand";
import { drawHandIdentity, handNameCandidates, moreNames } from "../src/chat/channel/handname";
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

/** A pool of these names (ir utils names), as the server answers it. */
const poolOf = (entries: { name: string; builtin?: boolean; reserved?: string; active?: boolean }[]) =>
  ({ entries, total: entries.length, active: entries.filter((e) => e.active).length, free: entries.filter((e) => !e.active).length }) as unknown as NamePool;

test("drawHandIdentity: a role's reserved name, else a free name none reserves", () => {
  const pool = poolOf([
    { name: "Aki", builtin: true, reserved: "前端" },
    { name: "Sora", builtin: true, active: true },
    { name: "Mina", builtin: true },
    { name: "Kuro" },
  ]);
  const role = { id: "r1", name: "前端", agent: "claude", agentName: "Aki", color: "#c8393e" } as Role;
  expect(drawHandIdentity(pool, role, [])).toEqual({ nick: "Aki", color: "#c8393e" });
  // Its reserved name, never another drawn in its place (one held is not picked: the hand).
  expect(drawHandIdentity(pool, { ...role, agentName: "Sora" }, []).nick).toBe("Sora");
  // No role: a free name and a preset colour none of the others has.
  const drawn = drawHandIdentity(pool, undefined, [{ nick: "Mina", color: "red" }]);
  expect(drawn.nick).toBe("Kuro");
  expect(drawn.color).toBeTruthy();
  expect(drawn.color).not.toBe("red");
  // None free: the role's colour alone.
  expect(drawHandIdentity(poolOf([{ name: "Sora", active: true }]), { ...role, agentName: undefined }, [{ nick: "Aki" }])).toEqual({ color: "#c8393e" });
});

test("handNameCandidates: none held, none another card reserves; its own name first, then a draw, built-in and added alike", () => {
  const pool = poolOf([
    { name: "Aki", builtin: true, reserved: "前端" },
    { name: "Sora", builtin: true, active: true },
    { name: "Mina", builtin: true },
    { name: "Yuki", builtin: true },
    { name: "Kuro" },
    { name: "Taken", builtin: true },
  ]);
  const names = (own?: string, current?: string, most?: number, seed?: number) => handNameCandidates(pool, own, new Set(["taken"]), current, most, seed).map((e) => e.name);
  const all = names();
  expect(all).not.toContain("Aki");
  expect(all).not.toContain("Sora");
  expect(all).not.toContain("Taken");
  expect(new Set(all)).toEqual(new Set(["Kuro", "Mina", "Yuki"]));
  // The card's own reserved name is its.
  expect(names("aki")).toContain("Aki");
  // Its name now first.
  expect(names(undefined, "Yuki")[0]).toBe("Yuki");
  expect(names(undefined, undefined, 2)).toHaveLength(2);
  // Another seed, another order; the same seed, the same.
  expect(names(undefined, undefined, 24, 7)).toEqual(names(undefined, undefined, 24, 7));
  expect(moreNames(pool, undefined, new Set(), 2)).toBe(true);
  expect(moreNames(pool, undefined, new Set(), 24)).toBe(false);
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
    const firstPick = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude · Role1"]')!;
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
    expect(labels).not.toContain("Claude · Role1");
    expect(labels).toContain("Claude · Role9");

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

/** This machine's own page, an admin: the hand of channel ch drawn, its roles roles. */
async function drawHand(ch: string, roles: Role[], pool: NamePool, agents = [{ agent: "claude", name: "Claude" }]) {
  dropPicks(ch);
  queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
  queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
  queryClient.setQueryData(["agents"], agents);
  queryClient.setQueryData(["roles", 0], roles);
  queryClient.setQueryData(["namepool", ""], pool);
  setCarried("list", [{ id: ch, title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);
  await act(async () => {
    root.render(
      <QueryClientProvider client={queryClient}>
        <Hand channel={ch} show />
      </QueryClientProvider>,
    );
  });
}
/** A card by its title, or by its label (职位; said after its title: "Claude · Opus"). */
const cardOf = (label: string) => host.querySelector<HTMLButtonElement>(`[data-card-pick][aria-label="${label}"], [data-card-pick][aria-label$=" · ${label}"]`)!;
const nameCards = () => [...host.querySelectorAll<HTMLButtonElement>("[data-name-card]")].map((b) => b.getAttribute("data-name-card"));

test("picking a card gives it a free name at once; its name pill lists the free names in hand, the card not moved", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-name",
      [
        { id: "r1", name: "Opus", agent: "claude", used: 30 },
        { id: "r2", name: "Fable", agent: "claude", used: 20 },
        { id: "r3", name: "Front", agent: "claude", agentName: "Aki", used: 10 },
      ],
      poolOf([
        { name: "Aki", builtin: true, reserved: "Front" },
        { name: "Sora", builtin: true, active: true },
        { name: "Mina", builtin: true },
        { name: "Yuki" },
      ]),
    );
    const opus = cardOf("Opus");
    act(() => opus.click());
    const pill = opus.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
    expect(["Mina", "Yuki"]).toContain(pill.textContent?.trim());
    const fable = cardOf("Fable");
    act(() => fable.click());
    const fableNick = fable.parentElement!.querySelector("[data-card-name]")!.textContent!.trim();
    expect(["Mina", "Yuki"]).toContain(fableNick);
    expect(fableNick).not.toBe(pill.textContent?.trim());

    const slot = opus.closest<HTMLDivElement>(".will-change-transform")!;
    const before = slot.style.transform;
    act(() => pill.click());
    expect(slot.style.transform).toBe(before);
    // Its own name, none held (Sora), none reserved by another card (Aki), none another card has.
    expect(nameCards()).toEqual([pill.textContent?.trim()]);
    expect(host.querySelector("[data-hand-name-bar]")).not.toBeNull();
    // A role's card: no generic cards to put on it, no other draw (all shown).
    expect(host.querySelector("[data-generic]")).toBeNull();
    expect(host.querySelector("[data-name-more]")).toBeNull();
    act(() => host.querySelector<HTMLButtonElement>("[data-name-back]")!.click());

    // Fable's name let go (its card drawn anew as naming ended): Opus may take it.
    act(() => cardOf("Fable").click());
    act(() => pill.click());
    expect(nameCards()).toContain(fableNick);
    act(() => host.querySelector<HTMLButtonElement>(`[data-name-card="${fableNick}"]`)!.click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const opusPicked = takePicks("ch-name").find((p) => p.role?.name === "Opus")!;
    expect(opusPicked.body.nick).toBe(fableNick);
  } finally {
    dropPicks("ch-name");
    restoreRO();
  }
});

test("a card whose reserved name an agent holds: 已占用, and it cannot be picked or sent", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-held",
      [
        { id: "r1", name: "Front", agent: "claude", agentName: "Sora", used: 30 },
        { id: "r2", name: "Back", agent: "claude", agentName: "Aki", used: 20 },
      ],
      poolOf([
        { name: "Sora", builtin: true, active: true, reserved: "Front" },
        { name: "Aki", builtin: true, reserved: "Back" },
        { name: "Mina", builtin: true },
      ]),
    );
    const front = cardOf("Front");
    expect(front.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.held", { name: "Sora" }));
    expect(front.disabled).toBe(true);
    expect(cardOf("Back").parentElement!.querySelector("[data-card-held]")).toBeNull();
    act(() => front.click());
    expect(front.getAttribute("aria-pressed")).toBe("false");
    expect(front.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.held", { name: "Sora" }));
    expect(front.parentElement!.querySelector("[data-card-name]")).toBeNull();
    act(() => cardOf("Back").click());
    expect(cardOf("Back").parentElement!.querySelector("[data-card-name]")!.textContent?.trim()).toBe("Aki");
    // Only Back is sent, with its own reserved name.
    const picks = takePicks("ch-held");
    expect(picks.map((p) => p.body)).toEqual([expect.objectContaining({ role: "r2", nick: "Aki" })]);
  } finally {
    dropPicks("ch-held");
    restoreRO();
  }
});

test("a generic card whose reserved name an agent holds: its chip 已占用, and it cannot be put on", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-generic-held",
      [
        { id: "g1", name: "Writer", agent: "" as Role["agent"], agentName: "Yuki" },
        { id: "g2", name: "Editor", agent: "" as Role["agent"], agentName: "Kuro" },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([
        { name: "Yuki", builtin: true, active: true, reserved: "Writer" },
        { name: "Kuro", builtin: true, reserved: "Editor" },
        { name: "Mina", builtin: true },
      ]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    const pill = () => kind.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
    expect(pill().textContent?.trim()).toBe("Mina");
    act(() => pill().click());
    const held = host.querySelector<HTMLButtonElement>('[data-generic="g1"]')!;
    expect(held.disabled).toBe(true);
    expect(held.querySelector("[data-generic-name]")?.textContent).toBe("Yuki");
    expect(held.querySelector("[data-generic-held]")?.textContent).toBe(t("channel.nickTaken"));
    act(() => held.click());
    expect(held.getAttribute("aria-pressed")).toBe("false");
    expect(pill().textContent?.trim()).toBe("Mina");
    expect(host.querySelector('[data-generic="g2"]')!.querySelector("[data-generic-held]")).toBeNull();
    const [card] = takePicks("ch-generic-held");
    expect(card!.body.role).toBeUndefined();
    expect(card!.body.nick).toBe("Mina");
  } finally {
    dropPicks("ch-generic-held");
    restoreRO();
  }
});

test("generic cards are no cards of the hand: put on a kind's card as it is named, sent as its role with the kind and model", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-generic",
      [
        { id: "g1", name: "Writer", agent: "" as Role["agent"], agentName: "Yuki", color: "#2d7ad8" },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([{ name: "Yuki", builtin: true, reserved: "Writer" }, { name: "Mina", builtin: true }]),
    );
    const labels = () => [...host.querySelectorAll<HTMLButtonElement>("[data-card-pick]")].map((b) => b.getAttribute("aria-label"));
    expect(labels().some((l) => l?.endsWith("Writer"))).toBe(false);
    const kind = cardOf("Claude");
    act(() => kind.click());
    const pill = () => kind.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
    expect(pill().textContent?.trim()).toBe("Mina");
    act(() => pill().click());
    const generic = host.querySelector<HTMLButtonElement>('[data-generic="g1"]')!;
    expect(generic.textContent).toContain("Writer");
    act(() => generic.click());
    expect(generic.getAttribute("aria-pressed")).toBe("true");
    // Its reserved name the card's title and name, its label under it.
    const writer = host.querySelector('[data-card-pick][aria-label="Yuki · Writer"]')!;
    expect(writer).not.toBeNull();
    expect(writer.parentElement!.querySelector("[data-card-label]")?.textContent).toBe("Writer");
    expect(pill().textContent?.trim()).toBe("Yuki");
    const [card] = takePicks("ch-generic");
    expect(card!.body).toEqual(expect.objectContaining({ agent: "claude", role: "g1", nick: "Yuki", color: "#2d7ad8" }));
  } finally {
    dropPicks("ch-generic");
    restoreRO();
  }
});

test("a card's effort: its own (a role's), else the level last picked for its model", async () => {
  const restoreRO = stubRO(960);
  try {
    const choices = { models: [{ value: "opus", name: "Opus", default: true, efforts: ["low", "high"] }], efforts: ["low", "high"] };
    queryClient.setQueryData(["agent-choices", "claude", ""], choices);
    vi.spyOn(api, "agentChoices").mockResolvedValue(choices as never);
    localStorage.setItem("ir:effort:opus", "high");
    await drawHand("ch-effort", [{ id: "r1", name: "Quick", agent: "claude", model: "opus", effort: "low", persona: "Fast.", used: 30 }], poolOf([]));
    const line = (label: string) => cardOf(label).parentElement!.textContent ?? "";
    expect(line("Quick")).toContain(t("effort.low"));
    expect(line("Quick")).not.toContain(t("effort.high"));
    // The kind's card has none of its own: the one last picked.
    expect(line("Claude")).toContain(t("effort.high"));
    act(() => cardOf("Quick").click());
    expect(takePicks("ch-effort")[0]!.body.effort).toBe("low");
  } finally {
    dropPicks("ch-effort");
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

test("a far node's card whose reserved name its agent holds: 已占用 as the hand shows, that node's names asked", async () => {
  const restoreRO = stubRO(960);
  const asked = vi.spyOn(api, "namePool").mockImplementation(async (node?: string) =>
    node === "n1" ? poolOf([{ name: "Nagi", builtin: true, active: true, reserved: "Naimao" }]) : poolOf([{ name: "Mina", builtin: true }]),
  );
  try {
    dropPicks("ch-far-held");
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], {
      ownName: "Kumo-2",
      apps: [
        { id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 },
        { id: "n1", name: "starfx", type: "iridium", online: true, far: true, shares: ["agy"], usedToday: 0 },
      ],
      logins: [{ app: "n1", id: "agy", name: "Antigravity", online: true, approvedAt: 1, usedToday: 0 }],
      invites: [],
    });
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
    queryClient.setQueryData(["roles", 0], [{ id: "r-local", name: "LocalRole", agent: "claude", used: 30 }]);
    queryClient.setQueryData(["roles", 0, "at", "n1"], [{ id: "r-far", name: "Naimao", agent: "agy", agentName: "Nagi", used: 40 }]);
    queryClient.setQueryData(["roles", 0, "used", "kinds"], {});
    setCarried("list", [{ id: "ch-far-held", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);
    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch-far-held" show />
        </QueryClientProvider>,
      );
    });
    await act(async () => {});
    const far = cardOf("Naimao");
    expect(far).not.toBeNull();
    expect(asked).toHaveBeenCalledWith("n1");
    expect(far.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.held", { name: "Nagi" }));
  } finally {
    dropPicks("ch-far-held");
    restoreRO();
  }
});

test("generic cards of one label: each chip its reserved name, the label after it", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-generic-band",
      [
        { id: "g1", name: "Poppin'Party", agent: "" as Role["agent"], agentName: "Kasumi", persona: "Guitar, vocals." },
        { id: "g2", name: "Poppin'Party", agent: "" as Role["agent"], agentName: "Tae", persona: "Lead guitar." },
        { id: "g3", name: "Roselia", agent: "" as Role["agent"], persona: "Keys." },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([{ name: "Kasumi", builtin: true, reserved: "Poppin'Party" }, { name: "Tae", builtin: true, reserved: "Poppin'Party" }, { name: "Mina", builtin: true }]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    act(() => kind.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!.click());
    const chip = (id: string) => host.querySelector<HTMLButtonElement>(`[data-generic="${id}"]`)!;
    const said = (id: string) => [chip(id).querySelector("[data-generic-name]")?.textContent, chip(id).querySelector("[data-generic-label]")?.textContent ?? ""];
    expect(said("g1")).toEqual(["Kasumi", "Poppin'Party"]);
    expect(said("g2")).toEqual(["Tae", "Poppin'Party"]);
    // None reserved: its label alone.
    expect(said("g3")).toEqual(["Roselia", ""]);
    expect(chip("g1").title).toBe("Kasumi · Poppin'Party");
  } finally {
    dropPicks("ch-generic-band");
    restoreRO();
  }
});
