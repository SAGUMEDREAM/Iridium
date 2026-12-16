// The desktop app shares the master switch. Each device remembers its own
// selection even while the master is off.
import { useSyncExternalStore } from "react";
import type { Season } from "./season";
import { keep, kept } from "./ui";

const KEY = "fun";
type Choices = {
  wine: boolean;
  walkers: boolean;
  rainbow: boolean;
  season: Season;
};
function read(): Choices {
  const raw = kept("fun:season");
  const season: Season =
    raw === "off"
      ? "off"
      : raw === "flow" || raw === "spring" || raw === "summer" || raw === "autumn" || raw === "winter"
        ? raw
        : raw === "solstice" || raw === "christmas" || raw === "mixed"
          ? "winter"
          : "auto";
  return {
    wine: kept("fun:wine") !== "0",
    walkers: kept("fun:walkers") !== "0",
    rainbow: kept("fun:rainbow") !== "0",
    season,
  };
}

let choices = read();
const subs = new Set<() => void>();
const subscribe = (f: () => void) => (subs.add(f), () => void subs.delete(f));
export const funOn = () => kept(KEY) === "1";
export const useFun = () => useSyncExternalStore(subscribe, funOn, () => false);
export const useChoices = () => useSyncExternalStore(subscribe, () => choices);

function show() {
  const root = document.documentElement;
  root.toggleAttribute("data-wine", funOn() && choices.wine);
  root.toggleAttribute("data-rainbow", funOn() && choices.rainbow);
  for (const f of subs) f();
}

export function setFun(on: boolean) {
  keep(KEY, on ? "1" : null);
  show();
}

export function chooseFun<K extends keyof Choices>(key: K, value: Choices[K]) {
  keep("fun:" + key, typeof value === "boolean" ? (value ? null : "0") : value);
  choices = { ...choices, [key]: value };
  show();
}

/** The root as kept, at the page's start; in the desktop app, as the app has it (?fun=, gui.go
 *  themed), kept here too. */
export function restoreFun() {
  const q = new URLSearchParams(location.search).get("fun");
  if (q === "1" || q === "0") keep(KEY, q === "1" ? "1" : null);
  show();
}

/** The rainbow's class for a name that is jeb_ exactly (a folder: its last part). */
export const jeb = (name?: string) => (name?.split(/[\\/]/).pop() === "jeb_" ? "g-jeb" : undefined);
