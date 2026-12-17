// Static analysis and gentle formatting for Iridium Code Mode (ir_code) scripts.
// Pure, zero-DOM, resilient to brief/clipped inputs: extracts actual ir.* calls (past helper
// bindings like `const base="...", rd=p=>ir.read(base+p)`) so collapsed work lines can group
// ir_code steps by what they did, step rows show meaningful targets instead of boilerplate, and
// StepCard can render diffs, unescaped commands, and readable formatted scripts.
import { placePath, splitPlace } from "../places";
import { cmdOf, irApiOf, type Cmd } from "./cmd";
import type { Diff, Kind } from "./fold";

export type RemotePlace = { target: string; label: string };

export type IcmOp =
  | { op: "edit"; path?: string; old?: string; next?: string; exact?: boolean; remote?: RemotePlace }
  | { op: "write"; path?: string; content?: string; exact?: boolean; remote?: RemotePlace }
  | { op: "read"; path?: string; offset?: number; limit?: number; isImage?: boolean; remote?: RemotePlace }
  | { op: "sh"; place?: string; command?: string; with?: string; cmd?: Cmd; remote?: RemotePlace }
  | { op: "bash"; command?: string; cmd?: Cmd }
  | { op: "api"; method?: string; path?: string; body?: string; cmd?: Cmd }
  | { op: "cu"; computer?: string; script?: string; goal?: string }
  | { op: "img"; action: "info" | "crop" | "resize" | "diff" | "emit"; detail?: string }
  | { op: "state"; action: "store" | "load" | "help"; key?: string };

export type IcmAnalysis = {
  kind: Kind;
  cmd?: Cmd;
  ops: IcmOp[];
  bases: string[];
  remote?: RemotePlace;
  summary: string;
  summaryCode: boolean;
  /** True when the script contains JS control flow / logic beyond boilerplate + ops + text/image. */
  hasLogic: boolean;
};

const PICTURE = /\.(png|jpe?g|gif|webp|bmp|avif)$/i;

// --- lightweight JS tokenizer (handles strings, template literals, comments, regexes, EOF clips) ---

type TplPart = { str: string } | { expr: Tok[] };
type Tok =
  | { t: "id"; v: string }
  | { t: "str"; v: string; cut?: boolean }
  | { t: "tpl"; parts: TplPart[]; cut?: boolean }
  | { t: "num"; v: string }
  | { t: "punc"; v: string };

const REGEX_PREV_PUNC = new Set(["(", "[", "{", ",", ";", ":", "=", "?", "!", "&", "|", "=>", "+"]);
const REGEX_PREV_KW = new Set(["return", "typeof", "void", "delete", "in", "of", "case", "throw", "new", "yield"]);
const IDENT_START = /[A-Za-z_$]/;
const IDENT_CONT = /[A-Za-z0-9_$]/;

function unescapeChar(src: string, i: number): [string, number] {
  const c = src[i];
  if (c === undefined) return ["", i];
  if (c === "n") return ["\n", i + 1];
  if (c === "r") return ["\r", i + 1];
  if (c === "t") return ["\t", i + 1];
  if (c === "b") return ["\b", i + 1];
  if (c === "f") return ["\f", i + 1];
  if (c === "0") return ["\0", i + 1];
  if (c === "\n") return ["", i + 1];
  if (c === "u") {
    if (src[i + 1] === "{") {
      const end = src.indexOf("}", i + 2);
      if (end > i + 2) {
        const cp = parseInt(src.slice(i + 2, end), 16);
        if (!Number.isNaN(cp)) return [String.fromCodePoint(cp), end + 1];
      }
    } else if (i + 5 <= src.length) {
      const cp = parseInt(src.slice(i + 1, i + 5), 16);
      if (!Number.isNaN(cp)) return [String.fromCharCode(cp), i + 5];
    }
  }
  if (c === "x" && i + 3 <= src.length) {
    const cp = parseInt(src.slice(i + 1, i + 3), 16);
    if (!Number.isNaN(cp)) return [String.fromCharCode(cp), i + 3];
  }
  return [c, i + 1];
}

function readQuoted(src: string, start: number, quote: string): { v: string; next: number; cut: boolean } {
  let out = "";
  let i = start + 1;
  while (i < src.length) {
    const c = src[i]!;
    if (c === quote) return { v: out, next: i + 1, cut: false };
    if (c === "\\") {
      if (i + 1 >= src.length) return { v: out, next: src.length, cut: true };
      const [ch, next] = unescapeChar(src, i + 1);
      out += ch;
      i = next;
    } else {
      out += c;
      i++;
    }
  }
  return { v: out, next: src.length, cut: true };
}

function readTemplate(src: string, start: number): { parts: TplPart[]; next: number; cut: boolean } {
  const parts: TplPart[] = [];
  let buf = "";
  let i = start + 1;
  while (i < src.length) {
    const c = src[i]!;
    if (c === "`") {
      if (buf) parts.push({ str: buf });
      return { parts, next: i + 1, cut: false };
    }
    if (c === "\\") {
      if (i + 1 >= src.length) {
        if (buf) parts.push({ str: buf });
        return { parts, next: src.length, cut: true };
      }
      const [ch, next] = unescapeChar(src, i + 1);
      buf += ch;
      i = next;
      continue;
    }
    if (c === "$" && src[i + 1] === "{") {
      if (buf) (parts.push({ str: buf }), (buf = ""));
      i += 2;
      const exprStart = i;
      let depth = 1;
      while (i < src.length && depth > 0) {
        const ch = src[i]!;
        if (ch === "'" || ch === '"') i = readQuoted(src, i, ch).next;
        else if (ch === "`") i = readTemplate(src, i).next;
        else if (ch === "{") (depth++, i++);
        else if (ch === "}") (depth--, i++);
        else i++;
      }
      const exprEnd = depth === 0 ? i - 1 : i;
      parts.push({ expr: tokenize(src.slice(exprStart, exprEnd)) });
      continue;
    }
    buf += c;
    i++;
  }
  if (buf) parts.push({ str: buf });
  return { parts, next: src.length, cut: true };
}

function skipRegex(src: string, start: number): number {
  let i = start + 1;
  let inClass = false;
  while (i < src.length) {
    const c = src[i]!;
    if (c === "\\") {
      i += 2;
      continue;
    }
    if (c === "[") inClass = true;
    else if (c === "]") inClass = false;
    else if (c === "/" && !inClass) {
      i++;
      while (i < src.length && /[a-z]/i.test(src[i]!)) i++;
      return i;
    } else if (c === "\n") return start + 1; // not a valid regex
    i++;
  }
  return src.length;
}

function tokenize(src: string): Tok[] {
  const out: Tok[] = [];
  let i = 0;
  while (i < src.length) {
    const c = src[i]!;
    if (c === " " || c === "\t" || c === "\r" || c === "\n") {
      i++;
      continue;
    }
    // Line comment
    if (c === "/" && src[i + 1] === "/") {
      const nl = src.indexOf("\n", i + 2);
      i = nl < 0 ? src.length : nl + 1;
      continue;
    }
    // Block comment
    if (c === "/" && src[i + 1] === "*") {
      const end = src.indexOf("*/", i + 2);
      i = end < 0 ? src.length : end + 2;
      continue;
    }
    // Regex literal heuristic
    if (c === "/") {
      const prev = out.at(-1);
      const allowsRegex = !prev || (prev.t === "punc" && REGEX_PREV_PUNC.has(prev.v)) || (prev.t === "id" && REGEX_PREV_KW.has(prev.v));
      if (allowsRegex) {
        const next = skipRegex(src, i);
        if (next > i + 1) {
          out.push({ t: "punc", v: "/re/" });
          i = next;
          continue;
        }
      }
    }
    if (c === "'" || c === '"') {
      const q = readQuoted(src, i, c);
      out.push(q.cut ? { t: "str", v: q.v, cut: true } : { t: "str", v: q.v });
      i = q.next;
      continue;
    }
    if (c === "`") {
      const tpl = readTemplate(src, i);
      out.push(tpl.cut ? { t: "tpl", parts: tpl.parts, cut: true } : { t: "tpl", parts: tpl.parts });
      i = tpl.next;
      continue;
    }
    if (c === "=" && src[i + 1] === ">") {
      out.push({ t: "punc", v: "=>" });
      i += 2;
      continue;
    }
    if ((c === "=" && src[i + 1] === "=") || (c === "!" && src[i + 1] === "=")) {
      const len = src[i + 2] === "=" ? 3 : 2;
      out.push({ t: "punc", v: src.slice(i, i + len) });
      i += len;
      continue;
    }
    if (c === "&" && src[i + 1] === "&") {
      out.push({ t: "punc", v: "&&" });
      i += 2;
      continue;
    }
    if (c === "|" && src[i + 1] === "|") {
      out.push({ t: "punc", v: "||" });
      i += 2;
      continue;
    }
    if ("(){}[],;.=+:?!&|".includes(c)) {
      out.push({ t: "punc", v: c });
      i++;
      continue;
    }
    if (c >= "0" && c <= "9") {
      let j = i + 1;
      while (j < src.length && /[0-9._]/.test(src[j]!)) j++;
      out.push({ t: "num", v: src.slice(i, j) });
      i = j;
      continue;
    }
    if (IDENT_START.test(c)) {
      let j = i + 1;
      while (j < src.length && IDENT_CONT.test(src[j]!)) j++;
      out.push({ t: "id", v: src.slice(i, j) });
      i = j;
      continue;
    }
    i++;
  }
  return out;
}

// --- expression & call helpers ---

const isPunc = (tok: Tok | undefined, v: string): boolean => tok?.t === "punc" && tok.v === v;
const isId = (tok: Tok | undefined, v?: string): boolean => tok?.t === "id" && (v === undefined || tok.v === v);

/** Index of matching closing bracket `)` / `}` / `]`, or tokens.length if clipped at EOF. */
function matchClose(toks: Tok[], openIdx: number, open: string, close: string): number {
  let depth = 0;
  for (let i = openIdx; i < toks.length; i++) {
    const t = toks[i]!;
    if (t.t === "punc" && t.v === open) depth++;
    else if (t.t === "punc" && t.v === close && --depth === 0) return i;
  }
  return toks.length;
}

/** Splits a token slice inside `(...)` or `[...]` by top-level commas. */
function splitArgs(toks: Tok[], start: number, end: number): Tok[][] {
  const args: Tok[][] = [];
  let cur: Tok[] = [];
  let p = 0;
  let b = 0;
  let k = 0;
  for (let i = start; i < end; i++) {
    const tok = toks[i]!;
    if (tok.t === "punc") {
      if (tok.v === "(") p++;
      else if (tok.v === ")") p = Math.max(0, p - 1);
      else if (tok.v === "{") b++;
      else if (tok.v === "}") b = Math.max(0, b - 1);
      else if (tok.v === "[") k++;
      else if (tok.v === "]") k = Math.max(0, k - 1);
      else if (tok.v === "," && p === 0 && b === 0 && k === 0) {
        args.push(cur);
        cur = [];
        continue;
      }
    }
    cur.push(tok);
  }
  if (cur.length) args.push(cur);
  return args;
}

type StrVal = { value: string; exact: boolean; cut?: boolean };

function evalString(toks: Tok[], vars: Map<string, StrVal>): StrVal | undefined {
  if (!toks.length) return undefined;
  // Array of string arguments: ["git", "status"]
  if (isPunc(toks[0], "[")) {
    const close = matchClose(toks, 0, "[", "]");
    const items = splitArgs(toks, 1, close);
    const parts: string[] = [];
    let exact = close < toks.length;
    for (const item of items) {
      const v = evalString(item, vars);
      if (!v) return undefined;
      parts.push(v.value);
      if (!v.exact) exact = false;
    }
    return parts.length ? { value: parts.join(" "), exact } : undefined;
  }
  // Split by top-level `+`
  const pieces: Tok[][] = [];
  let cur: Tok[] = [];
  let depth = 0;
  for (const tok of toks) {
    if (tok.t === "punc") {
      if ("({[".includes(tok.v)) depth++;
      else if (")}]".includes(tok.v)) depth = Math.max(0, depth - 1);
      else if (tok.v === "+" && depth === 0) {
        pieces.push(cur);
        cur = [];
        continue;
      }
    }
    cur.push(tok);
  }
  if (cur.length) pieces.push(cur);
  let out = "";
  let exact = true;
  let cut = false;
  let anyKnown = false;
  for (const piece of pieces) {
    if (!piece.length) continue;
    const first = piece[0]!;
    if (piece.length === 1 && first.t === "str") {
      out += first.v;
      anyKnown = true;
      if (first.cut) (exact = false), (cut = true);
    } else if (piece.length === 1 && first.t === "tpl") {
      anyKnown = true;
      if (first.cut) (exact = false), (cut = true);
      for (const part of first.parts) {
        if ("str" in part) out += part.str;
        else {
          const ev = evalString(part.expr, vars);
          if (ev) {
            out += ev.value;
            if (!ev.exact) exact = false;
          } else {
            out += "*";
            exact = false;
          }
        }
      }
    } else if (piece.length === 1 && first.t === "id") {
      const bound = vars.get(first.v);
      if (bound) {
        out += bound.value;
        anyKnown = true;
        if (!bound.exact) exact = false;
      } else {
        out += "*";
        exact = false;
      }
    } else {
      exact = false;
    }
  }
  return anyKnown ? { value: out, exact, ...(cut ? { cut: true } : {}) } : undefined;
}

/** Extracts shallow key -> string|number pairs from an object literal token slice. */
function evalObject(toks: Tok[], vars: Map<string, StrVal>): Record<string, string | number> | undefined {
  if (!isPunc(toks[0], "{")) return undefined;
  const close = matchClose(toks, 0, "{", "}");
  const entries = splitArgs(toks, 1, close);
  const out: Record<string, string | number> = {};
  for (const entry of entries) {
    if (!entry.length) continue;
    const keyTok = entry[0]!;
    const key = keyTok.t === "id" || keyTok.t === "str" ? keyTok.v : undefined;
    if (!key) continue;
    if (entry.length === 1 && keyTok.t === "id") {
      const v = vars.get(key);
      if (v) out[key] = v.value;
      continue;
    }
    if (!isPunc(entry[1], ":")) continue;
    const valToks = entry.slice(2);
    if (valToks.length === 1 && valToks[0]!.t === "num") {
      const n = Number(valToks[0]!.v);
      if (!Number.isNaN(n)) out[key] = n;
    } else {
      const s = evalString(valToks, vars);
      if (s) out[key] = s.value;
    }
  }
  return out;
}

function compactRaw(toks: Tok[]): string {
  return toks
    .map((t) => (t.t === "str" ? JSON.stringify(t.v) : t.t === "tpl" ? "`…`" : t.v))
    .join(" ")
    .replace(/\s*([.,:;()[\]{}])\s*/g, "$1")
    .replace(/,/g, ", ")
    .replace(/:/g, ": ")
    .trim();
}

// --- helper function alias tracking ---

type IrMethod = "read" | "edit" | "write" | "sh" | "bash" | "api" | "cu";

type Alias =
  | { kind: "ir"; method: IrMethod; params: string[]; argExprs: Tok[][]; closureVars: Map<string, StrVal> }
  | { kind: "fn"; params: string[]; body: Tok[]; closureVars: Map<string, StrVal>; closureAliases: Map<string, Alias> };

/** Detects arrow function header starting at `idx`: `p => ...` or `(p1, p2) => ...`. */
function matchArrow(toks: Tok[], idx: number): { params: string[]; bodyStart: number } | undefined {
  if (isId(toks[idx]) && isPunc(toks[idx + 1], "=>")) {
    return { params: [(toks[idx] as { t: "id"; v: string }).v], bodyStart: idx + 2 };
  }
  if (isPunc(toks[idx], "(")) {
    const close = matchClose(toks, idx, "(", ")");
    if (close < toks.length && isPunc(toks[close + 1], "=>")) {
      const params = splitArgs(toks, idx + 1, close)
        .map((a) => (a[0]?.t === "id" ? a[0].v : ""))
        .filter(Boolean);
      return { params, bodyStart: close + 2 };
    }
  }
  return undefined;
}

/** Finds end index (exclusive) of an arrow expression body (stops at top-level `,` or `;` or `}`). */
function arrowExprEnd(toks: Tok[], start: number): number {
  let p = 0;
  let b = 0;
  let k = 0;
  for (let i = start; i < toks.length; i++) {
    const tok = toks[i]!;
    if (tok.t === "punc") {
      if (tok.v === "(") p++;
      else if (tok.v === ")") {
        if (p === 0) return i;
        p--;
      } else if (tok.v === "{") b++;
      else if (tok.v === "}") {
        if (b === 0) return i;
        b--;
      } else if (tok.v === "[") k++;
      else if (tok.v === "]") {
        if (k === 0) return i;
        k--;
      } else if ((tok.v === "," || tok.v === ";") && p === 0 && b === 0 && k === 0) {
        return i;
      }
    }
  }
  return toks.length;
}

const IR_METHODS = new Set<IrMethod>(["read", "edit", "write", "sh", "bash", "api", "cu"]);

function extractAlias(params: string[], body: Tok[], vars: Map<string, StrVal>, aliases: Map<string, Alias>): Alias | undefined {
  // Unwrap `{ return ...; }` or simple single-statement expression body
  let expr = body;
  if (isPunc(expr[0], "{")) {
    const close = matchClose(expr, 0, "{", "}");
    expr = expr.slice(1, close);
    if (isId(expr[0], "return")) expr = expr.slice(1);
    while (expr.length && isPunc(expr.at(-1), ";")) expr = expr.slice(0, -1);
  }
  if (
    expr.length >= 4 &&
    isId(expr[0], "ir") &&
    isPunc(expr[1], ".") &&
    expr[2]?.t === "id" &&
    IR_METHODS.has(expr[2].v as IrMethod) &&
    isPunc(expr[3], "(")
  ) {
    const close = matchClose(expr, 3, "(", ")");
    if (close === expr.length - 1 || (close === expr.length - 2 && isPunc(expr.at(-1), ";"))) {
      return {
        kind: "ir",
        method: expr[2].v as IrMethod,
        params,
        argExprs: splitArgs(expr, 4, close),
        closureVars: new Map(vars),
      };
    }
  }
  // General helper function: keep its body + lexical bindings so invoking it resolves argument values.
  return { kind: "fn", params, body, closureVars: new Map(vars), closureAliases: new Map(aliases) };
}

// --- remote place extraction ---

function remoteOfPlace(raw?: string): RemotePlace | undefined {
  if (!raw) return undefined;
  const place = splitPlace(raw);
  if (place) {
    const dir = place.path.split("/").filter(Boolean).at(-1);
    return { target: raw, label: place.name + (dir ? " · " + dir : "") };
  }
  if (/^[^\s/]+@[^\s/]+$/.test(raw)) {
    return { target: raw, label: raw };
  }
  return undefined;
}

function remoteOfFile(raw?: string): RemotePlace | undefined {
  if (!raw) return undefined;
  const place = splitPlace(raw);
  if (!place) return undefined;
  return { target: raw, label: place.name };
}

// --- core call builder & token scanner ---

function recordIrCall(method: IrMethod, args: Tok[][], vars: Map<string, StrVal>, ops: IcmOp[]) {
  if (method === "read") {
    const p = args[0] ? evalString(args[0], vars) : undefined;
    const o = args[1] ? evalObject(args[1], vars) : undefined;
    const path = p?.value;
    ops.push({
      op: "read",
      path,
      ...(typeof o?.offset === "number" ? { offset: o.offset } : {}),
      ...(typeof o?.limit === "number" ? { limit: o.limit } : {}),
      ...(path && PICTURE.test(path) ? { isImage: true } : {}),
      ...(remoteOfFile(path) ? { remote: remoteOfFile(path) } : {}),
    });
    return;
  }
  if (method === "edit") {
    const p = args[0] ? evalString(args[0], vars) : undefined;
    const oldV = args[1] ? evalString(args[1], vars) : undefined;
    const nextV = args[2] ? evalString(args[2], vars) : undefined;
    const path = p?.value;
    const exact = !!(oldV?.exact && nextV?.exact);
    ops.push({
      op: "edit",
      path,
      ...(oldV ? { old: oldV.value } : {}),
      ...(nextV ? { next: nextV.value } : {}),
      exact,
      ...(remoteOfFile(path) ? { remote: remoteOfFile(path) } : {}),
    });
    return;
  }
  if (method === "write") {
    const p = args[0] ? evalString(args[0], vars) : undefined;
    const contentV = args[1] ? evalString(args[1], vars) : undefined;
    const path = p?.value;
    ops.push({
      op: "write",
      path,
      ...(contentV ? { content: contentV.value } : {}),
      exact: !!contentV?.exact,
      ...(remoteOfFile(path) ? { remote: remoteOfFile(path) } : {}),
    });
    return;
  }
  if (method === "bash") {
    const c = args[0] ? evalString(args[0], vars) : undefined;
    const command = c?.value?.trim();
    ops.push({ op: "bash", command, cmd: command ? cmdOf(command) : undefined });
    return;
  }
  if (method === "sh") {
    const pl = args[0] ? evalString(args[0], vars) : undefined;
    const c = args[1] ? evalString(args[1], vars) : undefined;
    const o = args[2] ? evalObject(args[2], vars) : undefined;
    const place = pl?.value;
    const command = c?.value?.trim();
    const cmd = (command && cmdOf(command)) || "remote";
    ops.push({
      op: "sh",
      place,
      command,
      ...(typeof o?.with === "string" ? { with: o.with } : {}),
      cmd,
      ...(remoteOfPlace(place) ? { remote: remoteOfPlace(place) } : {}),
    });
    return;
  }
  if (method === "api") {
    const m = args[0] ? evalString(args[0], vars) : undefined;
    const p = args[1] ? evalString(args[1], vars) : undefined;
    const methodStr = m?.value?.toUpperCase();
    const pathStr = p?.value;
    const body = args[2]?.length ? compactRaw(args[2]) : undefined;
    const cmd = irApiOf(methodStr, pathStr, []);
    ops.push({ op: "api", method: methodStr, path: pathStr, ...(body ? { body } : {}), ...(cmd ? { cmd } : {}) });
    return;
  }
  if (method === "cu") {
    const host = args[0] ? evalString(args[0], vars)?.value : undefined;
    const second = args[1];
    const obj = second ? evalObject(second, vars) : undefined;
    const script = !obj && second ? evalString(second, vars)?.value : undefined;
    const goal = typeof obj?.goal === "string" ? obj.goal.replace(/\s+/g, " ").trim() : undefined;
    ops.push({
      op: "cu",
      ...(host ? { computer: host } : {}),
      ...(script ? { script } : {}),
      ...(goal ? { goal } : {}),
    });
  }
}

const CONTROL_KW = new Set(["for", "while", "do", "switch", "try", "catch", "function"]);
const IMG_OPS = new Set(["info", "crop", "resize", "diff"] as const);
const MAX_FN_DEPTH = 4;

function scanTokens(toks: Tok[], vars: Map<string, StrVal>, aliases: Map<string, Alias>, depth = 0): { ops: IcmOp[]; hasLogic: boolean; bases: string[] } {
  const ops: IcmOp[] = [];
  const bases: string[] = [];
  let hasLogic = false;
  let i = 0;

  while (i < toks.length) {
    const tok = toks[i]!;

    // Detect control-flow logic (excluding simple `if (a.stderr) text(...)` output guards)
    if (tok.t === "id" && CONTROL_KW.has(tok.v)) {
      if (tok.v !== "function") hasLogic = true;
    }

    // Function declaration: `function name(p1, p2) { ... }`
    if (isId(tok, "function") && toks[i + 1]?.t === "id" && isPunc(toks[i + 2], "(")) {
      const fnName = (toks[i + 1] as { t: "id"; v: string }).v;
      const closeP = matchClose(toks, i + 2, "(", ")");
      const params = splitArgs(toks, i + 3, closeP)
        .map((a) => (a[0]?.t === "id" ? a[0].v : ""))
        .filter(Boolean);
      if (isPunc(toks[closeP + 1], "{")) {
        const closeB = matchClose(toks, closeP + 1, "{", "}");
        const alias = extractAlias(params, toks.slice(closeP + 1, closeB + 1), vars, aliases);
        if (alias) aliases.set(fnName, alias);
        i = closeB + 1;
        continue;
      }
    }

    // Variable declarations: `const a = "...", rd = p => ir.read(base + p), ...;`
    if (tok.t === "id" && (tok.v === "const" || tok.v === "let" || tok.v === "var")) {
      let j = i + 1;
      while (j < toks.length) {
        if (toks[j]?.t !== "id" || !isPunc(toks[j + 1], "=")) break;
        const varName = (toks[j] as { t: "id"; v: string }).v;
        const rhsStart = j + 2;
        const arrow = matchArrow(toks, rhsStart);
        if (arrow) {
          let bodyEnd: number;
          if (isPunc(toks[arrow.bodyStart], "{")) {
            bodyEnd = matchClose(toks, arrow.bodyStart, "{", "}") + 1;
          } else {
            bodyEnd = arrowExprEnd(toks, arrow.bodyStart);
          }
          const alias = extractAlias(arrow.params, toks.slice(arrow.bodyStart, bodyEnd), vars, aliases);
          if (alias) aliases.set(varName, alias);
          j = bodyEnd;
          if (isPunc(toks[j], ",")) {
            j++;
            continue;
          }
          break;
        }
        // Check if RHS is a pure string/concat expression (no `ir.` call in it)
        const exprEnd = arrowExprEnd(toks, rhsStart);
        const rhs = toks.slice(rhsStart, exprEnd);
        const hasCall = rhs.some((t, idx) => t.t === "id" && isPunc(rhs[idx + 1], "(")) || rhs.some((t, idx) => isId(t, "ir") && isPunc(rhs[idx + 1], "."));
        if (!hasCall) {
          const sv = evalString(rhs, vars);
          if (sv && sv.value) {
            vars.set(varName, sv);
            if (sv.value.endsWith("/") || sv.value.startsWith("/@ir/")) bases.push(sv.value);
          }
          j = exprEnd;
          if (isPunc(toks[j], ",")) {
            j++;
            continue;
          }
          break;
        }
        // RHS contains calls (e.g. `let a = ir.sh(...)`): let main loop scan inside it!
        j = rhsStart;
        break;
      }
      if (j > i + 1) {
        i = j;
        continue;
      }
    }

    // `ir.img.<op>(...)`
    const imgOpTok = toks[i + 4];
    if (
      isId(tok, "ir") &&
      isPunc(toks[i + 1], ".") &&
      isId(toks[i + 2], "img") &&
      isPunc(toks[i + 3], ".") &&
      imgOpTok?.t === "id" &&
      IMG_OPS.has(imgOpTok.v as "info" | "crop" | "resize" | "diff") &&
      isPunc(toks[i + 5], "(")
    ) {
      const action = imgOpTok.v as "info" | "crop" | "resize" | "diff";
      const close = matchClose(toks, i + 5, "(", ")");
      const args = splitArgs(toks, i + 6, close);
      // Scan arguments in case there is a nested ir.* call (e.g. ir.img.crop(ir.read("a.png"), ...))
      for (const a of args) {
        const sub = scanTokens(a, vars, aliases, depth);
        ops.push(...sub.ops);
      }
      const rest = args.slice(1).map(compactRaw).filter(Boolean).join(", ");
      ops.push({ op: "img", action, ...(rest ? { detail: rest } : {}) });
      i = close + 1;
      continue;
    }

    // `ir.<method>(...)` or `ir.help(...)`
    const mTok = toks[i + 2];
    if (isId(tok, "ir") && isPunc(toks[i + 1], ".") && mTok?.t === "id" && isPunc(toks[i + 3], "(")) {
      const m = mTok.v;
      const close = matchClose(toks, i + 3, "(", ")");
      const args = splitArgs(toks, i + 4, close);
      if (IR_METHODS.has(m as IrMethod)) {
        recordIrCall(m as IrMethod, args, vars, ops);
        i = close + 1;
        continue;
      }
      if (m === "help") {
        const topic = args[0] ? evalString(args[0], vars)?.value : undefined;
        ops.push({ op: "state", action: "help", ...(topic ? { key: topic } : {}) });
        i = close + 1;
        continue;
      }
    }

    // Standalone `image(...)`, `store(...)`, `load(...)`, or helper alias calls (not method calls `.foo(`)
    const isProp = i > 0 && isPunc(toks[i - 1], ".");
    if (!isProp && tok.t === "id" && isPunc(toks[i + 1], "(")) {
      const close = matchClose(toks, i + 1, "(", ")");
      const args = splitArgs(toks, i + 2, close);
      if (tok.v === "image") {
        for (const a of args) {
          const sub = scanTokens(a, vars, aliases, depth);
          ops.push(...sub.ops);
        }
        const arg = args[0] ? evalString(args[0], vars)?.value ?? compactRaw(args[0]) : undefined;
        ops.push({ op: "img", action: "emit", ...(arg ? { detail: arg } : {}) });
        i = close + 1;
        continue;
      }
      if (tok.v === "store" || tok.v === "load") {
        const key = args[0] ? evalString(args[0], vars)?.value : undefined;
        ops.push({ op: "state", action: tok.v, ...(key ? { key } : {}) });
        i = close + 1;
        continue;
      }
      const alias = aliases.get(tok.v);
      if (alias) {
        if (alias.kind === "ir") {
          const bound = new Map(alias.closureVars);
          for (let p = 0; p < alias.params.length; p++) {
            const v = args[p] ? evalString(args[p]!, vars) : undefined;
            if (v) bound.set(alias.params[p]!, v);
          }
          recordIrCall(alias.method, alias.argExprs, bound, ops);
        } else if (depth < MAX_FN_DEPTH) {
          const bound = new Map(alias.closureVars);
          for (let p = 0; p < alias.params.length; p++) {
            const v = args[p] ? evalString(args[p]!, vars) : undefined;
            if (v) bound.set(alias.params[p]!, v);
          }
          const sub = scanTokens(alias.body, bound, new Map(alias.closureAliases), depth + 1);
          ops.push(...sub.ops);
          if (sub.hasLogic) hasLogic = true;
        }
        i = close + 1;
        continue;
      }
    }

    i++;
  }

  return { ops, hasLogic, bases };
}

// --- semantic classification & summary ---

const CMD_RANK: Partial<Record<Cmd, number>> = {
  "git-commit": 30,
  "git-push": 30,
  "git-pull": 28,
  delete: 28,
  test: 26,
  build: 25,
  install: 24,
  "ir-new": 22,
  "ir-send": 21,
  "ir-stop": 21,
  "ir-archive": 20,
  "ir-unarchive": 20,
  "git-diff": 18,
  "git-log": 17,
  "git-status": 17,
  "git-branch": 17,
  git: 16,
  gh: 16,
  search: 15,
  file: 14,
  net: 14,
  service: 14,
  script: 13,
  "ir-read": 12,
  "ir-list": 12,
  "ir-find": 12,
  "ir-files": 12,
  "ir-machines": 12,
  "ir-ws": 12,
  "ir-access": 12,
  "ir-secret": 12,
  "ir-usage": 12,
  "ir-settings": 12,
  "ir-profile": 12,
  "ir-share": 12,
  "ir-answer": 12,
  "ir-wait": 12,
  read: 10,
  list: 9,
  remote: 2,
};

function bestCmd(cmds: (Cmd | undefined)[]): Cmd | undefined {
  let picked: Cmd | undefined;
  let score = -1;
  for (const c of cmds) {
    if (!c) continue;
    const s = CMD_RANK[c] ?? 10;
    if (s > score) {
      score = s;
      picked = c;
    }
  }
  return picked;
}

function classify(ops: IcmOp[], hasImages: boolean): { kind: Kind; cmd?: Cmd } {
  const edits = ops.filter((o) => o.op === "edit" || o.op === "write");
  if (edits.length) return { kind: "edit" };

  const cus = ops.filter((o) => o.op === "cu");
  if (cus.length) return { kind: "computer" };

  const shells = ops.filter((o): o is Extract<IcmOp, { op: "bash" | "sh" }> => o.op === "bash" || o.op === "sh");
  const apis = ops.filter((o): o is Extract<IcmOp, { op: "api" }> => o.op === "api");
  const reads = ops.filter((o): o is Extract<IcmOp, { op: "read" }> => o.op === "read");
  const imgs = ops.filter((o) => o.op === "img");

  if (shells.length) {
    const c = bestCmd(shells.map((s) => s.cmd));
    return { kind: "command", ...(c ? { cmd: c } : {}) };
  }
  if (apis.length) {
    const c = bestCmd(apis.map((a) => a.cmd));
    return c ? { kind: "command", cmd: c } : { kind: "code" };
  }
  if (reads.length) {
    if (reads.every((r) => r.isImage) || (hasImages && reads.some((r) => r.isImage))) return { kind: "image" };
    return { kind: "read" };
  }
  if (imgs.length || hasImages) return { kind: "image" };
  return { kind: "code" };
}

export function shortIcmPath(raw: string, cwd?: string, bases: string[] = []): string {
  for (const b of bases) {
    const norm = b.endsWith("/") ? b : b + "/";
    if (raw.startsWith(norm) && raw.length > norm.length) return raw.slice(norm.length);
  }
  const bare = placePath(raw);
  if (cwd && bare.startsWith(cwd + "/")) return bare.slice(cwd.length + 1);
  return bare;
}

function uniq(xs: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const x of xs) {
    if (!x || seen.has(x)) continue;
    seen.add(x);
    out.push(x);
  }
  return out;
}

function joinList(items: string[], max = 3): string {
  if (items.length <= max) return items.join(", ");
  return `${items.slice(0, max).join(", ")} +${items.length - max}`;
}

function firstMeaningfulLine(source: string): string {
  return (
    source
      .split("\n")
      .map((line) => line.trim())
      .find((line) => line && !line.startsWith("// @options:") && !line.startsWith("```")) ?? ""
  );
}

function summarize(ops: IcmOp[], source: string, cwd: string | undefined, bases: string[]): { summary: string; summaryCode: boolean } {
  const edits = ops.filter((o): o is Extract<IcmOp, { op: "edit" | "write" }> => o.op === "edit" || o.op === "write");
  const shells = ops.filter((o): o is Extract<IcmOp, { op: "bash" | "sh" }> => o.op === "bash" || o.op === "sh");
  const cus = ops.filter((o): o is Extract<IcmOp, { op: "cu" }> => o.op === "cu");
  const apis = ops.filter((o): o is Extract<IcmOp, { op: "api" }> => o.op === "api");
  const reads = ops.filter((o): o is Extract<IcmOp, { op: "read" }> => o.op === "read");
  const imgs = ops.filter((o): o is Extract<IcmOp, { op: "img" }> => o.op === "img");
  const states = ops.filter((o): o is Extract<IcmOp, { op: "state" }> => o.op === "state");

  if (edits.length) {
    const paths = uniq(edits.map((e) => (e.path ? shortIcmPath(e.path, cwd, bases) : "")));
    const head = paths.length ? joinList(paths, 3) : `${edits.length} edits`;
    const check = shells.find((s) => s.command && (s.cmd === "test" || s.cmd === "build"));
    const tail = check?.command ? ` · ${check.command.replace(/\s+/g, " ").trim()}` : "";
    return { summary: head + tail, summaryCode: true };
  }
  if (cus.length) {
    const first = cus[0]!;
    const head = first.goal ?? first.script?.split("\n")[0]?.trim();
    const text = [first.computer, head].filter(Boolean).join(" · ");
    if (text) return { summary: text, summaryCode: !first.goal };
  }
  if (shells.length) {
    const cmds = uniq(shells.map((s) => s.command?.replace(/\s+/g, " ").trim() ?? ""));
    if (cmds.length) {
      const head = cmds.length === 1 ? cmds[0]! : `${cmds[0]} (+${cmds.length - 1})`;
      return { summary: head, summaryCode: true };
    }
  }
  if (apis.length) {
    const labels = uniq(
      apis.map((a) => {
        if (!a.path) return "";
        return a.path.includes("/") ? [a.method, a.path].filter(Boolean).join(" ") : a.path;
      }),
    );
    if (labels.length) return { summary: joinList(labels, 2), summaryCode: true };
  }
  if (reads.length) {
    const paths = uniq(reads.map((r) => (r.path ? shortIcmPath(r.path, cwd, bases) : "")));
    if (paths.length) return { summary: joinList(paths, 3), summaryCode: true };
  }
  if (imgs.length) {
    const labels = uniq(imgs.map((im) => (im.action === "emit" ? im.detail || "image" : im.detail ? `${im.action}(${im.detail})` : im.action)));
    if (labels.length) return { summary: joinList(labels, 2), summaryCode: true };
  }
  if (states.length) {
    const s = states[0]!;
    const label = s.action === "help" ? (s.key ? `ir.help(${s.key})` : "ir.help()") : s.key ? `${s.action}(${s.key})` : s.action;
    return { summary: label, summaryCode: true };
  }
  return { summary: firstMeaningfulLine(source), summaryCode: true };
}

function commonRemote(ops: IcmOp[]): RemotePlace | undefined {
  const remotes: RemotePlace[] = [];
  for (const o of ops) {
    if ("remote" in o && o.remote) remotes.push(o.remote);
  }
  if (!remotes.length) return undefined;
  // Prefer an ir.sh remote (which includes the folder name) if present and unique by label prefix.
  const first = remotes.find((r) => r.label.includes(" · ")) ?? remotes[0]!;
  const hostOf = (label: string) => label.split(" · ")[0]!;
  const host = hostOf(first.label);
  return remotes.every((r) => hostOf(r.label) === host) ? first : undefined;
}

// --- cached entry point ---

const CACHE_MAX = 512;
const cache = new Map<string, IcmAnalysis>();

export function analyzeIcm(source: string, cwd?: string, hasImages = false): IcmAnalysis {
  const key = `${cwd ?? ""}\0${hasImages ? "1" : "0"}\0${source}`;
  const hit = cache.get(key);
  if (hit) return hit;

  const toks = tokenize(source);
  const { ops, hasLogic, bases } = scanTokens(toks, new Map(), new Map());
  const { kind, cmd } = classify(ops, hasImages);
  const { summary, summaryCode } = summarize(ops, source, cwd, bases);
  const remote = commonRemote(ops);
  const result: IcmAnalysis = {
    kind,
    ...(cmd ? { cmd } : {}),
    ops,
    bases,
    ...(remote ? { remote } : {}),
    summary,
    summaryCode,
    hasLogic,
  };

  if (cache.size >= CACHE_MAX) cache.clear();
  cache.set(key, result);
  return result;
}

/** Sums added/taken line counts across exact ir.edit and ir.write calls in an ir_code script. */
export function icmDiff(ops: readonly IcmOp[], lineDiff: (a: unknown, b: unknown) => Diff): Diff | undefined {
  let added = 0;
  let taken = 0;
  for (const o of ops) {
    if (o.op === "edit" && o.exact && o.old !== undefined && o.next !== undefined) {
      const d = lineDiff(o.old, o.next);
      added += d.added;
      taken += d.taken;
    } else if (o.op === "write" && o.exact && o.content !== undefined) {
      const lines = o.content ? o.content.replace(/\n$/, "").split("\n").length : 0;
      added += lines;
    }
  }
  return added || taken ? { added, taken } : undefined;
}

/** Breaks dense single-line multi-statement JS scripts (like one-liner ir_code calls) onto separate
 *  lines at top-level `;` without altering strings, templates, regexes, comments, or for(...) heads.
 *  Already multi-line formatted scripts are returned untouched. */
export function formatIcmCode(source: string): string {
  const lines = source.split("\n");
  // Leave already neatly formatted multi-line scripts untouched unless a single line is long & dense.
  const hasDense = lines.some((l) => l.length > 100 && l.includes(";"));
  if (!hasDense) return source;

  let out = "";
  let p = 0;
  let b = 0;
  let k = 0;
  let i = 0;
  let prevSig = "";

  while (i < source.length) {
    const c = source[i]!;
    // Line comment
    if (c === "/" && source[i + 1] === "/") {
      const nl = source.indexOf("\n", i + 2);
      const end = nl < 0 ? source.length : nl;
      out += source.slice(i, end);
      i = end;
      continue;
    }
    // Block comment
    if (c === "/" && source[i + 1] === "*") {
      const end = source.indexOf("*/", i + 2);
      const next = end < 0 ? source.length : end + 2;
      out += source.slice(i, next);
      i = next;
      continue;
    }
    // Strings
    if (c === "'" || c === '"') {
      const end = readQuoted(source, i, c).next;
      out += source.slice(i, end);
      prevSig = c;
      i = end;
      continue;
    }
    // Template literals
    if (c === "`") {
      const end = readTemplate(source, i).next;
      out += source.slice(i, end);
      prevSig = "`";
      i = end;
      continue;
    }
    // Regex literal
    if (c === "/" && (!prevSig || "([,{;:=?!&|".includes(prevSig))) {
      const end = skipRegex(source, i);
      if (end > i + 1) {
        out += source.slice(i, end);
        prevSig = "/";
        i = end;
        continue;
      }
    }
    if (c === "(") p++;
    else if (c === ")") p = Math.max(0, p - 1);
    else if (c === "{") b++;
    else if (c === "}") b = Math.max(0, b - 1);
    else if (c === "[") k++;
    else if (c === "]") k = Math.max(0, k - 1);

    out += c;
    if (c === ";" && p === 0 && b === 0 && k === 0) {
      // Break line if there is more non-whitespace code on this same line.
      let j = i + 1;
      while (j < source.length && (source[j] === " " || source[j] === "\t")) j++;
      if (j < source.length && source[j] !== "\n" && source[j] !== "\r") {
        out += "\n";
        i = j;
        prevSig = ";";
        continue;
      }
    }
    if (c !== " " && c !== "\t" && c !== "\r" && c !== "\n") prevSig = c;
    i++;
  }
  return out;
}
