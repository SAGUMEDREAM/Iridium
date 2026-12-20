import { CFB, read, utils } from "@e965/xlsx";
import { DOMParser, type Element } from "@xmldom/xmldom";
import { strFromU8, unzipSync } from "fflate";
import { slideText, wordText } from "./office-legacy";
import type { OfficeKind } from "./preview-lib";

type Sheet = { name: string; firstRow: number; columns: string[]; rows: string[][] };
type Block = { text?: string; title?: boolean; image?: Uint8Array; table?: string[][] };
type Shape = Block & { box?: number[]; size?: number; color?: string; center?: boolean };
export type DocumentView =
  | { type: "sheet"; sheets: Sheet[]; cut: boolean }
  | { type: "word"; blocks: Block[]; plain: boolean }
  | { type: "slides"; slides: Shape[][]; ratio?: number };

function workbook(data: Uint8Array): DocumentView {
  const book = read(data, { type: "array", sheetRows: 1000, cellHTML: false, cellFormula: false, bookVBA: false });
  const sheets: Sheet[] = [];
  let cut = false, cells = 100000, chars = 2_000_000;
  for (const [i, name] of book.SheetNames.entries()) {
    if (book.Workbook?.Sheets?.[i]?.Hidden) continue;
    if (sheets.length >= 50 || cells <= 0 || chars <= 0) {
      cut = true;
      break;
    }
    const page = book.Sheets[name];
    const sheet: Sheet = { name, firstRow: 1, columns: [], rows: [] };
    sheets.push(sheet);
    if (!page?.["!ref"]) continue;
    // Avoid expanding an untrusted worksheet dimension into a dense array.
    const { s, e } = utils.decode_range(page["!ref"]);
    if (s.c < 0 || s.r < 0 || s.c > 16383 || s.r > 1048575) throw Error();
    const width = Math.min(100, e.c - s.c + 1);
    if (width < 1) continue;
    sheet.firstRow = s.r + 1;
    sheet.columns = Array.from({ length: width }, (_, j) => utils.encode_col(s.c + j));
    const height = Math.min(1000, e.r - s.r + 1, Math.floor(cells / width));
    if (page["!fullref"] || width <= e.c - s.c || height <= e.r - s.r) cut = true;
    for (let r = s.r; r < s.r + height; r++) {
      if (chars <= 0) {
        cut = true;
        break;
      }
      sheet.rows.push(sheet.columns.map(col => {
        cells--;
        const cell = page[col + (r + 1)];
        const value = cell?.v == null ? "" : cell.w ?? utils.format_cell(cell);
        const text = value.slice(0, Math.max(0, Math.min(chars, 4096)));
        if (text.length !== value.length) cut = true;
        chars -= text.length;
        return text;
      }));
    }
  }
  if (!sheets.length) throw Error();
  return { type: "sheet", sheets, cut };
}

const all = (el: Element, name: string) => Array.from(el.getElementsByTagNameNS("*", name));
const first = (el: Element | undefined, name: string) => el?.getElementsByTagNameNS("*", name).item(0) ?? undefined;
const attr = (el: Element | undefined, key: string) => el?.getAttribute(key) ?? "";
const value = (el: Element | undefined, key: string) => Number(attr(el, key)) || 0;
const paragraph = (el: Element) => all(el, "*").map(n => {
  if (n.localName === "t") return n.textContent;
  if (n.localName === "br") return "\n";
  if (n.localName === "tab") return "\t";
  return "";
}).join("");

function openXML(data: Uint8Array, kind: OfficeKind): DocumentView {
  let remaining = 64 << 20, entries = 0;
  const files = unzipSync(data, { filter: entry => {
    remaining -= entry.originalSize;
    if (remaining < 0 || ++entries > 4096) throw Error("large");
    if (kind === "sheet") return false;
    return /^(word\/(document\.xml|_rels\/document\.xml\.rels)|ppt\/(presentation\.xml|_rels\/presentation\.xml\.rels|slides\/(_rels\/)?slide\d+\.xml(\.rels)?)|(ppt|word)\/media\/[\w.-]+\.(png|jpe?g|webp|gif))$/i.test(entry.name);
  } });
  if (kind === "sheet") return workbook(data);
  const parser = new DOMParser({ onError: level => { if (level !== "warning") throw Error(); } });
  let xmlBytes = 0, blocks = 0, imageBytes = 0;
  function xml(path: string) {
    const file = files[path];
    if (!file) throw Error();
    xmlBytes += file.length;
    if (xmlBytes > 12 << 20) throw Error("large");
    const text = strFromU8(file);
    if (/<!DOCTYPE|<!ENTITY/i.test(text)) throw Error();
    const root = parser.parseFromString(text, "application/xml").documentElement;
    if (!root) throw Error();
    return root;
  }
  function relations(path: string) {
    const refs = new Map<string, string>();
    if (files[path]) {
      for (const r of all(xml(path), "Relationship")) {
        if (attr(r, "TargetMode") !== "External") refs.set(attr(r, "Id"), attr(r, "Target"));
      }
    }
    return refs;
  }
  // Only raster bytes held in this archive. Never pass a relationship URL to the browser.
  function image(el: Element, refs: Map<string, string>) {
    const path = refs.get(attr(first(el, "blip"), "r:embed"));
    if (!path || !/^(?:\.\.\/)?media\/[\w.-]+\.(?:png|jpe?g|webp|gif)$/i.test(path)) return;
    const bytes = files[(kind === "word" ? "word/" : "ppt/") + path.replace(/^\.\.\//, "")];
    if (bytes && (imageBytes += bytes.length) > 32 << 20) throw Error("large");
    if (!bytes) return;
    // Never let XML, HTML or an SVG mislabeled as a raster become a blob URL.
    if ((bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) ||
        (bytes[0] === 0x89 && strFromU8(bytes.subarray(1, 4)) === "PNG") ||
        strFromU8(bytes.subarray(0, 3)) === "GIF" ||
        (strFromU8(bytes.subarray(0, 4)) === "RIFF" && strFromU8(bytes.subarray(8, 12)) === "WEBP")) return bytes;
  }
  if (kind === "word") {
    const refs = relations("word/_rels/document.xml.rels");
    const body = first(xml("word/document.xml"), "body");
    if (!body) throw Error();
    const out: Block[] = [];
    for (let n = body.firstChild; n; n = n.nextSibling) {
      if (n.nodeType !== 1) continue;
      const node = n as Element;
      if (node.localName === "p") {
        const text = paragraph(node);
        const title = /^(Heading|Title|标题)/i.test(attr(first(node, "pStyle"), "w:val"));
        if (text) out.push({ text, title });
        for (const drawing of all(node, "drawing")) {
          const bytes = image(drawing, refs);
          if (bytes) out.push({ image: bytes });
        }
      } else if (node.localName === "tbl") {
        const table = all(node, "tr").map(row => all(row, "tc").map(cell => {
          if (++blocks > 20000) throw Error("large");
          return all(cell, "p").map(paragraph).join("\n");
        }));
        out.push({ table });
      }
      if (out.length > 10000) throw Error("large");
    }
    if (!out.length) throw Error();
    return { type: "word", blocks: out, plain: false };
  }
  const presentation = xml("ppt/presentation.xml");
  const rels = relations("ppt/_rels/presentation.xml.rels");
  const size = first(presentation, "sldSz");
  const w = value(size, "cx") || 9144000, h = value(size, "cy") || 6858000;
  const ids = all(presentation, "sldId");
  if (!ids.length) throw Error();
  if (ids.length > 500) throw Error("large");
  const slides = ids.map(id => {
    const path = rels.get(attr(id, "r:id"));
    if (!path || !/^slides\/slide\d+\.xml$/.test(path)) throw Error();
    const slide = xml("ppt/" + path);
    const refs = relations("ppt/slides/_rels/" + path.slice(7) + ".rels");
    const shapes: Shape[] = [];
    for (const item of all(slide, "*")) {
      if (!["sp", "pic", "graphicFrame"].includes(item.localName ?? "")) continue;
      if (++blocks > 10000) throw Error("large");
      const xfrm = first(item, "xfrm"), pos = first(xfrm, "off"), dim = first(xfrm, "ext");
      const box = pos && dim ? [value(pos, "x") / w, value(pos, "y") / h, value(dim, "cx") / w, value(dim, "cy") / h] : undefined;
      const text = all(item, "p").map(paragraph).join("\n").trim();
      const bytes = image(item, refs);
      if (!text && !bytes) continue;
      const style = first(item, "rPr");
      const color = attr(first(style, "srgbClr"), "val");
      const title = /title/i.test(attr(first(item, "ph"), "type"));
      shapes.push({ text, title, image: bytes, box, size: value(style, "sz") * 127 / w,
        color: /^[0-9a-f]{6}$/i.test(color) ? "#" + color : undefined, center: attr(first(item, "pPr"), "algn") === "ctr" });
    }
    return shapes;
  });
  return { type: "slides", slides, ratio: w / h };
}

export function parseOffice(data: Uint8Array, kind: OfficeKind): DocumentView {
  if (data[0] === 0x50 && data[1] === 0x4b && (kind === "sheet" || kind === "word" || kind === "slides")) return openXML(data, kind);
  if (data[0] !== 0xd0 || data[1] !== 0xcf) throw Error();
  const file = CFB.read(data, { type: "array" });
  if (CFB.find(file, "EncryptedPackage")) throw Error("locked");
  // CFB returns plain arrays for some streams, including the mini stream.
  const stream = (name: string) => new Uint8Array(CFB.find(file, name).content);
  if (kind === "sheet" && (CFB.find(file, "Workbook") || CFB.find(file, "Book"))) return workbook(data);
  if (kind === "doc") {
    const text = wordText(stream);
    if (text) return { type: "word", blocks: [{ text }], plain: true };
  }
  if (kind === "slides") {
    const slides = slideText(stream).map(lines => lines.map((text, i) => ({ text, title: i === 0 })));
    if (slides.length) return { type: "slides", slides };
  }
  throw Error();
}
