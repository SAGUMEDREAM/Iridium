// The centered window shared by the file previews (chat/files.tsx), the file browser, the usage,
// 管理, a forward, a session's record and a terminal: one backdrop, centering and unfold animation.
//
// On a computer, a press beside the window (the backdrop, Base UI's; the window's gap at each
// side, styles.css .win) or Esc (where the window lets it) shuts it, with no close key. In the
// phone's layout (ui.tsx PHONE), every FileWindow renders an explicit top-right Dialog.Close ×
// IconKey (replacing the old invisible data-window-top band), while child pages keep their own
// top-left ‹ back keys and MobileCapsule (mobilecapsule.tsx) provides bottom status/actions and
// damped swipe-up dismissal.
import { Dialog } from "@base-ui/react/dialog";
import { X } from "lucide-react";
import { useCallback, useEffect, useRef, useSyncExternalStore, type KeyboardEventHandler, type ReactNode } from "react";
import { t } from "./i18n";
import { cn, DialogPortal, IconKey, PHONE, useMedia } from "./ui";

/** Mounted FileWindow portal instance tracked for MobileCapsule hosting and swipe-up dismissal. */
export type ActiveWindow = {
  id: number;
  host: HTMLDivElement | null;
  popup: HTMLDivElement | null;
  backdrop: HTMLDivElement | null;
  closing: boolean;
  close: () => void;
};

let nextWinId = 1;
let windows: ActiveWindow[] = [];
const winSubs = new Set<() => void>();
const bumpWindows = () => {
  windows = [...windows];
  winSubs.forEach((f) => f());
};
const subscribeWindows = (f: () => void) => (winSubs.add(f), () => void winSubs.delete(f));
const getWindows = () => windows;

/** Subscribes to the stack of portal-mounted FileWindow instances (topmost opened last). */
export const useActiveWindows = () => useSyncExternalStore(subscribeWindows, getWindows, getWindows);

/** Closes every currently open FileWindow through its canonical Dialog.Close path. */
export function closeAllWindows() {
  for (let i = windows.length - 1; i >= 0; i--) {
    const w = windows[i]!;
    if (!w.closing) w.close();
  }
}

/** Registers a non-Dialog floating overlay (such as the mobile three-piece Settings stage) into
 *  the ActiveWindow stack so MobileCapsule hosts above it and provides 1:1 upward swipe dismissal. */
export function useFloatingWindow(active: boolean, onClose: () => void) {
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  const entryRef = useRef<ActiveWindow | null>(null);
  if (!entryRef.current) {
    entryRef.current = {
      id: nextWinId++,
      host: null,
      popup: null,
      backdrop: null,
      closing: false,
      close: () => {
        const cur = entryRef.current;
        if (!cur || cur.closing) return;
        cur.closing = true;
        bumpWindows();
        closeRef.current();
      },
    };
  }

  useEffect(() => {
    const cur = entryRef.current!;
    cur.closing = !active;
    if (active) {
      if (!windows.includes(cur)) windows = [...windows, cur];
      bumpWindows();
    } else if (windows.includes(cur)) {
      bumpWindows();
    }
  }, [active]);

  const setHost = useCallback((el: HTMLDivElement | null) => {
    const cur = entryRef.current!;
    if (cur.host === el) return;
    cur.host = el;
    if (windows.includes(cur)) bumpWindows();
  }, []);

  const setPopup = useCallback((el: HTMLDivElement | null) => {
    const cur = entryRef.current!;
    if (cur.popup === el) return;
    cur.popup = el;
    if (el) {
      if (!windows.includes(cur)) windows = [...windows, cur];
      bumpWindows();
    } else if (windows.includes(cur)) {
      windows = windows.filter((w) => w !== cur);
      winSubs.forEach((f) => f());
    }
  }, []);

  const setBackdrop = useCallback((el: HTMLDivElement | null) => {
    entryRef.current!.backdrop = el;
  }, []);

  useEffect(
    () => () => {
      const cur = entryRef.current;
      if (cur && windows.includes(cur)) {
        windows = windows.filter((w) => w !== cur);
        winSubs.forEach((f) => f());
      }
    },
    [],
  );

  return { setHost, setPopup, setBackdrop };
}

/** A large window's size, its kind (styles.css .win): s a board or home panel, m (the default) the
 *  file browser and the windows like it, l the roles, n the settings (upright: narrower, taller), fit
 *  m's width as tall as its content. Width and height are the kind's alone, never a caller's: every one keeps its gap to the
 *  screen's edges and the safe areas (docs/前端设计规范.md 大窗口). */
export type WindowSize = "s" | "m" | "l" | "n" | "fit";

/** Centered dialog shell for a file preview, the file browser and the windows like it; callers set
 *  its kind and layout. */
export function FileWindow({ size = "m", className, children, onKeyDown }: { size?: WindowSize; className?: string; children: ReactNode; onKeyDown?: KeyboardEventHandler<HTMLDivElement> }) {
  const phone = useMedia(PHONE);
  const closeBtn = useRef<HTMLButtonElement | null>(null);
  const moRef = useRef<MutationObserver | null>(null);

  const entryRef = useRef<ActiveWindow | null>(null);
  if (!entryRef.current) {
    entryRef.current = {
      id: nextWinId++,
      host: null,
      popup: null,
      backdrop: null,
      closing: false,
      close: () => {
        const cur = entryRef.current;
        if (!cur || cur.closing) return;
        cur.closing = true;
        bumpWindows();
        closeBtn.current?.click();
      },
    };
  }

  const setHost = useCallback((el: HTMLDivElement | null) => {
    const cur = entryRef.current!;
    if (cur.host === el) return;
    cur.host = el;
    if (windows.includes(cur)) bumpWindows();
  }, []);

  // Only register in the active window stack while DialogPortal has actually mounted Dialog.Popup
  // (closed Dialog.Root siblings keep FileWindow mounted in React, with their portals unmounted).
  const setPopup = useCallback((el: HTMLDivElement | null) => {
    const cur = entryRef.current!;
    if (cur.popup === el) return;
    moRef.current?.disconnect();
    moRef.current = null;
    cur.popup = el;
    if (el) {
      cur.closing = el.hasAttribute("data-closed") || el.hasAttribute("data-ending-style");
      windows = [...windows.filter((w) => w !== cur), cur];
      const mo = new MutationObserver(() => {
        const shut = el.hasAttribute("data-closed") || el.hasAttribute("data-ending-style");
        if (shut !== cur.closing) {
          cur.closing = shut;
          if (windows.includes(cur)) bumpWindows();
        }
      });
      mo.observe(el, { attributes: true, attributeFilter: ["data-closed", "data-ending-style"] });
      moRef.current = mo;
      winSubs.forEach((f) => f());
    } else {
      cur.closing = false;
      if (windows.includes(cur)) {
        windows = windows.filter((w) => w !== cur);
        winSubs.forEach((f) => f());
      }
    }
  }, []);

  const setBackdrop = useCallback((el: HTMLDivElement | null) => {
    const cur = entryRef.current!;
    cur.backdrop = el;
  }, []);

  useEffect(
    () => () => {
      const cur = entryRef.current;
      moRef.current?.disconnect();
      moRef.current = null;
      if (cur && windows.includes(cur)) {
        windows = windows.filter((w) => w !== cur);
        winSubs.forEach((f) => f());
      }
    },
    [],
  );

  return (
    <DialogPortal>
      <Dialog.Backdrop ref={setBackdrop} data-window-shade="" className="fixed inset-0 z-50 overflow-hidden overscroll-contain bg-paper/70 backdrop-blur-sm transition-opacity duration-(--dur-2) data-ending-style:opacity-0 data-starting-style:opacity-0" />
      <Dialog.Popup ref={setPopup} onKeyDown={onKeyDown} data-win={size} className={cn("win g-unfold z-50 flex flex-col text-ink outline-none", className)}>
        <div className={cn("relative flex min-h-0 flex-1 flex-col overflow-hidden bg-paper shadow-(--shadow-float)", phone ? "rounded-(--phone-dock-radius)" : "rounded-xl")}>
          {children}
          {/* Kept last inside the window so opening focus still lands on the content's own first control. */}
          {phone && (
            <Dialog.Close
              ref={closeBtn}
              data-window-close=""
              render={
                <IconKey label={t("nav.close")} className="absolute top-2 right-2 z-20 pointer-coarse:top-1.5 pointer-coarse:right-1.5">
                  <X size={17} />
                </IconKey>
              }
            />
          )}
        </div>
      </Dialog.Popup>
      {phone && <div ref={setHost} data-base-ui-portal="" className="contents" />}
    </DialogPortal>
  );
}
