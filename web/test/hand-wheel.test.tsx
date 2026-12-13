import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import { Hand } from "../src/chat/channel/hand";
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

test("hovering a card after scrolling the fan wheel never resets scrollLeft", async () => {
  const RO = globalThis.ResizeObserver;
  let width = 390;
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

  try {
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    queryClient.setQueryData(["agents"], [
      { agent: "claude", name: "Claude" },
      { agent: "codex", name: "Codex" },
      { agent: "pi", name: "Pi" },
    ]);
    queryClient.setQueryData(["roles", 0], [
      { id: "r1", name: "RoleA", agent: "claude", used: 30 },
      { id: "r2", name: "RoleB", agent: "codex", used: 20 },
      { id: "r3", name: "RoleC", agent: "pi", used: 10 },
    ]);
    setCarried("list", [{ id: "ch1", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);

    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch1" show bottom={80} />
        </QueryClientProvider>,
      );
    });

    const strip = host.querySelector<HTMLDivElement>(".overflow-x-auto")!;
    expect(strip).not.toBeNull();
    const scrollSpy = vi.spyOn(strip, "scrollTo").mockImplementation((opts?: ScrollToOptions | number) => {
      if (typeof opts === "object" && opts && typeof opts.left === "number") strip.scrollLeft = opts.left;
    });

    // Simulate user scrolling right along the wheel, then hovering multiple cards.
    strip.scrollLeft = 220;
    act(() => strip.dispatchEvent(new Event("scroll")));
    scrollSpy.mockClear();

    const cards = host.querySelectorAll<HTMLButtonElement>("[data-card-pick]");
    expect(cards.length).toBeGreaterThanOrEqual(3);
    act(() => {
      cards[1]!.parentElement!.dispatchEvent(new PointerEvent("pointerenter", { bubbles: true }));
    });
    act(() => {
      cards[2]!.parentElement!.dispatchEvent(new PointerEvent("pointerenter", { bubbles: true }));
    });

    expect(scrollSpy).not.toHaveBeenCalled();
    expect(strip.scrollLeft).toBe(220);
  } finally {
    globalThis.ResizeObserver = RO;
  }
});
