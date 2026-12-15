// Mobile session row swipe-to-reveal actions (swipe.tsx, sidebar.tsx): contextual action priority
// (mark done > mark read > pin/unpin) + archive/restore, native CSS Scroll Snap state sync,
// single-open-row coordination, tap-to-dismiss, and Inbox sheet click isolation.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Session, Side, SideRow } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { reset as resetPending } from "../src/pending";
import { InboxList, Sidebar, sessionSwipeActions } from "../src/sidebar";
import { setCarried } from "../src/store";
import { resetSwipe } from "../src/swipe";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

const ses = (id: string, extra: Partial<Session> = {}): Session =>
  ({
    id,
    cwd: "/w",
    updatedAt: 1000,
    agent: "claude",
    status: "idle",
    hosted: false,
    live: false,
    workspace: 1,
    channel: true,
    name: `Chat ${id}`,
    ...extra,
  }) as Session;

const sideRow = (id: string, extra: Partial<SideRow> = {}): SideRow => ({
  id,
  title: `Chat ${id}`,
  agent: "claude",
  lamp: "idle",
  updatedAt: 1000,
  ...extra,
});

const side = (extra: Partial<Side> = {}): Side => ({ needs: [], running: [], done: [], favs: [], ...extra });

function mount(node: React.ReactElement) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  act(() => root.render(node));
  return {
    host,
    unmount: () => {
      act(() => root.unmount());
      host.remove();
    },
  };
}

function swipeLeft(row: HTMLElement) {
  const panel = row.querySelector<HTMLElement>("[data-swipe-actions]")!;
  Object.defineProperty(panel, "offsetWidth", { configurable: true, value: 150 });
  act(() => {
    const send = (name: string, x: number) => row.dispatchEvent(new PointerEvent(name, {
      bubbles: true, pointerId: 1, pointerType: "touch", isPrimary: true, button: 0, clientX: x, clientY: 20,
    }));
    send("pointerdown", 200);
    send("pointermove", 70);
    send("pointerup", 70);
  });
}

describe("sessionSwipeActions", () => {
  beforeEach(() => {
    resetPending();
    vi.restoreAllMocks();
  });

  test("prioritizes mark done > mark read > pin/unpin alongside archive", () => {
    const needBoth = sessionSwipeActions(ses("a", { needs: "confirm plan" }), { full: true, unread: 3, at: true });
    expect(needBoth.map((x) => [x.key, x.label, x.tone])).toEqual([
      ["done", t("menu.markDone"), "done"],
      ["archive", t("menu.archive"), "archive"],
    ]);

    const unreadOnly = sessionSwipeActions(ses("b"), { full: true, unread: 2, at: false });
    expect(unreadOnly.map((x) => [x.key, x.label, x.tone])).toEqual([
      ["read", t("menu.markRead"), "read"],
      ["archive", t("menu.archive"), "archive"],
    ]);

    const atOnly = sessionSwipeActions(ses("c"), { full: true, unread: 0, at: true });
    expect(atOnly.map((x) => [x.key, x.label, x.tone])).toEqual([
      ["read", t("menu.markRead"), "read"],
      ["archive", t("menu.archive"), "archive"],
    ]);

    const idle = sessionSwipeActions(ses("d"), { full: true, unread: 0, at: false });
    expect(idle.map((x) => [x.key, x.label, x.tone])).toEqual([
      ["pin", t("menu.pin"), "pin"],
      ["archive", t("menu.archive"), "archive"],
    ]);

    const pinned = sessionSwipeActions(ses("e", { pinned: true }), { full: true, unread: 0, at: false });
    expect(pinned.map((x) => [x.key, x.label, x.tone])).toEqual([
      ["unpin", t("menu.unpin"), "pin"],
      ["archive", t("menu.archive"), "archive"],
    ]);
  });

  test("handles archived, gone, guest, and far-node sessions", () => {
    expect(sessionSwipeActions(ses("a", { archived: true }), { full: true, unread: 0, at: false }).map((x) => x.key)).toEqual(["unarchive"]);
    expect(sessionSwipeActions(ses("b", { archived: true, gone: true }), { full: true, unread: 0, at: false }).map((x) => x.key)).toEqual(["recheck"]);
    expect(sessionSwipeActions(ses("c"), { full: false, unread: 0, at: false }).map((x) => x.key)).toEqual(["pin"]);
    expect(sessionSwipeActions(ses("d", { archived: true }), { full: false, unread: 0, at: false })).toEqual([]);
    expect(sessionSwipeActions(ses("peer/ch1"), { full: false, unread: 1, at: false }).map((x) => x.key)).toEqual(["read", "archive"]);
  });

  test("runs the same API mutations as sessionActions", async () => {
    const patchChannel = vi.spyOn(api, "patchChannel").mockResolvedValue(undefined as never);
    const patch = vi.spyOn(api, "patch").mockResolvedValue(undefined as never);
    const read = vi.spyOn(api, "read").mockResolvedValue(undefined as never);

    const sNeed = ses("s1", { needs: "review" });
    setCarried("list", [sNeed]);
    const actsNeed = sessionSwipeActions(sNeed, { full: true, unread: 0, at: false });
    actsNeed[0]!.run();
    actsNeed[1]!.run();
    await Promise.resolve();
    expect(patchChannel).toHaveBeenCalledWith("s1", { need: "" });
    expect(patch).toHaveBeenCalledWith("s1", { archived: true }, true);

    const sUnread = ses("s2");
    setCarried("list", [sUnread]);
    sessionSwipeActions(sUnread, { full: true, unread: 4, at: false })[0]!.run();
    await Promise.resolve();
    expect(read).toHaveBeenCalledWith("s2", expect.any(Number));

    const sPin = ses("s3");
    setCarried("list", [sPin]);
    sessionSwipeActions(sPin, { full: true, unread: 0, at: false })[0]!.run();
    await Promise.resolve();
    expect(patch).toHaveBeenCalledWith("s3", { pinned: true }, true);
  });
});

describe("mobile SwipeRow integration", () => {
  beforeEach(() => {
    resetPending();
    resetSwipe();
    vi.restoreAllMocks();
    setCarried("side", undefined);
    setCarried("unread", {});
    setCarried("ats", {});
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
    vi.spyOn(api, "me").mockResolvedValue(LOCAL_ME as never);
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
    queryClient.setQueryData(["me"], LOCAL_ME);
  });

  afterEach(() => {
    resetSwipe();
  });

  function renderSidebar(phone: boolean, sessions: Session[], onSelect = vi.fn()) {
    setCarried("list", sessions);
    const tree = buildTree(sessions, [{ id: 1, name: "proj", path: "/w" }], "未归类", 0);
    return mount(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Sidebar
            tree={tree}
            expanded={() => true}
            toggle={() => {}}
            more={() => 0}
            showMore={() => {}}
            foldBack={() => {}}
            selected=""
            onSelect={onSelect}
            phone={phone}
            searching={false}
            search={null}
            onSearch={() => {}}
            confirms={[]}
            onConfirm={() => {}}
            wsPlus={(_w, el) => el}
            me={null}
            chatCode={() => {}}
            panelsCode={() => {}}
          />
        </Tooltip.Provider>
      </QueryClientProvider>,
    );
  }

  test("renders swipe rows on mobile layout only, never on desktop", () => {
    const sessions = [ses("s1"), ses("s2", { needs: "check" })];
    const desktop = renderSidebar(false, sessions);
    expect(desktop.host.querySelectorAll("[data-swipe-row]").length).toBe(0);
    desktop.unmount();

    const mobile = renderSidebar(true, sessions);
    const rows = mobile.host.querySelectorAll<HTMLElement>("[data-swipe-row]");
    expect(rows.length).toBe(2);
    // At rest, revealed action buttons are removed from keyboard tab order.
    const buttons = mobile.host.querySelectorAll<HTMLButtonElement>("[data-swipe-action]");
    expect(buttons.length).toBe(4);
    for (const b of buttons) expect(b.tabIndex).toBe(-1);
    mobile.unmount();
  });

  test("swipe open toggles tabIndex, closes other open row, dismisses on content tap, and runs actions", async () => {
    const patch = vi.spyOn(api, "patch").mockResolvedValue(undefined as never);
    const onSelect = vi.fn();
    const sessions = [ses("s1", { updatedAt: 2000 }), ses("s2", { updatedAt: 1000 })];
    const { host, unmount } = renderSidebar(true, sessions, onSelect);

    const [row1, row2] = [...host.querySelectorAll<HTMLElement>("[data-swipe-row]")];
    expect(row1).toBeTruthy();
    expect(row2).toBeTruthy();
    swipeLeft(row1!);
    expect(row1!.hasAttribute("data-swipe-open")).toBe(true);
    for (const b of row1!.querySelectorAll<HTMLButtonElement>("[data-swipe-action]")) {
      expect(b.tabIndex).toBe(0);
    }

    // Tapping row1's content while open closes it without opening the session.
    const row1Item = row1!.querySelector<HTMLElement>('[role="treeitem"]')!;
    act(() => {
      row1Item.click();
    });
    expect(onSelect).not.toHaveBeenCalled();
    expect(row1!.hasAttribute("data-swipe-open")).toBe(false);
    swipeLeft(row1!);
    expect(row1!.hasAttribute("data-swipe-open")).toBe(true);
    swipeLeft(row2!);
    expect(row1!.hasAttribute("data-swipe-open")).toBe(false);
    expect(row2!.hasAttribute("data-swipe-open")).toBe(true);

    // Clicking Archive on row2 runs the archive patch without selecting the row.
    const archiveBtn = row2!.querySelector<HTMLButtonElement>('[data-swipe-action="archive"]')!;
    await act(async () => {
      archiveBtn.click();
      await Promise.resolve();
    });
    expect(patch).toHaveBeenCalledWith("s2", { archived: true }, true);
    expect(onSelect).not.toHaveBeenCalled();

    unmount();
  });

  test("mobile Inbox sheet supports swipe actions without closing the sheet", async () => {
    const patchChannel = vi.spyOn(api, "patchChannel").mockResolvedValue(undefined as never);
    const sNeed = ses("n1", { needs: "reply needed" });
    const sDone = ses("d1");
    setCarried("list", [sNeed, sDone]);
    setCarried("side", side({ needs: [sideRow("n1", { needs: "reply needed", mine: true })], done: [sideRow("d1")] }));

    const close = vi.fn();
    const onSelect = vi.fn();
    const { host, unmount } = mount(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <InboxList sheet selected="" onSelect={onSelect} onConfirm={() => {}} chatCode={() => {}} close={close} />
        </Tooltip.Provider>
      </QueryClientProvider>,
    );

    const swipeRows = [...host.querySelectorAll<HTMLElement>("[data-swipe-row]")];
    expect(swipeRows.length).toBe(2);
    const needRow = swipeRows[0]!;
    const doneBtn = needRow.querySelector<HTMLButtonElement>('[data-swipe-action="done"]')!;
    expect(doneBtn).toBeTruthy();

    swipeLeft(needRow);
    await act(async () => {
      doneBtn.click();
      await Promise.resolve();
    });

    expect(patchChannel).toHaveBeenCalledWith("n1", { need: "" });
    expect(close).not.toHaveBeenCalled();
    expect(onSelect).not.toHaveBeenCalled();
    // Optimistically cleared from Inbox needs while keeping the remaining done row interactive.
    expect(host.querySelectorAll("[data-swipe-row]").length).toBe(1);

    // Clicking the remaining closed row in Inbox still selects it and closes the sheet.
    const item = host.querySelector<HTMLElement>('[data-swipe-row] [role="treeitem"]')!;
    act(() => {
      item.click();
    });
    expect(onSelect).toHaveBeenCalledWith("d1");
    expect(close).toHaveBeenCalledTimes(1);

    unmount();
  });

  // On a computer in the portrait layout (kumo #277): a mouse drag and a touchpad's two fingers.
  describe("on a computer", () => {
    const realMatrix = (globalThis as { DOMMatrixReadOnly?: unknown }).DOMMatrixReadOnly;
    beforeEach(() => {
      // jsdom has no DOMMatrix: a row's translate3d read back as a matrix's m41.
      (globalThis as { DOMMatrixReadOnly?: unknown }).DOMMatrixReadOnly = class {
        m41: number;
        constructor(t: string) {
          this.m41 = Number(/translate3d\((-?[\d.]+)px/.exec(t)?.[1] ?? 0);
        }
      };
    });
    afterEach(() => {
      (globalThis as { DOMMatrixReadOnly?: unknown }).DOMMatrixReadOnly = realMatrix;
      vi.useRealTimers();
    });
    const rowOf = (host: HTMLElement) => {
      const row = host.querySelector<HTMLElement>("[data-swipe-row]")!;
      Object.defineProperty(row.querySelector("[data-swipe-actions]")!, "offsetWidth", { configurable: true, value: 150 });
      return row;
    };
    const mouse = (row: HTMLElement, name: string, x: number, y = 20) =>
      row.dispatchEvent(new PointerEvent(name, { bubbles: true, cancelable: true, pointerId: 1, pointerType: "mouse", isPrimary: true, button: 0, clientX: x, clientY: y }));
    const dragStart = (row: HTMLElement, x: number, y = 20) => {
      const target = row.querySelector('[role="treeitem"]')!;
      const e = Object.assign(new Event("dragstart", { bubbles: true, cancelable: true }), { clientX: x, clientY: y, dataTransfer: { setData() {}, effectAllowed: "" } });
      act(() => void target.dispatchEvent(e));
      return e.defaultPrevented;
    };

    test("a mouse dragged left opens the row and right puts it back; the click after a drag opens nothing; a click still opens the row", () => {
      const onSelect = vi.fn();
      const { host, unmount } = renderSidebar(true, [ses("s1")], onSelect);
      const row = rowOf(host);
      act(() => {
        mouse(row, "pointerdown", 200);
        mouse(row, "pointermove", 196);
      });
      // The row's own drag (to another place) starts a few px in: across, it is the swipe's.
      expect(dragStart(row, 196)).toBe(true);
      act(() => {
        mouse(row, "pointermove", 120);
        mouse(row, "pointermove", 70);
      });
      expect(document.documentElement.style.userSelect).toBe("none");
      act(() => void mouse(row, "pointerup", 70));
      expect(row.hasAttribute("data-swipe-open")).toBe(true);
      expect(document.documentElement.style.userSelect).toBe("");
      act(() => row.querySelector<HTMLElement>('[role="treeitem"]')!.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 })));
      expect(onSelect).not.toHaveBeenCalled();
      act(() => {
        mouse(row, "pointerdown", 70);
        mouse(row, "pointermove", 80);
        mouse(row, "pointermove", 200);
        mouse(row, "pointerup", 200);
      });
      expect(row.hasAttribute("data-swipe-open")).toBe(false);
      // A click with no drag opens the row.
      act(() => {
        mouse(row, "pointerdown", 100);
        mouse(row, "pointerup", 100);
        row.querySelector<HTMLElement>('[role="treeitem"]')!.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
      });
      expect(onSelect).toHaveBeenCalledWith("s1");
      unmount();
    });

    test("a mouse dragged down a row moves it to another place, as before: the swipe gives way", () => {
      const { host, unmount } = renderSidebar(true, [ses("s1")]);
      const row = rowOf(host);
      act(() => {
        mouse(row, "pointerdown", 200, 20);
        mouse(row, "pointermove", 199, 25);
      });
      expect(dragStart(row, 199, 25)).toBe(false);
      expect(row.hasAttribute("data-swipe-open")).toBe(false);
      unmount();
    });

    test("two fingers across a row open it and back across put it back; up or down they scroll the list", () => {
      vi.useFakeTimers();
      const { host, unmount } = renderSidebar(true, [ses("s1")]);
      const row = rowOf(host);
      const wheel = (dx: number, dy: number) => {
        const e = new WheelEvent("wheel", { bubbles: true, cancelable: true, deltaX: dx, deltaY: dy });
        act(() => void row.dispatchEvent(e));
        return e.defaultPrevented;
      };
      // Up or down: the list's.
      expect(wheel(2, 30)).toBe(false);
      expect(wheel(0, 30)).toBe(false);
      act(() => void vi.advanceTimersByTime(400));
      expect(row.hasAttribute("data-swipe-open")).toBe(false);
      // A scroll up whose first steps went a pixel sideways (kumo #501): the list's still.
      vi.setSystemTime(Date.now() + 1000);
      expect(wheel(1, 0)).toBe(false);
      expect(wheel(2, 1)).toBe(false);
      expect(wheel(1, -12)).toBe(false);
      expect(wheel(2, -30)).toBe(false);
      act(() => void vi.advanceTimersByTime(400));
      expect(row.hasAttribute("data-swipe-open")).toBe(false);
      // A pause, then across, past half of the keys' width: open once they stop.
      vi.setSystemTime(Date.now() + 1000);
      expect(wheel(30, 2)).toBe(true);
      wheel(30, 0);
      wheel(30, 0);
      act(() => void vi.advanceTimersByTime(400));
      expect(row.hasAttribute("data-swipe-open")).toBe(true);
      // Back the other way: put back.
      vi.setSystemTime(Date.now() + 1000);
      wheel(-60, 0);
      wheel(-60, 0);
      act(() => void vi.advanceTimersByTime(400));
      expect(row.hasAttribute("data-swipe-open")).toBe(false);
      // Across, less than half: back as it was.
      vi.setSystemTime(Date.now() + 1000);
      wheel(40, 0);
      act(() => void vi.advanceTimersByTime(400));
      expect(row.hasAttribute("data-swipe-open")).toBe(false);
      unmount();
    });
  });
});
