// Mobile bottom panel expand/restore (sheet.tsx, file-window.tsx): clicking expand hides the top
// drag handle and snaps flush to 100dvh across Sheet and FileWindow, persists across panels, and
// restores cleanly from any panel's tucked top-right restore button.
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
              <div>settings</div>
            </FileWindow>
          </Dialog.Root>
        </Tooltip.Provider>,
      );
    });

    const sheetEl = host.querySelector<HTMLElement>(".phone-sheet")!;
    const winEl = document.querySelector<HTMLElement>(".win")!;
    expect(sheetEl).toBeTruthy();
    expect(winEl).toBeTruthy();

    // Initially not maximized: both show the drag handle with an expand button.
    expect(sheetEl.hasAttribute("data-maximized")).toBe(false);
    expect(winEl.hasAttribute("data-maximized")).toBe(false);
    expect(sheetEl.querySelector("[data-phone-handle]")).toBeTruthy();
    expect(winEl.querySelector("[data-phone-handle]")).toBeTruthy();

    // Click expand on Sheet -> both Sheet and FileWindow maximize and hide their handles.
    const expandBtn = sheetEl.querySelector<HTMLButtonElement>('[data-phone-max="expand"]')!;
    expect(expandBtn).toBeTruthy();
    act(() => {
      expandBtn.click();
    });

    expect(getPhonePanelMaximized()).toBe(true);
    expect(localStorage.getItem("sheetMax.phone")).toBe("1");
    expect(sheetEl.hasAttribute("data-maximized")).toBe(true);
    expect(sheetEl.className).toContain("rounded-t-none");
    expect(sheetEl.className).toContain("border-t-0");
    expect(sheetEl.querySelector("[data-phone-handle]")).toBeNull();
    expect(sheetEl.querySelector('[data-phone-max="restore"]')).toBeTruthy();

    expect(winEl.hasAttribute("data-maximized")).toBe(true);
    expect(winEl.querySelector("[data-phone-handle]")).toBeNull();
    const winRestore = winEl.querySelector<HTMLButtonElement>('[data-phone-max="restore"]')!;
    expect(winRestore).toBeTruthy();
    expect(winEl.querySelector("[data-window-close]")).toBeTruthy();

    // Click restore on FileWindow -> both panels restore and handles return.
    act(() => {
      winRestore.click();
    });

    expect(getPhonePanelMaximized()).toBe(false);
    expect(localStorage.getItem("sheetMax.phone")).toBeNull();
    expect(sheetEl.hasAttribute("data-maximized")).toBe(false);
    expect(sheetEl.querySelector("[data-phone-handle]")).toBeTruthy();
    expect(winEl.hasAttribute("data-maximized")).toBe(false);
    expect(winEl.querySelector("[data-phone-handle]")).toBeTruthy();

    act(() => root.unmount());
    host.remove();
  });

  test("expand and restore buttons scroll 1:1 with panel content instead of staying fixed", () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);

    act(() => {
      root.render(
        <Tooltip.Provider>
          <Sheet open setOpen={() => {}} size="half" name="phone" from={() => true} label="会话" onHeight={() => {}}>
            <div data-scroller className="overflow-y-auto">
              <div data-horiz />
            </div>
          </Sheet>
          <Dialog.Root open>
            <FileWindow>
              <div data-win-scroller className="overflow-y-auto" />
            </FileWindow>
          </Dialog.Root>
        </Tooltip.Provider>,
      );
    });

    const sheetEl = host.querySelector<HTMLElement>(".phone-sheet")!;
    const sheetScroller = sheetEl.querySelector<HTMLElement>("[data-scroller]")!;
    const horiz = sheetEl.querySelector<HTMLElement>("[data-horiz]")!;
    const expandWrap = sheetEl.querySelector<HTMLElement>('[data-phone-max="expand"]')!.parentElement!;

    // Scrolling content moves the expand button upward with the list.
    sheetScroller.scrollTop = 48;
    act(() => {
      sheetScroller.dispatchEvent(new Event("scroll"));
    });
    expect(expandWrap.style.transform).toBe("translate3d(0, -48px, 0)");
    expect(expandWrap.style.pointerEvents).toBe("none");

    // Horizontal swipe scroll event (scrollTop === 0 on another element) must not reset it.
    act(() => {
      horiz.dispatchEvent(new Event("scroll"));
    });
    expect(expandWrap.style.transform).toBe("translate3d(0, -48px, 0)");

    // Scrolling back to top brings it back cleanly.
    sheetScroller.scrollTop = 0;
    act(() => {
      sheetScroller.dispatchEvent(new Event("scroll"));
    });
    expect(expandWrap.style.transform).toBe("");
    expect(expandWrap.style.pointerEvents).toBe("");

    // Maximize -> restore buttons in both Sheet and FileWindow scroll with their content.
    act(() => {
      sheetEl.querySelector<HTMLButtonElement>('[data-phone-max="expand"]')!.click();
    });
    const sheetRestoreWrap = sheetEl.querySelector<HTMLElement>('[data-phone-max="restore"]')!.parentElement!;
    sheetScroller.scrollTop = 32;
    act(() => {
      sheetScroller.dispatchEvent(new Event("scroll"));
    });
    expect(sheetRestoreWrap.style.transform).toBe("translate3d(0, -32px, 0)");

    const winEl = document.querySelector<HTMLElement>(".win")!;
    const winScroller = winEl.querySelector<HTMLElement>("[data-win-scroller]")!;
    const winRestoreWrap = winEl.querySelector<HTMLElement>('[data-phone-max="restore"]')!.parentElement!;
    winScroller.scrollTop = 64;
    act(() => {
      winScroller.dispatchEvent(new Event("scroll"));
    });
    expect(winRestoreWrap.style.transform).toBe("translate3d(0, -64px, 0)");
    expect(winRestoreWrap.style.pointerEvents).toBe("none");

    act(() => root.unmount());
    host.remove();
  });
});
