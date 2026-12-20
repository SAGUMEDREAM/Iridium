import { afterEach, beforeEach, expect, test, vi } from "vitest";
const marker = () => document.querySelector('meta[name="ir-server"]');
async function scope(id = "") {
  marker()?.remove();
  if (id) {
    const meta = document.createElement("meta");
    meta.name = "ir-server";
    meta.content = id;
    document.head.append(meta);
  }
  vi.resetModules();
  return import("../src/serverScope");
}
beforeEach(() => { globalThis.localStorage.clear(); globalThis.sessionStorage.clear(); });
afterEach(() => { marker()?.remove(); vi.resetModules(); });
test.each(["localStorage", "sessionStorage"] as const)("clearing home preserves other nodes' %s, including existing records", async kind => {
  globalThis[kind].setItem("draft", "home draft");
  globalThis[kind].setItem("abcdefghijklmnopqrstuvwxyz:draft", "remote draft");
  globalThis[kind].setItem("desktop-" + "a".repeat(32) + ":draft", "desktop draft");
  const home = (await scope())[kind];
  expect(home.length).toBe(1);
  expect(home.key(0)).toBe("draft");
  home.clear();
  expect(globalThis[kind].getItem("draft")).toBeNull();
  expect(globalThis[kind].getItem("abcdefghijklmnopqrstuvwxyz:draft")).toBe("remote draft");
  expect(globalThis[kind].getItem("desktop-" + "a".repeat(32) + ":draft")).toBe("desktop draft");
});
test("registered arbitrary scopes remain isolated from home and each other", async () => {
  const first = (await scope("record-one")).localStorage;
  first.setItem("draft", "one");
  const second = (await scope("record-two")).localStorage;
  second.setItem("draft", "two");
  const home = (await scope()).localStorage;
  home.setItem("draft", "home");
  home.clear();
  expect(first.getItem("draft")).toBe("one");
  second.clear();
  expect(first.getItem("draft")).toBe("one");
  expect(second.getItem("draft")).toBeNull();
});
