// Adding the page to the home screen on mobile browsers (kumo, 2026-12-17: desktop browsers use
// the native desktop app, never a Chrome/Safari PWA): Android Chrome offers it by
// beforeinstallprompt; iOS has no such event, only its Share menu. Installed, desktop, or a
// browser with neither: null (no row).
import { useSyncExternalStore } from "react";

type Prompt = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: string }> };

/** key: the mobile browser's prompt is ready; ios: the Share menu hint; null: no row. */
export type Install = "key" | "ios" | null;

let ask: Prompt | null = null;
const told = new Set<() => void>();
const changed = () => told.forEach((f) => f());

const standalone = () => matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;
const ua = navigator.userAgent;
const ios = /iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
const mobile = ios || /Android/.test(ua);

/** Keeps the mobile browser's offer for the key; runs at start (main.tsx), as the event comes once. */
export function watchInstall() {
  if (!mobile) return;
  addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault();
    ask = e as Prompt;
    changed();
  });
  addEventListener("appinstalled", () => {
    ask = null;
    changed();
  });
}

const now = (): Install => (!mobile || standalone() ? null : ask ? "key" : ios ? "ios" : null);

export function useInstall(): Install {
  return useSyncExternalStore((f) => (told.add(f), () => void told.delete(f)), now, now);
}

/** Shows the browser's own prompt; its offer is spent either way. */
export async function install() {
  const p = ask;
  if (!p) return;
  await p.prompt();
  await p.userChoice.catch(() => undefined);
  ask = null;
  changed();
}
