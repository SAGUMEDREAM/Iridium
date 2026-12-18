// The list in two on the stream (stream.ts, the server's session.LiveKey; kumo, 2026-12-18): the
// sessions not archived ("live") and those archived ("archived") come apart, and are carried as
// "list", whole; the archived ones are not sent again as the others change.
import { afterAll, expect, test, vi } from "vitest";
import type { Session } from "../src/api/types.gen";
import { getCarried } from "../src/store";
import { follow } from "../src/stream";

class Sock {
  static last: Sock | undefined;
  static OPEN = 1;
  static CLOSED = 3;
  static CONNECTING = 0;
  readyState = 1;
  sent: string[] = [];
  onopen?: () => void;
  onmessage?: (m: { data: string }) => void;
  onclose?: () => void;
  constructor() {
    Sock.last = this;
  }
  send(s: string) {
    this.sent.push(s);
  }
  close() {}
}
vi.stubGlobal("WebSocket", Sock);
afterAll(() => vi.unstubAllGlobals());

const s = (id: string, archived = false): Session => ({ id, agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1, ...(archived ? { archived } : {}) });
const state = (key: string, value: unknown) => Sock.last!.onmessage!({ data: JSON.stringify({ op: 7, body: { type: "state", data: { key, value } } }) });
const ids = () => getCarried<Session[]>("list")?.map((x) => x.id);

test("live and archived are carried as one list; either may change alone", () => {
  follow(null);
  Sock.last!.onopen!();
  expect(JSON.parse(Sock.last!.sent[0]!).body._watch).toEqual(expect.arrayContaining(["live", "archived"]));
  expect(JSON.parse(Sock.last!.sent[0]!).body._watch).not.toContain("list");
  state("live", [s("a"), s("b")]);
  expect(ids()).toEqual(["a", "b"]);
  state("archived", [s("old", true)]);
  expect(ids()).toEqual(["a", "b", "old"]);
  // Only the live part again: the archived ones stay.
  state("live", [s("a")]);
  expect(ids()).toEqual(["a", "old"]);
  // One archived: it leaves one part and comes in the other.
  state("archived", [s("a", true), s("old", true)]);
  state("live", []);
  expect(ids()).toEqual(["a", "old"]);
  expect(getCarried<Session[]>("list")?.every((x) => x.archived)).toBe(true);
});
