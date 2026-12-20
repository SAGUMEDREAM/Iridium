import { CFB, utils, write } from "@e965/xlsx";
import { strToU8, zipSync } from "fflate";
import { expect, test } from "vitest";
import { parseOffice } from "../src/chat/office";

test("Word reads paragraphs and table cells as data, ignoring external images and refusing DTDs", () => {
  const doc = (body: string) => zipSync({
    "word/document.xml": strToU8(body),
    "word/_rels/document.xml.rels": strToU8('<Relationships><Relationship Id="ext" TargetMode="External" Target="https://example.com/remote.png"/></Relationships>'),
  });
  const xml = '<w:document xmlns:w="word" xmlns:r="rel"><w:body>' +
    '<w:p><w:t>&lt;script&gt;</w:t><w:tab/><w:t>正文</w:t><w:drawing><w:blip r:embed="ext"/></w:drawing></w:p>' +
    '<w:tbl><w:tr><w:tc><w:p><w:t>123</w:t></w:p></w:tc></w:tr></w:tbl></w:body></w:document>';
  expect(parseOffice(doc(xml), "word")).toMatchObject({ blocks: [{ text: "<script>\t正文" }, { table: [["123"]] }] });
  expect(() => parseOffice(doc("<!DOCTYPE document>" + xml), "word")).toThrow();
  expect(() => parseOffice(new Uint8Array(12), "word")).toThrow();
});

test("slide IDs resolve in presentation order, excluding unused slides and notes", () => {
  const slide = (name: string) => strToU8('<sld><sp><p><t>' + name + '</t></p></sp></sld>');
  const deck = zipSync({
    "ppt/presentation.xml": strToU8('<presentation xmlns:r="rel"><sldId r:id="b"/><sldId r:id="a"/></presentation>'),
    "ppt/_rels/presentation.xml.rels": strToU8('<Relationships><Relationship Id="a" Target="slides/slide1.xml"/><Relationship Id="b" Target="slides/slide3.xml"/></Relationships>'),
    "ppt/slides/slide1.xml": slide("one"),
    "ppt/slides/slide2.xml": slide("unused"),
    "ppt/slides/slide3.xml": slide("three"),
    "ppt/notesSlides/notesSlide3.xml": slide("private"),
  });
  expect(parseOffice(deck, "slides")).toMatchObject({ slides: [[{ text: "three" }], [{ text: "one" }]] });
});

test.each(["xlsx", "xls"] as const)("sparse %s uses original coordinates and cached values without exposing hidden tabs", bookType => {
  const book = utils.book_new();
  const page = utils.aoa_to_sheet([]);
  utils.sheet_add_aoa(page, [[12, 0, "str"]], { origin: "C4" });
  page.C4.z = "0.00";
  utils.book_append_sheet(book, page, "Visible");
  utils.book_append_sheet(book, utils.aoa_to_sheet([[100]]), "Private");
  utils.book_set_sheet_visibility(book, 1, 1);
  const bytes = new Uint8Array(write(book, { type: "array", bookType }));
  const view = parseOffice(bytes, "sheet");
  if (view.type !== "sheet") throw Error();
  expect(view.sheets.map(s => s.name)).toEqual(["Visible"]);
  const sheet = view.sheets[0]!;
  const start = sheet.columns.indexOf("C");
  expect(sheet.rows[4 - sheet.firstRow]!.slice(start, start + 3)).toEqual(["12.00", "0", "str"]);
});

test("a far-off cell does not cause an unbounded preview grid", () => {
  const book = utils.book_new();
  const page = utils.aoa_to_sheet([["first"]]);
  utils.sheet_add_aoa(page, [["last"]], { origin: "XFD2" });
  utils.book_append_sheet(book, page, "Wide");
  const view = parseOffice(new Uint8Array(write(book, { type: "array", bookType: "xlsx" })), "sheet");
  expect(view).toMatchObject({ cut: true });
  if (view.type === "sheet") expect(view.sheets[0]!.columns.length).toBe(100);
});

test("Word 97 piece table switches encodings and stops at the end of the main story", () => {
  const doc = new Uint8Array(512);
  const fib = new DataView(doc.buffer);
  fib.setUint16(0, 0xa5ec, true);
  fib.setUint16(10, 0x200, true);
  fib.setUint32(76, 4, true);
  fib.setUint32(422, 33, true);
  doc.set([65, 66, 45, 78, 135, 101, 33, 0], 480);
  const table = new Uint8Array(33);
  const clx = new DataView(table.buffer);
  table[0] = 2;
  clx.setUint32(1, 28, true);
  clx.setUint32(9, 2, true);
  clx.setUint32(13, 5, true);
  clx.setUint32(19, 0x40000000 + 2 * 480, true);
  clx.setUint32(27, 482, true);
  const file = CFB.utils.cfb_new();
  CFB.utils.cfb_add(file, "WordDocument", doc);
  CFB.utils.cfb_add(file, "1Table", table);
  const bytes = new Uint8Array(CFB.write(file, { type: "array" }));
  expect(parseOffice(bytes, "doc")).toMatchObject({ blocks: [{ text: "AB中文" }] });
});
