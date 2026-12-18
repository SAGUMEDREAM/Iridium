import { Toast } from "@base-ui/react/toast";
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, ApiError, queryClient } from "../src/api/client";
import type { LinkConfirmation, Me } from "../src/api/types.gen";
import { setLang, t } from "../src/i18n";
import { LinkConfirmDialog } from "../src/linkconfirm";
import { agentsQ } from "../src/data";
import { setCarried } from "../src/store";
import { toasts } from "../src/toast";
import { ConfirmCard } from "../src/confirms";
import { LinkDetail, LoginDetail } from "../src/manage";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = {
  id: "home/k1",
  name: "kumo",
  app: "home",
  node: "home",
  login: "k1",
  local: true,
  web: true,
  public: true,
  admin: true,
  bash: true,
  master: true,
  usedToday: 0,
};

let mount: HTMLDivElement;
let root: ReturnType<typeof createRoot>;

async function draw(node: ReactNode) {
  await act(async () => {
    root.render(
      <QueryClientProvider client={queryClient}>
        <Toast.Provider toastManager={toasts}>
          <Tooltip.Provider>{node}</Tooltip.Provider>
        </Toast.Provider>
      </QueryClientProvider>,
    );
  });
}

async function click(el: Element) {
  await act(async () => {
    el.dispatchEvent(new MouseEvent("click", { bubbles: true }));
  });
}

beforeEach(() => {
  setLang("zh");
  queryClient.clear();
  queryClient.setQueryData(["me"], ME);
  queryClient.setQueryData(["apps"], { apps: [{ id: "host", name: "Kumo-2", type: "host", host: true, online: true, computer: { agents: [{ agent: "claude", version: "1.0.0" }] } }], logins: [], links: [], invites: [], joined: [], ownName: "Kumo-2" });
  queryClient.setQueryData(agentsQ.queryKey, [
    { agent: "claude", modes: [] },
    { agent: "codex", modes: [], missing: true },
    { agent: "agy", modes: [] },
  ]);
  queryClient.setQueryData(["workspaces"], []);
  setCarried("guilds", { guilds: [{ id: 10, name: "Iridium 开发", path: "/w/ir" }, { id: 11, name: "测试组", path: "/w/t" }], folders: [] });
  setCarried("list", [
    { id: "c1", title: "Alpha", agent: "", cwd: "/w/ir", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace: 10 } as never,
    { id: "c2", title: "Beta", agent: "", cwd: "/w/t", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace: 11 } as never,
  ]);
  mount = document.createElement("div");
  document.body.appendChild(mount);
  root = createRoot(mount);
});

afterEach(() => {
  act(() => root.unmount());
  mount.remove();
  vi.restoreAllMocks();
});

describe("LinkConfirmDialog", () => {
  test("one-way confirmation omits back and hides share-back switch", async () => {
    const confirmLink = vi.spyOn(api, "confirmLink").mockResolvedValue({ ok: true });
    const onClose = vi.fn();
    const req: LinkConfirmation = {
      name: "FriendPC",
      by: { id: "peer/a1", name: "Alex" },
      login: "kumo",
      admin: true,
    };
    await draw(<LinkConfirmDialog code="c1" request={req} onClose={onClose} />);
    expect(mount.textContent).toContain("FriendPC");
    expect(mount.textContent).toContain("Alex");
    expect(mount.textContent).toContain(t("link.oneWay"));
    expect(mount.querySelector('[role="switch"]')).toBeNull();
    const btn = [...mount.querySelectorAll("button")].find((b) => b.textContent?.includes(t("link.confirmAction")))!;
    await click(btn);
    expect(confirmLink).toHaveBeenCalledWith({ code: "c1" });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  test("two-way confirmation renders LinkGroupPicker and sends back: null when unchecked", async () => {
    const confirmLink = vi.spyOn(api, "confirmLink").mockResolvedValue({ ok: true });
    const onClose = vi.fn();
    const req: LinkConfirmation = {
      name: "BobPC",
      by: { id: "peer/b1", name: "Bob" },
      login: "kumo",
      admin: true,
      back: {},
      agents: ["claude", "agy"],
      groups: [{ id: 10, name: "Iridium 开发" }],
    };
    await draw(<LinkConfirmDialog code="c2" request={req} onClose={onClose} />);
    expect(mount.querySelector('[data-link-groups-more]')).not.toBeNull();
    const sw = mount.querySelector('[role="switch"]')!;
    expect(sw.getAttribute("aria-checked")).toBe("true");
    await click(sw);
    expect(sw.getAttribute("aria-checked")).toBe("false");
    const btn = [...mount.querySelectorAll("button")].find((b) => b.textContent?.includes(t("link.confirmAction")))!;
    await click(btn);
    expect(confirmLink).toHaveBeenCalledWith({ code: "c2", back: null });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  test("two-way confirmation sends chosen agents and groups", async () => {
    const confirmLink = vi.spyOn(api, "confirmLink").mockResolvedValue({ ok: true });
    const onClose = vi.fn();
    const req: LinkConfirmation = {
      name: "BobPC",
      by: { id: "peer/b1", name: "Bob" },
      login: "kumo",
      admin: true,
      back: {},
    };
    await draw(<LinkConfirmDialog code="c3" request={req} onClose={onClose} />);
    await click(mount.querySelector('button[role="checkbox"][aria-label="Claude"]')!);
    const grp = [...mount.querySelectorAll('[role="group"] button')].find((b) => b.textContent?.includes("Iridium 开发"))!;
    await click(grp);
    const btn = [...mount.querySelectorAll("button")].find((b) => b.textContent?.includes(t("link.confirmAction")))!;
    await click(btn);
    expect(confirmLink).toHaveBeenCalledWith({
      code: "c3",
      back: { all: false, groups: [10], offered: [{ login: "claude", agent: "claude" }] },
    });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  test("error states show concise status and close button", async () => {
    await draw(<LinkConfirmDialog code="" onClose={() => {}} />);
    expect(mount.textContent).toContain(t("link.confirmMissing"));
    await draw(<LinkConfirmDialog code="bad" error={new ApiError(422, "gone")} onClose={() => {}} />);
    expect(mount.textContent).toContain(t("link.confirmInvalid"));
    await draw(<LinkConfirmDialog code="bad" error={new ApiError(403, "no")} onClose={() => {}} />);
    expect(mount.textContent).toContain(t("link.confirmAuth"));
  });

  test("LoginDetail exposes copyable node/login ID, pending LinkDetail hides pair-code copy, and PairCard shows sender name", async () => {
    queryClient.setQueryData(["github"], { bindings: [] });
    queryClient.setQueryData(["passkeys", "k1"], { passkeys: [] });
    queryClient.setQueryData(["devices", "k1"], { devices: [] });
    await draw(<LoginDetail l={{ app: "home", id: "k1", name: "kumo", approvedAt: 1, online: true } as never} />);
    expect(mount.textContent).toContain("home/k1");

    await draw(
      <LinkDetail
        l={{
          id: "lk-p",
          name: "peer.example",
          url: "https://peer.example",
          pairing: "pending",
          confirm: "https://peer.example/_ir/link?code=xyz",
          offered: [],
        } as never}
      />,
    );
    expect(mount.textContent).toContain("https://peer.example/_ir/link?code=xyz");
    expect(mount.textContent).toContain(t("link.copyConfirm"));
    expect(mount.textContent).toContain(t("link.openConfirm"));
    expect(mount.textContent).not.toContain("配对码");

    await draw(
      <ConfirmCard
        at="x"
        c={{
          id: "n-lk",
          kind: "link_confirm",
          name: "FriendPC",
          asker: "peer/a1",
          createdAt: 1,
          expiresAt: 2,
          pair: { name: "FriendPC", type: "iridium", node: "peer", login: { id: "peer/a1", name: "Alex" } },
        } as never}
      />,
    );
    expect(mount.textContent).toContain("Alex");
    expect(mount.textContent).toContain("peer/a1");
  });
});
