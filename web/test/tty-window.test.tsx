// A human shell drops out of the list on exit. Its screen lives in the
// mounted terminal until the viewer leaves, whichever notification arrives first.
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { beforeAll, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { App, Me, Term } from "../src/api/types.gen";
import { t } from "../src/i18n";
import * as ttyOpen from "../src/tty/open";
import { hideTerm, pickTerm } from "../src/tty/open";
import TermWindow from "../src/tty/frame";

let mockMe: Partial<Me> | undefined;
let mockApps: { apps: App[] } | undefined;

vi.mock("../src/data", async (original) => ({
  ...(await original<typeof import("../src/data")>()),
  useMachines: () => [],
  useMe: () => ({ data: mockMe }),
  useApps: () => ({ data: mockApps }),
}));

vi.mock("@xterm/xterm", () => ({
  Terminal: class {
    parser = new Proxy({}, { get: () => () => {} });
    options = {};
    screen = document.createElement("pre");
    open(el: HTMLElement) { el.append(this.screen); }
    write(data: Uint8Array | string) {
      if (typeof data !== "string") this.screen.append(new TextDecoder().decode(data));
    }
    focus() {}
    dispose() { this.screen.remove(); }
    onData() { return { dispose() {} }; }
    onBinary = this.onData;
    onResize = this.onData;
  },
}));

class Socket {
  onmessage?: (e: { data: string | ArrayBuffer }) => void;
  close() {}
}

beforeAll(() => ttyOpen.loadTermWindow());

test.each(["list", "exit"])("the current shell keeps its last screen with %s first", async (first) => {
  const a: Term = { id: "t-0001", cols: 80, rows: 24, started: 1, pinned: true };
  const b = { ...a, id: "t-0002", started: 2 };
  const sockets: Socket[] = [];
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("WebSocket", class extends Socket {
    constructor() { super(); sockets.push(this); }
  });
  const stop = vi.spyOn(api, "termStop").mockResolvedValue({ text: "" });
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  const list = async (terms: Term[]) => {
    await act(async () => {
      queryClient.setQueryData(["terms"], terms);
      root.render(<QueryClientProvider client={queryClient}><TermWindow /></QueryClientProvider>);
    });
  };
  const tab = (id: string) => document.querySelector<HTMLButtonElement>(`[data-tab="${id}"] [role="tab"]`);
  try {
    pickTerm(a);
    await list([a, b]);
    expect(document.body.textContent).not.toContain(t("tty.running"));
    const ws = sockets[0]!;
    if (first === "list") await list([b]);
    await act(async () => {
      ws.onmessage!({ data: new TextEncoder().encode("final output").buffer });
      ws.onmessage!({ data: JSON.stringify({ t: "exit", exit: 7 }) });
    });
    // A late list must not be needed for the dead shell to leave the shared list.
    expect(queryClient.getQueryData(["terms"])).toEqual([b]);
    expect(tab(a.id)?.getAttribute("aria-selected")).toBe("true");
    expect(document.body.textContent).toContain("final output");
    expect(document.body.textContent).toContain(t("tty.code", { code: "7" }));
    await act(async () => {
      if (first === "list") tab(b.id)!.click();
      else (tab(a.id)!.nextElementSibling as HTMLButtonElement).click();
    });
    expect(tab(a.id)).toBeNull();
    expect(tab(b.id)?.getAttribute("aria-selected")).toBe("true");
    expect(document.body.textContent).not.toContain("final output");
    expect(stop).not.toHaveBeenCalled();
  } finally {
    await act(async () => root.unmount());
    hideTerm();
    host.remove();
    queryClient.removeQueries({ queryKey: ["terms"] });
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  }
});

test("terminal header hides Running text and renders a right-side machine dropdown switcher", async () => {
  const a: Term = { id: "t-0010", cols: 80, rows: 24, started: 1, pinned: true };
  mockMe = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, public: false, shell: true, usedToday: 0 };
  mockApps = {
    apps: [
      { id: "host", name: "host", host: true, online: true, usedToday: 0 },
      { id: "peer", name: "studio", type: "iridium", online: true, usedToday: 0, linkGrant: { bash: true } },
      { id: "mac-1", name: "kumodeMac", owner: { id: "o1", name: "kumo" }, online: true, usedToday: 0, computer: { os: "darwin", home: "/Users/kumo", sep: "/", agents: [], shell: true, seenAt: 1 } },
    ],
  };
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("WebSocket", Socket);
  const openAt = vi.spyOn(ttyOpen, "openTermAt").mockResolvedValue();
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  try {
    pickTerm(a);
    await act(async () => {
      queryClient.setQueryData(["terms"], [a]);
      root.render(<QueryClientProvider client={queryClient}><TermWindow /></QueryClientProvider>);
    });
    expect(document.body.textContent).not.toContain(t("tty.running"));
    const switcher = document.querySelector<HTMLButtonElement>(`button[aria-label="${t("browse.switchLocation")}"]`)!;
    expect(switcher).not.toBeNull();
    expect(switcher.textContent).toContain(t("browse.localServer"));
    expect(switcher.textContent).not.toContain(t("browse.location"));
    expect(switcher.textContent).not.toContain("·");

    await act(async () => switcher.click());
    const macOption = [...document.querySelectorAll<HTMLElement>('[role="option"]')].find((el) => el.textContent?.includes("kumodeMac"))!;
    expect(macOption).toBeTruthy();
    expect([...document.querySelectorAll('[role="option"]')].some((el) => el.textContent?.includes("studio"))).toBe(true);
    await act(async () => macOption.click());
    expect(openAt).toHaveBeenCalledWith("mac-1");
  } finally {
    mockMe = undefined;
    mockApps = undefined;
    await act(async () => root.unmount());
    hideTerm();
    host.remove();
    queryClient.removeQueries({ queryKey: ["terms"] });
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  }
});
