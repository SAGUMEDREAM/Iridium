// The Hub and corner notifications use the same cached avatars, logo fallbacks and node badge.
import type { ReactNode } from "react";
import type { SideRow } from "../api/types.gen";
import { stackShadow, stackSlots } from "../facestack";
import { Logo } from "../ui";

type Source = { title: string; face?: string; local?: boolean };

export function ServerCorner({ srv, size = 14 }: { srv: Source; size?: number }) {
  if (srv.face) {
    return (
      <img
        src={srv.face}
        alt=""
        draggable={false}
        className="rounded-full object-cover"
        style={{ width: size, height: size }}
      />
    );
  }
  return (
    <span
      className="grid place-items-center rounded-full g-disc font-semibold text-ink-2"
      style={{ width: size, height: size, fontSize: Math.max(8, Math.round(size * 0.56)) }}
    >
      {srv.local ? "Ir" : [...(srv.title || "?")][0]?.toUpperCase()}
    </span>
  );
}

export function SideFace({ row, srv, children }: { row: SideRow; srv: Source; children?: ReactNode }) {
  const faces = row.face || !row.faces?.length ? [row.face] : row.faces.slice(0, 4);
  const slots = stackSlots(faces.length, 36);
  return (
    <span className="relative block size-9 shrink-0">
      {faces.map((face, i) => {
        const { size, left, top } = slots[i];
        const agent = row.agents?.[i] ?? row.agent;
        return (
          <span
            key={i}
            className="g-disc absolute grid place-items-center overflow-hidden rounded-face"
            style={{ left, top, width: size, height: size, boxShadow: stackShadow(36) }}
          >
            {face ? (
              <img src={face} alt="" draggable={false} className="size-full object-cover" />
            ) : agent ? (
              <Logo agent={agent} size={Math.round(size * 0.65)} />
            ) : (
              <span className="font-semibold text-ink-2" style={{ fontSize: Math.round(size * 0.45) }}>
                {[...(row.title || srv.title || "?")][0]?.toUpperCase()}
              </span>
            )}
          </span>
        );
      })}
      {children}
      <span className="absolute -right-1 -bottom-1 grid rounded-full" style={{ boxShadow: "0 0 0 1.5px var(--paper)" }}>
        <ServerCorner srv={srv} />
      </span>
    </span>
  );
}
