// A bound pair (docs/link.md "账号绑定"): a login of this Iridium ("home") and one of a linked one
// ("otae") are one person everywhere: who.ts reads the other node's login as the one here (no
// node, no badge), its message by the name and face the pair chose, read marks one.
import { afterEach, describe, expect, test } from "vitest";
import type { Bind } from "../src/api/types.gen";
import { msgOf } from "../src/chat/channel/lib";
import { readMarks } from "../src/chat/channel/rows";
import { setCarried } from "../src/store";
import { oneID, pairOf, personPattern, selfNode, who } from "../src/who";

const here = `${selfNode()}/kumo`;
const pair: Bind = { here, there: "otae/Kumo", peer: "otae", peerName: "Otae", state: "bound", name: "Kumo", avatar: "/face", hereName: "kumo", thereName: "Kumo" };

afterEach(() => setCarried("binds", undefined));

describe("bound pair", () => {
  test("the other node's login is the one here", () => {
    expect(who("otae/Kumo").node).toBe("otae");
    setCarried("binds", { binds: [pair] });
    expect(pairOf("otae/Kumo")?.here).toBe(here);
    expect(oneID("otae/Kumo")).toBe(here);
    expect(who("otae/Kumo")).toMatchObject({ kind: "person", id: "otae/Kumo", login: "kumo" });
    expect(who("otae/Kumo").node).toBeUndefined();
    expect(personPattern("otae/Kumo")).toBe(personPattern(here));
  });

  test("an ask is no pair", () => {
    setCarried("binds", { binds: [{ ...pair, state: "sent" }] });
    expect(pairOf("otae/Kumo")).toBeUndefined();
  });

  test("its words: by the one here, the chosen name and face", () => {
    setCarried("binds", { binds: [pair] });
    const m = msgOf({ id: "3", content: "hi", user: { id: "otae/Kumo", name: "Kumo · Otae" } });
    expect(m?.author).toMatchObject({ kind: "person", id: here, name: "Kumo", avatar: "/face" });
    expect(m?.author).not.toHaveProperty("node");
  });

  test("read marks: one, the further", () => {
    setCarried("binds", { binds: [pair] });
    const g = (n: number) => ({ key: `g${n}`, lines: [{ m: { n } }] });
    const marks = readMarks([g(1), g(2)] as never, [
      { member: here, seq: 1 },
      { member: "otae/Kumo", seq: 2 },
    ]);
    expect([...marks.values()].flat()).toEqual([{ member: "otae/Kumo", seq: 2 }]);
  });
});
