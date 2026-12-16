import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { App, Me, Session } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { HeadKeys } from "../src/sidebar";
import { setCarried } from "../src/store";
import * as ttyOpen from "../src/tty/open";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME_SHELL: Me = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, public: false, shell: true, usedToday: 0 };
const HOST_APP: App = { id: "host", name: "host", host: true, online: true, usedToday: 0 };
const BOX_APP: App = { id: "box-1", name: "box", owner: { id: "o1", name: "kumo" }, online: true, usedToday: 0, computer: { os: "linux", home: "/home/u", sep: "/", agents: [], shell: true, seenAt: 1 } };
const WIN_APP: App = { id: "win-1", name: "win", owner: BOX_APP.owner, online: true, usedToday: 0, computer: { os: "windows", home: "C:\\Users\\u", sep: "\\", agents: [], shell: true, seenAt: 1 } };

describe("HeadKeys + menu", () => {
  beforeEach(() => {
    localStorage.clear();
    setCarried("list", undefined);
    setCarried("side", undefined);
    queryClient.clear();
  });

  afterEach(() => vi.restoreAllMocks());

  test("searches and opens a new shell only on the permitted computer chosen by the user", async () => {
    const sess = { id: "s1", title: "s1", cwd: "/w", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, computer: "box-1", channel: true } as Session;
    setCarried("list", [sess]);
    queryClient.setQueryData(["me"], ME_SHELL);
    const other = { ...BOX_APP, id: "private", name: "Private", owner: { id: "o2", name: "Other" } };
    const shared = { ...other, id: "shared-2", name: "Shared", users: ["o1"] };
    const apps = { ownName: "Home", apps: [HOST_APP, BOX_APP, WIN_APP, other, shared], logins: [], invites: [] };
    queryClient.setQueryData(["apps"], apps);
    vi.spyOn(api, "apps").mockResolvedValue(apps);
    const termSpy = vi.spyOn(ttyOpen, "openShell").mockResolvedValue();
    const onSearch = vi.fn();
    const panelsCode = vi.fn();

    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <HeadKeys
              searching={false}
              onSearch={onSearch}
              panelsCode={panelsCode}
              selected="s1"
              onSelect={() => {}}
              onConfirm={() => {}}
              chatCode={() => {}}
            />
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );

    const trigger = host.querySelector<HTMLButtonElement>("[data-search-key]")!;
    expect(trigger).not.toBeNull();
    await act(async () => trigger.dispatchEvent(new PointerEvent("pointerover", { bubbles: true })));
    expect(panelsCode).toHaveBeenCalled();

    await act(async () => trigger.click());
    const items = [...document.querySelectorAll<HTMLButtonElement>("[role=menuitem]")];
    const search = items.find((item) => item.textContent?.includes(t("nav.search")))!;
    expect(items.some((item) => item.textContent === t("browse.title"))).toBe(false);
    await act(async () => search.click());
    expect(onSearch).toHaveBeenCalledTimes(1);

    await act(async () => trigger.click());
    const newTerm = [...document.querySelectorAll<HTMLButtonElement>("[role=menuitem]")].find((item) => item.textContent === t("tty.new"))!;
    await act(async () => newTerm.click());
    expect(termSpy).not.toHaveBeenCalled();
    const machines = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')];
    expect(machines.map((b) => b.textContent).sort()).toEqual(["Home", "Shared", "box"]);
    await act(async () => machines.find((b) => b.textContent === "Shared")!.click());
    expect(termSpy).toHaveBeenCalledExactlyOnceWith("shared-2");

    await act(async () => root.unmount());
    host.remove();
  });

  test("keeps search available without host or terminal access", async () => {
    queryClient.setQueryData(["me"], { ...ME_SHELL, local: false, bash: false, shell: false });
    queryClient.setQueryData(["apps"], { apps: [HOST_APP], logins: [], invites: [] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [HOST_APP], logins: [], invites: [] });
    const onSearch = vi.fn();
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <HeadKeys
              searching={false}
              onSearch={onSearch}
              panelsCode={() => {}}
              selected=""
              onSelect={() => {}}
              onConfirm={() => {}}
              chatCode={() => {}}
            />
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );

    const trigger = host.querySelector<HTMLButtonElement>("[data-search-key]")!;
    expect(trigger).not.toBeNull();
    await act(async () => trigger.click());
    const items = [...document.querySelectorAll<HTMLButtonElement>("[role=menuitem]")];
    expect(items.map((el) => el.textContent?.replace("⌘K", "").trim())).toEqual([t("nav.search")]);
    await act(async () => items[0]!.click());
    expect(onSearch).toHaveBeenCalledTimes(1);

    await act(async () => root.unmount());
    host.remove();
  });
});
