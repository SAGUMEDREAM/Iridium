// A corner notification is a local app page. Pressed, the card opens its detail beside it
// (detail.tsx), fetched as the card came up; its 打开 key opens the conversation. A decision
// always names the card that was visible at the time of the click.
import { ChevronRight, X } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Color, SideRow } from "../api/types.gen";
import { Choice } from "../choice";
import { Marked } from "../marked";
import { cn, IconKey } from "../ui";
import { ask, followTheme, onAnswer, whenReady } from "./bridge";
import { SideFace } from "./sideface";
import { useWords, w } from "./words";

/** A corner card as the app has it (approve.go cornerCard). */
export type NoticeCard = {
  title: string;
  node: string;
  nodeFace?: string;
  agent?: string;
  color?: Color;
  row: SideRow;
  text: string;
  quick?: boolean;
  waiting?: boolean;
};

type NoticeState = {
  serial: number;
  more: number;
  busy: boolean;
  failed: boolean;
  notice: NoticeCard;
  /** Its detail is open beside it: a note does not count down meanwhile. */
  detail?: boolean;
};

/** Whose the card is: the face, the name, its Iridium and agent. */
export function NoticeHead({ card, right }: { card: NoticeCard; right?: boolean }) {
  return (
    <span className={cn("flex w-full items-center gap-3", right && "pr-7")}>
      <SideFace row={card.row} srv={{ title: card.node, face: card.nodeFace }} />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate text-sm font-semibold">
          <Marked inline color={card.title === card.agent ? card.color : card.row.color}>{card.title || w("未命名")}</Marked>
        </span>
        <span className="truncate text-xs text-ink-3">
          {card.node}
          {card.agent && card.agent !== card.title && (
            <> · <Marked inline color={card.color} className="text-ink-2">{card.agent}</Marked></>
          )}
        </span>
      </span>
    </span>
  );
}

function send(op: string, serial?: number) {
  ask("ir:notice:" + JSON.stringify({ op, serial }));
}

export function Notice() {
  useWords();
  const cardRef = useRef<HTMLDivElement>(null);
  const [st, setState] = useState<NoticeState>();
  useEffect(() => {
    const stop = onAnswer((d) => {
      if (!d.notice || typeof d.serial !== "number") return;
      followTheme(d);
      setState(d as NoticeState);
    });
    whenReady(() => send("hello"));
    return stop;
  }, []);
  const serial = st?.serial;
  useLayoutEffect(() => {
    if (!serial || !cardRef.current) return;
    const height = Math.ceil(cardRef.current.getBoundingClientRect().height);
    ask("ir:notice:" + JSON.stringify({ op: "ready", serial, height }));
  }, [serial, st?.notice.text]);
  useLayoutEffect(() => {
    const root = cardRef.current;
    if (!root || !serial || !st?.notice.waiting || st.detail) return;
    let remaining = 10_000;
    let deadline = 0;
    let timer: number | undefined;
    const resume = () => {
      if (timer !== undefined) return;
      deadline = performance.now() + remaining;
      timer = window.setTimeout(() => send("expire", serial), remaining);
    };
    const pause = () => {
      if (timer === undefined) return;
      window.clearTimeout(timer);
      timer = undefined;
      remaining = Math.max(0, deadline - performance.now());
    };
    // A replaced button may never fire mouseout. Listen on the persistent root itself.
    root.addEventListener("mouseenter", pause);
    root.addEventListener("mouseleave", resume);
    if (!root.matches(":hover")) resume();
    return () => {
      window.clearTimeout(timer);
      root.removeEventListener("mouseenter", pause);
      root.removeEventListener("mouseleave", resume);
    };
  }, [serial, st?.notice.waiting, st?.detail]);
  useEffect(() => {
    if (!serial) return;
    const dismiss = (e: KeyboardEvent) => {
      if (e.key === "Escape") send("dismiss", serial);
    };
    window.addEventListener("keydown", dismiss);
    return () => window.removeEventListener("keydown", dismiss);
  }, [serial]);

  if (!st) return null;
  return (
    <div ref={cardRef} className="relative flex flex-col gap-3 bg-paper p-3.5 text-ink select-none">
      <NoticeCard key={serial} {...st} />
    </div>
  );
}

// Keep the hover target mounted, but replace the action buttons when the card changes.
function NoticeCard({ serial, notice: card, more, busy, failed }: NoticeState) {
  const open = () => send("open", serial);
  const detail = () => send("detail", serial);
  // Its detail fetched again as the card is pointed at or pressed (docs/前端设计规范.md "完整").
  const ahead = () => send("ahead", serial);
  return (
    <>
      <IconKey className="absolute top-2 right-2 z-10" label={w("关闭")} onClick={() => send("dismiss", serial)}>
        <X size={15} />
      </IconKey>
      <button type="button" onClick={detail} onPointerEnter={ahead} onPointerDown={ahead} onFocus={ahead} className="g-press flex flex-col gap-3 rounded-md px-1 pt-0.5 text-left">
        <NoticeHead card={card} right />
        <span className="line-clamp-4 w-full text-sm leading-5 wrap-anywhere text-ink-2">{card.text}</span>
      </button>
      <div className="flex shrink-0 items-center gap-1">
        <span className="flex h-9 min-w-0 items-center gap-1.5 px-1.5 text-xs text-ink-2">
          <span className="size-1.5 shrink-0 rounded-full bg-need" />
          {card.quick ? (
            <button type="button" onClick={detail} onPointerEnter={ahead} onPointerDown={ahead} onFocus={ahead} className="g-press flex h-9 items-center gap-1 hover:text-ink">
              {w("查看")} <ChevronRight size={13} />
            </button>
          ) : w("需要你")}
        </span>
        <span className="min-w-0 flex-1 truncate text-xs text-ink-3" role="status">
          {failed ? <span className="text-err">{w("操作失败")}</span> : more > 0 && w("还有 {n} 项", { n: more })}
        </span>
        {card.quick ? (
          <Choice
            className="max-w-[48%] gap-1 [&>button]:h-9 [&>button]:rounded-lg [&>button]:px-2 [&>button]:text-sm"
            no={{ children: w("拒绝"), disabled: busy, onClick: () => send("deny", serial) }}
            go={{ children: w("批准"), disabled: busy, onClick: () => send("allow", serial) }}
          />
        ) : (
          <button type="button" onClick={open} className="g-press g-picked h-9 rounded-lg px-4 text-sm font-medium">
            {card.waiting ? w("打开频道") : w("打开")}
          </button>
        )}
      </div>
    </>
  );
}
