// The two UI paths must never turn a message-scoped request into permanent access.
import { Menu } from "@base-ui/react/menu";
import { notifyManager, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import { BotMenuItem, BotSettings, ChannelWork } from "../src/botwork";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("message delegation and unattended access send distinct scopes for each selected machine", async () => {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const me = { id: "node/user", admin: true, bash: true };
  const bot = "node/build/main";
  const panel = { bots: [{ id: bot, name: "Build" }], targets: ["host@home", "box@home"], grants: [] };
  const writes: unknown[] = [];
  vi.stubGlobal("fetch", async (_url: string, init: RequestInit) => {
    if (init.method === "POST") writes.push(JSON.parse(String(init.body)));
    return Response.json(panel);
  });
  const click = async (text: string) => {
    const button = [...document.querySelectorAll<HTMLElement>("button,[role=menuitem]")].find((b) => b.textContent === text);
    expect(button, text).toBeDefined();
    await act(async () => button!.click());
  };
  try {
    queryClient.setQueryData(["me"], me);
    for (const ch of ["", "room"]) queryClient.setQueryData(["bot-work", me.id, ch], panel);
    await act(async () => root.render(
      <QueryClientProvider client={queryClient}>
        <ChannelWork channel="room">
          <Menu.Root defaultOpen>
            <Menu.Trigger>menu</Menu.Trigger>
            <Menu.Portal><Menu.Positioner><Menu.Popup><BotMenuItem seq={42} /></Menu.Popup></Menu.Positioner></Menu.Portal>
          </Menu.Root>
        </ChannelWork>
      </QueryClientProvider>,
    ));
    await click(t("bot.authorize"));
    await click("box@home");
    await click("host@home");
    await click(t("bot.shell"));
    expect(document.body.textContent).toContain(t("bot.shellHint"));
    await click(t("bot.write"));
    expect(document.body.textContent).not.toContain(t("bot.shellHint"));
    await click(t("bot.confirm"));
    expect(writes).toEqual(panel.targets.map((target) => ({ bot, target, access: "write", channel_id: "room", message_id: "42" })));
    notifyManager.setScheduler(queueMicrotask);
    const settingsKey = ["bot-work", me.id, ""];
    queryClient.setQueryData(settingsKey, { ...panel, bots: [] });
    await act(async () => root.render(
      <QueryClientProvider client={queryClient}>
        <BotSettings app="build" who={me.id} />
      </QueryClientProvider>,
    ));
    const expand = host.querySelector<HTMLButtonElement>("button[aria-expanded]");
    await act(async () => expand!.click());
    expect(host.textContent).toContain(t("bot.noLogin"));
    await act(async () => { queryClient.setQueryData(settingsKey, panel); });
    await click("box@home");
    await click(t("bot.allowLong"));
    expect(writes[2]).toEqual({ bot, target: "box@home", access: "read", permanent: true });

    await act(async () => expand!.click());
    await click("box@home");
    await click(t("bot.shell"));
    const replacement = "node/build/secondary";
    await act(async () => {
      queryClient.setQueryData(settingsKey, { ...panel, bots: [{ id: replacement, name: "Secondary" }] });
    });
    const submit = [...host.querySelectorAll("button")].find((b) => b.textContent === t("bot.allowLong") && !b.hasAttribute("aria-expanded"));
    expect(submit?.disabled).toBe(true);
    await click("box@home");
    await click(t("bot.allowLong"));
    expect(writes[3]).toEqual({ bot: replacement, target: "box@home", access: "read", permanent: true });
  } finally {
    act(() => root.unmount());
    host.remove();
    queryClient.clear();
    notifyManager.setScheduler((callback) => setTimeout(callback, 0));
    vi.unstubAllGlobals();
  }
});
