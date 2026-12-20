import { ChevronLeft, ChevronRight } from "lucide-react";
import type { ReactNode } from "react";
import { t } from "../i18n";

export const control = "g-press grid size-8 shrink-0 place-items-center rounded-md hover:g-picked disabled:opacity-35 pointer-coarse:size-10";

export function Pages({ page, count, change, children }: { page: number; count: number; change: (page: number) => void; children?: ReactNode }) {
  return (
    <div className="flex shrink-0 items-center justify-center gap-1 border-b border-edge py-1 text-sm text-ink-2 tabular-nums">
      <button className={control} aria-label={t("preview.prev")} disabled={page <= 1} onClick={() => change(page - 1)}><ChevronLeft size={17} /></button>
      <input key={page} aria-label={t("preview.page")} className="w-12 rounded border border-edge text-center" inputMode="numeric" defaultValue={page}
        onKeyDown={e => { if (e.key === "Enter") e.currentTarget.blur(); }}
        onBlur={e => {
          const n = Number(e.target.value);
          if (Number.isInteger(n) && n >= 1 && n <= count) change(n);
          else e.target.value = String(page);
        }} />
      <span>/ {count}</span>
      <button className={control} aria-label={t("preview.next")} disabled={page >= count} onClick={() => change(page + 1)}><ChevronRight size={17} /></button>
      {children}
    </div>
  );
}
