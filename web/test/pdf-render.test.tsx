import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";

const state = vi.hoisted(() => ({
  renders: [] as { promise: Promise<void>; cancel: ReturnType<typeof vi.fn>; finish: () => void }[],
  busy: false,
}));
vi.mock("pdfjs-dist/legacy/build/pdf.mjs", () => ({
  version: "test", GlobalWorkerOptions: {},
  getDocument: () => ({
    destroy: async () => {},
    promise: Promise.resolve({
      numPages: 1,
      getPage: async () => ({
        getViewport: ({ scale }: { scale: number }) => ({ width: 100 * scale, height: 100 * scale }),
        render: () => {
          if (state.busy) throw Error("canvas still in use");
          state.busy = true;
          let reject!: (error: Error) => void;
          const task = {
            promise: new Promise<void>((_, no) => { reject = no; }),
            cancel: vi.fn(),
            finish: () => { state.busy = false; reject(Error("cancelled")); },
          };
          state.renders.push(task);
          return task;
        },
      }),
    }),
  }),
}));
import PDF from "../src/chat/pdf-preview";
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
let root: ReturnType<typeof createRoot> | undefined;
afterEach(async () => {
  await act(async () => {
    root?.unmount();
    for (const task of state.renders) task.finish();
  });
  vi.unstubAllGlobals();
  state.renders = [];
  state.busy = false;
  document.body.innerHTML = "";
});

test("a resize waits for asynchronous render cancellation before reusing the canvas", async () => {
  let resize!: () => void;
  vi.stubGlobal("ResizeObserver", class {
    constructor(callback: () => void) { resize = callback; }
    observe(el: Element) { Object.defineProperty(el, "clientWidth", { value: 400, configurable: true }); }
    disconnect() {}
  });
  const host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  await act(async () => root!.render(<PDF url="/file.pdf" name="file.pdf" />));
  await act(async () => resize());
  expect(state.renders).toHaveLength(1);
  await act(async () => { resize(); resize(); });
  expect(state.renders[0]!.cancel).toHaveBeenCalled();
  expect(state.renders).toHaveLength(1);
  await act(async () => state.renders[0]!.finish());
  expect(state.renders).toHaveLength(2);
  expect(host.querySelector('[role="status"]')).toBeNull();
});
