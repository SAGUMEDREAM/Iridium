import { Dialog } from "@base-ui/react/dialog";
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { FileWindow } from "../src/file-window";
import { getPhonePanelMaximized, resetPhonePanelMaximized, Sheet } from "../src/sheet";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

function setPhoneMatch(on: boolean) {
  window.matchMedia = ((query: string) =>
    ({
      matches: on && query.includes("519px"),
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }) as MediaQueryList) as typeof window.matchMedia;
}

describe("mobile bottom panel maximize and restore", () => {
  let origMatchMedia: typeof window.matchMedia;

  beforeEach(() => {
    origMatchMedia = window.matchMedia;
    setPhoneMatch(true);
    resetPhonePanelMaximized();
  });

  afterEach(() => {
    act(() => resetPhonePanelMaximized());
    window.matchMedia = origMatchMedia;
  });

  test("expanding Sheet hides handle, syncs FileWindow, persists, and restoring from FileWindow syncs back", () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);

    act(() => {
      root.render(
        <Tooltip.Provider>
          <Sheet open setOpen={() => {}} size="half" name="phone" from={() => true} label="会话" onHeight={() => {}}>
            <div>sessions</div>
          </Sheet>
          <Dialog.Root open>
            <FileWindow>
              <div data-content="">settings</div>
            </FileWindow>
          </Dialog.Root>
        </Tooltip.Provider>,
      );
    });

    const sheetEl = host.querySelector<HTMLElement>(".phone-sheet")!;
    const winEl = document.querySelector<HTMLElement>(".win")!;
    expect(sheetEl).toBeTruthy();
    expect(winEl).toBeTruthy();

    const handle = sheetEl.querySelector<HTMLElement>("[data-phone-handle]")!;
    const tap = () => act(() => {
      handle.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
    });
    tap();
    expect(getPhonePanelMaximized()).toBe(false);
    tap();
    expect(getPhonePanelMaximized()).toBe(true);
    expect(localStorage.getItem("sheetMax.phone")).toBe("1");
    for (const panel of [sheetEl, winEl]) {
      expect(panel.hasAttribute("data-maximized")).toBe(true);
      expect(panel.querySelector("[data-phone-handle]")).toBeNull();
    }
    expect(winEl.querySelector("[data-window-close]")).toBeTruthy();

    function pull(target: HTMLElement) {
      act(() => {
        const point = (clientY: number) => ({ clientX: 100, clientY });
        target.dispatchEvent(new TouchEvent("touchstart", { bubbles: true, touches: [point(10) as Touch] }));
        target.dispatchEvent(new TouchEvent("touchend", { bubbles: true, changedTouches: [point(150) as Touch] }));
      });
    }
    const content = winEl.querySelector<HTMLElement>("[data-content]")!;
    content.scrollTop = 80;
    pull(content);
    expect(winEl.querySelector("[data-phone-handle]")).toBeNull();
    content.scrollTop = 0;
    pull(content);
    expect(getPhonePanelMaximized()).toBe(true);
    expect(sheetEl.querySelector("[data-phone-handle]")).toBeNull();
    const grip = winEl.querySelector<HTMLElement>("[data-phone-handle]")!;
    expect(grip).toBeTruthy();
    pull(grip);
    expect(localStorage.getItem("sheetMax.phone")).toBeNull();
    for (const panel of [sheetEl, winEl]) {
      expect(panel.hasAttribute("data-maximized")).toBe(false);
      expect(panel.querySelector("[data-phone-handle]")).toBeTruthy();
    }

    act(() => root.unmount());
    host.remove();
  });
});
