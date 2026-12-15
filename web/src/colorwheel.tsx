import { Popover } from "@base-ui/react/popover";
import { Menu } from "@base-ui/react/menu";
import { Check } from "lucide-react";
import { useState, type CSSProperties, type PointerEvent, type ReactNode, useEffect, useRef } from "react";
import { t } from "./i18n";
import { checkInk, parseHex, toHex, toRGB } from "./tagcolor";
import { cn, keep, kept, PopSurface } from "./ui";

const RECENT = "color.recent";
const recent = () =>
  (kept(RECENT) ?? "")
    .split(",")
    .filter((c) => /^#[0-9a-f]{6}$/.test(c))
    .slice(0, 7);
const hues = "conic-gradient(#f00, #ff0, #0f0, #0ff, #00f, #f0f, #f00)";
export const spectrum = `radial-gradient(circle closest-side, white, transparent), ${hues}`;

type HSV = { h: number; s: number; v: number };

function hsv(hex: string, hue = 0): HSV {
  const [r, g, b] = toRGB(hex);
  const max = Math.max(r, g, b);
  const delta = max - Math.min(r, g, b);
  const sector = max === r ? (g - b) / delta : max === g ? (b - r) / delta + 2 : (r - g) / delta + 4;
  return { h: delta ? (sector * 60 + 360) % 360 : hue, s: max ? delta / max : 0, v: max / 255 };
}

function hexOf({ h, s, v }: HSV) {
  const byte = (n: number) => {
    const k = (n + h / 60) % 6;
    return 255 * v * (1 - s * Math.max(0, Math.min(k, 4 - k, 1)));
  };
  return toHex([byte(5), byte(3), byte(1)]);
}

function Wheel({ value, apply, preview }: { value?: string; apply: (c: string) => void; preview?: (c: string) => void }) {
  const [history] = useState(recent);
  const [color, setColor] = useState(() => hsv(parseHex(value ?? "") ?? history[0] ?? "#77bbdd"));
  // Shown where it is used as it is turned (kumo #544: the rail's colour), once touched.
  const touched = useRef(false);
  const [rgb, setRGB] = useState(false);
  const [text, setText] = useState<string[]>();
  const hex = hexOf(color);
  useEffect(() => void (touched.current && preview?.(hex)), [hex]);
  const full = hexOf({ ...color, v: 1 });
  const angle = (color.h * Math.PI) / 180;
  const fields = text ?? (rgb ? toRGB(hex).map(String) : [hex.toUpperCase()]);
  const invalid = !!text && !(rgb ? text.every((n) => /^\d{1,3}$/.test(n) && +n <= 255) : parseHex(text[0]));
  const change = (next: HSV) => {
    touched.current = true;
    setText(undefined);
    setColor(next);
  };
  const point = (e: PointerEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const x = ((e.clientX - rect.left) / rect.width) * 2 - 1;
    const y = ((e.clientY - rect.top) / rect.height) * 2 - 1;
    change({ ...color, h: ((Math.atan2(x, -y) * 180) / Math.PI + 360) % 360, s: Math.min(1, Math.hypot(x, y)) });
  };
  const edit = (i: number, next: string) => {
    const parts = fields.with(i, next);
    setText(parts);
    const c = rgb ? parseHex(`rgb(${parts.join(",")})`) : parseHex(next);
    touched.current = true;
    if (c) setColor(hsv(c, color.h));
  };
  return (
    <div
      className="flex flex-col gap-3 p-3.5"
      onKeyDown={(e) => {
        if (e.key !== "Escape" && e.key !== "Tab") e.stopPropagation();
        if (e.key === "Enter" && e.target instanceof HTMLInputElement && !invalid && !e.nativeEvent.isComposing) {
          e.preventDefault();
          apply(hex);
        }
      }}
    >
      <div
        className="relative mx-auto mt-1 aspect-square w-[min(100%,188px,38dvh)] touch-none rounded-full cursor-crosshair select-none"
        style={{ background: spectrum }}
        title={t("color.wheel")}
        onPointerDown={(e) => {
          if (!e.isPrimary || e.button !== 0) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          point(e);
        }}
        onPointerMove={(e) => {
          if (e.currentTarget.hasPointerCapture(e.pointerId)) point(e);
        }}
        aria-hidden
      >
        <span className="absolute inset-0 rounded-full bg-black" style={{ opacity: 1 - color.v }} />
        <span
          className="pointer-events-none absolute size-4 -translate-1/2 rounded-full border-2 border-white shadow-[0_1px_5px_#0008,inset_0_0_0_0.5px_#0004]"
          style={{
            background: hex,
            left: `${50 + Math.sin(angle) * color.s * 50}%`,
            top: `${50 - Math.cos(angle) * color.s * 50}%`,
          }}
        />
      </div>
      <input
        aria-label={t("color.brightness")}
        className="ir-brightness w-full"
        type="range"
        min={0}
        max={255}
        value={Math.round(color.v * 255)}
        style={{ "--wheel-color": full } as CSSProperties}
        onChange={(e) => change({ ...color, v: e.target.valueAsNumber / 255 })}
      />
      <div className="flex items-center justify-between gap-2">
        <span className="grid size-7 shrink-0 place-items-center rounded-full ring-1 ring-edge" style={{ background: hex, color: checkInk(hex) }}>
          <Check size={14} strokeWidth={3} />
        </span>
        <span className="flex rounded-lg bg-fill p-0.5 text-[12px] font-medium">
          {["HEX", "RGB"].map((label, i) => (
            <button
              type="button"
              key={label}
              aria-pressed={rgb === !!i}
              onClick={() => {
                setRGB(!!i);
                setText(undefined);
              }}
              className={cn("g-press h-7 rounded-md px-3 hover:text-ink focus-visible:outline-2", rgb === !!i ? "bg-paper text-ink shadow-sm" : "text-ink-3")}
            >
              {label}
            </button>
          ))}
        </span>
      </div>
      <div className="flex min-w-0 gap-1.5">
        {fields.map((s, i) => (
          <input
            key={rgb ? i : "hex"}
            value={s}
            aria-label={rgb ? ["R", "G", "B"][i] : "HEX"}
            aria-invalid={invalid}
            autoComplete="off"
            spellCheck={false}
            inputMode={rgb ? "numeric" : "text"}
            className="g-field h-9 min-w-0 flex-1 rounded-lg px-1.5 text-center font-mono text-sm tabular-nums aria-invalid:text-err focus-visible:outline-2"
            onFocus={(e) => e.currentTarget.select()}
            onChange={(e) => edit(i, e.target.value)}
            onBlur={() => {
              if (!invalid) setText(undefined);
            }}
          />
        ))}
      </div>
      {invalid && (
        <span className="text-xs text-err" role="alert">
          {t("color.invalid")}
        </span>
      )}
      {history.length > 0 && (
        <div className="flex items-center gap-0.5" role="group" aria-label={t("color.recent")}>
          {history.map((c) => (
            <button
              key={c}
              type="button"
              className="g-press grid size-7 min-w-0 place-items-center rounded-full hover:g-picked focus-visible:outline-2"
              aria-label={c}
              title={c}
              onClick={() => apply(c)}
            >
              <span className="size-4 rounded-full ring-1 ring-edge" style={{ background: c }} />
            </button>
          ))}
        </div>
      )}
      <div className="flex items-center justify-between">
        <button type="button" className="g-press h-8 rounded-md px-2 text-sm text-ink-3 hover:g-picked hover:text-ink" onClick={() => apply("")}>
          {t("color.clear")}
        </button>
        <button type="button" disabled={invalid} className="g-press h-8 rounded-lg bg-ink px-4 text-sm font-medium text-on-ink disabled:opacity-40" onClick={() => apply(hex)}>
          {t("color.apply")}
        </button>
      </div>
    </div>
  );
}

/** A custom trigger can be a dot on a card, a menu item or the last dot of ColorDots. */
export function ColorPicker({
  value,
  onChange,
  onPreview,
  menu,
  children,
  className,
}: {
  value?: string;
  onChange: (c: string) => void;
  /** The colour turned to, as it is turned; "" once the wheel is closed (chosen or not). */
  onPreview?: (c: string) => void;
  menu?: boolean;
  children: ReactNode;
  className?: string;
}) {
  const [open, setOpenNow] = useState(false);
  const setOpen = (o: boolean) => {
    setOpenNow(o);
    if (!o) onPreview?.("");
  };
  const apply = (c: string) => {
    if (c) keep(RECENT, [c, ...recent().filter((old) => old !== c)].slice(0, 7).join(","));
    onChange(c);
    setOpen(false);
  };
  const props = { "aria-label": t("color.custom"), title: value || t("color.custom"), className, children };
  const surface = (
    <PopSurface submenu={menu} align="end" className="no-bar max-h-(--available-height) w-[min(238px,calc(100vw-16px))] overflow-y-auto overscroll-contain">
      <Wheel value={value} apply={apply} {...(onPreview ? { preview: onPreview } : {})} />
    </PopSurface>
  );
  return menu ? (
    <Menu.SubmenuRoot open={open} onOpenChange={setOpen}>
      <Menu.SubmenuTrigger {...props} openOnHover={false} />
      {surface}
    </Menu.SubmenuRoot>
  ) : (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger {...props} />
      {surface}
    </Popover.Root>
  );
}
