// @vitest-environment happy-dom
// Quote bars (over the composer and over replies) reuse NickWords so Satori <at> mentions render
// with member colours following agent vs person rules, without nesting buttons inside the quote bar.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, knowMe, queryClient, type ChannelMessage } from "../src/api/client";
import type { Session, SessionState } from "../src/api/types.gen";
import { msgOf, type AgentRow } from "../src/chat/channel/lib";
import { NickWords, Nicks, SeqRefs, type Named } from "../src/chat/channel/nick";
import { GroupView, type QuotedPreview } from "../src/chat/channel/page";
import { grouped, ordered } from "../src/chat/channel/rows";
import { Composer } from "../src/chat/composer";
import { QuoteLine } from "../src/chat/said";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: Root[] = [];
const fetched = globalThis.fetch;

const agentRow = (session: string, nick: string, extra: Partial<AgentRow> = {}): AgentRow => ({
  session,
  member: extra.node ? `${extra.node}/agent:${session}` : `home/agent:${session}`,
  agent: "claude",
  nick,
  call: nick,
  name: "Claude",
  status: "idle",
  on: [],
  ...extra,
});

const TOKI = agentRow("s1", "Toki");
const ZEN = agentRow("s2", "Mr_Zen");
const KAEDE = agentRow("k1", "Kaede", { node: "otae" });
const KUMO: AgentRow = { session: "", member: "home/kumo", agent: "" as AgentRow["agent"], nick: "kumo", call: "kumo", name: "", status: "idle", on: [], person: true };
const NAMED: Named = {
  agents: [TOKI, ZEN],
  people: [KUMO, KAEDE],
  names: ["Toki", "Mr_Zen", "kumo", "Kaede", "全体成员", "全体Agent"],
  card: () => <div>profile-card</div>,
  channel: "c1",
};
const SESSION = { id: "c1", agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1, title: "c", workspace: 1, channel: true, messages: [] } as unknown as SessionState;

beforeEach(() => {
  knowMe({ id: "home/kumo", app: "home", login: "kumo" });
  vi.spyOn(api, "workspaces").mockResolvedValue([]);
  vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
  vi.spyOn(globalThis, "fetch").mockImplementation(async () => new Response("{}", { status: 404 }));
  queryClient.setQueryData(["me"], { id: "home/kumo", app: "home", login: "kumo", local: true });
  setCarried("list", [
    { id: "s1", agent: "claude", cwd: "/w", status: "idle", color: "purple", updatedAt: 1 } as Session,
    { id: "s2", agent: "claude", cwd: "/w", status: "idle", color: "blue", updatedAt: 1 } as Session,
  ]);
  setCarried("session:otae/k1", { id: "otae/k1", agent: "claude", cwd: "/w", status: "idle", color: "green", node: "otae", updatedAt: 1 } as SessionState);
  localStorage.clear();
});

afterEach(() => {
  while (roots.length) act(() => roots.pop()!.unmount());
  vi.restoreAllMocks();
  globalThis.fetch = fetched;
  queryClient.clear();
  document.body.innerHTML = "";
});

async function draw(node: ReactNode): Promise<HTMLDivElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Nicks.Provider value={NAMED}>
            <SeqRefs.Provider value={{ end: 50, jump: () => {} }}>{node}</SeqRefs.Provider>
          </Nicks.Provider>
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}

describe("quote bar rendering", () => {
  test("renders <at> mentions as names with member colours and no raw XML", async () => {
    const box = await draw(
      <QuoteLine
        who="Mr_Zen"
        words={<NickWords text={'<at name="Toki" platform="starfx"/> 和 <at id="otae/agent:k1"/> 还有 <at type="all"/>'} line plainNicks={false} n={40} />}
      />,
    );
    const text = box.textContent ?? "";
    expect(text).toContain("@Toki");
    expect(text).toContain("@Kaede");
    expect(text).toContain("@全体成员");
    expect(text).not.toContain("<at");
    expect(text).not.toContain("otae/agent:k1");
    const marks = Array.from(box.querySelectorAll<HTMLElement>(".tag-mark[data-on]"));
    expect(marks.map((el) => el.textContent)).toEqual(["@Toki", "@Kaede"]);
    expect(marks[0]!.style.getPropertyValue("--mark")).toContain("--tag-purple");
    expect(marks[1]!.style.getPropertyValue("--mark")).toContain("--tag-green");
  });

  test("agent quotes highlight only <at> while person quotes also highlight plain @name", async () => {
    const box = await draw(
      <>
        <div data-agent>
          <QuoteLine words={<NickWords text={'<at name="Toki"/> 按 @Mr_Zen 的意见'} line plainNicks={false} n={40} />} />
        </div>
        <div data-person>
          <QuoteLine words={<NickWords text={'<at name="Toki"/> 和 @Mr_Zen'} line plainNicks={true} n={40} />} />
        </div>
      </>,
    );
    expect(Array.from(box.querySelectorAll("[data-agent] .tag-mark[data-on]"), (el) => el.textContent)).toEqual(["@Toki"]);
    expect(box.querySelector("[data-agent]")?.textContent).toContain("@Mr_Zen");
    expect(Array.from(box.querySelectorAll("[data-person] .tag-mark[data-on]"), (el) => el.textContent)).toEqual(["@Toki", "@Mr_Zen"]);
  });

  test("quote bars contain no nested buttons and forward clicks to unquote or jump", async () => {
    const unquote = vi.fn();
    const jump = vi.fn();
    const cm: ChannelMessage = { id: "41", content: '<quote id="33"/>回复', user: { id: "home/kumo", name: "kumo" }, created_at: 1_000_000, _data: { kind: "user" } };
    const g = grouped(ordered([msgOf(cm)!], new Map(), []), () => false)[0]!;
    const preview: QuotedPreview = {
      who: "Mr_Zen",
      author: { kind: "agent", session: "s2", nick: "Mr_Zen", name: "Claude" },
      text: '<at name="Toki" platform="starfx"/> 复审意见 #31 <sharp id="s1" name="会话"/>',
      plainNicks: false,
      n: 33,
    };

    const box = await draw(
      <>
        <Composer
          s={SESSION}
          nicks={[TOKI, ZEN]}
          people={[KUMO]}
          turn={false}
          quote={{ n: 33, who: "Mr_Zen", text: <NickWords text={'<at name="Toki"/> #31'} line plainNicks={false} n={33} /> }}
          unquote={unquote}
          onSent={() => {}}
          onSentDone={() => {}}
          cycleMode={() => {}}
          openModel={() => {}}
          openMode={() => {}}
          openUsage={() => {}}
          openContext={() => false}
        />
        <GroupView
          g={g}
          channel="c1"
          agents={[TOKI, ZEN]}
          who={() => ({ mine: true, who: { kind: "you", name: "kumo", device: "computer" } })}
          record={() => {}}
          call={() => {}}
          may
          quoted={(n) => (n === 33 ? preview : undefined)}
          jump={jump}
          bars={() => null}
        />
      </>,
    );

    const composerBtn = box.querySelector<HTMLButtonElement>(`button[aria-label="${t("msg.unquote")}"]`)!;
    expect(composerBtn.querySelectorAll("button, a, [role=button]")).toHaveLength(0);
    await act(async () => composerBtn.querySelector<HTMLElement>(".tag-mark[data-on]")!.click());
    expect(unquote).toHaveBeenCalledTimes(1);

    const quotedBtn = box.querySelector<HTMLButtonElement>('[data-seq="41"] [data-nopick] button')!;
    expect(quotedBtn.querySelectorAll("button, a, [role=button]")).toHaveLength(0);
    const marks = Array.from(quotedBtn.querySelectorAll<HTMLElement>(".tag-mark[data-on]"));
    expect(marks.map((el) => el.textContent)).toEqual(["Mr_Zen", "@Toki"]);
    await act(async () => marks[1]!.click());
    expect(jump).toHaveBeenCalledWith(33);
  });
});
