import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import type { CUHostInfo, CUInput } from "../src/api/types.gen";
import { CUScreenKey, CUScreenOverlay } from "../src/chat/channel/cuscreen";
import { resetCUScreenMemoryForTest } from "../src/chat/channel/custream";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

function makeClient() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  qc.setQueryData(["me"], { id: "node/kumo", admin: true, bash: true, shell: true });
  qc.setQueryData(["apps"], {
    apps: [
      { id: "otae", name: "otae", type: "iridium", online: true, avatar: "/v1/internal/apps/otae/avatar" },
      { id: "mac-1", name: "kumodeMac", type: "computer", online: true, os: "darwin", caps: ["cu"] },
    ],
    logins: [],
  });
  return qc;
}

describe("CUScreenOverlay redesigned preview, cross-Link, and phone control", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    setCarried("cu:ch-1", null);
    setCarried("cu:otae/ch-far", null);
    resetCUScreenMemoryForTest();
  });

  test("expands in-place with Choose dropdown, no native select/close/middot/dead colors, and PopSurface clipboard", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const qc = makeClient();
    const hosts: CUHostInfo[] = [
      { host: "host@otae", name: "otae", os: "linux", supported: true },
      { host: "kumodeMac@Kumo-2", name: "kumodeMac", os: "darwin", supported: true },
    ];
    qc.setQueryData(["cuHosts"], hosts);

    const streamURLs: string[] = [];
    const inputs: CUInput[] = [];

    vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.includes("/v1/internal/cu/hosts")) return Response.json(hosts);
      if (url.includes("/v1/internal/cu/stream")) {
        streamURLs.push(url);
        return new Response(new ReadableStream({ start() {} }), { status: 200 });
      }
      if (url.includes("/v1/internal/cu/input")) {
        const body = JSON.parse(String(init?.body ?? "{}")) as CUInput;
        inputs.push(body);
        if (body.kind === "copy") return Response.json({ ok: true, text: "remote-clip-value" });
        return Response.json({ ok: true });
      }
      return Response.json({});
    });

    try {
      setCarried("cu:ch-1", { active: true, host: "host@otae", target: "Browser", liveCap: true, seq: 1 });
      await act(async () => {
        root.render(
          <QueryClientProvider client={qc}>
            <div className="relative h-[800px] w-[1000px]">
              <CUScreenKey id="ch-1" />
              <CUScreenOverlay id="ch-1" />
            </div>
          </QueryClientProvider>,
        );
      });

      const aside = host.querySelector("aside");
      expect(aside).not.toBeNull();
      expect(streamURLs.some((u) => u.includes("tier=mini"))).toBe(true);
      // No native <select>, no × close button, no middot separator, no dead Tailwind palette classes.
      expect(aside!.querySelector("select")).toBeNull();
      expect(aside!.querySelector(`button[aria-label="${t("cu.close")}"]`)).toBeNull();
      expect(aside!.textContent).not.toContain("·");
      expect(aside!.innerHTML).not.toMatch(/\b(emerald|rose|amber)-/);
      expect(aside!.querySelector("[title]")).toBeNull();

      // Host selector trigger uses Base UI Select (Choose) with machine avatar.
      const picker = aside!.querySelector<HTMLButtonElement>(`button[aria-label="${t("cu.host")}"]`);
      expect(picker).not.toBeNull();
      expect(picker!.textContent).toContain("otae");

      // Double-click stage expands in-place (no FileWindow).
      const stage = aside!.querySelector<HTMLDivElement>("[data-cu-stage]");
      expect(stage).not.toBeNull();
      await act(async () => {
        stage!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
      });
      expect(document.querySelector("[data-win]")).toBeNull();
      expect(streamURLs.some((u) => u.includes("tier=large"))).toBe(true);

      // Double-click again collapses to mini.
      await act(async () => {
        stage!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
      });
      expect(aside!.className).toContain("right-2.5");

      // Re-expand and enter Control mode -> tier=high.
      await act(async () => {
        stage!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
      });
      const ctrlBtn = [...aside!.querySelectorAll("button")].find((b) => b.textContent?.includes(t("cu.control")));
      expect(ctrlBtn).toBeDefined();
      await act(async () => ctrlBtn!.click());
      expect(streamURLs.some((u) => u.includes("tier=high"))).toBe(true);

      // Clipboard opens in PopSurface portal, reads remote clipboard, and pastes back.
      const clipBtn = aside!.querySelector<HTMLButtonElement>(`button[aria-label="${t("cu.clipboard")}"]`);
      expect(clipBtn).not.toBeNull();
      await act(async () => clipBtn!.click());

      const readBtn = [...document.body.querySelectorAll("button")].find((b) => b.textContent === t("cu.copyRemote"));
      expect(readBtn).toBeDefined();
      await act(async () => readBtn!.click());
      expect(inputs.some((x) => x.kind === "copy")).toBe(true);
      const clipInput = document.body.querySelector<HTMLInputElement>(`input[placeholder="${t("cu.clipboardPlaceholder")}"]`);
      expect(clipInput?.value).toBe("remote-clip-value");

      const pasteBtn = [...document.body.querySelectorAll("button")].find((b) => b.textContent === t("cu.sendPaste"));
      expect(pasteBtn).toBeDefined();
      await act(async () => pasteBtn!.click());
      expect(inputs.some((x) => x.kind === "paste" && x.text === "remote-clip-value")).toBe(true);
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });

  test("shows cross-Link channel key and overlay, preferring matching far node host", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const qc = makeClient();
    const hosts: CUHostInfo[] = [
      { host: "host@Kumo-2", name: "Kumo-2", os: "linux", supported: true, local: true },
      { host: "host@otae", name: "otae", os: "linux", supported: true },
    ];
    qc.setQueryData(["cuHosts"], hosts);

    const streamURLs: string[] = [];
    vi.stubGlobal("fetch", async (input: string | URL | Request) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.includes("/v1/internal/cu/hosts")) return Response.json(hosts);
      if (url.includes("/v1/internal/cu/stream")) {
        streamURLs.push(url);
        return new Response(new ReadableStream({ start() {} }), { status: 200 });
      }
      return Response.json({});
    });

    try {
      await act(async () => {
        root.render(
          <QueryClientProvider client={qc}>
            <div className="relative h-[800px] w-[1000px]">
              <CUScreenKey id="otae/ch-far" />
              <CUScreenOverlay id="otae/ch-far" />
            </div>
          </QueryClientProvider>,
        );
      });

      const key = host.querySelector<HTMLButtonElement>(`button[aria-label="${t("cu.screen")}"]`);
      expect(key).not.toBeNull();
      await act(async () => key!.click());

      const aside = host.querySelector("aside");
      expect(aside).not.toBeNull();
      expect(streamURLs.some((u) => u.includes("computer=host%40otae"))).toBe(true);
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });

  test("phone control mode sits above composer dock, tracks cursor via ref, scrolls by midpoint, and handles IME", async () => {
    const prevMatchMedia = window.matchMedia;
    window.matchMedia = vi.fn().mockImplementation((q: string) => ({
      matches: q.includes("519px") || q.includes("767px"),
      media: q,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      onchange: null,
      dispatchEvent: () => false,
    }));

    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const qc = makeClient();
    const hosts: CUHostInfo[] = [{ host: "host@otae", name: "otae", os: "linux", supported: true }];
    qc.setQueryData(["cuHosts"], hosts);

    const inputs: CUInput[] = [];
    vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.includes("/v1/internal/cu/hosts")) return Response.json(hosts);
      if (url.includes("/v1/internal/cu/stream")) return new Response(new ReadableStream({ start() {} }), { status: 200 });
      if (url.includes("/v1/internal/cu/input")) {
        inputs.push(JSON.parse(String(init?.body ?? "{}")) as CUInput);
        return Response.json({ ok: true });
      }
      return Response.json({});
    });

    const firePtr = (el: Element, type: string, init: Record<string, unknown>) => {
      const Ev = typeof PointerEvent === "function" ? PointerEvent : MouseEvent;
      const ev = new Ev(type, { bubbles: true, cancelable: true, ...init });
      Object.defineProperty(ev, "pointerId", { value: init.pointerId ?? 1 });
      Object.defineProperty(ev, "pointerType", { value: init.pointerType ?? "touch" });
      el.dispatchEvent(ev);
    };

    try {
      setCarried("cu:ch-1", { active: true, host: "host@otae", liveCap: true, seq: 1 });
      await act(async () => {
        root.render(
          <QueryClientProvider client={qc}>
            <div className="relative h-[844px] w-[390px]">
              <CUScreenOverlay id="ch-1" />
            </div>
          </QueryClientProvider>,
        );
      });

      const aside = host.querySelector("aside")!;
      const ctrlBtn = aside.querySelector<HTMLButtonElement>(`button[aria-label="${t("cu.control")}"]`)!;
      await act(async () => ctrlBtn.click());

      // Expanded phone panel must sit above composer dock (z-41) and show single-row touch toolbar.
      expect(aside.className).toContain("z-45");
      expect(aside.querySelector("[data-cu-touchbar]")).not.toBeNull();
      expect(aside.querySelector("[data-cu-touchbar]")!.className).toContain("flex-nowrap");

      const stage = aside.querySelector<HTMLDivElement>("[data-cu-stage]")!;
      vi.spyOn(stage, "getBoundingClientRect").mockReturnValue({
        left: 0,
        top: 0,
        width: 300,
        height: 200,
        right: 300,
        bottom: 200,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });

      // Trackpad drag moves cursorRef synchronously and subsequent tap uses fresh coords (not 0.5, 0.5).
      await act(async () => {
        firePtr(stage, "pointerdown", { pointerId: 1, pointerType: "touch", clientX: 50, clientY: 50 });
        firePtr(stage, "pointermove", { pointerId: 1, pointerType: "touch", clientX: 110, clientY: 90 });
        firePtr(stage, "pointerup", { pointerId: 1, pointerType: "touch", clientX: 110, clientY: 90 });
      });
      await act(async () => {
        firePtr(stage, "pointerdown", { pointerId: 2, pointerType: "touch", clientX: 80, clientY: 80 });
        firePtr(stage, "pointerup", { pointerId: 2, pointerType: "touch", clientX: 80, clientY: 80 });
      });
      const tap = inputs.find((x) => x.kind === "click");
      expect(tap).toBeDefined();
      expect(tap!.x!).toBeGreaterThan(0.6);
      expect(tap!.y!).toBeGreaterThan(0.6);

      // Two-finger pan scrolls by midpoint delta (one tick per 20px midpoint move, not doubled).
      inputs.length = 0;
      await act(async () => {
        firePtr(stage, "pointerdown", { pointerId: 3, pointerType: "touch", clientX: 50, clientY: 50 });
        firePtr(stage, "pointerdown", { pointerId: 4, pointerType: "touch", clientX: 150, clientY: 50 });
        firePtr(stage, "pointermove", { pointerId: 3, pointerType: "touch", clientX: 50, clientY: 90 });
        firePtr(stage, "pointermove", { pointerId: 4, pointerType: "touch", clientX: 150, clientY: 90 });
        firePtr(stage, "pointerup", { pointerId: 3, pointerType: "touch", clientX: 50, clientY: 90 });
        firePtr(stage, "pointerup", { pointerId: 4, pointerType: "touch", clientX: 150, clientY: 90 });
      });
      const totalDy = inputs.filter((x) => x.kind === "scroll").reduce((s, x) => s + (x.dy ?? 0), 0);
      expect(totalDy).toBe(2);

      // IME composition emits final text only on compositionend.
      inputs.length = 0;
      const kb = aside.querySelector<HTMLInputElement>(`input[aria-label="${t("cu.keyboard")}"]`)!;
      await act(async () => {
        kb.dispatchEvent(new CompositionEvent("compositionstart", { bubbles: true }));
        kb.value = "nihao";
        kb.dispatchEvent(new Event("input", { bubbles: true }));
      });
      expect(inputs.length).toBe(0);
      await act(async () => {
        kb.value = "你好";
        kb.dispatchEvent(new CompositionEvent("compositionend", { bubbles: true, data: "你好" }));
      });
      expect(inputs).toHaveLength(1);
      expect(inputs[0]!.kind).toBe("type");
      expect(inputs[0]!.text).toBe("你好");
    } finally {
      window.matchMedia = prevMatchMedia;
      await act(async () => root.unmount());
      host.remove();
    }
  });
});
