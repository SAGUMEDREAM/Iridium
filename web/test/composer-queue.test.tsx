import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { SessionState } from "../src/api/types.gen";
import { Composer } from "../src/chat/composer";
import * as ui from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
const roots: ReturnType<typeof createRoot>[] = [];
const solo: SessionState = { id: "agent-one", title: "Agent", agent: "codex", cwd: "/w", status: "running", hosted: true, live: true, updatedAt: 1, asks: [], tasks: [], queue: [], end: 0, proc: 1, canQueue: true };
function draw(capable = true, running = true) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  const s = { ...solo, id: "channel-one", channel: true };
  act(() => root.render(<QueryClientProvider client={queryClient}><Tooltip.Provider>
    <Composer s={s} solo={{ ...solo, canQueue: capable, status: running ? "running" : "idle" }} turn={running}
      nicks={[{ session: solo.id, member: "home/agent:" + solo.id, agent: "codex", name: "Agent", nick:"Agent", on:[], status: "running" }]}
      onSent={() => {}} onSentDone={() => {}} cycleMode={() => {}} openModel={() => {}} openMode={() => {}} openUsage={() => {}} openContext={() => false} />
  </Tooltip.Provider></QueryClientProvider>));
  const box = host.querySelector("textarea")!;
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(box, "next instruction");
    box.dispatchEvent(new Event("input", { bubbles: true }));
  });
  return box;
}
beforeEach(() => {
  vi.stubGlobal("crypto", { getRandomValues: crypto.getRandomValues.bind(crypto) });
  queryClient.clear();
  localStorage.clear();
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404, headers: { "content-type": "application/json" } }));
  vi.spyOn(ui, "fine").mockReturnValue(true);
});
afterEach(() => {
  for (const root of roots.splice(0)) act(() => root.unmount());
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});
const sendSpy = () => vi.spyOn(api, "send").mockImplementation(async () => ({} as Awaited<ReturnType<typeof api.send>>));
async function press(box: HTMLTextAreaElement, options: KeyboardEventInit) {
  await act(async () => { box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true, ...options })); });
}
test.each([true, false])("Ctrl+Enter explicitly queues for the sole agent, running=%s", async running => {
  const send = sendSpy();
  const box = draw(true, running);
  await press(box, { ctrlKey: true });
  expect(send).toHaveBeenCalledTimes(1);
  expect(send.mock.calls[0]![7]).toBe(solo.id);
  expect(send.mock.calls[0]![3]).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
});
test("Enter retains immediate sending", async () => {
  const send = sendSpy();
  const box = draw();
  await press(box, {});
  expect(send).toHaveBeenCalledTimes(1);
  expect(send.mock.calls[0]![7]).toBeUndefined();
});
test("Ctrl+Enter on an unsupported server preserves the draft without sending", async () => {
  const send = sendSpy();
  const box = draw(false);
  await press(box, { ctrlKey: true });
  expect(send).not.toHaveBeenCalled();
  expect(box.value).toBe("next instruction");
});
test("composition, key repeat and Shift+Enter cannot enqueue", async () => {
  const send = sendSpy();
  const box = draw();
  await press(box, { ctrlKey: true, isComposing: true });
  await press(box, { ctrlKey: true, repeat: true });
  await press(box, { shiftKey: true });
  expect(send).not.toHaveBeenCalled();
});
