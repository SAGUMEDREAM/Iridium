// ICM (ir_code) analysis, work-line icon grouping/filtering, and StepCard detail view.
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { knowMe, queryClient } from "../src/api/client";
import type { Block } from "../src/api/types.gen";
import { argOf, diffOf, foldLine, kindOfCall, runCmds, type Step } from "../src/chat/fold";
import { analyzeIcm, formatIcmCode } from "../src/chat/icm";
import { StepCard } from "../src/chat/said";
import { briefBlocks, resetSpans, seedSpans } from "../src/chat/spans";
import { WorkLine } from "../src/chat/work";
import { t } from "../src/i18n";

const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
function draw(node: ReactNode): HTMLDivElement {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
}

const icmCall = (code: string, extra: Record<string, unknown> = {}, more: Partial<Omit<Block, "kind">> = {}): Step => ({
  at: `icm.${Math.random()}`,
  kind: "tool",
  name: "ir_code",
  input: JSON.stringify({ code, ...extra }),
  result: { at: "r", text: "ok" },
  ...more,
});

beforeEach(() => {
  queryClient.setQueryData(["me"], LOCAL_ME);
  knowMe({ id: "home/o1", app: "home", login: "o1" });
});

afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.unstubAllGlobals();
  queryClient.removeQueries({ queryKey: ["record-block"] });
  act(() => resetSpans());
  document.body.innerHTML = "";
});

describe("ICM static analyzer & formatting", () => {
  const EITO_PREFIX =
    'const base="/@ir/host@Kumo-2/home/iridium/ir-wt/eito-link-lite-bash/",rd=p=>ir.read(base+p), edit=(p,a,b)=>ir.edit(base+p,a,b), wr=(p,s)=>ir.write(base+p,s); ';

  test("ignores uninvoked helper aliases and classifies actual ir.sh / ir.api / alias calls", () => {
    const shRead = analyzeIcm(EITO_PREFIX + 'let a=ir.sh(base,"cat internal/desktop/joincode.go"); text(a.stdout)');
    expect(shRead.kind).toBe("command");
    expect(shRead.cmd).toBe("read");
    expect(shRead.summary).toBe("cat internal/desktop/joincode.go");
    expect(shRead.remote).toEqual({
      target: "/@ir/host@Kumo-2/home/iridium/ir-wt/eito-link-lite-bash/",
      label: "host@Kumo-2 · eito-link-lite-bash",
    });

    const shSearch = analyzeIcm(EITO_PREFIX + `let a=ir.sh(base,"git grep -nE 'wantsCode|joincode' -- internal/"); text(a.stdout)`);
    expect(shSearch.kind).toBe("command");
    expect(shSearch.cmd).toBe("search");
    expect(shSearch.summary).toContain("git grep -nE");

    const apiRead = analyzeIcm(EITO_PREFIX + 'let ms=ir.api("POST","message.list",{channel_id:"bde483e9",limit:100}); text(ms)');
    expect(apiRead.kind).toBe("command");
    expect(apiRead.cmd).toBe("ir-read");
    expect(apiRead.summary).toBe("message.list");

    const aliasRead = analyzeIcm(EITO_PREFIX + "text(String(rd('internal/desktop/joincode.go')).slice(0,300))");
    expect(aliasRead.kind).toBe("read");
    expect(aliasRead.summary).toBe("internal/desktop/joincode.go");
    expect(aliasRead.remote?.label).toBe("host@Kumo-2");

    const aliasEdit = analyzeIcm(EITO_PREFIX + 'edit("internal/desktop/gui.go", "a\\nb", "a\\nB\\nc")');
    expect(aliasEdit.kind).toBe("edit");
    expect(aliasEdit.summary).toBe("internal/desktop/gui.go");
    expect(aliasEdit.ops[0]).toMatchObject({
      op: "edit",
      path: "/@ir/host@Kumo-2/home/iridium/ir-wt/eito-link-lite-bash/internal/desktop/gui.go",
      old: "a\nb",
      next: "a\nB\nc",
      exact: true,
    });

    // Nested helper function wrapping rd/wr aliases (real pattern from Mamoru chat)
    const nestedHelper = analyzeIcm(
      EITO_PREFIX +
        'const change=(p,f)=>{let orig=rd(p),s=orig; f(); if(orig!==s)wr(p,s)}; change("web/test/appwin-settings.test.tsx",()=>{})',
    );
    expect(nestedHelper.kind).toBe("edit");
    expect(nestedHelper.summary).toBe("web/test/appwin-settings.test.tsx");
    expect(nestedHelper.remote?.label).toBe("host@Kumo-2");
  });

  test("handles clipped/brief inputs, template literals, const variables, ir.cu and ir.img", () => {
    // Clipped mid-string (like a 400-char brief block)
    const clipped = analyzeIcm(EITO_PREFIX + 'let a=ir.sh(base,"git grep -nE \'wantsCode|joincode');
    expect(clipped.kind).toBe("command");
    expect(clipped.cmd).toBe("search");
    expect(clipped.summary).toContain("git grep -nE");

    const tpl = analyzeIcm('const wt = "/repo/"; const s = ir.read(`${wt}web/src/ui.tsx`, { offset: 10, limit: 40 }); text(s)', "/repo");
    expect(tpl.kind).toBe("read");
    expect(tpl.summary).toBe("web/src/ui.tsx");
    expect(tpl.ops[0]).toMatchObject({ op: "read", offset: 10, limit: 40 });

    const cu = analyzeIcm('const r = ir.cu("host@mac", { goal: "open versions page", accept: "done", stop: "err" }); image(r.image)');
    expect(cu.kind).toBe("computer");
    expect(cu.summary).toBe("host@mac · open versions page");
    expect(cu.summaryCode).toBe(false);

    const img = analyzeIcm('const im = ir.read("shot.png"); image(ir.img.crop(im, 0, 0, 200, 100))');
    expect(img.kind).toBe("image");

    const pure = analyzeIcm("const xs = [1, 2, 3]; text(xs.reduce((a, b) => a + b, 0))");
    expect(pure.kind).toBe("code");
    expect(pure.summary).toBe("const xs = [1, 2, 3]; text(xs.reduce((a, b) => a + b, 0))");
  });

  test("computes diff stats for exact ir.edit and ir.write calls and feeds foldLine", () => {
    const editStep = icmCall('const p = "/w/a.ts"; const o = "one\\ntwo"; const n = "one\\ntwo2\\nthree"; ir.edit(p, o, n)');
    const writeStep = icmCall('ir.write("/w/b.ts", "l1\\nl2\\nl3\\n")');
    expect(diffOf(editStep)).toEqual({ added: 2, taken: 1 });
    expect(diffOf(writeStep)).toEqual({ added: 3, taken: 0 });
    expect(argOf(editStep, "/w")).toEqual({ arg: "a.ts", code: true, diff: { added: 2, taken: 1 } });
    expect(foldLine([editStep, writeStep])).toEqual([{ name: "ir_code", n: 2, failed: 0, diff: { added: 5, taken: 1 } }]);
  });

  test("formatIcmCode splits dense one-liners at top-level semicolons without breaking strings or for-loops", () => {
    const dense =
      'const base="/@ir/host@Kumo-2/repo/"; let a=ir.sh(base,"cat a.go; grep foo b.go"); for(let i=0;i<3;i++) text(i); if(a.stderr)text(a.stderr)';
    const formatted = formatIcmCode(dense);
    expect(formatted.split("\n")).toEqual([
      'const base="/@ir/host@Kumo-2/repo/";',
      'let a=ir.sh(base,"cat a.go; grep foo b.go");',
      "for(let i=0;i<3;i++) text(i);",
      "if(a.stderr)text(a.stderr)",
    ]);
    const neat = "const a = 1;\nconst b = 2;";
    expect(formatIcmCode(neat)).toBe(neat);
  });

  test("runCmds groups ir_code steps by semantic kind, cmd, and error state", () => {
    const steps: Step[] = [
      icmCall('ir.sh("host@n", "cat a.go")'),
      icmCall('ir.sh("host@n", "git grep foo")'),
      icmCall('ir.sh("host@n", "sed -n 1,20p b.go")'),
      icmCall('ir.api("POST", "message.list", { channel_id: "c" })'),
      icmCall('ir.edit("a.go", "x", "y")'),
      icmCall('ir.bash("go test ./...")', {}, { result: { at: "r", text: "FAIL", error: true } }),
    ];
    expect(runCmds(steps, "ir_code")).toEqual([
      { kind: "command", cmd: "read", n: 2, failed: false },
      { kind: "command", cmd: "search", n: 1, failed: false },
      { kind: "command", cmd: "ir-read", n: 1, failed: false },
      { kind: "edit", cmd: undefined, n: 1, failed: false },
      { kind: "command", cmd: "test", n: 1, failed: true },
    ]);
    expect(kindOfCall(steps[4]!)).toBe("edit");
  });

  test("briefBlocks preserves ir_code code up to 1000 chars and precomputed diff", () => {
    const longEdit = 'const pad = "' + "x".repeat(450) + '"; ir.edit("/w/a.go", "a", "b\\nc")';
    const brief = briefBlocks([
      { at: "1.0", kind: "tool", id: "c1", name: "mcp__ir__ir_code", input: JSON.stringify({ code: longEdit }), result: { at: "2.0", text: "big output" } },
      { at: "3.0", kind: "tool", id: "c2", name: "mcp__ir__icu", input: JSON.stringify({ computer: "mac@n", goal: "open tab" }), result: { at: "4.0", text: "ok" } },
    ]);
    expect(JSON.parse(brief[0]!.input!)).toMatchObject({ code: longEdit, _diff: { added: 2, taken: 1 } });
    expect(JSON.parse(brief[1]!.input!)).toEqual({ computer: "mac@n", goal: "open tab" });
  });
});

describe("ICM WorkLine grouping & StepCard detail rendering", () => {
  test("WorkLine splits ir_code steps into semantic icon groups: count-1 opens card directly, count>1 filters", () => {
    const session = "s-icm-group";
    seedSpans([
      {
        session,
        from: 10,
        to: 30,
        brief: false,
        blocks: [
          {
            at: "10.0",
            kind: "tool",
            id: "i1",
            name: "ir_code",
            input: JSON.stringify({ code: 'const base="/@ir/host@Kumo-2/repo/"; ir.sh(base, "cat a.go")' }),
            result: { at: "11.0", text: "package a" },
          },
          {
            at: "12.0",
            kind: "tool",
            id: "i2",
            name: "ir_code",
            input: JSON.stringify({ code: 'const base="/@ir/host@Kumo-2/repo/"; ir.sh(base, "sed -n 1,5p b.go")' }),
            result: { at: "13.0", text: "package b" },
          },
          {
            at: "14.0",
            kind: "tool",
            id: "i3",
            name: "ir_code",
            input: JSON.stringify({ code: 'const base="/@ir/host@Kumo-2/repo/"; ir.edit(base + "a.go", "old", "new1\\nnew2")' }),
            result: { at: "15.0", text: "ok" },
          },
        ],
      },
    ]);

    const host = draw(<WorkLine channel="c-icm" n={1} session={session} work={{ steps: 3, running: false, from: 10, to: 30, ms: 900 }} may />);
    // Two distinct groups: read (x2) and edit (x1), plus +2 -1 diff stat
    expect(host.textContent).toContain("×2");
    expect(host.textContent).toContain("+2");
    expect(host.textContent).toContain("−1");

    // Clicking the count-1 edit icon opens its StepCard directly with unified diff
    const editBtn = host.querySelector<HTMLButtonElement>("button[aria-haspopup=dialog]")!;
    act(() => editBtn.click());
    const dialog = document.querySelector("[role=dialog]")!;
    expect(dialog.textContent).toContain("a.go");
    expect(dialog.textContent).toContain("new1");
    expect(dialog.textContent).toContain("new2");
    act(() => editBtn.click());

    // Clicking the count-2 read icon expands and filters to only the 2 read steps
    const readFilter = host.querySelector<HTMLButtonElement>("button[aria-pressed]")!;
    act(() => readFilter.click());
    const rows = [...host.querySelectorAll("[data-step-row]")].map((el) => el.textContent);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toContain("cat a.go");
    expect(rows[0]).toContain("host@Kumo-2 · repo");
    expect(rows[0]).not.toContain("const base=");
    expect(rows[1]).toContain("sed -n 1,5p b.go");
  });

  test("StepCard renders extracted ops, collapsible formatted script, non-default options, and images ahead of text", () => {
    const code =
      'const base="/@ir/host@Kumo-2/repo/",rd=p=>ir.read(base+p); let a=ir.sh(base,"git grep -n foo"); text(a.stdout)';
    const step: Step = {
      at: "50.0",
      kind: "tool",
      id: "c50",
      name: "ir_code",
      input: JSON.stringify({ code, timeout_ms: 25000, max_output_tokens: 8000 }),
      result: { at: "51.0", text: "match:1:foo", images: [{ mime: "image/png", w: 200, h: 100 }] },
    };
    const host = draw(<StepCard s={step} session="s-card" cwd="/repo" />);
    // Extracted bash command shown unescaped, with remote label
    expect(host.querySelector("[data-icm-ops]")?.textContent).toContain("git grep -n foo");
    expect(host.querySelector("[data-icm-ops]")?.textContent).toContain("host@Kumo-2 · repo");
    // Non-default options shown quietly
    expect(host.textContent).toContain("25s");
    expect(host.textContent).toContain("8k tok");
    // Script starts collapsed when ops cover the call and there is no error
    const scriptBtn = [...host.querySelectorAll("button")].find((b) => b.textContent?.includes(t("msg.script")))!;
    expect(scriptBtn.getAttribute("aria-expanded")).toBe("false");
    // Expanding reveals formatted multi-line script
    act(() => scriptBtn.click());
    expect(scriptBtn.getAttribute("aria-expanded")).toBe("true");
    expect(host.textContent).toContain("rd=p=>ir.read(base+p)");
    // Emitted image is rendered before stdout output
    const html = host.innerHTML;
    expect(html.indexOf("<img")).toBeGreaterThan(-1);
    expect(html.indexOf("match:1:foo")).toBeGreaterThan(html.indexOf("<img"));
  });

  test("StepCard expands formatted script by default when an ir_code call errors", () => {
    const step: Step = {
      at: "60.0",
      kind: "tool",
      id: "c60",
      name: "ir_code",
      input: JSON.stringify({ code: 'const r = ir.api("GET", "internal/missing"); text(r.items.length)' }),
      result: { at: "61.0", text: "TypeError: 404 page not found", error: true },
    };
    const host = draw(<StepCard s={step} session="s-err" />);
    const scriptBtn = [...host.querySelectorAll("button")].find((b) => b.textContent?.includes(t("msg.script")))!;
    expect(scriptBtn.getAttribute("aria-expanded")).toBe("true");
    expect(host.textContent).toContain("TypeError: 404 page not found");
  });

  test("StepCard renders unescaped file body for exact ir.write calls", () => {
    const step: Step = {
      at: "70.0",
      kind: "tool",
      id: "c70",
      name: "ir_code",
      input: JSON.stringify({ code: 'ir.write("/repo/hello.go", "package main\\nfunc main() {}\\n")' }),
      result: { at: "71.0", text: "" },
    };
    const host = draw(<StepCard s={step} session="s-write" cwd="/repo" />);
    const ops = host.querySelector("[data-icm-ops]")!;
    expect(ops.textContent).toContain("hello.go");
    expect(ops.textContent).toContain("+2");
    expect(ops.textContent).toContain("func main() {}");
  });
});
