// The window's keys in the desktop app (internal/desktop/chrome.go): in a Mac's main window they are
// the system's own at its top left (lit), and the page draws none of its own (kumo, 2026-12-15).
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import { WinKeys } from "../src/appkey";
import type { AppState } from "../src/irapp";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => void (document.body.innerHTML = ""));

const tell = (s: Partial<AppState>) =>
  window.dispatchEvent(
    new CustomEvent("ir-app", { detail: { app: "ir-app", version: "0", name: "m", servers: [], update: "", ...s } }),
  );

async function keys(s: Partial<AppState>) {
  tell(s);
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <Tooltip.Provider>
        <WinKeys />
      </Tooltip.Provider>,
    ),
  );
  const mark = host.querySelector("[data-win-keys]");
  const n = host.querySelectorAll("button").length;
  act(() => root.unmount());
  return { mark, n };
}

test("a Mac's main window: no keys of the page's own, the place still marked", async () => {
  const { mark, n } = await keys({ os: "darwin", lights: true });
  expect(n).toBe(0);
  expect(mark).not.toBeNull();
});

test("a window of its own on a Mac, Windows, Linux: the page's three keys", async () => {
  for (const os of ["darwin", "windows", "linux"]) {
    const { n } = await keys({ os, lights: false });
    expect(n).toBe(3);
  }
});
