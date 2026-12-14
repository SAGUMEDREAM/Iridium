import { useRef, type CSSProperties, type ReactNode } from "react";
import type { Color } from "./api/types.gen";
import { colorVar } from "./tagcolor";
import { cn } from "./ui";

export { colorVar };

/** A session's name (an agent's), its colour tag a highlighter's stroke over it, the whole height
 *  of the letters, light (the user, 2026-11-06): drawn left to right as it is given, wiped back off
 *  in its colour as it is taken off (styles.css .tag-mark). Its room is the name's: it moves
 *  nothing. A flex item: truncated, or wrapping anywhere (wrap: an @name among words); inline:
 *  inside an ellipsis-truncated line (sidebar preview), no negative margin so the left edge is not
 *  clipped. className, the name's own. */
export function Marked({ color, className, wrap, inline, children }: { color?: Color; className?: string; wrap?: boolean; inline?: boolean; children: ReactNode }) {
  const last = useRef(color);
  if (color) last.current = color;
  const shown = color ?? last.current;
  return (
    <span
      data-on={color ? "" : undefined}
      className={cn(
        "tag-mark",
        inline ? shown && "px-0.5" : "-mx-1 min-w-0 px-1",
        !inline && (wrap ? "[overflow-wrap:anywhere]" : "truncate"),
        className,
      )}
      style={shown ? ({ "--mark": `color-mix(in oklch,${colorVar(shown)} 32%,#0000)` } as CSSProperties) : undefined}
    >
      {children}
    </span>
  );
}
