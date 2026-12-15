// The desktop app's detail window beside a corner card (web/src/appwin/detail.tsx): the page's own
// ask card (chat/askcard.tsx), whole, answered through the app; its words the page's.
import { readFileSync } from "node:fs";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import DetailPage from "../src/appwin/detail";
import { Notice } from "../src/appwin/notice";
import { ASK_ZH } from "../src/appwin/askwords";
import { takeAppLang, w } from "../src/appwin/words";
import { en } from "../src/i18n/en";
import { zh } from "../src/i18n/zh";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => {
  delete (window as unknown as { _wails?: unknown })._wails;
  document.body.innerHTML = "";
  takeAppLang("zh");
});

const tell = (detail: unknown) => window.dispatchEvent(new CustomEvent("ir-app", { detail }));
const notice = { title: "部署", node: "此电脑", row: { id: "c1", title: "部署", agent: "claude", lamp: "waiting", updatedAt: 1 }, text: "运行命令 ls" };
const long = "rsync -av --delete ./dist/ deploy@example.com:/srv/www/" + "x".repeat(300);

async function open(detail: unknown) {
  const calls: string[] = [];
  (window as unknown as { _wails: { invoke: (m: string) => void } })._wails = { invoke: (m) => calls.push(m) };
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () => root.render(<DetailPage />));
  await act(async () => tell({ serial: 3, notice, detail, failed: false, lang: "zh", theme: "light" }));
  const sent = () => calls.filter((c) => c.startsWith("ir:detail:")).map((c) => JSON.parse(c.slice("ir:detail:".length)));
  return { host, sent };
}

const press = async (host: HTMLElement, text: string) => {
  const b = [...host.querySelectorAll("button")].find((x) => x.textContent?.trim() === text);
  expect(b, text).toBeTruthy();
  await act(async () => b!.click());
};

describe("the detail window", () => {
  test("an approval: its command whole, its keys, 打开频道 last", async () => {
    const ask = { requestId: "r1", kind: "permission", tool: "Bash", input: { command: long }, card: { id: "ask:s1:r1", kind: "permission", title: "Bash", summary: [], options: [] } };
    const { host, sent } = await open({ kind: "ask", ask, cwd: "/srv" });
    expect(sent()[0]).toEqual({ op: "hello" });
    expect(sent().find((m) => m.op === "ready")).toMatchObject({ serial: 3 });
    expect(host.textContent).toContain(long);
    const keys = [...host.querySelectorAll("button")].map((b) => b.textContent?.trim()).filter(Boolean);
    expect(keys.at(-1)).toBe("打开频道");
    expect(keys).toContain("拒绝");
    expect(keys).toContain("允许");
    await press(host, "允许");
    expect(sent().find((m) => m.op === "ask")).toMatchObject({ serial: 3, reply: { option: "allow" } });
    await press(host, "打开频道");
    expect(sent().at(-1)).toEqual({ op: "open", serial: 3 });
  });

  test("a plan: its Markdown drawn in the page's look, its keys", async () => {
    const ask = { requestId: "r3", kind: "plan", tool: "ExitPlanMode", input: { plan: "# 上线\n\n1. **构建**\n2. 发布" }, card: { id: "ask:s1:r3", kind: "plan", title: "", summary: [], options: [] } };
    const { host, sent } = await open({ kind: "ask", ask });
    expect(host.querySelector(".prose-ir h1")?.textContent).toBe("上线");
    expect(host.querySelectorAll(".prose-ir ol li")).toHaveLength(2);
    await press(host, "照此执行");
    expect(sent().find((m) => m.op === "ask")).toMatchObject({ reply: { option: "approve" } });
  });

  test("a question: its options and own words, sent through the app", async () => {
    const ask = {
      requestId: "r2",
      kind: "question",
      tool: "AskUserQuestion",
      input: { questions: [{ question: "用哪个数据库？", options: [{ label: "Postgres" }, { label: "SQLite" }] }] },
      card: { id: "ask:s1:r2", kind: "question", title: "", summary: [], options: [] },
    };
    const { host, sent } = await open({ kind: "ask", ask });
    expect(host.textContent).toContain("用哪个数据库？");
    await press(host, "2SQLite");
    await act(async () => host.querySelector("form")!.requestSubmit());
    expect(sent().find((m) => m.op === "ask")).toMatchObject({ reply: { choices: ["0.1"] } });
  });

  test("the card's words are the page's", () => {
    const used = new Set([...readFileSync("src/chat/askcard.tsx", "utf8").matchAll(/t\("(ask\.[A-Za-z]+)"/g)].map((m) => m[1]!));
    for (const k of used) expect(Object.keys(ASK_ZH), k).toContain(k);
    for (const [k, v] of Object.entries(ASK_ZH)) {
      expect(v, k).toBe(zh[k as keyof typeof zh]);
      takeAppLang("en");
      expect(w(v), k).toBe(en[k as keyof typeof en]);
      takeAppLang("zh");
    }
  });
});

describe("a note's corner card with its detail open", () => {
  test("does not count down while the detail is open, and does again once it closes", async () => {
    vi.useFakeTimers();
    try {
      const calls: string[] = [];
      (window as unknown as { _wails: { invoke: (m: string) => void } })._wails = { invoke: (m) => calls.push(m) };
      const host = document.createElement("div");
      document.body.append(host);
      const root = createRoot(host);
      await act(async () => root.render(<Notice />));
      const note = { ...notice, waiting: true, text: "看一下" };
      await act(async () => tell({ serial: 5, more: 0, busy: false, failed: false, notice: note, detail: true }));
      await act(async () => vi.advanceTimersByTime(11_000));
      const expired = () => calls.some((c) => c.startsWith("ir:notice:") && JSON.parse(c.slice(10)).op === "expire");
      expect(expired()).toBe(false);
      expect(host.textContent).toContain("看一下");
      await act(async () => tell({ serial: 5, more: 0, busy: false, failed: false, notice: note, detail: false }));
      await act(async () => vi.advanceTimersByTime(11_000));
      expect(expired()).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });
});
