// A look kept on this device (外观's 颜色, 头像框): its value as kept (parse: what was kept, or
// nothing, to one it can be), set and kept (its default kept as nothing), and listened to.
import { useSyncExternalStore } from "react";
import { keep, kept } from "./ui";

export function deviceSetting<T extends string>(key: string, parse: (kept: string | null) => T, empty: T) {
  const subs = new Set<() => void>();
  const now = () => parse(kept(key));
  const listen = (f: () => void) => (subs.add(f), () => void subs.delete(f));
  return {
    now,
    /** Sets it, kept (empty: nothing kept), and tells who listens. */
    set(v: T) {
      keep(key, v === empty ? null : v);
      for (const f of subs) f();
    },
    listen,
    use: () => useSyncExternalStore(listen, now, () => empty),
  };
}
