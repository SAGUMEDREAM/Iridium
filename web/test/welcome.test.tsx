import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Me } from "../src/api/types.gen";
import { RELEASES_URL } from "../src/appdownload";
import { t } from "../src/i18n";
import { SettingsPanel } from "../src/settings";
import Welcome from "../src/welcome";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = {
  id: "home/u1",
  name: "kumo",
  app: "home",
  node: "home",
  login: "u1",
  local: true,
  public: false,
  canBindPasskey: false,
  welcome: true,
  admin: true,
  bash: true,
  usedToday: 0,
};

const origUA = navigator.userAgent;

afterEach(() => {
  document.body.innerHTML = "";
  queryClient.clear();
  Object.defineProperty(navigator, "userAgent", { value: origUA, configurable: true });
  delete (window as unknown as { _wails?: unknown })._wails;
  vi.restoreAllMocks();
});

async function draw(gone = vi.fn()): Promise<{ el: HTMLDivElement; gone: ReturnType<typeof vi.fn> }> {
  const host = document.createElement("div");
  document.body.append(host);
  await act(async () =>
    createRoot(host).render(
      <QueryClientProvider client={queryClient}>
        <Welcome gone={gone} />
      </QueryClientProvider>,
    ),
  );
  return { el: host, gone };
}

test("onboarding keeps GitHub step and finishes on skip with no download step", async () => {
  vi.useFakeTimers();
  try {
    queryClient.setQueryData(["me"], ME);
    queryClient.setQueryData(["github"], { bindings: [] });
    const finish = vi.spyOn(api, "finishWelcome").mockResolvedValue({ ok: true });
    const { el, gone } = await draw();
    expect(el.textContent).toContain(t("welcome.github"));
    const skip = [...el.querySelectorAll("button")].find((b) => b.textContent === t("welcome.skip"));
    expect(skip).toBeTruthy();
    await act(async () => skip!.click());
    expect(finish).toHaveBeenCalledTimes(1);
    await act(async () => {
      vi.advanceTimersByTime(600);
    });
    expect(gone).toHaveBeenCalledTimes(1);
  } finally {
    vi.useRealTimers();
  }
});

test("onboarding finishes immediately without rendering when passkey and GitHub are satisfied", async () => {
  queryClient.setQueryData(["me"], ME);
  queryClient.setQueryData(["github"], { bindings: [{ member: ME.id, user: "kumo" }] });
  const finish = vi.spyOn(api, "finishWelcome").mockResolvedValue({ ok: true });
  const { el, gone } = await draw();
  expect(el.querySelector('[role="dialog"]')).toBeNull();
  expect(finish).toHaveBeenCalledTimes(1);
  expect(gone).toHaveBeenCalledTimes(1);
});

test("SettingsPanel shows GitHub and direct download links outside desktop app and hides them inside", async () => {
  Object.defineProperty(navigator, "userAgent", {
    value: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/120.0.0.0",
    configurable: true,
  });
  queryClient.setQueryData(["me"], ME);
  const host = document.createElement("div");
  document.body.append(host);
  await act(async () =>
    createRoot(host).render(
      <QueryClientProvider client={queryClient}>
        <SettingsPanel theme="auto" setTheme={() => {}} done={() => {}} />
      </QueryClientProvider>,
    ),
  );
  const links = [...host.querySelectorAll("a")];
  expect(links.some((a) => a.getAttribute("href") === RELEASES_URL && a.getAttribute("target") === "_blank")).toBe(true);
  expect(links.some((a) => a.getAttribute("href")?.includes("iridium-app-darwin-arm64.zip"))).toBe(true);

  host.innerHTML = "";
  (window as unknown as { _wails?: { invoke: () => void } })._wails = { invoke: () => {} };
  await act(async () =>
    createRoot(host).render(
      <QueryClientProvider client={queryClient}>
        <SettingsPanel theme="auto" setTheme={() => {}} done={() => {}} />
      </QueryClientProvider>,
    ),
  );
  expect(host.querySelectorAll("a").length).toBe(0);
});
