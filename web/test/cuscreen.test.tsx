import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { CUInput } from "../src/api/types.gen";
import { CUScreenOverlay } from "../src/chat/channel/cuscreen";
import { resetCUScreenMemoryForTest } from "../src/chat/channel/custream";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

describe("CUScreenOverlay top-of-pane preview & interactive control", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    setCarried("cu:ch-1", null);
    resetCUScreenMemoryForTest();
  });

  test("expands in-place on double-click without FileWindow portal, upgrades to tier=high on control, and proxies clipboard", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);

    const streamURLs: string[] = [];
    const inputs: CUInput[] = [];

    vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.includes("/v1/internal/cu/hosts")) {
        return Response.json([{ host: "host@kumodeMac", name: "kumodeMac", os: "darwin", supported: true }]);
      }
      if (url.includes("/v1/internal/cu/stream")) {
        streamURLs.push(url);
        return new Response(new ReadableStream({ start() {} }), { status: 200 });
      }
      if (url.includes("/v1/internal/cu/input")) {
        const body = JSON.parse(String(init?.body ?? "{}")) as CUInput;
        inputs.push(body);
        if (body.kind === "copy") {
          return Response.json({ ok: true, text: "remote-clip-value" });
        }
        return Response.json({ ok: true });
      }
      return Response.json({});
    });

    try {
      queryClient.setQueryData(["me"], { id: "node/kumo", admin: true, bash: true, shell: true });
      setCarried("cu:ch-1", { active: true, host: "host@kumodeMac", target: "djay Pro", liveCap: true, seq: 1 });

      await act(async () => {
        root.render(
          <QueryClientProvider client={queryClient}>
            <div className="relative h-[800px] w-[1000px]">
              <CUScreenOverlay id="ch-1" />
            </div>
          </QueryClientProvider>,
        );
      });

      const aside = host.querySelector("aside");
      expect(aside).not.toBeNull();
      expect(streamURLs.some((u) => u.includes("tier=mini"))).toBe(true);

      // Double-clicking stage expands in-place at top of pane (zero FileWindow / [data-win] portals).
      const stage = aside!.querySelector<HTMLDivElement>("div.group");
      expect(stage).not.toBeNull();
      await act(async () => {
        stage!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
      });
      expect(document.querySelector("[data-win]")).toBeNull();
      expect(streamURLs.some((u) => u.includes("tier=large"))).toBe(true);

      // Double-clicking again in preview mode collapses back to mini.
      await act(async () => {
        stage!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
      });
      expect(aside!.className).toContain("right-3");

      // Re-expand and enter Control mode -> stream switches to tier=high.
      await act(async () => {
        stage!.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
      });
      const ctrlBtn = [...aside!.querySelectorAll("button")].find((b) => b.textContent?.includes(t("cu.control")));
      expect(ctrlBtn).toBeDefined();
      await act(async () => ctrlBtn!.click());
      expect(streamURLs.some((u) => u.includes("tier=high"))).toBe(true);

      // Open clipboard bar, read remote clipboard, and send paste to remote.
      const clipBtn = aside!.querySelector<HTMLButtonElement>(`button[aria-label="${t("cu.clipboard")}"]`);
      expect(clipBtn).not.toBeNull();
      await act(async () => clipBtn!.click());

      const readBtn = [...aside!.querySelectorAll("button")].find((b) => b.textContent === t("cu.copyRemote"));
      expect(readBtn).toBeDefined();
      await act(async () => readBtn!.click());
      expect(inputs.some((x) => x.kind === "copy")).toBe(true);
      const clipInput = aside!.querySelector<HTMLInputElement>('input[type="text"]');
      expect(clipInput?.value).toBe("remote-clip-value");

      const pasteBtn = [...aside!.querySelectorAll("button")].find((b) => b.textContent === t("cu.sendPaste"));
      expect(pasteBtn).toBeDefined();
      await act(async () => pasteBtn!.click());
      expect(inputs.some((x) => x.kind === "paste" && x.text === "remote-clip-value")).toBe(true);
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });
});
