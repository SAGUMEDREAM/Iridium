import { Maximize, Minus, Plus } from "lucide-react";
import { getDocument, GlobalWorkerOptions, version, type PDFDocumentProxy, type RenderTask } from "pdfjs-dist/legacy/build/pdf.mjs";
import worker from "pdfjs-dist/legacy/build/pdf.worker.min.mjs?url";
import { useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import { Spinner } from "../ui";
import { control, Pages } from "./page-controls";

GlobalWorkerOptions.workerSrc = worker;
const assets = import.meta.env.DEV ? new URL("/node_modules/pdfjs-dist/", location.origin).href : new URL("./pdf-" + version + "/", import.meta.url).href;

// Paint a single page. No annotation, link, form or scripting layer.
export default function PDF({ url, name }: { url: string; name: string }) {
  const [doc, setDoc] = useState<PDFDocumentProxy>();
  const [error, setError] = useState("");
  const [page, setPage] = useState(1);
  const [zoom, setZoom] = useState(1);
  const area = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const drawing = useRef<Promise<void>>(Promise.resolve());
  useEffect(() => {
    const task = getDocument({
      url: new URL(url, location.href).href, cMapUrl: assets + "cmaps/", cMapPacked: true,
      standardFontDataUrl: assets + "standard_fonts/", wasmUrl: assets + "wasm/", iccUrl: assets + "iccs/",
      maxImageSize: 16_000_000, disableWorkerRendering: true,
    });
    let closed = false;
    task.onPassword = () => {
      if (!closed) setError(t("preview.locked"));
      void task.destroy();
    };
    task.promise.then(pdf => { if (!closed) setDoc(pdf); }, () => {
      if (!closed) setError(e => e || t("msg.unreadable"));
    });
    return () => { closed = true; void task.destroy(); };
  }, [url]);

  useEffect(() => {
    const box = area.current, el = canvas.current;
    if (!doc || !box || !el) return;
    let closed = false;
    let render: RenderTask | undefined;
    let observer: ResizeObserver | undefined;
    let revision = 0;
    el.hidden = true;
    const fail = () => { if (!closed) setError(t("msg.unreadable")); };
    doc.getPage(page).then(p => {
      if (closed) return;
      const { width, height } = p.getViewport({ scale: 1 });
      if (!(width > 0 && height > 0)) return fail();
      observer = new ResizeObserver(() => {
        if (!box.clientWidth || closed) return;
        const requested = ++revision;
        render?.cancel();
        // Cancellation settles asynchronously. Reuse the canvas only after
        // the preceding render has released it, including across effects.
        drawing.current = drawing.current.then(async () => {
          if (closed || requested !== revision || !box.clientWidth) return;
          try {
            const fit = Math.min(box.clientWidth * zoom / width, 16000 / height);
            const scale = Math.min(fit * devicePixelRatio, Math.sqrt(8e6 / (width * height)), 8192 / Math.max(width, height));
            const viewport = p.getViewport({ scale });
            el.width = Math.ceil(viewport.width);
            el.height = Math.ceil(viewport.height);
            el.style.width = width * fit + "px";
            el.hidden = false;
            const current = render = p.render({ canvas: el, viewport });
            await current.promise;
          } catch {
            if (!closed && requested === revision) fail();
          } finally {
            render = undefined;
          }
        });
      });
      observer.observe(box);
    }).catch(fail);
    return () => { closed = true; observer?.disconnect(); render?.cancel(); };
  }, [doc, page, zoom]);

  if (error) return <div role="status" className="p-6 text-center text-sm text-ink-3">{error}</div>;
  if (!doc) return <Spinner className="min-h-40" />;
  return (
    <div className="flex h-full flex-col">
      <Pages count={doc.numPages} page={page} change={setPage}>
        <button aria-label={"PDF · " + t("app.zoomOut")} className={control} disabled={zoom <= 0.5} onClick={() => setZoom(z => z - 0.25)}><Minus size={16} /></button>
        <button aria-label={t("preview.fit")} className={control} onClick={() => setZoom(1)}><Maximize size={15} /></button>
        <button aria-label={"PDF · " + t("app.zoomIn")} className={control} disabled={zoom >= 4} onClick={() => setZoom(z => z + 0.25)}><Plus size={16} /></button>
      </Pages>
      <div key={page} ref={area} className="min-h-0 flex-1 overflow-auto overscroll-contain">
        <canvas ref={canvas} aria-label={name} className="mx-auto max-w-none" />
      </div>
    </div>
  );
}
