import { useEffect, useRef, useState } from "react";
import { Segmented } from "../segmented";
import { ask, onAnswer } from "./bridge";
import { useWords, w } from "./words";

export type Shortcuts = { global?: string; previous: string; next: string; digits: string };

export function chordLabel(chord: string, mac: boolean) {
  const keys: Record<string, string> = {
    Up: "↑",
    Down: "↓",
    Left: "←",
    Right: "→",
    Plus: "+",
    ...(mac ? { Ctrl: "⌃", Alt: "⌥", Shift: "⇧", Cmd: "⌘" } : { Cmd: "Super" }),
  };
  return chord
    .split("+")
    .map((k) => keys[k] ?? k)
    .join(mac ? "" : "+");
}

export function KeySettings({ keys, mac }: { keys: Shortcuts; mac: boolean }) {
  useWords();
  const [record, setRecord] = useState("");
  const [error, setError] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const save = (key: string, value: string) => {
    setError(false);
    ask("ir:shortcuts:" + JSON.stringify({ key, value }));
  };
  useEffect(
    () =>
      onAnswer((d) => {
        if (d.shortcutError) setError(true);
      }),
    [],
  );
  useEffect(() => {
    const node = ref.current;
    if (!node || !record) return;
    const hit = (e: Event) => {
      const chord = (e as CustomEvent<string>).detail;
      if (chord === "Escape") {
        setRecord("");
        return;
      }
      if (record === "global" && (chord === "Backspace" || chord === "Delete")) {
        save("global", "");
        setRecord("");
        return;
      }
      if (!chord.includes("+") && !/^F\d{1,2}$/.test(chord)) return;
      save(record, chord);
      setRecord("");
    };
    node.addEventListener("ir-key-record", hit);
    return () => node.removeEventListener("ir-key-record", hit);
  }, [record]);

  const row = (name: "global" | "previous" | "next", title: string) => (
    <div className="flex min-h-13 items-center gap-3 px-2.5">
      <span className="min-w-0 flex-1 truncate text-sm">{w(title)}</span>
      <span className="flex shrink-0 items-center gap-1.5">
        <button
          type="button"
          aria-label={w(title)}
          data-key-record={record === name ? "" : undefined}
          className={
            "g-press inline-flex h-7 items-center rounded-md px-2.5 font-mono text-xs transition-colors " +
            (record === name
              ? "g-picked font-sans text-ink ring-1 ring-ink"
              : keys[name]
                ? "g-tag text-ink hover:g-picked"
                : "g-tag font-sans text-ink-3 hover:g-picked hover:text-ink")
          }
          onClick={() => {
            setError(false);
            setRecord(name);
          }}
          onBlur={() => setRecord("")}
        >
          {record === name ? w("请按键") : keys[name] ? chordLabel(keys[name]!, mac) : w("未设置")}
        </button>
        {name === "global" && keys.global && (
          <button
            type="button"
            onClick={() => {
              save("global", "");
              setRecord("");
            }}
            className="g-press rounded-md px-1.5 py-1 text-xs text-ink-3 hover:text-ink-2"
          >
            {w("清除")}
          </button>
        )}
      </span>
    </div>
  );

  const digits = [
    { v: "primary", label: mac ? "⌘ 1–9" : "Ctrl+1–9" },
    { v: "alt", label: mac ? "⌥ 1–9" : "Alt+1–9" },
    { v: "off", label: w("关闭快捷键") },
  ];
  return (
    <div ref={ref} className="flex flex-col">
      {row("global", "全局唤出")}
      {row("previous", "上一台服务器")}
      {row("next", "下一台服务器")}
      <div className="flex min-h-13 items-center gap-3 px-2.5">
        <span className="min-w-0 flex-1 truncate text-sm">{w("数字切服")}</span>
        <Segmented
          label={w("数字切服")}
          value={keys.digits}
          onChange={(v) => save("digits", v)}
          items={digits.map((it) => ({ ...it, icon: <span className="text-xs font-medium">{it.label}</span> }))}
        />
      </div>
      {error && (
        <p role="alert" className="mt-1 px-2.5 text-xs text-err">
          {w("快捷键已被占用或不可用")}
        </p>
      )}
    </div>
  );
}
