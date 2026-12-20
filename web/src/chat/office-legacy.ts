// Read only the main Word story and the current PowerPoint slide list. Scanning
// compound files for strings would also show old revisions, notes and metadata.
const wide = new TextDecoder("utf-16le");
const narrow = new TextDecoder("windows-1252");

function reader(data: Uint8Array) {
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  return {
    short: (at: number) => view.getUint16(at, true),
    long: (at: number) => view.getUint32(at, true),
  };
}

type Stream = (name: string) => Uint8Array;

// Word 97–2003 FIB -> CLX -> PlcPcd (character positions followed by piece descriptors).
export function wordText(stream: Stream) {
  const doc = stream("WordDocument");
  const fib = reader(doc);
  if (fib.short(0) !== 0xa5ec) throw Error();
  if (fib.short(10) & 0x100) throw Error("locked");
  const table = stream(fib.short(10) & 0x200 ? "1Table" : "0Table");
  const { short, long } = reader(table);
  const size = fib.long(76);
  if (size > 1_000_000) throw Error("large");
  let pos = fib.long(418);
  while (table[pos] === 1) pos += 3 + short(pos + 1);
  if (table[pos] !== 2) throw Error();
  const length = long(pos + 1);
  pos += 5;
  const count = (length - 4) / 12;
  if (pos + length > table.length || !Number.isInteger(count) || count > 50000) throw Error();
  let text = "";
  for (let i = 0; i < count; i++) {
    const start = long(pos + 4 * i);
    if (start >= size) break;
    const chars = Math.min(size, long(pos + 4 * i + 4)) - start;
    const fc = long(pos + 4 * (count + 1) + 8 * i + 2);
    const compact = fc & 0x40000000;
    const offset = compact ? (fc & 0x3fffffff) / 2 : fc;
    const end = offset + chars * (compact ? 1 : 2);
    if (chars < 0 || end > doc.length) throw Error();
    text += (compact ? narrow : wide).decode(doc.subarray(offset, end));
  }
  return text.replace(/\x13[^\x13-\x15]*[\x14\x15]/g, "").replace(/[\r\v]/g, "\n").replace(/\x07/g, "\t").replace(/[\x00-\x08\x0c-\x1f]/g, "").trim();
}

// PowerPoint 97–2003 stores incremental edits in a chain of persist directories.
// Resolve references newest first. Only follow slide records in SlideListWithText.
export function slideText(stream: Stream) {
  const data = stream("PowerPoint Document");
  const { short, long } = reader(data);
  const offsets = new Map<number, number>();
  let edit = reader(stream("Current User")).long(16);
  const docId = long(edit + 24);
  let remaining = 100000;
  function record(at: number, limit = data.length) {
    const end = at + 8 + long(at + 4);
    if (end > limit || --remaining < 0) throw Error();
    return { type: short(at + 2), instance: short(at) >> 4, start: at + 8, end };
  }
  function* children(r: ReturnType<typeof record>) {
    for (let i = r.start; i < r.end;) {
      const child = record(i, r.end);
      yield child;
      i = child.end;
    }
  }
  while (edit) {
    const user = record(edit);
    if (user.type !== 4085) throw Error();
    if (user.end - user.start > 28 && long(user.start + 28)) throw Error("locked");
    const dir = record(long(edit + 20));
    if (dir.type !== 6002 && dir.type !== 6001) throw Error();
    for (let at = dir.start; at < dir.end;) {
      const index = long(at);
      at += 4;
      let id = index & 0xfffff;
      for (let n = index >>> 20; n; n--, id++, at += 4) {
        if (at + 4 > dir.end || --remaining < 0) throw Error();
        if (!offsets.has(id)) offsets.set(id, long(at));
      }
    }
    const prev = long(edit + 16);
    if (prev >= edit) throw Error();
    edit = prev;
  }
  function resolve(id: number, type: number) {
    const offset = offsets.get(id);
    if (offset === undefined) throw Error();
    const r = record(offset);
    if (r.type !== type) throw Error();
    return r;
  }
  const slides: string[][] = [];
  let bytes = 0;
  function extract(r: ReturnType<typeof record>, lines: string[], depth = 0) {
    if (r.type === 4000 || r.type === 4008) {
      bytes += r.end - r.start;
      if (bytes > 2_000_000) throw Error("large");
      lines.push((r.type === 4000 ? wide : narrow).decode(data.subarray(r.start, r.end)).replace(/[\r\v]/g, "\n"));
    } else if (depth < 16 && (r.type === 1036 || r.type === 0xf00d || (r.type >= 0xf002 && r.type <= 0xf004))) {
      for (const child of children(r)) extract(child, lines, depth + 1);
    }
  }
  for (const list of children(resolve(docId, 1000))) {
    if (list.type !== 4080 || list.instance !== 0) continue;
    for (const item of children(list)) {
      if (item.type === 1011) {
        if (slides.length >= 500) throw Error("large");
        const lines: string[] = [];
        for (const shape of children(resolve(long(item.start), 1006))) extract(shape, lines);
        slides.push(lines);
      } else if (slides.length) extract(item, slides.at(-1)!);
    }
  }
  return slides;
}
