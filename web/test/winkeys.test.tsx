// The window's keys in the desktop app (internal/desktop/chrome.go winChrome, kumo #185): where the
// app has them, as its rail and the window's layout are: at the right, at the left, close alone,
// or none (a Mac's own); the room the window's own take over the top bar's left end kept free.
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import { AppLead, WinKeys } from "../src/appkey";
import type { AppChrome } from "../src/irapp";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => void (document.body.innerHTML = ""));

const tell = (detail: object) => window.dispatchEvent(new CustomEvent("ir-app", { detail }));

async function draw(os: string, chrome: AppChrome | null) {
  tell({ app: "ir-app", version: "0", name: "m", servers: [], update: "", os });
  if (chrome) tell({ chrome });
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <Tooltip.Provider>
        <div data-at="lead">
          <AppLead />
        </div>
        <div data-at="right">
          <WinKeys />
        </div>
      </Tooltip.Provider>,
    ),
  );
  const at = (s: string) => host.querySelector(`[data-at=${s}]`)!;
  const got = {
    left: at("lead").querySelectorAll("button").length,
    right: at("right").querySelectorAll("button").length,
    marked: !!at("right").querySelector("[data-win-keys]"),
    inset: (at("lead").querySelector("span[aria-hidden]") as HTMLElement | null)?.style.width ?? "",
    room: (at("right").querySelector("[data-win-keys]") as HTMLElement | null)?.style.width ?? "",
  };
  act(() => root.unmount());
  return got;
}

test("an app of before: the three at the right", async () => {
  // Nothing told of the chrome yet in this module: the app's keys at the right.
  expect(await draw("windows", null)).toMatchObject({ left: 0, right: 3 });
});

test("a Mac's own over the rail: none of the page's, the place still marked", async () => {
  expect(await draw("darwin", { keys: "", inset: 0 })).toEqual({ left: 0, right: 0, marked: true, inset: "", room: "" });
});

test("a Mac's own over the page: their room kept at the left", async () => {
  expect(await draw("darwin", { keys: "", inset: 68 })).toMatchObject({ left: 0, right: 0, inset: "68px" });
});

test("a Mac's own at the window's top right: their room kept at the right", async () => {
  expect(await draw("darwin", { keys: "", inset: 0, right: 68 })).toMatchObject({ left: 0, right: 0, marked: true, room: "68px" });
});

test("the rail at the right in the portrait layout: the page's keys at the left", async () => {
  expect(await draw("windows", { keys: "left", inset: 0 })).toMatchObject({ left: 3, right: 0, marked: true });
});

test("the rail at the top hidden in the portrait layout: close alone, the rail's key's room", async () => {
  expect(await draw("linux", { keys: "close", inset: 48 })).toMatchObject({ left: 0, right: 1, inset: "48px" });
});
