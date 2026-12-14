// Channel need quick-dismiss circle (sidebar.tsx) and immediate optimistic need clear when
// sending a reply through Composer even when LiveSession itself omits `needs`.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, knowMe, queryClient } from "../src/api/client";
import type { Session, SessionState, Side } from "../src/api/types.gen";
import { Composer } from "../src/chat/composer";
import { setLang, t } from "../src/i18n";
import { fromServer, fromServerSide, reset } from "../src/pending";
import { InboxList } from "../src/sidebar";
import { getCarried, setCarried, sharedRows } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME = { id: "home/kumo", name: "kumo", app: "home", node: "home", login: "kumo", local: true, public: false, admin: true, bash: true, usedToday: 0 };

const roots: ReturnType<typeof createRoot>[] = [];
function draw(node: ReactNode): HTMLDivElement {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>{node}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}

const makeChannel = (id: string, more: Partial<Session> = {}): Session =>
  ({
    id,
    name: "修复骨架屏与主页",
    agent: "claude",
    cwd: "/w",
    status: "idle",
    hosted: false,
    live: false,
    channel: true,
    updatedAt: 100,
    role: "",
    ...more,
  }) as Session;

beforeEach(() => {
  setLang("zh");
  reset();
  queryClient.clear();
  knowMe({ id: ME.id, app: ME.app, login: ME.login });
  queryClient.setQueryData(["me"], ME);
  queryClient.setQueryData(["apps"], { apps: [], logins: [], invites: [], links: [], computers: [] });
  queryClient.setQueryData(["workspaces"], []);
  queryClient.setQueryData(["settings"], {});
  vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [], links: [], computers: [] } as never);
  vi.spyOn(api, "workspaces").mockResolvedValue([] as never);
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
  setCarried("list", null);
  setCarried("side", null);
  setCarried("noderows", null);
});

afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
  reset();
});

test("clicking the circular checkmark button in InboxList clears need without opening channel or closing Inbox", async () => {
  const ch = makeChannel("c1", { needs: "确认桌面端 App 是否已更新", needsFor: [ME.id], needsNames: ["kumo"] });
  setCarried("list", fromServer(sharedRows([ch])));
  const side: Side = {
    needs: [{ id: "c1", title: ch.name!, agent: "claude", lamp: "waiting", asked: true, mine: true, needs: ch.needs, needsNames: ["kumo"], updatedAt: 100 }],
    done: [],
    running: [],
    favs: [],
  };
  setCarried("side", fromServerSide(side));

  let resolvePatch!: () => void;
  const patchSpy = vi.spyOn(api, "patchChannel").mockImplementation(
    () =>
      new Promise((resolve) => {
        resolvePatch = () => resolve({ id: "c1", kind: "channel", need: "" } as never);
      }),
  );

  const onSelect = vi.fn();
  const onClose = vi.fn();
  const host = draw(<InboxList selected="" onSelect={onSelect} onConfirm={() => {}} chatCode={() => {}} close={onClose} />);

  const btn = host.querySelector<HTMLButtonElement>('button[data-need-done]');
  expect(btn).not.toBeNull();
  expect(btn!.getAttribute("aria-label")).toBe(t("menu.markDone"));

  act(() => {
    btn!.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true }));
    btn!.click();
  });

  // Optimistically cleared immediately across list and side, without opening the channel or closing Inbox.
  expect(patchSpy).toHaveBeenCalledWith("c1", { need: "" });
  expect(onSelect).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();
  expect(getCarried<Session[]>("list")![0]!.needs).toBe("");
  expect(getCarried<Side>("side")!.needs).toHaveLength(0);

  await act(async () => {
    resolvePatch();
  });
});

test("sending a message in Composer clears channel need immediately even while api.send waits for agent startup", async () => {
  const ch = makeChannel("c2", { needs: "确认是否继续", needsFor: [ME.id], needsNames: ["kumo"] });
  setCarried("list", fromServer(sharedRows([ch])));
  const side: Side = {
    needs: [{ id: "c2", title: ch.name!, agent: "claude", lamp: "waiting", asked: true, mine: true, needs: ch.needs, needsNames: ["kumo"], updatedAt: 100 }],
    done: [],
    running: [],
    favs: [],
  };
  setCarried("side", fromServerSide(side));

  // Real SessionState from GET /v1/internal/sessions/{id} does not carry `needs`.
  const liveState = {
    id: "c2",
    name: ch.name,
    agent: "claude",
    cwd: "/w",
    status: "idle",
    hosted: false,
    live: false,
    channel: true,
    updatedAt: 100,
    role: "",
    asks: [],
    tasks: [],
    end: 0,
    proc: 0,
    queue: [],
  } as unknown as SessionState;
  expect(liveState.needs).toBeUndefined();

  let resolveSend!: () => void;
  const sendSpy = vi.spyOn(api, "send").mockImplementation(
    () =>
      new Promise((resolve) => {
        resolveSend = () => resolve({ input: "in-1", seq: 42, said: true });
      }),
  );

  const host = draw(
    <Composer
      s={liveState}
      turn={false}
      onSent={() => {}}
      onSentDone={() => {}}
      cycleMode={() => {}}
      openModel={() => {}}
      openMode={() => {}}
      openUsage={() => {}}
      openContext={() => false}
    />,
  );

  const input = host.querySelector<HTMLTextAreaElement>("textarea")!;
  expect(input).not.toBeNull();
  act(() => {
    const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
    setter.call(input, "继续吧");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });

  const sendBtn = host.querySelector<HTMLButtonElement>(`button[aria-label="${t("composer.send")}"]`)!;
  expect(sendBtn.disabled).toBe(false);
  act(() => {
    sendBtn.click();
  });

  // Cleared immediately on send while api.send is still pending (agent starting).
  expect(sendSpy).toHaveBeenCalledTimes(1);
  expect(getCarried<Session[]>("list")![0]!.needs).toBe("");
  expect(getCarried<Side>("side")!.needs).toHaveLength(0);

  await act(async () => {
    resolveSend();
  });
  expect(getCarried<Session[]>("list")![0]!.needs).toBe("");
});
