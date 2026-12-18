// The transcript as Satori messages (src/satori.ts): each block of the table the server's encoder
// is tested on (internal/satori/testdata/blocks.json) reads back as the server sends it.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, test } from "vitest";
import type { Block } from "../src/api/types.gen";
import { blockOf } from "../src/satori";

const table = JSON.parse(readFileSync(join(import.meta.dirname, "../../internal/satori/testdata/blocks.json"), "utf8")) as {
  cases: { name: string; block: Block; content: string }[];
};

describe("blockOf", () => {
  test.each(table.cases.map((c) => [c.name, c] as const))("%s", (_, c) => {
    expect(blockOf({ id: c.block.at, content: c.content, created_at: c.block.time })).toEqual(c.block);
  });
  test("a file uploaded at another Iridium is its node's (docs/link.md 附件)", () => {
    const b = blockOf({ id: "1.0", content: `a pic<img src="internal:app/kumo/files/ch1/abcd1234" title="pic.png" size="3" mime="image/png" mtime="1" node="east"/>` });
    expect(b.files?.[0]).toMatchObject({ ref: "east/abcd1234", name: "pic.png", path: "" });
    // A link of its keeps its id, the node on it already.
    const l = blockOf({ id: "1.0", content: `<img src="internal:app/kumo/files/ch1/x" title="a" path="ir:east/aaaaaaaaaa" node="east"/>` });
    expect(l.files?.[0]?.ref).toBe("east/aaaaaaaaaa");
    // Its URL as a reader here is given it (satori nodefiles.go): the node in the escaped ref.
    const r = blockOf({ id: "1.0", content: `<img src="internal:app/kumo/files/east%2Fch1/east%2Fabcd1234" title="a" node="east"/>` });
    expect(r.files?.[0]?.ref).toBe("east/abcd1234");
  });
});
