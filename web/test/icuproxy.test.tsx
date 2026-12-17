// icu proxy settings block: renders status, switches engine/provider, stores inline secret, and tests connectivity.
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { Me, Settings } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { ICUProxyBlock } from "../src/icuproxy";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const me: Me = { id: "home/o1", name: "otae", app: "home", node: "home", login: "o1", web: true, admin: true, bash: true, public: true, usedToday: 0 };
const json = (v: unknown) => new Response(JSON.stringify(v), { status: 200, headers: { "content-type": "application/json" } });

let settings: Settings;
let secrets: { name: string }[];
let puts: unknown[];
let secretPuts: { name: string; body: unknown }[];
let testCalls: unknown[];

beforeEach(() => {
  queryClient.clear();
  localStorage.clear();
  puts = [];
  secretPuts = [];
  testCalls = [];
  secrets = [{ name: "OPENROUTER_API_KEY" }];
  settings = {
    idleReap: "1h",
    modes: {},
    lang: "zh",
    beta: false,
    sync: [],
    cuProxy: {
      ready: true,
      resolvedEngine: "vlm",
      resolvedProvider: "openrouter",
      resolvedModel: "qwen/qwen4-35b-a3b",
      resolvedSecret: "OPENROUTER_API_KEY",
    },
  };
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    const u = String(url);
    if (u.endsWith("/v1/internal/me")) return json(me);
    if (u.endsWith("/v1/internal/secrets")) return json({ secrets });
    if (u.includes("/v1/internal/secrets/") && init?.method === "PUT") {
      const name = decodeURIComponent(u.split("/v1/internal/secrets/")[1]!);
      const body = JSON.parse(String(init.body));
      secretPuts.push({ name, body });
      if (!secrets.some((x) => x.name === name)) secrets = [...secrets, { name }];
      return json({ name });
    }
    if (u.endsWith("/v1/internal/settings")) {
      if (init?.method === "PUT") {
        const p = JSON.parse(String(init.body));
        puts.push(p);
        const next = { ...settings.cuProxy!, ...p.cuProxy };
        const eng = next.engine || "vlm";
        const prov = next.provider || "openrouter";
        settings = {
          ...settings,
          cuProxy: {
            ...next,
            ready: true,
            resolvedEngine: eng,
            resolvedProvider: prov,
            resolvedModel: next.model || (eng === "jev" ? "typesafe/jev-1.16" : "qwen/qwen4-35b-a3b"),
            resolvedSecret: next.secret || "OPENROUTER_API_KEY",
          },
        };
      }
      return json(settings);
    }
    if (u.endsWith("/v1/internal/icu/proxy/test")) {
      const body = init?.body ? JSON.parse(String(init.body)) : {};
      testCalls.push(body);
      return json({ ok: true, engine: "vlm", model: "qwen/qwen4-35b-a3b", secret: "OPENROUTER_API_KEY", ms: 420 });
    }
    return new Response("{}", { status: 404, headers: { "content-type": "application/json" } });
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

test("ICUProxyBlock switches engine, shows custom URL input, and tests connectivity", async () => {
  const host = document.createElement("div");
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <ICUProxyBlock />
      </QueryClientProvider>,
    ),
  );

  await vi.waitFor(() => expect(host.textContent).toContain(t("icuProxy.ready")));
  expect(host.textContent).toContain("OPENROUTER_API_KEY");
  expect(host.querySelector("#icu-proxy-url")).toBeNull();

  // Switch engine to Jev
  const jevBtn = [...host.querySelectorAll<HTMLButtonElement>('[role="radio"]')].find((b) => b.textContent === t("icuProxy.engineJev"));
  expect(jevBtn).toBeTruthy();
  await act(async () => jevBtn!.click());
  await vi.waitFor(() => expect(puts).toEqual([{ cuProxy: { engine: "jev" } }]));
  expect(host.textContent).toContain("TypeSafe");

  // Select custom provider -> Base URL input appears
  const customBtn = [...host.querySelectorAll<HTMLButtonElement>('[role="radio"]')].find((b) => b.textContent === t("icuProxy.custom"));
  expect(customBtn).toBeTruthy();
  await act(async () => customBtn!.click());
  await vi.waitFor(() => expect(host.querySelector("#icu-proxy-url")).not.toBeNull());

  // Run connectivity test
  const testBtn = [...host.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent === t("icuProxy.test"));
  expect(testBtn).toBeTruthy();
  await act(async () => testBtn!.click());
  await vi.waitFor(() => expect(host.textContent).toContain(t("icuProxy.connected", { ms: 420 })));
  expect(testCalls.length).toBe(1);

  act(() => root.unmount());
});
