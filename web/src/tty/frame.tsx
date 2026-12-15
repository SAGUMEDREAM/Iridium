// Mount the panel immediately, even while xterm and the list of shells are in flight.
import { Dialog } from "@base-ui/react/dialog";
import { lazy, Suspense, useCallback, useLayoutEffect, useRef, useState } from "react";
import type { Term } from "../api/types.gen";
import { FileWindow } from "../file-window";
import { t } from "../i18n";
import { PHONE, Spinner, useMedia } from "../ui";
import { byStart, currentTab, hideTerm, isTab, loadTermWindow, pickTerm, useSelectedTerm, useTabFrom, useTermOpening, useTerms } from "./open";

const TermPage = lazy(loadTermWindow);

function Pending() {
  return (
    <>
      <Dialog.Title className="sr-only">{t("tty.title")}</Dialog.Title>
      <Spinner className="flex-1" />
    </>
  );
}

const stop = (e: { stopPropagation: () => void }) => e.stopPropagation();

/** The window, shut till a terminal is shown; what it showed kept as it shuts. */
export default function TermWindow() {
  const selected = useSelectedTerm();
  const opening = useTermOpening();
  const id = selected?.id ?? null;
  const terms = useTerms();
  const from = useTabFrom();
  const phone = useMedia(PHONE);
  const [down, setDown] = useState<Set<string>>(() => new Set());
  const onDown = useCallback((id: string, offline: boolean) => {
    setDown((prev) => {
      if (prev.has(id) === offline) return prev;
      const next = new Set(prev);
      if (offline) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);
  const tabs = terms.filter((x) => x.id !== id && isTab(x, from));
  if (selected) {
    const listed = terms.find((x) => x.id === id && x.started === selected.started);
    // Keep the mounted terminal until its socket reports an exit or disconnect.
    const active = selected.ended ? selected : listed ?? (!down.has(selected.id) ? selected : undefined);
    if (active && isTab(active, from, selected.id)) tabs.push(active);
  }
  tabs.sort(byStart);
  const at = currentTab(tabs, id, selected ?? undefined);
  const lastAtRef = useRef<Term | undefined>(undefined);
  if (at) lastAtRef.current = at;
  else if (!tabs.length) lastAtRef.current = undefined;
  const open = (!!id && !!at) || opening;
  // On PHONE, keep the live xterm view mounted while hidden so hopping Terminal <-> Usage <-> Files
  // shows the exact screen buffer on frame 0 without reconnecting or flashing blank.
  const pageAt = at ?? (phone && lastAtRef.current ? tabs.find((t) => t.id === lastAtRef.current!.id) ?? tabs[0] : undefined);
  useLayoutEffect(() => {
    if (!id || id === at?.id) return;
    if (at) pickTerm(at);
    else hideTerm();
  }, [id, at]);
  return (
    <Dialog.Root
      open={open}
      onOpenChange={(o, d) => {
        if (o) return;
        // Escape goes to the program (vi, a prompt), never shuts its window.
        if (d.reason === "escape-key") return d.cancel();
        hideTerm();
      }}
    >
      {/* By the small viewport: a phone browser's bar sliding in or out does not resize it. */}
      <FileWindow keepMounted={phone && !!pageAt} className="[--win-vh:100svh]">
        {/* Presses in it are its own: not the page's under it in React's tree. */}
        <div className="contents" onClick={stop} onDoubleClick={stop} onContextMenu={stop} onPointerDown={stop} onMouseDown={stop} onTouchStart={stop}>
          <Suspense fallback={<Pending />}>
            {pageAt ? (
              <TermPage tabs={tabs} x={pageAt} active={!!id && !!at} phone={phone} down={down.has(pageAt.id)} onDown={onDown} />
            ) : <Pending />}
          </Suspense>
        </div>
      </FileWindow>
    </Dialog.Root>
  );
}
