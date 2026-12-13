// Mobile FileWindow explicit top-right × close button and MobileCapsule three-state behavior:
//   - PHONE FileWindow shows explicit top-right × (no blind-spot data-window-top); desktop .win
//     and PopSurface keep zero × close keys.
//   - State A: live channel pulse (stage + steps), pending approval jump, and idle return.
//   - State B: AgentsBoard phone multi-select takeover with SureKey-parity two-step confirmation.
//   - State C: damped 1:1 vertical swipe-up (>= 36px) dismisses active FileWindow; < 36px cancels;
//              prefers-reduced-motion skips spatial drag transforms while preserving dismissal.
import { Dialog } from "@base-ui/react/dialog";
import { Popover } from "@base-ui/react/popover";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, useState, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { AgentsBoard } from "../src/agentsboard";
import { managedQ } from "../src/agentsopen";
import { api, queryClient } from "../src/api/client";
import type { ManagedAgent, Me, Need } from "../src/api/types.gen";
import { FileWindow } from "../src/file-window";
import { setLang, t } from "../src/i18n";
import { HandDirectoryBar } from "../src/chat/channel/hand";
import { toggle, undeal } from "../src/chat/channel/picks";
import { ChangelogMount, closeChangelog } from "../src/home/version";
import { compactQuotaBars, pagesOf } from "../src/mobiledock";
import { MobileCapsule, setCapsuleBatch, setCapsulePulse } from "../src/mobilecapsule";
import { RoleBoard } from "../src/roleboard";
import { showRole } from "../src/rolesopen";
import { setCarried } from "../src/store";
import { PHONE, PopSurface } from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = { id: "u1", name: "kumo", app: "", node: "", admin: true, bash: true, usedToday: 0, public: false };
const roots: Root[] = [];

function stubMedia({ phone, reduced = false }: { phone: boolean; reduced?: boolean }) {
  vi.stubGlobal("matchMedia", (q: string) => ({
    matches: (q === PHONE && phone) || (q.includes("prefers-reduced-motion") && reduced),
    media: q,
    onchange: null,
    addEventListener() {},
    removeEventListener() {},
    addListener() {},
    removeListener() {},
    dispatchEvent: () => false,
  }));
}

function draw(node: ReactNode) {
  const host = document.createElement("div");
  document.body.appendChild(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => {
    root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>);
  });
  return host;
}

function makeAgents(): ManagedAgent[] {
  const now = new Date();
  const baseToday = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 12, 0).getTime();
  const hour = 3_600_000;
  return [
    { id: "w1", name: "Runner", status: "running", agent: "claude", updatedAt: baseToday - hour, in: [{ id: "c1", name: "Dev" }] },
    { id: "t1", name: "TodayOne", status: "idle", agent: "claude", updatedAt: baseToday - 2 * hour, in: [{ id: "c2", name: "General" }] },
    { id: "t2", name: "TodayTwo", status: "idle", agent: "codex", updatedAt: baseToday - 3 * hour, in: [{ id: "c2", name: "General" }] },
    { id: "old1", name: "OldYear", status: "idle", agent: "claude", updatedAt: new Date("2024-06-01T10:00").getTime() },
  ];
}

function pointer(target: EventTarget, type: string, clientX: number, clientY: number, pointerId = 1) {
  const ev = new PointerEvent(type, {
    bubbles: true,
    cancelable: true,
    clientX,
    clientY,
    pointerId,
    pointerType: "touch",
    button: 0,
  });
  act(() => {
    target.dispatchEvent(ev);
  });
}

beforeEach(() => {
  setLang("zh");
  queryClient.clear();
  queryClient.setQueryData(["me"], ME);
  queryClient.setQueryData(["apps"], { apps: [] });
  setCarried("list", [
    { id: "ch1", name: "Link 单向与名单 0.3.0", agent: "claude", status: "idle", createdAt: 1, updatedAt: 2, channel: true },
  ]);
  setCarried("needs", null);
  setCapsulePulse("ch1", null);
  setCapsuleBatch(null);
  showRole("");
});

afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.unstubAllGlobals();
  setCarried("list", null);
  setCarried("needs", null);
  setCapsulePulse("ch1", null);
  setCapsuleBatch(null);
  showRole("");
  document.documentElement.removeAttribute("data-dock-swap");
  document.body.innerHTML = "";
});

describe("FileWindow × close rule and subpage back navigation", () => {
  test("PHONE FileWindow renders explicit top-right × without data-window-top and closes on click", () => {
    stubMedia({ phone: true });
    let closed = 0;
    function Harness() {
      const [open, setOpen] = useState(true);
      return (
        <Dialog.Root open={open} onOpenChange={(o) => { setOpen(o); if (!o) closed++; }}>
          <FileWindow>
            <Dialog.Title>测试窗口</Dialog.Title>
          </FileWindow>
        </Dialog.Root>
      );
    }
    draw(<Harness />);

    expect(document.querySelector("[data-window-top]")).toBeNull();
    const closeBtn = document.querySelector<HTMLButtonElement>("[data-window-close]")!;
    expect(closeBtn).not.toBeNull();
    expect(closeBtn.getAttribute("aria-label")).toBe(t("nav.close"));

    act(() => closeBtn.click());
    expect(closed).toBe(1);
  });

  test("desktop FileWindow and PopSurface render zero × close buttons", () => {
    stubMedia({ phone: false });
    draw(
      <>
        <Dialog.Root open>
          <FileWindow>
            <Dialog.Title>桌面窗口</Dialog.Title>
          </FileWindow>
        </Dialog.Root>
        <Popover.Root open>
          <Popover.Trigger>锚点</Popover.Trigger>
          <PopSurface>小菜单内容</PopSurface>
        </Popover.Root>
      </>,
    );

    expect(document.querySelector("[data-window-close]")).toBeNull();
    expect(document.querySelector("[data-window-top]")).toBeNull();
    expect(document.querySelector(`button[aria-label="${t("nav.close")}"]`)).toBeNull();
  });

  test("PHONE PopSurface also keeps zero × close buttons, while RoleBoard child detail keeps top-left ‹ back", () => {
    stubMedia({ phone: true });
    queryClient.setQueryData(["roles", 0], [{ id: "r1", name: "设计角色", agent: "claude", persona: "UI" }]);
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude", modes: [] }]);
    queryClient.setQueryData(["choices", "claude", "roles"], { models: [], efforts: [] });
    queryClient.setQueryData(["choices", "claude", ""], { models: [], efforts: [] });
    queryClient.setQueryData(["personas"], []);
    showRole("r1");

    draw(
      <>
        <Popover.Root open>
          <Popover.Trigger>锚点</Popover.Trigger>
          <PopSurface>手机小弹层</PopSurface>
        </Popover.Root>
        <Dialog.Root open>
          <FileWindow size="l">
            <RoleBoard />
          </FileWindow>
        </Dialog.Root>
      </>,
    );

    // Only FileWindow has ×, never PopSurface.
    expect(document.querySelectorAll("[data-window-close]")).toHaveLength(1);
    const backBtn = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === t("role.title"))!;
    expect(backBtn).not.toBeUndefined();
    act(() => backBtn.click());
    expect(document.querySelector("h2")?.textContent).toContain(t("role.title"));
  });
});

describe("MobileCapsule States A, B, and C", () => {
  test("State A transitions between idle return, live channel pulse, and pending approval jump", () => {
    stubMedia({ phone: true });
    let closed = 0;
    const confirmed: Need[] = [];

    function Harness() {
      const [open, setOpen] = useState(true);
      return (
        <>
          <Dialog.Root open={false}>
            <FileWindow>
              <Dialog.Title>未打开的前置窗口</Dialog.Title>
            </FileWindow>
          </Dialog.Root>
          <Dialog.Root open={open} onOpenChange={(o) => { setOpen(o); if (!o) closed++; }}>
            <FileWindow>
              <Dialog.Title>用量</Dialog.Title>
            </FileWindow>
          </Dialog.Root>
          <Dialog.Root open={false}>
            <FileWindow>
              <Dialog.Title>未打开的后置窗口</Dialog.Title>
            </FileWindow>
          </Dialog.Root>
          <MobileCapsule under={{ name: "chat", id: "ch1" }} onConfirm={(c) => confirmed.push(c)} />
        </>
      );
    }
    draw(<Harness />);

    // 1. Idle state shows permanent home dock controls (quota, game, version — no dead return stick)
    const cap = document.querySelector<HTMLElement>("[data-mobile-capsule]")!;
    expect(cap).not.toBeNull();
    const idle = cap.querySelector("[data-capsule-state='idle']")!;
    expect(idle).not.toBeNull();
    expect(idle.querySelector("[data-dock-key='quota']")).not.toBeNull();
    expect(idle.querySelector("[data-dock-key='game']")).not.toBeNull();
    expect(idle.querySelector("[data-dock-key='version']")).not.toBeNull();
    expect(idle.querySelector("[data-dock-key='return']")).toBeNull();

    // 2. Live channel pulse (working agent + stage + steps)
    let jumped = 0;
    act(() => {
      setCapsulePulse("ch1", {
        work: { status: "running", who: "主程_Riku", stage: "思考中", steps: 3, jump: () => { jumped++; } },
      });
    });
    const pulseBtn = cap.querySelector<HTMLButtonElement>("[data-capsule-state='pulse']")!;
    expect(pulseBtn).not.toBeNull();
    expect(pulseBtn.textContent).toContain("主程_Riku");
    expect(pulseBtn.textContent).toContain("思考中 · 3 步");
    expect(pulseBtn.querySelector(".row-lamp[data-s='running']")).not.toBeNull();

    // 3. Pending approval takes priority over work pulse
    const need: Need = { id: "n1", kind: "app_join", name: "Otae-1 请求接入", asker: "Otae-1", createdAt: 1, expiresAt: 999999 };
    act(() => {
      setCarried("needs", { pending: [need] });
    });
    const askBtn = cap.querySelector<HTMLButtonElement>("[data-capsule-state='approval']")!;
    expect(askBtn).not.toBeNull();
    expect(askBtn.textContent).toContain("Otae-1 请求接入");
    expect(askBtn.querySelector(".row-lamp[data-s='needs']")).not.toBeNull();

    act(() => askBtn.click());
    expect(confirmed).toEqual([need]);
    expect(closed).toBe(1);
    expect(jumped).toBe(0);
  });

  test("State B takes over AgentsBoard phone multi-select bar with SureKey two-step confirmation and blur disarm", async () => {
    stubMedia({ phone: true });
    queryClient.setQueryData(managedQ(ME).queryKey, makeAgents());
    vi.spyOn(api, "managedAgents").mockResolvedValue(makeAgents());
    const archiveSpy = vi.spyOn(api, "archiveAgents").mockResolvedValue({ ids: ["t2", "old1"] } as never);

    draw(
      <>
        <Dialog.Root open>
          <FileWindow size="s">
            <AgentsBoard me={ME} close={() => {}} />
          </FileWindow>
        </Dialog.Root>
        <MobileCapsule under={{ name: "chat", id: "ch1" }} onConfirm={() => {}} />
      </>,
    );

    const dialog = document.querySelector<HTMLElement>("[role='dialog']")!;
    const cap = document.querySelector<HTMLElement>("[data-mobile-capsule]")!;

    // Enter multi-select and pick TodayTwo + older (2 rows across 1 channel).
    const multiBtn = [...dialog.querySelectorAll("button")].find((b) => b.textContent === t("msg.pick"))!;
    act(() => multiBtn.click());
    const olderBtn = dialog.querySelector<HTMLButtonElement>(`button[aria-label="${t("managed.pickOlder")} TodayTwo"]`)!;
    act(() => olderBtn.click());

    // Internal AgentsBoard footer is suppressed; MobileCapsule renders [data-agent-actions].
    expect(dialog.querySelector("[data-agent-actions]")).toBeNull();
    const actions = cap.querySelector<HTMLElement>("[data-agent-actions]")!;
    expect(actions).not.toBeNull();
    expect(actions.textContent).toContain(t("managed.picked", { n: 2 }));

    const archiveBtn = () => [...cap.querySelectorAll<HTMLButtonElement>("[data-agent-actions] button")].at(-1)!;
    expect(archiveBtn().textContent).toContain(t("managed.archive"));

    // First click arms confirmation in place without calling API.
    act(() => {
      archiveBtn().focus();
      archiveBtn().click();
    });
    expect(archiveSpy).not.toHaveBeenCalled();
    expect(archiveBtn().textContent).toContain(t("managed.confirm", { n: 2 }));

    // Blurring the armed button disarms it back to the initial action label.
    act(() => {
      archiveBtn().blur();
    });
    expect(archiveBtn().textContent).toContain(t("managed.archive"));

    // Re-arm and confirm on second press -> executes archiveAgents and returns capsule to State A.
    act(() => archiveBtn().click());
    expect(archiveBtn().textContent).toContain(t("managed.confirm", { n: 2 }));
    await act(async () => {
      archiveBtn().click();
    });
    expect(archiveSpy).toHaveBeenCalledWith(["t2", "old1"], true);
    expect(cap.querySelector("[data-agent-actions]")).toBeNull();
    expect(cap.querySelector("[data-capsule-state='idle']")).not.toBeNull();
  });

  test("State C damped 1:1 swipe-up cancels under 36px and dismisses at >= 36px", () => {
    stubMedia({ phone: true, reduced: false });
    let closed = 0;
    function Harness() {
      const [open, setOpen] = useState(true);
      return (
        <>
          <Dialog.Root open={open} onOpenChange={(o) => { setOpen(o); if (!o) closed++; }}>
            <FileWindow>
              <Dialog.Title>设置</Dialog.Title>
            </FileWindow>
          </Dialog.Root>
          <MobileCapsule under={{ name: "chat", id: "ch1" }} onConfirm={() => {}} />
        </>
      );
    }
    draw(<Harness />);

    const popup = document.querySelector<HTMLElement>("[role='dialog']")!;
    const cap = document.querySelector<HTMLElement>("[data-mobile-capsule]")!;

    // 1. Sub-threshold upward drag (24px < 36px) tracks 1:1 during move and springs back on release.
    pointer(cap, "pointerdown", 180, 800);
    pointer(window, "pointermove", 180, 776);
    expect(popup.style.transform).toContain("translateY(-24px)");
    pointer(window, "pointerup", 180, 776);
    expect(closed).toBe(0);
    expect(popup.style.transform).toBe("");

    // 2. Threshold upward drag (40px >= 36px) dismisses the active FileWindow.
    pointer(cap, "pointerdown", 180, 800);
    pointer(window, "pointermove", 180, 760);
    pointer(window, "pointerup", 180, 760);
    expect(closed).toBe(1);
  });

  test("State C under prefers-reduced-motion omits spatial transform while still dismissing at >= 36px", () => {
    stubMedia({ phone: true, reduced: true });
    let closed = 0;
    function Harness() {
      const [open, setOpen] = useState(true);
      return (
        <>
          <Dialog.Root open={open} onOpenChange={(o) => { setOpen(o); if (!o) closed++; }}>
            <FileWindow>
              <Dialog.Title>设置</Dialog.Title>
            </FileWindow>
          </Dialog.Root>
          <MobileCapsule under={{ name: "home" }} onConfirm={() => {}} />
        </>
      );
    }
    draw(<Harness />);

    const popup = document.querySelector<HTMLElement>("[role='dialog']")!;
    const cap = document.querySelector<HTMLElement>("[data-mobile-capsule]")!;

    pointer(cap, "pointerdown", 180, 800);
    pointer(window, "pointermove", 180, 756);
    expect(popup.style.transform).toBe("");
    expect(Number(popup.style.opacity)).toBeLessThan(1);
    pointer(window, "pointerup", 180, 756);
    expect(closed).toBe(1);
  });

  test("renders permanent useful dock controls while Sheet is open and supports swipe-down dismissal", () => {
    stubMedia({ phone: true });
    queryClient.setQueryData(["me"], { ...ME, local: true, shell: true });
    queryClient.setQueryData(["apps"], { apps: [{ id: "h1", name: "host", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    let sheetCloses = 0;
    let openedFiles = 0;
    draw(
      <MobileCapsule
        under={{ name: "home" }}
        onConfirm={() => {}}
        sheetOpen
        onSheet={() => { sheetCloses++; }}
        onOpenFiles={() => { openedFiles++; }}
      />,
    );

    const cap = document.querySelector<HTMLElement>("[data-mobile-capsule]")!;
    expect(cap).not.toBeNull();
    // Flush Sheet owns a full paper floor to bottom:0, so no stage veil may paint over Home's dock.
    expect(document.querySelector(".phone-stage-veil")).toBeNull();
    expect(cap.hasAttribute("data-dock-steady")).toBe(true);
    const sheetBtn = cap.querySelector<HTMLButtonElement>("[data-dock-key='sheet']")!;
    expect(sheetBtn.getAttribute("aria-pressed")).toBe("true");
    expect(cap.querySelector("[data-dock-key='quota']")).not.toBeNull();
    expect(cap.querySelector("[data-dock-key='term']")).not.toBeNull();
    expect(cap.querySelector("[data-dock-key='game']")).not.toBeNull();
    expect(cap.querySelector("[data-dock-key='version']")).not.toBeNull();
    const filesBtn = cap.querySelector<HTMLButtonElement>("[data-dock-key='files']")!;
    expect(filesBtn.getAttribute("aria-label")).toBe(t("home.files"));

    act(() => filesBtn.click());
    expect(openedFiles).toBe(1);
    expect(sheetCloses).toBe(1);
    expect(document.documentElement.hasAttribute("data-dock-swap")).toBe(true);

    pointer(cap, "pointerdown", 180, 760);
    pointer(window, "pointermove", 180, 804);
    pointer(window, "pointerup", 180, 804);
    expect(sheetCloses).toBe(2);
  });

  test("FileWindow keepMounted preserves panel DOM while hidden and excludes it from active dock host", async () => {
    stubMedia({ phone: true });
    let toggle!: (v: boolean) => void;
    function Harness() {
      const [open, setOpen] = useState(true);
      toggle = setOpen;
      return (
        <>
          <Dialog.Root open={open} onOpenChange={setOpen}>
            <FileWindow keepMounted>
              <Dialog.Title>常驻窗口</Dialog.Title>
              <div data-kept-body="">ready</div>
            </FileWindow>
          </Dialog.Root>
          <MobileCapsule under={{ name: "home" }} onConfirm={() => {}} />
        </>
      );
    }
    draw(<Harness />);

    expect(document.querySelector("[data-kept-body]")?.textContent).toBe("ready");
    expect(document.querySelector(".phone-stage-veil")).toBeNull();
    expect(document.querySelector("[data-mobile-capsule]")?.hasAttribute("data-dock-steady")).toBe(true);

    await act(async () => {
      toggle(false);
      await new Promise((r) => setTimeout(r, 30));
    });
    // Panel DOM stays mounted (closed/hidden) for instant reopen without remount flash.
    expect(document.querySelector("[data-kept-body]")?.textContent).toBe("ready");
    const popup = document.querySelector<HTMLElement>("[role='dialog']")!;
    expect(popup.hasAttribute("data-closed") || popup.hidden).toBe(true);
    expect(document.querySelector("[data-mobile-capsule]")).toBeNull();
  });

  test("compactQuotaBars merges multi-agent windows into two rows via barRows", () => {
    expect(compactQuotaBars(undefined)).toEqual([null, null]);
    expect(
      compactQuotaBars([
        { agent: "claude", group: "session", percent: 18 },
        { agent: "claude", group: "weekly", percent: 51 },
        { agent: "codex", group: "five_hour", percent: 64 },
        { agent: "codex", group: "seven_day", percent: 30 },
      ]),
    ).toEqual([64, 51]);
  });

  test("HandDirectoryBar keeps its fixed-height slot mounted across loading and remote-node card picks", () => {
    stubMedia({ phone: true });
    queryClient.setQueryData(["me"], { ...ME, local: true });
    setCarried("list", []);
    undeal("ch-empty");

    // Before session arrives, the fixed-height slot stays mounted and invisible instead of returning null.
    draw(<HandDirectoryBar channel="ch-empty" show />);
    const slot = () => document.querySelector<HTMLElement>("[data-hand-dir]");
    expect(slot()).not.toBeNull();
    expect(slot()!.hasAttribute("data-hidden")).toBe(true);
    expect(slot()!.className).toContain("invisible");

    // Once session loads, the slot becomes visible at the exact same height.
    act(() => {
      setCarried("list", [
        { id: "ch-empty", title: "", cwd: "/home/iridium/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never,
      ]);
    });
    expect(slot()).not.toBeNull();
    expect(slot()!.hasAttribute("data-hidden")).toBe(false);
    expect(slot()!.className).not.toContain("invisible");

    // Picking a remote-node (Link) role card keeps the slot mounted and invisible with no explanatory copy.
    act(() => {
      toggle("ch-empty", {
        key: "far:n1:kind:agy",
        name: "Toki",
        agent: "agy",
        node: { id: "n1", name: "starfx" },
        body: { node: "n1", agent: "agy" },
      });
    });
    expect(slot()).not.toBeNull();
    expect(slot()!.hasAttribute("data-hidden")).toBe(true);
    expect(slot()!.className).toContain("invisible");

    undeal("ch-empty");
  });

  test("clicking 历史 in MobileCapsule VersionKey opens the shared ChangelogMount window", () => {
    stubMedia({ phone: true });
    closeChangelog();
    queryClient.setQueryData(["changelog"], [{ version: "0.3.0", zh: [{ kind: "added", text: "统一底栏" }], en: [{ kind: "added", text: "Unified dock" }] }]);
    queryClient.setQueryData(["home"], { version: "0.3.0", days: [], online: [], quota: [] });
    let sheetCloses = 0;

    draw(
      <>
        <ChangelogMount />
        <MobileCapsule under={{ name: "home" }} onConfirm={() => {}} sheetOpen onSheet={() => { sheetCloses++; }} />
      </>,
    );

    const verBtn = document.querySelector<HTMLButtonElement>("[data-mobile-capsule] [data-dock-key='version']")!;
    expect(verBtn).not.toBeNull();
    act(() => verBtn.click());
    const histBtn = [...document.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent === t("home.history"))!;
    expect(histBtn).not.toBeNull();
    act(() => histBtn.click());

    expect(sheetCloses).toBe(1);
    expect(document.querySelector("[role='dialog']")?.textContent).toContain("统一底栏");
    act(() => closeChangelog());
  });

  test("horizontally scrollable bottom dock integrates Sheet header controls ahead of low-priority game/version", () => {
    stubMedia({ phone: true });
    queryClient.setQueryData(["me"], { ...ME, local: true, shell: true });
    queryClient.setQueryData(["apps"], { apps: [{ id: "h1", name: "host", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    let searched = 0;
    let openedSettings = 0;
    let sheetCloses = 0;
    draw(
      <MobileCapsule
        under={{ name: "home" }}
        onConfirm={() => {}}
        sheetOpen
        onSheet={() => { sheetCloses++; }}
        dockExtras={{
          inbox: <button type="button" data-dock-key="inbox">inbox</button>,
          plus: <button type="button" data-dock-key="plus">+</button>,
          searching: false,
          onSearch: () => { searched++; },
          onSettings: () => { openedSettings++; },
        }}
      />,
    );

    const cap = document.querySelector<HTMLElement>("[data-mobile-capsule]")!;
    const rail = cap.querySelector<HTMLElement>("[data-dock-rail]")!;
    expect(rail).not.toBeNull();
    expect(rail.className).toContain("snap-x");
    expect(rail.className).toContain("overflow-x-auto");
    // [≡] stays pinned outside the horizontal snap pager.
    expect(rail.querySelector("[data-dock-key='sheet']")).toBeNull();
    expect(cap.querySelector("[data-dock-key='sheet']")).not.toBeNull();
    expect(pagesOf([46, 46, 46, 62, 46, 46, 46, 46, 64], -1, 300)).toEqual([[0, 1, 2, 3, 4, 5], [6, 7, 8]]);

    const keys = [...rail.querySelectorAll<HTMLElement>("[data-dock-key]")].map((el) => el.getAttribute("data-dock-key"));
    expect(keys).toEqual(["plus", "inbox", "search", "quota", "term", "files", "settings", "game", "version"]);
    expect(cap.querySelector<HTMLElement>("[data-dock-key='sheet']")?.className).toContain("bg-(--wave-deep)");

    act(() => rail.querySelector<HTMLButtonElement>("[data-dock-key='search']")!.click());
    expect(searched).toBe(1);

    act(() => rail.querySelector<HTMLButtonElement>("[data-dock-key='settings']")!.click());
    expect(openedSettings).toBe(1);
    expect(sheetCloses).toBe(1);
  });
});
