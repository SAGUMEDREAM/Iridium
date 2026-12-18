// The desktop app's own page (app/, docs/app.md "登录"): built apart (vite.app.config.ts) into
// app/assets/ui, with the web app's own parts and look.
import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { textPaste } from "../editmenu";
import { FieldMenu } from "../fieldmenu";
import "../styles.css";
import { AskPanel } from "./ask";
import { followTheme, onAnswer } from "./bridge";
import { ConsolePage, type ConsoleState } from "./console";
import Detail from "./detail";
import { Hub } from "./hub";
import { Login } from "./login";
import { Notice } from "./notice";
import { useWords, w } from "./words";

addEventListener("contextmenu", (e) => {
  if (!(e.target as Element).closest?.("input,textarea,[contenteditable]")) e.preventDefault();
});

function AppEditMenu() {
  useWords();
  return (
    <FieldMenu
      labels={{ cut: w("剪切"), copy: w("复制"), paste: w("粘贴"), selectAll: w("全选") }}
      readClipboard={() => textPaste(true)}
      onError={() => {}}
    />
  );
}

type HomeMode = "console" | "add" | "who";

function initialHomeMode(): HomeMode {
  const h = location.hash.replace(/^#/, "");
  if (h === "console") return "console";
  if (h === "who") return "who";
  return "add";
}

/** Switches cleanly between Login (who/add) and ConsolePage (#console) inside the main window's
 *  home pane, keeping pre-injected first-frame console data and window chrome across switches. */
function HomeRoot() {
  const [mode, setMode] = useState<HomeMode>(initialHomeMode);
  const [consoleData, setConsoleData] = useState<ConsoleState | null>(null);
  const [chrome, setChrome] = useState<{ keys: string; inset: number } | null>(null);
  const [full, setFull] = useState(false);

  useEffect(() => {
    const onHash = () => setMode(initialHomeMode());
    window.addEventListener("hashchange", onHash);
    const stop = onAnswer((d) => {
      followTheme(d);
      if (typeof d.max === "boolean") setFull(d.max);
      const ch = d.chrome as { keys?: unknown; inset?: unknown } | undefined;
      if (ch && typeof ch === "object") {
        setChrome({
          keys: typeof ch.keys === "string" ? ch.keys : "right",
          inset: typeof ch.inset === "number" ? ch.inset : 0,
        });
      }
      if (d.console && typeof d.console === "object") {
        setConsoleData(d.console as ConsoleState);
      }
      if (d.view === "console") setMode("console");
      else if (d.view === "who" || d.view === "add") setMode(d.view);
    });
    return () => {
      window.removeEventListener("hashchange", onHash);
      stop();
    };
  }, []);

  if (mode === "console") {
    return <ConsolePage initial={consoleData} chrome={chrome} full={full} />;
  }
  return <Login initialView={mode} />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <AppEditMenu />
    {location.hash === "#ask" ? (
      <AskPanel />
    ) : location.hash === "#notice" ? (
      <Notice />
    ) : location.hash === "#detail" ? (
      <Detail />
    ) : location.hash === "#hub" || location.hash.startsWith("#hub:") ? (
      <Hub />
    ) : (
      <HomeRoot />
    )}
  </StrictMode>,
);
