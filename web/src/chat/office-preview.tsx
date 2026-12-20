import { useEffect, useState } from "react";
import { t } from "../i18n";
import { Spinner } from "../ui";
import type { DocumentView } from "./office";
import { Pages } from "./page-controls";
import { rangeTotal, type OfficeKind } from "./preview-lib";

type Result = DocumentView | "invalid" | "large" | "locked";
const maxBytes = 24 << 20;

async function load(url: string, signal: AbortSignal) {
  const r = await fetch(url, { signal, redirect: "error", headers: { Range: "bytes=0-" + maxBytes } });
  if (!r.ok || !r.body) throw Error();
  const reader = r.body.getReader();
  try {
    const length = rangeTotal(r.headers.get("Content-Range")) ?? Number(r.headers.get("Content-Length"));
    if (length > maxBytes) return;
    const chunks: Uint8Array[] = [];
    let total = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      total += value.length;
      if (total > maxBytes) return;
      chunks.push(value);
    }
    const bytes = new Uint8Array(total);
    let offset = 0;
    for (const chunk of chunks) {
      bytes.set(chunk, offset);
      offset += chunk.length;
    }
    return bytes;
  } finally {
    await reader.cancel();
  }
}

export default function Office({ url, kind }: { url: string; kind: OfficeKind }) {
  const [view, setView] = useState<Result>();
  useEffect(() => {
    const controller = new AbortController();
    let worker: Worker | undefined;
    let timeout: number | undefined;
    const stop = () => {
      controller.abort();
      worker?.terminate();
      window.clearTimeout(timeout);
    };
    const finish = (result: Result) => {
      if (controller.signal.aborted) return;
      setView(result);
      stop();
    };
    load(url, controller.signal).then(bytes => {
      if (controller.signal.aborted) return;
      if (!bytes) return finish("large");
      worker = new Worker(new URL("./office.worker.ts", import.meta.url), { type: "module" });
      worker.onmessage = e => finish(e.data);
      worker.onerror = () => finish("invalid");
      timeout = window.setTimeout(() => finish("invalid"), 15000);
      worker.postMessage({ bytes, kind }, [bytes.buffer]);
    }).catch(() => finish("invalid"));
    return stop;
  }, [url, kind]);

  if (!view) return <Spinner className="min-h-40" />;
  if (typeof view === "string") return <div role="status" className="p-6 text-center text-sm text-ink-3">
    {t(view === "large" ? "preview.large" : view === "locked" ? "preview.locked" : "msg.unreadable")}
  </div>;
  if (view.type === "sheet") return <Workbook {...view} />;
  if (view.type === "slides") return <Slides {...view} />;
  return (
    <div className="mx-auto max-w-3xl space-y-3 p-5 text-sm leading-relaxed break-words whitespace-pre-wrap">
      {view.plain && <div className="text-xs text-ink-3">{t("preview.text")}</div>}
      {view.blocks.map(({ text, title, table, image }, i) =>
        table ? <div key={i} className="overflow-auto"><Grid rows={table} /></div>
          : image ? <Picture key={i} data={image} />
          : <p key={i} className={title ? "text-lg font-semibold" : undefined}>{text}</p>)}
    </div>
  );
}

function Picture({ data }: { data: Uint8Array }) {
  const [src, setSrc] = useState<string>();
  useEffect(() => {
    const href = URL.createObjectURL(new Blob([new Uint8Array(data)]));
    setSrc(href);
    return () => URL.revokeObjectURL(href);
  }, [data]);
  return <img src={src} alt="" loading="lazy" className="mx-auto max-h-full max-w-full object-contain" />;
}

function Slides({ slides, ratio }: Extract<DocumentView, { type: "slides" }>) {
  const [page, setPage] = useState(1);
  const [text, setText] = useState(false);
  const shapes = slides[page - 1]!;
  const layout = ratio && shapes.length > 0 && shapes.every(s => s.box && s.box.every(v => Math.abs(v) <= 2) && s.box[2]! > 0 && s.box[3]! > 0);
  return (
    <div className="flex h-full flex-col">
      <Pages page={page} count={slides.length} change={setPage}>
        {layout ? <button className="g-press rounded-md px-2 py-1 text-xs hover:g-picked" onClick={() => setText(!text)}>
          {t(text ? "preview.slide" : "preview.text")}
        </button> : <span className="text-xs text-ink-3">{t("preview.text")}</span>}
      </Pages>
      <div key={page} className="flex min-h-0 flex-1 flex-col overflow-auto overscroll-contain p-3 [container-type:size]">
        {!shapes.length ? <div className="m-auto text-sm text-ink-3">{t("msg.noPreview")}</div>
          : layout && !text ? (
            <div className="relative m-auto w-full shrink-0 overflow-hidden bg-white text-black shadow-sm [container-type:inline-size]" style={{ aspectRatio: ratio, maxWidth: ratio * 100 + "cqh" }}>
              {shapes.map(({ text, box, image, color, size, center, title }, i) => {
                const [x, y, w, h] = box!;
                return <div key={i} className="absolute flex flex-col justify-center leading-tight break-words whitespace-pre-wrap"
                  style={{ left: x * 100 + "%", top: y * 100 + "%", width: w * 100 + "%", height: h * 100 + "%",
                    fontSize: Math.min(15, (size || (title ? 0.04 : 0.025)) * 100) + "cqw",
                    color: color === "#FFFFFF" || color === "#ffffff" ? undefined : color, textAlign: center ? "center" : "left" }}>
                  {image && <Picture data={image} />}{text}
                </div>;
              })}
            </div>
          ) : <div className="space-y-3 p-3 text-sm break-words whitespace-pre-wrap">
            {shapes.map(({ image, text, title }, i) => <div key={i} className={title ? "text-lg font-semibold" : undefined}>
              {image && <Picture data={image} />}{text}
            </div>)}
          </div>}
      </div>
    </div>
  );
}

function Workbook({ sheets, cut }: Extract<DocumentView, { type: "sheet" }>) {
  const [index, setIndex] = useState(0);
  const [page, setPage] = useState(1);
  const sheet = sheets[index]!;
  const start = (page - 1) * 100;
  return (
    <div className="flex h-full flex-col">
      <div className="flex shrink-0 items-center gap-2 border-b border-edge p-2">
        <select aria-label={t("preview.sheet")} className="min-w-0 rounded-md bg-paper p-1 text-sm" value={index}
          onChange={e => { setIndex(Number(e.target.value)); setPage(1); }}>
          {sheets.map((s, i) => <option value={i} key={i}>{s.name}</option>)}
        </select>
        {cut && <span className="text-xs text-ink-3">{t("preview.limit")}</span>}
      </div>
      <div key={index + "-" + page} className="min-h-0 flex-1 overflow-auto overscroll-contain">
        {sheet.rows.length ? <Grid columns={sheet.columns} first={sheet.firstRow + start} rows={sheet.rows.slice(start, start + 100)} />
          : <div className="p-6 text-center text-sm text-ink-3">{t("preview.empty")}</div>}
      </div>
      {sheet.rows.length > 100 && <Pages page={page} count={Math.ceil(sheet.rows.length / 100)} change={setPage} />}
    </div>
  );
}

function Grid({ rows, columns, first = 1 }: { rows: string[][]; columns?: string[]; first?: number }) {
  return (
    <table className="min-w-full border-separate border-spacing-0 text-left text-sm tabular-nums">
      {columns && <thead className="sticky top-0 z-10 bg-paper text-xs text-ink-3">
        <tr><th />{columns.map(c => <th key={c} className="border-r border-b border-edge p-2 text-center font-normal">{c}</th>)}</tr>
      </thead>}
      <tbody>{rows.map((row, i) => <tr key={i} className="hover:g-picked">
        {columns && <th className="sticky left-0 border-r border-b border-edge bg-paper p-2 text-xs font-normal text-ink-3">{i + first}</th>}
        {row.map((cell, j) => <td key={j} className="max-w-96 min-w-20 border-r border-b border-edge px-3 py-1.5 break-words whitespace-pre-wrap">{cell}</td>)}
      </tr>)}</tbody>
    </table>
  );
}
