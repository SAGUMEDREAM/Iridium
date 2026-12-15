// This terminal's own: the device it runs on (its messages' badge, a key on its face's corner), and
// the round crop a face is changed through. Comes with the panel, not the first screen.
import { Crop as CropBox } from "./crop";
import { useQueryClient } from "@tanstack/react-query";
import { EyeOff, Laptop, Monitor, Smartphone } from "lucide-react";
import type { ReactNode } from "react";
import { api } from "./api/client";
import { type Device, type Me } from "./api/types.gen";
import { NO_ME, useMe } from "./data";
import { t } from "./i18n";
import { errText, toast } from "./toast";
import { Tip } from "./ui";

/** The devices a terminal may say it runs on, in the picker's order; none: no badge shown. */
const DEVICES = ["computer", "laptop", "phone", "none"] as const satisfies readonly Device[];
const DEVICE_ICON: Record<Device, (size: number) => ReactNode> = {
  computer: (n) => <Monitor size={n} />,
  laptop: (n) => <Laptop size={n} />,
  phone: (n) => <Smartphone size={n} />,
  none: (n) => <EyeOff size={n} />,
};

/** The device this terminal runs on, for every panel to see: the badge on its messages' avatar. A
 *  key on the face's corner, as that badge is, its icon the device now; a press goes on to the next
 *  (the user, 2026-11-08). Under a pointer it inverts: a key, not a mark (the
 *  user, 2026-11-12). */
export function DeviceKey() {
  const qc = useQueryClient();
  const me: Me = useMe().data ?? NO_ME;
  const device: Device = me.device ?? "computer";
  const next = DEVICES[(DEVICES.indexOf(device) + 1) % DEVICES.length]!;
  const set = async (d: Device) => {
    // At once in the page; back as it was if the daemon says no.
    qc.setQueryData(["me"], { ...me, device: d } satisfies Me);
    try {
      const got = await api.device(d);
      qc.setQueryData(["me"], (m: Me | undefined) => m && { ...m, device: got.device });
      void qc.invalidateQueries({ queryKey: ["apps"] });
    } catch (e) {
      qc.setQueryData(["me"], (m: Me | undefined) => m && { ...m, device });
      toast(t("me.device"), { error: true, description: errText(e) });
    }
  };
  // Ringed in the ground under it, as a badge on a face is (ui.tsx Badge); its hit wider than it.
  return (
    <Tip label={`${t("me.device")} · ${t(`device.${device}`)}`}>
      <button
        type="button"
        aria-label={`${t("me.device")} · ${t(`device.${device}`)}`}
        onClick={() => void set(next)}
        className="g-press absolute -right-0.75 -bottom-0.75 grid size-5 place-items-center rounded-full bg-disc text-ink-2 shadow-[inset_0_0_0_0.5px_var(--disc-edge),0_0_0_1.5px_var(--paper)] before:absolute before:-inset-2 before:content-[''] hover:bg-ink hover:text-on-ink focus-visible:bg-ink focus-visible:text-on-ink"
      >
        <span key={device} className="g-pop grid place-items-center">
          {DEVICE_ICON[device](12)}
        </span>
      </button>
    </Tip>
  );
}

/** Round crop: drag to place, slide to zoom. Sent as a 256px PNG; the gate stores 128px. The picture
 *  always covers the circle: it cannot be dragged, nor zoomed back, to leave a gap (the user,
 *  2026-11-06). The preview is the picture whole, as drawn into the PNG. */
export function Crop({ src, onCancel, onDone, take }: { src: string; onCancel: () => void; onDone: (b: Blob) => void; take?: { current: (() => Promise<Blob | null>) | null } }) {
  return <CropBox src={src} onCancel={onCancel} onDone={onDone} take={take} labels={{ zoom: t("me.zoom"), cancel: t("me.cancel"), done: t("me.done") }} />;
}
