import { readFileSync } from "node:fs";
import path from "node:path";
import { expect, test } from "vitest";

// internal/desktop/bridge.go wheelZoom (kumo #426): on Windows, Ctrl and the wheel step the app's
// zoom; a wheel the page took itself (a picture zoomed in its viewer, chat/zoom.tsx) is the page's.
const src = readFileSync(path.join(__dirname, "../../internal/desktop/bridge.go"), "utf8");
const js = src.match(/const wheelZoom = `([\s\S]*?)`/)![1]!;

function page() {
  const sent: string[] = [];
  const w = window as unknown as { _wails?: { invoke: (m: string) => void } };
  w._wails = { invoke: (m) => void sent.push(m) };
  new Function(js)();
  return sent;
}

// The test DOM's WheelEvent leaves ctrlKey out: given on the event itself.
const wheel = (deltaY: number, ctrlKey: boolean) => {
  const e = new Event("wheel", { bubbles: true, cancelable: true });
  Object.defineProperties(e, { deltaY: { value: deltaY }, deltaMode: { value: 0 }, ctrlKey: { value: ctrlKey }, metaKey: { value: false } });
  return e as WheelEvent;
};

test("Ctrl and the wheel: the app's zoom, a step per notch, small deltas summed", () => {
  const sent = page();
  const plain = wheel(100, false);
  document.body.dispatchEvent(plain);
  expect(plain.defaultPrevented).toBe(false);
  const notch = wheel(-100, true);
  document.body.dispatchEvent(notch);
  expect(notch.defaultPrevented).toBe(true);
  for (const d of [10, 10, 10, 10, 15]) document.body.dispatchEvent(wheel(d, true));
  expect(sent).toEqual(["ir:zoom:in", "ir:zoom:out"]);
});

test("a picture's viewer zooming with Ctrl and the wheel: the picture's, the app's zoom as it was", () => {
  const sent = page();
  const viewer = document.createElement("div");
  document.body.append(viewer);
  viewer.addEventListener("wheel", (e) => (e as WheelEvent).ctrlKey && e.preventDefault(), { passive: false });
  for (let i = 0; i < 4; i++) viewer.dispatchEvent(wheel(-100, true));
  expect(sent).toEqual([]);
  viewer.remove();
});
