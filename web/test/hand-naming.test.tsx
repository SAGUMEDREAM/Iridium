import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { NamePool, Role } from "../src/api/types.gen";
import { choicesQ, HERE } from "../src/chat/choices";
import { HAND_SPLIT_KEY, Hand, type Card } from "../src/chat/channel/hand";
import { drawHandIdentity, handNameCandidates, moreNames } from "../src/chat/channel/handname";
import { HandPickChips } from "../src/chat/channel/handpicks";
import { dropPicks, takePicks, toggle, undeal, usePicks } from "../src/chat/channel/picks";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  localStorage.clear();
  queryClient.clear();
  vi.spyOn(api, "farKindsUsed").mockResolvedValue({});
  vi.spyOn(api, "recentKindsUsed").mockResolvedValue([]);
  vi.spyOn(api, "agentChoices").mockResolvedValue({ models: [], efforts: [] });
  vi.spyOn(api, "namePool").mockResolvedValue(poolOf([]));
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

test("deleting a role from a full hand brings the next role into the hand", async () => {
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
    // Role1 is gone and Role9 entered the 8-card hand.
    const labels = [...host.querySelectorAll<HTMLButtonElement>("[data-card-pick]")].map((b) => b.getAttribute("aria-label"));
    expect(labels).not.toContain("Claude · Role1");
    expect(labels).toContain("Claude · Role9");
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

test("picking a card gives it a free name at once, its title; the name pressed lists the free names in hand, the card not moved", async () => {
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
    // No generic cards to put on it, no other draw (all shown); pressing the name changed nothing.
    expect(host.querySelector("[data-generic]")).toBeNull();
    expect(pill.textContent?.trim()).toBe(nameCards()[0]);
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
    expect(front.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.taken"));
    expect(front.disabled).toBe(true);
    expect(cardOf("Back").parentElement!.querySelector("[data-card-held]")).toBeNull();
    act(() => front.click());
    expect(front.getAttribute("aria-pressed")).toBe("false");
    expect(front.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.taken"));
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
    await vi.waitFor(() => {
      const far = cardOf("Naimao");
      expect(far?.parentElement?.querySelector("[data-card-held]")?.textContent).toBe(t("hand.taken"));
    });
    expect(asked).toHaveBeenCalledWith("n1");
  } finally {
    dropPicks("ch-far-held");
    restoreRO();
  }
});


const GENERIC = "" as Role["agent"];
const pillOf = (card: HTMLButtonElement) => card.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
const rerollOf = (card: HTMLButtonElement) => card.parentElement!.querySelector<HTMLButtonElement>("[data-card-reroll]")!;

test("a picked card: its title the name it starts with, a ↻ key in its colour before it, its kind under it; no pill", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand("ch-pill", [{ id: "r1", name: "Opus", agent: "claude", color: "#c8393e", used: 30 }], poolOf([{ name: "Mina", builtin: true }]));
    const opus = cardOf("Opus");
    expect(opus.parentElement!.querySelector("[data-card-name]")).toBeNull();
    expect(opus.parentElement!.querySelector("[data-card-title]")).toBeNull();
    act(() => opus.click());
    const row = cardOfPicked().parentElement!.querySelector<HTMLElement>("[data-card-title]")!;
    expect(cardOfPicked().parentElement!.querySelector("[data-card-pill]")).toBeNull();
    // The ↻ first, then the name (no chevron), in the title's place.
    expect([...row.children].map((e) => e.hasAttribute("data-card-reroll") ? "reroll" : e.hasAttribute("data-card-name") ? "name" : "?")).toEqual(["reroll", "name"]);
    expect(row.querySelectorAll("svg")).toHaveLength(1);
    expect(pillOf(cardOfPicked()).textContent?.trim()).toBe("Mina");
    expect(pillOf(cardOfPicked()).querySelector("span")!.className).toContain("truncate");
    expect(rerollOf(cardOfPicked()).getAttribute("aria-label")).toBe(t("hand.another"));
    expect(rerollOf(cardOfPicked()).style.backgroundColor).not.toBe("");
    expect(cardOfPicked().getAttribute("aria-label")).toBe("Mina · Opus");
    // The line under the title: its kind.
    expect(cardOfPicked().parentElement!.querySelector("[data-card-kind]")!.textContent).toContain("Claude");
  } finally {
    dropPicks("ch-pill");
    restoreRO();
  }
});

test("a card behind the one named: the hand card's frame; a generic card its folder in one line, no colour code; picked by band and tick, no outline; the bar's picked tab filled, back no grey", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-behind",
      [
        { id: "g1", name: "Guitar", agent: GENERIC, agentName: "Tomori", color: "#77bbdd", folder: "邦多利/MyGO!!!!!" },
        { id: "g2", name: "Keys", agent: GENERIC, agentName: "Soyo", folder: "邦多利/MyGO!!!!!" },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([{ name: "Tomori", builtin: true, reserved: "Guitar" }, { name: "Soyo", builtin: true, reserved: "Keys", active: true }, { name: "Mina", builtin: true }]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    act(() => pillOf(kind).click());
    // The card named: no ring drawn on it.
    expect(cardOfPicked().parentElement!.className).not.toMatch(/(^| )ring-/);
    const tomori = host.querySelector<HTMLButtonElement>('[data-generic="g1"]')!;
    expect(tomori.querySelector("[data-behind-title]")!.textContent).toBe("Tomori");
    const where = tomori.querySelector<HTMLElement>("[data-generic-where]")!;
    expect(where.textContent).toBe("邦多利 / MyGO!!!!!");
    expect(where.className).toContain("truncate");
    expect(tomori.textContent).not.toMatch(/#[0-9a-f]{3,8}/i);
    expect(tomori.textContent).not.toContain(t("role.generic"));
    // Held: 已占用 on the next line, the card faint and not put on.
    const soyo = host.querySelector<HTMLButtonElement>('[data-generic="g2"]')!;
    expect(soyo.disabled).toBe(true);
    expect(soyo.querySelector("[data-generic-where]")!.textContent).toBe("邦多利 / MyGO!!!!!");
    expect(soyo.querySelector("[data-generic-held]")!.textContent).toBe(t("hand.taken"));
    // The hand card's frame, its title's place: the same classes.
    const title = cardOfPicked().parentElement!.querySelector<HTMLElement>("[data-card-title]")!;
    for (const c of ["mt-2.5", "text-[17px]", "leading-5.5"]) {
      expect(title.className).toContain(c);
      expect(tomori.querySelector("[data-behind-title]")!.className).toContain(c);
    }
    // Put on: picked by its band and tick, no outline, no 当前.
    act(() => tomori.click());
    act(() => pillOf(cardOfPicked()).click());
    const on = host.querySelector<HTMLButtonElement>('[data-generic="g1"]')!;
    expect(on.getAttribute("aria-pressed")).toBe("true");
    expect(on.className).not.toMatch(/(^| )ring-/);
    expect(on.textContent).toBe("Tomori邦多利 / MyGO!!!!!");
    // The bar: the picked tab filled ink, no outline; back paper as the rest, no grey.
    const tab = host.querySelector<HTMLButtonElement>('[data-name-tab=""]')!;
    expect(tab.getAttribute("aria-pressed")).toBe("true");
    expect(tab.className).toContain("bg-ink");
    expect(tab.className).not.toMatch(/border-ink\/|(^| )ring-/);
    const back = host.querySelector<HTMLButtonElement>("[data-name-back]")!;
    expect(back.className).not.toContain("bg-fill");
    expect(back.className).toContain("bg-paper");
  } finally {
    dropPicks("ch-behind");
    restoreRO();
  }
});

test("↻ puts a random generic card with an identity on at once, nothing opened; the name opens the panel, the identity kept", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-reroll",
      [
        { id: "g1", name: "Writer", agent: GENERIC, agentName: "Yuki", color: "#2d7ad8" },
        { id: "g2", name: "Editor", agent: GENERIC, agentName: "Kuro", color: "#1f9d55" },
        { id: "g3", name: "Plain", agent: GENERIC, persona: "No identity." },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([{ name: "Yuki", builtin: true, reserved: "Writer" }, { name: "Kuro", builtin: true, reserved: "Editor" }, { name: "Mina", builtin: true }]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    expect(pillOf(kind).textContent?.trim()).toBe("Mina");
    act(() => rerollOf(kind).click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    let [card] = takePicksKeep("ch-reroll");
    expect(["g1", "g2"]).toContain(card!.body.role);
    const first = card!.body.role;
    expect(card!.body.nick).toBe(first === "g1" ? "Yuki" : "Kuro");
    expect(card!.body.color).toBe(first === "g1" ? "#2d7ad8" : "#1f9d55");
    expect(pillOf(cardOfPicked()).textContent?.trim()).toBe(card!.body.nick);
    // Again: the other one.
    act(() => rerollOf(cardOfPicked()).click());
    [card] = takePicksKeep("ch-reroll");
    expect(card!.body.role).toBe(first === "g1" ? "g2" : "g1");
    // The name: the panel, the identity as it was.
    const before = JSON.stringify(takePicksKeep("ch-reroll"));
    act(() => pillOf(cardOfPicked()).click());
    expect(host.querySelector("[data-hand-name-bar]")).not.toBeNull();
    expect(JSON.stringify(takePicksKeep("ch-reroll"))).toBe(before);
    // 随机 first and pressed: the generic cards (the one on first, ticked) and the free names.
    expect(host.querySelector('[data-name-tab=""]')!.getAttribute("aria-pressed")).toBe("true");
    const shown = [...host.querySelectorAll<HTMLButtonElement>("[data-generic]")];
    expect(shown[0]!.getAttribute("data-generic")).toBe(card!.body.role);
    expect(shown[0]!.getAttribute("aria-pressed")).toBe("true");
    // A generic card with no reserved name is no identity: not drawn under 随机.
    expect(new Set(shown.map((b) => b.getAttribute("data-generic")))).toEqual(new Set(["g1", "g2"]));
    expect(nameCards()).toEqual(["Mina"]);
    // A name taken: the generic card off.
    act(() => host.querySelector<HTMLButtonElement>('[data-name-card="Mina"]')!.click());
    [card] = takePicksKeep("ch-reroll");
    expect(card!.body.role).toBeUndefined();
    expect(card!.body.nick).toBe("Mina");
  } finally {
    dropPicks("ch-reroll");
    restoreRO();
  }
});

/** The cards picked in ch, left picked (without marking the hand as dealt). */
function takePicksKeep(ch: string) {
  const out = takePicks(ch);
  undeal(ch);
  for (const c of out) toggle(ch, c);
  return out;
}
/** The card picked (its pick key pressed). */
const cardOfPicked = () => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-pressed="true"]')!;

test("↻ with no generic card: a free name and a free colour from the pool, also on a bound card with its own reserved name", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-reroll-pool",
      [{ id: "r1", name: "Front", agent: "claude", agentName: "Aki", color: "#c8393e", persona: "Builds pages.", used: 30 }],
      poolOf([{ name: "Aki", builtin: true, reserved: "Front" }, { name: "Mina", builtin: true }, { name: "Yuki", builtin: true }]),
    );
    const front = cardOf("Front");
    act(() => front.click());
    expect(pillOf(front).textContent?.trim()).toBe("Aki");
    act(() => rerollOf(front).click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const [card] = takePicksKeep("ch-reroll-pool");
    expect(["Mina", "Yuki"]).toContain(card!.body.nick);
    expect(card!.body.role).toBe("r1");
    expect(card!.body.color).toBeTruthy();
    expect(card!.body.color).not.toBe("#c8393e");
    // Titled the name drawn, its kind under it.
    expect(cardOfPicked().getAttribute("aria-label")).toBe(`${card!.body.nick} · Front`);
    expect(cardOfPicked().parentElement!.querySelector("[data-card-kind]")!.textContent).toContain("Claude");
    expect(pillOf(cardOfPicked()).textContent?.trim()).toBe(card!.body.nick);
  } finally {
    dropPicks("ch-reroll-pool");
    restoreRO();
  }
});

test("a bound role card with a generic card put on: sent with its agent, model, effort, preset and key, role the generic card", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-bound-generic",
      [
        { id: "g1", name: "Writer", agent: GENERIC, agentName: "Yuki", avatar: "/g1.png" },
        { id: "r1", name: "Quick", agent: "claude", agentName: "Aki", model: "haiku", effort: "low", attach: "claude.ultracode", persona: "Fast.", used: 30 },
      ],
      poolOf([{ name: "Yuki", builtin: true, reserved: "Writer" }, { name: "Aki", builtin: true, reserved: "Quick" }]),
    );
    const quick = cardOf("Quick");
    act(() => quick.click());
    act(() => rerollOf(quick).click());
    const [card] = takePicksKeep("ch-bound-generic");
    expect(card!.body).toEqual(expect.objectContaining({ agent: "claude", model: "haiku", effort: "low", attach: "claude.ultracode", role: "g1", nick: "Yuki" }));
    expect(cardOfPicked().getAttribute("aria-label")).toBe("Yuki · Writer");
    // Put on from the panel too: the same; a pool name back, the role's own again.
    act(() => pillOf(cardOfPicked()).click());
    act(() => host.querySelector<HTMLButtonElement>('[data-name-card="Aki"]')!.click());
    const [back] = takePicksKeep("ch-bound-generic");
    expect(back!.body.role).toBe("r1");
    expect(back!.body.agent).toBeUndefined();
    expect(back!.body.nick).toBe("Aki");
    expect(cardOfPicked().getAttribute("aria-label")).toBe("Aki · Quick");
  } finally {
    dropPicks("ch-bound-generic");
    restoreRO();
  }
});

test("the naming panel's tabs: 随机, the folders, 未分组; a folder its cards in hand, its subfolders in the bar, up again; one held 已占用", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-folders",
      [
        { id: "g1", name: "Poppin'Party", agent: GENERIC, agentName: "Kasumi", folder: "BanG Dream/Poppin'Party" },
        { id: "g2", name: "Poppin'Party", agent: GENERIC, agentName: "Tae", folder: "BanG Dream/Poppin'Party" },
        { id: "g3", name: "Roselia", agent: GENERIC, agentName: "Yukina", folder: "BanG Dream" },
        { id: "g4", name: "Loose", agent: GENERIC, agentName: "Nagi" },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([
        { name: "Kasumi", builtin: true, reserved: "Poppin'Party" },
        { name: "Tae", builtin: true, reserved: "Poppin'Party", active: true },
        { name: "Yukina", builtin: true, reserved: "Roselia" },
        { name: "Nagi", builtin: true, reserved: "Loose" },
        { name: "Mina", builtin: true },
      ]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    act(() => pillOf(kind).click());
    const tabs = () => [...host.querySelectorAll<HTMLButtonElement>("[data-name-tab]")].map((b) => b.textContent);
    const inHand = () => [...host.querySelectorAll<HTMLButtonElement>("[data-generic]")].map((b) => b.getAttribute("data-generic"));
    expect(tabs()).toEqual([t("hand.random"), "BanG Dream", t("role.folderUngrouped")]);
    act(() => host.querySelector<HTMLButtonElement>('[data-name-tab="BanG Dream"]')!.click());
    expect(inHand()).toEqual(["g1", "g2", "g3"]);
    expect(nameCards()).toEqual([]);
    expect(tabs()).toEqual(["BanG Dream", "Poppin'Party"]);
    expect(host.querySelector("[data-name-up]")).not.toBeNull();
    act(() => host.querySelector<HTMLButtonElement>(`[data-name-tab="BanG Dream/Poppin'Party"]`)!.click());
    expect(inHand()).toEqual(["g1", "g2"]);
    const tae = host.querySelector<HTMLButtonElement>('[data-generic="g2"]')!;
    expect(tae.disabled).toBe(true);
    expect(tae.querySelector("[data-generic-held]")?.textContent).toBe(t("hand.taken"));
    act(() => host.querySelector<HTMLButtonElement>("[data-name-up]")!.click());
    expect(inHand()).toEqual(["g1", "g2", "g3"]);
    act(() => host.querySelector<HTMLButtonElement>("[data-name-up]")!.click());
    expect(tabs()[0]).toBe(t("hand.random"));
    act(() => host.querySelector<HTMLButtonElement>('[data-name-tab="-"]')!.click());
    expect(inHand()).toEqual(["g4"]);
    // A card pressed: put on, the panel closed.
    act(() => host.querySelector<HTMLButtonElement>('[data-generic="g4"]')!.click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const [card] = takePicksKeep("ch-folders");
    expect(card!.body).toEqual(expect.objectContaining({ agent: "claude", role: "g4", nick: "Nagi" }));
  } finally {
    dropPicks("ch-folders");
    restoreRO();
  }
});

test("clicking a hand card opens two independent scrollable panes and split bottom bars while keeping left picking live", async () => {
  const restoreRO = stubRO(1024);
  try {
    const decors: Role[] = Array.from({ length: 8 }, (_, i) => ({
      id: `d${i + 1}`,
      kind: "decor" as const,
      name: "",
      agent: "" as Role["agent"],
      agentName: `Idol${i + 1}`,
      color: "#e22b30",
      folder: "765PRO",
    }));
    const roleCard: Role = { id: "r1", name: "Supervisor", agent: "claude", model: "opus", color: "#014b13", persona: "review" };
    await drawHand(
      "ch-stage",
      [roleCard, ...decors],
      poolOf([
        { name: "Mina", builtin: true },
        { name: "Yuki", builtin: true },
      ]),
      [{ agent: "claude", name: "Claude" }, { agent: "codex", name: "Codex" }],
    );

    // Initially full fan mode: no right strip or split bars yet.
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("fan");
    expect(host.querySelector("[data-hand-right-strip]")).toBeNull();
    expect(host.querySelector("[data-hand-split-bars]")).toBeNull();
    expect(host.querySelectorAll("[data-decor-card]").length).toBe(0);

    // Click the role card -> enters split stage with two independent strips and two split bottom bars.
    const roleBtn = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude · Supervisor"]')!;
    act(() => roleBtn.click());
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("stage");
    const leftStrip = host.querySelector<HTMLElement>("[data-hand-left-strip]")!;
    const rightStrip = host.querySelector<HTMLElement>("[data-hand-right-strip]")!;
    expect(leftStrip).not.toBeNull();
    expect(rightStrip).not.toBeNull();
    expect(host.querySelector("[data-stage-divider]")).not.toBeNull();
    expect(host.querySelector('[data-stage-left="role:r1"][data-stage-target]')).not.toBeNull();

    // Unselected left cards (e.g. Codex) remain in the left strip so the user can keep browsing & picking.
    expect(leftStrip.querySelector('[data-card-pick][aria-label="Codex"]')).not.toBeNull();
    // Decor cards live exclusively in the independent right strip.
    expect(leftStrip.querySelectorAll("[data-decor-card]").length).toBe(0);
    const firstBatch = [...rightStrip.querySelectorAll<HTMLButtonElement>("[data-decor-card]")];
    expect(firstBatch.length).toBe(6);

    // Split bottom selector bar: left has drill bar (agent/server chips), right has decor bar (Random / folder / Shuffle), united by one continuous draggable separator and no edge fade masks.
    expect(host.querySelector("[data-hand-split-bars]")).not.toBeNull();
    expect(host.querySelector("[data-split-bar-divider]")).toBeNull();
    const divider = host.querySelector<HTMLElement>('[data-stage-divider][role="separator"]')!;
    expect(divider).not.toBeNull();
    expect(divider.getAttribute("aria-orientation")).toBe("vertical");
    expect(leftStrip.style.maskImage).toBe("");
    expect(rightStrip.style.maskImage).toBe("");
    expect(host.querySelector("[data-hand-left-bar] [data-hand-drill]")).not.toBeNull();
    expect(host.querySelector("[data-hand-right-bar] [data-hand-decor-bar]")).not.toBeNull();
    expect(host.querySelector("[data-decor-back]")).toBeNull();

    // Independent wheel scrolling (both vertical deltaY and horizontal trackpad deltaX) on right
    // strip does not move left strip, and vice versa.
    Object.defineProperty(leftStrip, "scrollWidth", { configurable: true, value: 900 });
    Object.defineProperty(leftStrip, "clientWidth", { configurable: true, value: 512 });
    Object.defineProperty(rightStrip, "scrollWidth", { configurable: true, value: 960 });
    Object.defineProperty(rightStrip, "clientWidth", { configurable: true, value: 512 });
    act(() => {
      rightStrip.dispatchEvent(new WheelEvent("wheel", { deltaY: 120, cancelable: true }));
    });
    expect(rightStrip.scrollLeft).toBe(120);
    expect(leftStrip.scrollLeft).toBe(0);
    act(() => {
      rightStrip.dispatchEvent(new WheelEvent("wheel", { deltaX: 60, deltaY: -10, cancelable: true }));
    });
    expect(rightStrip.scrollLeft).toBe(180);
    expect(leftStrip.scrollLeft).toBe(0);
    act(() => {
      leftStrip.dispatchEvent(new WheelEvent("wheel", { deltaX: 90, cancelable: true }));
    });
    expect(leftStrip.scrollLeft).toBe(90);
    expect(rightStrip.scrollLeft).toBe(180);
    act(() => {
      leftStrip.dispatchEvent(new WheelEvent("wheel", { deltaY: 30, cancelable: true }));
    });
    expect(leftStrip.scrollLeft).toBe(120);
    expect(rightStrip.scrollLeft).toBe(180);

    // Click a decor card on the right -> overlays decor appearance while preserving role:r1.
    const chosenId = firstBatch[0]!.getAttribute("data-decor-card")!;
    act(() => firstBatch[0]!.click());
    const [dressed] = takePicksKeep("ch-stage");
    expect(dressed!.body.role).toBe("r1");
    expect(dressed!.body.decor).toBe(chosenId);
    expect(dressed!.body.color).toBe("#e22b30");

    // Click the same decor card again -> removes decor and restores role's default color.
    act(() => rightStrip.querySelector<HTMLButtonElement>(`[data-decor-card="${chosenId}"]`)!.click());
    const [undressed] = takePicksKeep("ch-stage");
    expect(undressed!.body.role).toBe("r1");
    expect(undressed!.body.decor).toBeUndefined();
    expect(undressed!.body.color).toBe("#014b13");

    // Shuffle button deals another batch on the right; left drill bar stays interactive without closing stage.
    expect(host.querySelector("[data-decor-more]")).not.toBeNull();
    act(() => host.querySelector<HTMLButtonElement>("[data-decor-more]")!.click());
    expect(rightStrip.querySelectorAll("[data-decor-card]").length).toBe(6);

    // Clicking an unselected card in the left pane picks it in 1 -> 2 order (role:r1 stays at slot 0,
    // kind:codex inserts cleanly at slot 1 behind it and becomes the active decor target).
    const leftOrder = () => [...leftStrip.querySelectorAll<HTMLElement>("[data-stage-left]")].map((el) => el.getAttribute("data-stage-left"));
    act(() => leftStrip.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Codex"]')!.click());
    expect(takePicksKeep("ch-stage")).toHaveLength(2);
    expect(leftOrder().slice(0, 2)).toEqual(["role:r1", "kind:codex"]);
    expect(host.querySelector('[data-stage-left="kind:codex"][data-stage-target]')).not.toBeNull();

    // Clicking another picked card (role:r1 at slot 0) focuses it WITHOUT swapping or moving cards (kumo #95).
    act(() => leftStrip.querySelector<HTMLButtonElement>('[data-stage-left="role:r1"] [data-card-pick]')!.click());
    expect(leftOrder().slice(0, 2)).toEqual(["role:r1", "kind:codex"]);
    expect(host.querySelector('[data-stage-left="role:r1"][data-stage-target]')).not.toBeNull();

    // Switching left drill bar to an agent keeps the split stage open.
    const drillAgentBtn = host.querySelector<HTMLButtonElement>('[data-hand-left-bar] [data-drill-agent="claude"]');
    if (drillAgentBtn) {
      act(() => drillAgentBtn.click());
      expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("stage");
    }

    // Unpicking role:r1 leaves order unchanged (no swap on unpick); unpicking kind:codex returns to full fan.
    act(() => leftStrip.querySelector<HTMLButtonElement>('[data-stage-left="role:r1"] [data-card-pick]')!.click());
    expect(takePicksKeep("ch-stage")).toHaveLength(1);
    act(() => leftStrip.querySelector<HTMLButtonElement>('[data-stage-left="kind:codex"] [data-card-pick]')!.click());
    expect(takePicksKeep("ch-stage")).toHaveLength(0);
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("fan");
  } finally {
    dropPicks("ch-stage");
    restoreRO();
  }
});

test("unnamed picked card always carries a fixed model without inline model picker and preserves model under decor (58d69d60, #110)", async () => {
  const restoreRO = stubRO(960);
  try {
    const claudeChoices = {
      efforts: ["low", "high"],
      models: [
        { value: "opus", name: "Claude Opus", default: true },
        { value: "sonnet", name: "Claude Sonnet" },
      ],
    };
    vi.spyOn(api, "agentChoices").mockResolvedValue(claudeChoices);
    queryClient.setQueryData(choicesQ("claude", HERE).queryKey, claudeChoices);
    const decor: Role = { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30" };
    // Empty name pool so the picked card starts with no lockedNick.
    await drawHand("ch-unnamed-model", [decor], poolOf([]), [{ agent: "claude", name: "Claude" }]);

    // Click recommended Claude card -> immediately enters decor stage with fixed default model "opus" (no model picker!).
    const claudeCard = host.querySelector<HTMLButtonElement>("[data-card-pick]")!;
    act(() => claudeCard.click());
    expect(host.querySelector("[data-hand-model-bar]")).toBeNull();
    expect(host.querySelector("[data-model-card]")).toBeNull();
    expect(host.textContent).not.toContain("选模型");

    // Automatically enters decor stage, shows "Claude Opus" on its runs line, keeps [data-card-name]
    // trigger even with empty pool, and applying decor preserves model: "opus".
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("stage");
    expect(host.querySelector("[data-card-name]")).not.toBeNull();
    expect(host.textContent).toContain("Claude Opus");
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d1"]')!.click());
    const [picked] = takePicksKeep("ch-unnamed-model");
    expect(picked!.body).toEqual(expect.objectContaining({ agent: "claude", model: "opus", decor: "d1", nick: "Haruka", color: "#e22b30" }));
  } finally {
    dropPicks("ch-unnamed-model");
    restoreRO();
  }
});

test("picking a card with zero decor cards still swaps the picked card to the left front", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-swap-nodecor",
      [],
      poolOf([{ name: "Mina", builtin: true }, { name: "Yuki", builtin: true }]),
      [
        { agent: "claude", name: "Claude" },
        { agent: "codex", name: "Codex" },
        { agent: "pi", name: "pi" },
      ],
    );
    const picks = () => [...host.querySelectorAll<HTMLButtonElement>("[data-card-pick]")];
    expect(picks().map((b) => b.getAttribute("aria-label"))).toEqual(["Claude", "Codex", "pi"]);

    // Click the 3rd card (pi) -> stays in fan mode (no decor cards), swaps pi smoothly to slot 0.
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="pi"]')!.click());
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("fan");
    expect(picks()[0]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[1]!.getAttribute("aria-label")).toBe("Claude");
    expect(picks()[2]!.getAttribute("aria-label")).toBe("Codex");

    // Click Codex (now slot 2) -> swaps Codex smoothly into slot 1 behind pi, keeping slot 0 steady.
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Codex"]')!.click());
    expect(picks()[0]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[1]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[2]!.getAttribute("aria-label")).toBe("Claude");

    // Unpicking does NOT swap or reshuffle cards: cards stay in their current stable order (kumo #95).
    act(() => picks()[1]!.click());
    expect(picks()[0]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[1]!.getAttribute("aria-label")).toBe("Codex");
    expect(picks()[2]!.getAttribute("aria-label")).toBe("Claude");
    act(() => picks()[0]!.click());
    expect(picks().map((b) => b.getAttribute("aria-label"))).toEqual(["pi", "Codex", "Claude"]);
  } finally {
    dropPicks("ch-swap-nodecor");
    restoreRO();
  }
});

test("drilling into detailed agent model selection and picking a model still shows right decor cards (#117)", async () => {
  const restoreRO = stubRO(1024);
  try {
    const codexChoices = {
      efforts: ["low", "high"],
      models: [
        { value: "gpt-6.3-astra", name: "GPT-6.3-Astra", default: true },
        { value: "gpt-6.2-sol", name: "GPT-6.2-Sol" },
      ],
    };
    vi.spyOn(api, "agentChoices").mockResolvedValue(codexChoices);
    queryClient.setQueryData(choicesQ("codex", HERE).queryKey, codexChoices);
    const decors: Role[] = [
      { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30", folder: "765PRO" },
      { id: "d2", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Chihaya", color: "#2743d2", folder: "765PRO" },
    ];
    await drawHand("ch-drill-decor", decors, poolOf([{ name: "Ryoichi", builtin: true }]), [{ agent: "codex", name: "Codex" }]);

    // Drill down to Codex's detailed model cards BEFORE picking anything.
    act(() => host.querySelector<HTMLButtonElement>('[data-drill-agent="codex"]')!.click());
    expect(host.querySelector("[data-hand-drill]")?.getAttribute("data-hand-drill")).toBe("agent");
    // Pick GPT-6.2-Sol directly from the detailed model list -> right decor pane opens immediately.
    const solBtn = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="GPT-6.2-Sol"]')!;
    expect(solBtn).not.toBeNull();
    act(() => solBtn.click());
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("stage");
    expect(host.querySelectorAll("[data-hand-right-strip] [data-decor-card]").length).toBe(2);
    // Apply decor card d2 onto GPT-6.2-Sol -> preserves model gpt-6.2-sol!
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d2"]')!.click());
    const [picked] = takePicksKeep("ch-drill-decor");
    expect(picked!.body).toEqual(expect.objectContaining({ agent: "codex", model: "gpt-6.2-sol", decor: "d2", nick: "Chihaya", color: "#2743d2" }));
  } finally {
    dropPicks("ch-drill-decor");
    restoreRO();
  }
});

test("unified split divider drags both card strip and bottom bar together, resets on double-click, and persists in localStorage (#144)", async () => {
  const restoreRO = stubRO(1000);
  try {
    const decors: Role[] = [
      { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30" },
      { id: "d2", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Chihaya", color: "#2743d2" },
    ];
    await drawHand("ch-split-drag", decors, poolOf([{ name: "Mina", builtin: true }]), [{ agent: "claude", name: "Claude" }]);
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude"]')!.click());

    const divider = host.querySelector<HTMLElement>('[data-stage-divider][role="separator"]')!;
    const leftStrip = host.querySelector<HTMLElement>("[data-hand-left-strip]")!;
    const leftBar = host.querySelector<HTMLElement>("[data-hand-left-bar]")!;
    expect(leftStrip.style.width).toBe("500px");
    expect(leftBar.style.width).toBe("500px");

    // Drag divider right by +120px -> both left card strip and left bottom bar move in lockstep and persist.
    act(() => {
      divider.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true, cancelable: true, clientX: 500, button: 0 }));
    });
    act(() => {
      divider.dispatchEvent(new MouseEvent("pointermove", { bubbles: true, cancelable: true, clientX: 620 }));
    });
    expect(leftStrip.style.width).toBe("620px");
    expect(leftBar.style.width).toBe("620px");
    act(() => {
      divider.dispatchEvent(new MouseEvent("pointerup", { bubbles: true, cancelable: true, clientX: 620 }));
    });
    expect(Number(localStorage.getItem(HAND_SPLIT_KEY[0]))).toBeCloseTo(0.62, 3);

    // Arrow key nudges split width and persists; double-click resets to 50/50.
    act(() => {
      divider.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true, cancelable: true }));
    });
    expect(leftStrip.style.width).toBe("604px");
    expect(Number(localStorage.getItem(HAND_SPLIT_KEY[0]))).toBeCloseTo(0.604, 3);

    act(() => {
      divider.dispatchEvent(new MouseEvent("dblclick", { bubbles: true, cancelable: true }));
    });
    expect(leftStrip.style.width).toBe("500px");
    expect(leftBar.style.width).toBe("500px");
    expect(Number(localStorage.getItem(HAND_SPLIT_KEY[0]))).toBeCloseTo(0.5, 3);

    // Pre-saved ratio is restored on next fresh mount.
    localStorage.setItem(HAND_SPLIT_KEY[0], "0.6500");
    act(() => root.unmount());
    root = createRoot(host);
    await drawHand("ch-split-drag-2", decors, poolOf([{ name: "Mina", builtin: true }]), [{ agent: "claude", name: "Claude" }]);
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude"]')!.click());
    expect(host.querySelector<HTMLElement>("[data-hand-left-strip]")!.style.width).toBe("650px");
    expect(host.querySelector<HTMLElement>("[data-hand-left-bar]")!.style.width).toBe("650px");
  } finally {
    dropPicks("ch-split-drag");
    dropPicks("ch-split-drag-2");
    restoreRO();
  }
});

test("empty-pool picked card keeps explicit color and never renders 换名称 in card title or chip (#216)", async () => {
  const restoreRO = stubRO(960);
  const ch = "ch-empty-pool-copy";
  try {
    await drawHand(ch, [], poolOf([]), [{ agent: "codex", name: "Codex" }]);
    act(() => host.querySelector<HTMLButtonElement>("[data-card-pick]")!.click());
    const [picked] = takePicksKeep(ch);
    expect(picked!.body.color).toBeTruthy();
    expect(host.querySelector("[data-card-name]")?.textContent?.trim()).toBe("Codex");
    expect(host.textContent).not.toContain(t("hand.pickName"));

    // HandPickChips also avoids rendering "Codex → 换名称" when nick is empty.
    const chipHost = document.createElement("div");
    document.body.appendChild(chipHost);
    const chipRoot = createRoot(chipHost);
    try {
      await act(async () => {
        chipRoot.render(<HandPickChips channel={ch} cards={[picked!]} />);
      });
      expect(chipHost.textContent).not.toContain(t("hand.pickName"));
      expect(chipHost.textContent).not.toContain("→");
      expect(chipHost.querySelector("[data-hand-chip-name]")?.textContent).toBe("Codex");
    } finally {
      act(() => chipRoot.unmount());
      chipHost.remove();
    }
  } finally {
    dropPicks(ch);
    restoreRO();
  }
});

test("one-way far node whose namePool fails falls back to local pool when drawing identity (#216)", async () => {
  const restoreRO = stubRO(960);
  const ch = "ch-oneway-far-pool";
  vi.spyOn(api, "namePool").mockImplementation(async (node?: string) => {
    if (node === "n-oneway") throw new Error("no such node");
    return poolOf([{ name: "Airi", builtin: true }]);
  });
  try {
    dropPicks(ch);
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], {
      ownName: "Kumo-2",
      apps: [
        { id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 },
        { id: "n-oneway", name: "codex-a", type: "iridium", online: true, far: true, shares: ["codex"], usedToday: 0 },
      ],
      logins: [{ app: "n-oneway", id: "codex", name: "Codex", online: true, approvedAt: 1, usedToday: 0 }],
      invites: [],
    });
    queryClient.setQueryData(["roles", 0], []);
    queryClient.setQueryData(["roles", 0, "at", "n-oneway"], []);
    queryClient.setQueryData(["agents"], []);
    queryClient.setQueryData(["roles", 0, "used", "kinds"], {});
    queryClient.setQueryData(["roles", 0, "recent"], []);
    queryClient.setQueryData(["namepool", ""], poolOf([{ name: "Airi", builtin: true }]));
    setCarried("list", [{ id: ch, title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "codex", status: "idle", hosted: false, live: false, channel: true } as never]);
    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel={ch} show />
        </QueryClientProvider>,
      );
    });
    await vi.waitFor(() => {
      expect(host.querySelector<HTMLButtonElement>("[data-card-pick]")).not.toBeNull();
    });
    act(() => host.querySelector<HTMLButtonElement>("[data-card-pick]")!.click());
    const [picked] = takePicksKeep(ch);
    expect(picked!.body.nick).toBe("Airi");
    expect(picked!.body.color).toBeTruthy();
    expect(host.querySelector("[data-card-name]")?.textContent?.trim()).toBe("Airi");
  } finally {
    dropPicks(ch);
    restoreRO();
  }
});

test("clicking 随机 while already on 随机 reshuffles the right decor deck (#267)", async () => {
  const restoreRO = stubRO(1024);
  const ch = "ch-random-reshuffle";
  try {
    const decors: Role[] = Array.from({ length: 10 }, (_, i) => ({
      id: `d${i + 1}`,
      kind: "decor" as const,
      name: "",
      agent: "" as Role["agent"],
      agentName: `Idol${i + 1}`,
      color: "#e22b30",
    }));
    await drawHand(ch, decors, poolOf([{ name: "Mina", builtin: true }]), [{ agent: "claude", name: "Claude" }]);
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude"]')!.click());

    const visibleIds = () => [...host.querySelectorAll<HTMLElement>("[data-hand-right-strip] [data-decor-card]")].map((el) => el.getAttribute("data-decor-card"));
    const first = visibleIds();
    expect(first).toHaveLength(6);

    const randomBtn = host.querySelector<HTMLButtonElement>('[data-hand-decor-bar] [data-decor-tab=""]')!;
    expect(randomBtn).not.toBeNull();
    act(() => randomBtn.click());
    const second = visibleIds();
    expect(second).toHaveLength(6);
    expect(second).not.toEqual(first);
  } finally {
    dropPicks(ch);
    restoreRO();
  }
});
