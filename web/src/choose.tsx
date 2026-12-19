// A choice of a few, drawn as our own popup (the settings' rows). Apart from ui.tsx: Base UI's
// Select stays out of the first screen.
import { Select } from "@base-ui/react/select";
import { Check, ChevronDown } from "lucide-react";
import type { ReactNode } from "react";
import { cn, popupPortal, MENU_ROW } from "./ui";

const SelectPortal = popupPortal(Select.Portal);

/** A choice's key: the one picked and a chevron, lifted under the pointer and while open (the
 *  roster's tier key is drawn the same). */
export const CHOOSE_KEY = "g-press flex h-7 max-w-48 min-w-0 cursor-default items-center gap-1 rounded-md pr-1.5 pl-2.5 text-sm outline-none hover:g-picked disabled:opacity-40 data-popup-open:g-picked";
const CHOOSE_COMPACT_KEY = "g-press flex h-6 max-w-48 min-w-0 cursor-default items-center gap-1 rounded-md px-1 text-xs outline-none hover:g-picked disabled:opacity-40 data-popup-open:g-picked pointer-coarse:h-7";

export type ChooseOption = { value: string; label: ReactNode; hint?: ReactNode; group?: string; disabled?: boolean };

/** A choice of a few, our own popup rather than the system's (the user, 2026-11-06): the key shows
 *  the one picked; its list unfolds under it, frosted like the menus, each its label and a faint
 *  hint, a check by the one picked. */
export function Choose({
  value,
  options,
  onChange,
  label,
  disabled,
  className,
  popupClassName,
  align = "end",
  prefix,
  suffix,
  compact,
}: {
  value: string;
  options: ChooseOption[];
  onChange: (v: string) => void;
  label: string;
  disabled?: boolean;
  className?: string;
  popupClassName?: string;
  align?: "start" | "end";
  prefix?: ReactNode;
  suffix?: ReactNode;
  compact?: boolean;
}) {
  let lastGroup: string | undefined;
  return (
    <Select.Root value={value} onValueChange={(v) => v !== null && onChange(v as string)} items={options.map((o) => ({ value: o.value, label: o.label }))} disabled={disabled}>
      <Select.Trigger aria-label={label} className={cn(compact ? CHOOSE_COMPACT_KEY : CHOOSE_KEY, className)}>
        {prefix}
        <Select.Value className="min-w-0 truncate" />
        {suffix}
        <Select.Icon className="shrink-0 text-ink-3">
          <ChevronDown size={14} />
        </Select.Icon>
      </Select.Trigger>
      <SelectPortal>
        {/* Above the folder picker's window (file-window.tsx FileWindow above, z-70): the picker opens over a group's popup. */}
        <Select.Positioner side="bottom" align={align} sideOffset={6} collisionPadding={8} alignItemWithTrigger={false} className="z-80">
          <Select.Popup className={cn("g-unfold glass thick float no-bar max-h-(--available-height) min-w-(--anchor-width) overflow-y-auto overscroll-contain rounded-lg p-1.5 text-ink outline-none", popupClassName)}>
            {options.map((o, i) => {
              const showGroup = o.group && o.group !== lastGroup;
              lastGroup = o.group;
              return (
                <div key={o.value}>
                  {showGroup && (
                    <div className={cn("px-2 pb-1 text-[11px] font-medium text-ink-4", i > 0 ? "mt-1 border-t border-edge/60 pt-2" : "pt-0.5")}>
                      {o.group}
                    </div>
                  )}
                  <Select.Item value={o.value} disabled={o.disabled} className={MENU_ROW}>
                    <span className="flex min-w-0 flex-1 flex-col">
                      <Select.ItemText>{o.label}</Select.ItemText>
                      {o.hint && <span className="text-xs text-ink-3">{o.hint}</span>}
                    </span>
                    <Select.ItemIndicator className="shrink-0 text-ink-2">
                      <Check size={14} />
                    </Select.ItemIndicator>
                  </Select.Item>
                </div>
              );
            })}
          </Select.Popup>
        </Select.Positioner>
      </SelectPortal>
    </Select.Root>
  );
}
