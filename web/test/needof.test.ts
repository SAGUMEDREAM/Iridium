import { expect, test } from "vitest";
import { lampOf, needForMe, needOf } from "../src/ui";

// A channel keeps one need-user mark per agent (kumo #254): each viewer sees the newest on it, the others the newest.
test("a viewer sees the mark on it", () => {
  const s = {
    channel: true,
    status: "idle" as const,
    needs: "等 Seita 改完",
    needsFor: ["n/seita"],
    needsMore: [{ needs: "等 kumo 确认", needsFor: ["n/kumo"] }],
  };
  expect(needOf(s, "n/kumo")).toEqual({ need: { needs: "等 kumo 确认", needsFor: ["n/kumo"] }, me: true });
  expect(needOf(s, "n/seita").need.needs).toBe("等 Seita 改完");
  expect(needOf(s, "n/otae")).toMatchObject({ need: { needs: "等 Seita 改完" }, me: false });
  expect(needForMe(s, "n/kumo")).toBe(true);
  expect(needForMe(s, "n/otae")).toBe(false);
  expect(lampOf(s, "n/kumo")).toBe("waiting");
});
