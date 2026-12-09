/**
 * Reference JavaScript/TypeScript SDK for Repository Evidence Notation (REN v1.0 / sREN).
 * Zero external dependencies; uses standard ES modules and Web TextEncoder/TextDecoder.
 */

export const DEFAULT_NONCE_SEED = 482917;

const NONCE_MIN = 100000;
const NONCE_MAX = 999999;
const NONCE_SPACE = 900000;
const NONCE_STRIDE = 107921; // gcd(107921, 900000) === 1
const CLOSING_RESERVE_BYTES = 40;

const NONCE_OPEN_RE = /^<<<([1-9][0-9]{5})$/;
const DIRECTIVE_RE = /^@([a-z][a-z0-9_-]*)(?: +(.*))?$/;
const ATTR_KEY_RE = /^[a-z][a-z0-9_-]*$/;
const SOURCE_LINE_RE = /^>?([1-9][0-9]*) /;
const WINDOW_TOKEN_RE = /^([1-9][0-9]*)-([1-9][0-9]*)\/([1-9][0-9]*)$/;

export const BIDI_RUNES = new Set([
  "\u202a",
  "\u202b",
  "\u202c",
  "\u202d",
  "\u202e",
  "\u2066",
  "\u2067",
  "\u2068",
  "\u2069",
  "\u200e",
  "\u200f",
  "\u061c",
]);

const utf8Encoder = new TextEncoder();
const utf8Decoder = new TextDecoder("utf-8", { fatal: true });

export class RenSyntaxError extends Error {
  constructor(message) {
    super(message);
    this.name = "RenSyntaxError";
  }
}

function readQuoted(text, start) {
  if (start >= text.length || text[start] !== '"') {
    return { ok: false, value: "", next: start };
  }
  let out = "";
  let i = start + 1;
  while (i < text.length) {
    const ch = text[i];
    if (ch === "\\" && i + 1 < text.length && (text[i + 1] === '"' || text[i + 1] === "\\")) {
      out += text[i + 1];
      i += 2;
      continue;
    }
    if (ch === '"') {
      return { ok: true, value: out, next: i + 1 };
    }
    out += ch;
    i++;
  }
  return { ok: false, value: "", next: start };
}

/**
 * Splits a directive's raw header into positional arguments and key=value attributes.
 */
export function parseHeaderTokens(raw) {
  const positionals = [];
  const attrs = Object.create(null);

  const n = raw.length;
  let i = 0;
  while (i < n) {
    while (i < n && (raw[i] === " " || raw[i] === "\t")) {
      i++;
    }
    if (i >= n) break;

    if (raw[i] === '"') {
      const q = readQuoted(raw, i);
      if (q.ok) {
        positionals.push(q.value);
        i = q.next;
        continue;
      }
    }

    const start = i;
    let eqIdx = -1;
    while (i < n && raw[i] !== " " && raw[i] !== "\t") {
      if (raw[i] === "=" && eqIdx < 0) {
        eqIdx = i;
        break;
      }
      i++;
    }

    if (eqIdx > start && ATTR_KEY_RE.test(raw.slice(start, eqIdx))) {
      const key = raw.slice(start, eqIdx);
      const valStart = eqIdx + 1;
      if (valStart < n && raw[valStart] === '"') {
        const q = readQuoted(raw, valStart);
        if (q.ok) {
          attrs[key] = q.value;
          i = q.next;
          continue;
        }
      }
      i = valStart;
      while (i < n && raw[i] !== " " && raw[i] !== "\t") {
        i++;
      }
      attrs[key] = raw.slice(valStart, i);
      continue;
    }

    while (i < n && raw[i] !== " " && raw[i] !== "\t") {
      i++;
    }
    positionals.push(raw.slice(start, i));
  }

  return { positionals, attrs: { ...attrs } };
}

/**
 * Parses a call-graph edge line (`<- ` or `-> `) into direction, 1-indexed hop depth, and body.
 */
export function parseEdgeDepth(line) {
  let spaces = 0;
  while (spaces < line.length && line[spaces] === " ") {
    spaces++;
  }
  if (spaces % 2 !== 0) return null;
  const rest = line.slice(spaces);
  if (rest.startsWith("<- ")) {
    return { direction: "<-", depth: spaces / 2 + 1, body: rest.slice(3) };
  }
  if (rest.startsWith("-> ")) {
    return { direction: "->", depth: spaces / 2 + 1, body: rest.slice(3) };
  }
  return null;
}

/**
 * Parses a REN v1.0 document (sREN or REN-Compact) in strict O(N) time.
 */
export function parseRen(text) {
  const blocks = [];
  let cur = null;
  let openNonce = null;
  let fenceLines = [];

  for (const rawLine of text.split("\n")) {
    // State 1: Inside an open nonce fence (strictly opaque verbatim payload)
    if (openNonce !== null) {
      if (rawLine === `>>>${openNonce}`) {
        if (cur === null) {
          cur = { directive: "_anonymous", rawHeader: "", positionals: [], attrs: {}, lines: [], fences: [] };
          blocks.push(cur);
        }
        cur.fences.push({ nonce: openNonce, lines: fenceLines });
        openNonce = null;
        fenceLines = [];
      } else {
        fenceLines.push(rawLine);
      }
      continue;
    }

    // State 2: Outside fence — check for nonce fence open
    const mOpen = NONCE_OPEN_RE.exec(rawLine);
    if (mOpen) {
      openNonce = mOpen[1];
      fenceLines = [];
      continue;
    }

    // State 3: Outside fence — check for column-0 @directive
    const mDir = DIRECTIVE_RE.exec(rawLine);
    if (mDir) {
      const rawHeader = mDir[2] ?? "";
      const { positionals, attrs } = parseHeaderTokens(rawHeader);
      cur = {
        directive: mDir[1],
        rawHeader,
        positionals,
        attrs,
        lines: [],
        fences: [],
      };
      blocks.push(cur);
      continue;
    }

    if (rawLine === "") continue;
    if (cur === null) {
      cur = { directive: "_preamble", rawHeader: "", positionals: [], attrs: {}, lines: [], fences: [] };
      blocks.push(cur);
    }
    cur.lines.push(rawLine);
  }

  if (openNonce !== null) {
    throw new RenSyntaxError(`REN syntax error: unclosed nonce fence <<<${openNonce} at EOF`);
  }
  return blocks;
}

/**
 * Selects a 6-digit nonce verified not to collide with <<< or >>> in body.
 */
export function pickSafeNonce(body, seed = DEFAULT_NONCE_SEED) {
  let seedNum = Number.parseInt(String(seed).trim(), 10);
  if (!Number.isInteger(seedNum) || seedNum < NONCE_MIN || seedNum > NONCE_MAX) {
    seedNum = DEFAULT_NONCE_SEED;
  }

  let cand = String(seedNum);
  if (!body.includes(`>>>${cand}`) && !body.includes(`<<<${cand}`)) {
    return cand;
  }

  const base = seedNum - NONCE_MIN;
  for (let step = 1; step <= NONCE_SPACE; step++) {
    const num = NONCE_MIN + ((base + step * NONCE_STRIDE) % NONCE_SPACE);
    cand = String(num);
    if (!body.includes(`>>>${cand}`) && !body.includes(`<<<${cand}`)) {
      return cand;
    }
  }
  throw new Error("exhausted all 900,000 6-digit REN nonces");
}

/**
 * Wraps body inside a collision-verified <<<NNNNNN ... >>>NNNNNN fence.
 */
export function writeNonceBlock(body, seed = DEFAULT_NONCE_SEED) {
  const nonce = pickSafeNonce(body, seed);
  if (body.length === 0) {
    return `<<<${nonce}\n>>>${nonce}\n`;
  }
  const normalized = body.endsWith("\n") ? body : `${body}\n`;
  return `<<<${nonce}\n${normalized}>>>${nonce}\n`;
}

/**
 * Strips all 12 Unicode BiDi control runes, collapses whitespace, and removes ASCII CTL bytes.
 */
export function sanitizeSingleLineValue(text) {
  let out = "";
  let prevSpace = false;
  for (const ch of text) {
    if (BIDI_RUNES.has(ch)) continue;
    if (ch === "\r" || ch === "\n" || ch === "\t" || ch === " ") {
      if (out.length > 0 && !prevSpace) {
        out += " ";
        prevSpace = true;
      }
      continue;
    }
    const cp = ch.codePointAt(0);
    if (cp !== undefined && (cp < 0x20 || cp === 0x7f)) continue;
    out += ch;
    prevSpace = false;
  }
  return out.replace(/ +$/, "");
}

/**
 * Sanitizes untrusted single-line text and neutralizes leading @, #, <<<, >>> with backslash.
 */
export function sanitizeUntrustedSingleLine(text) {
  const out = sanitizeSingleLineValue(text);
  if (
    out.startsWith("@") ||
    out.startsWith("#") ||
    out.startsWith("<<<") ||
    out.startsWith(">>>")
  ) {
    return `\\${out}`;
  }
  return out;
}

/**
 * Formats an untrusted repository prose line prefixed with `~ `.
 */
export function formatUntrustedLine(text) {
  return `~ ${sanitizeUntrustedSingleLine(text)}`;
}

function utf8ByteLength(str) {
  return utf8Encoder.encode(str).length;
}

function utf8Prefix(str, maxBytes) {
  const bytes = utf8Encoder.encode(str);
  if (bytes.length <= maxBytes) return str;
  let end = maxBytes;
  while (end > 0) {
    try {
      return utf8Decoder.decode(bytes.subarray(0, end));
    } catch {
      end--;
    }
  }
  return "";
}

function rewriteFileWindowHeader(header, lastDeliveredLine) {
  const prefix = "@file ";
  if (!header.startsWith(prefix)) return header;
  const rest = header.slice(prefix.length);
  let rewritten = header;

  let i = 0;
  while (i < rest.length && rest[i] === " ") i++;

  if (i < rest.length && rest[i] === '"') {
    const q = readQuoted(rest, i);
    if (q.ok) {
      let j = q.next;
      while (j < rest.length && rest[j] === " ") j++;
      let k = j;
      while (k < rest.length && rest[k] !== " ") k++;
      const m = WINDOW_TOKEN_RE.exec(rest.slice(j, k));
      if (m) {
        const start = Number.parseInt(m[1], 10);
        const total = Number.parseInt(m[3], 10);
        const newEnd = Math.max(start, lastDeliveredLine);
        rewritten = `${prefix}${rest.slice(0, j)}${start}-${newEnd}/${total}${rest.slice(k)}`;
      }
    }
  } else {
    let tok1End = i;
    while (tok1End < rest.length && rest[tok1End] !== " ") tok1End++;
    const tok1 = rest.slice(i, tok1End);
    const colon = tok1.lastIndexOf(":");
    if (colon > 0) {
      const m = WINDOW_TOKEN_RE.exec(tok1.slice(colon + 1));
      if (m) {
        const start = Number.parseInt(m[1], 10);
        const total = Number.parseInt(m[3], 10);
        const newEnd = Math.max(start, lastDeliveredLine);
        rewritten = `${prefix}${rest.slice(0, i + colon + 1)}${start}-${newEnd}/${total}${rest.slice(tok1End)}`;
      }
    }

    if (rewritten === header) {
      let j = tok1End;
      while (j < rest.length && rest[j] === " ") j++;
      let k = j;
      while (k < rest.length && rest[k] !== " ") k++;
      const m = WINDOW_TOKEN_RE.exec(rest.slice(j, k));
      if (m) {
        const start = Number.parseInt(m[1], 10);
        const total = Number.parseInt(m[3], 10);
        const newEnd = Math.max(start, lastDeliveredLine);
        rewritten = `${prefix}${rest.slice(0, j)}${start}-${newEnd}/${total}${rest.slice(k)}`;
      }
    }
  }

  const { positionals } = parseHeaderTokens(rewritten.slice(prefix.length));
  if (!positionals.includes("truncated")) {
    rewritten += " truncated";
  }
  return rewritten;
}

/**
 * Enforces a UTF-8 byte budget while guaranteeing fence closure and truthful @file headers.
 */
export function capNonceOutputCleanly(out, maxBytes) {
  if (maxBytes <= 0 || utf8ByteLength(out) <= maxBytes) {
    return out;
  }

  const cutBudget = maxBytes - CLOSING_RESERVE_BYTES;
  if (cutBudget <= 0) {
    return "[truncated]";
  }

  let prefix = utf8Prefix(out, cutBudget);
  const lastNL = prefix.lastIndexOf("\n");
  if (lastNL >= 0) {
    prefix = prefix.slice(0, lastNL);
  }

  const lines = prefix.split("\n");
  let openNonce = null;
  let sawFirstFence = false;
  let inPrimaryFence = false;
  let lastDeliveredLine = 0;

  for (const ln of lines) {
    if (openNonce === null) {
      const mOpen = NONCE_OPEN_RE.exec(ln);
      if (mOpen) {
        openNonce = mOpen[1];
        if (!sawFirstFence) {
          sawFirstFence = true;
          inPrimaryFence = true;
        }
      }
      continue;
    }
    if (ln === `>>>${openNonce}`) {
      openNonce = null;
      inPrimaryFence = false;
      continue;
    }
    if (inPrimaryFence) {
      const mSrc = SOURCE_LINE_RE.exec(ln);
      if (mSrc) {
        lastDeliveredLine = Number.parseInt(mSrc[1], 10);
      }
    }
  }

  const primaryOpenAtCut = inPrimaryFence && openNonce !== null;
  if (primaryOpenAtCut && lastDeliveredLine > 0 && lines.length > 0 && lines[0].startsWith("@file ")) {
    lines[0] = rewriteFileWindowHeader(lines[0], lastDeliveredLine);
  }

  const rebuilt = lines.join("\n").replace(/\n+$/, "");
  if (openNonce !== null) {
    return `${rebuilt}\n[truncated]\n>>>${openNonce}\n`;
  }
  return `${rebuilt}\n[truncated]`;
}

function normalizePosixPath(p) {
  const parts = p.trim().split("/");
  const stack = [];
  for (const part of parts) {
    if (!part || part === ".") continue;
    if (part === "..") {
      if (stack.length > 0 && stack[stack.length - 1] !== "..") {
        stack.pop();
      } else {
        stack.push("..");
      }
    } else {
      stack.push(part);
    }
  }
  return stack.join("/") || ".";
}

/**
 * Compaction-aware 4-state session deduplication ledger (ren-dedup/1.0).
 */
export class ReadIntervalLedger {
  constructor() {
    this._minActiveTurn = 0;
    this._entries = new Map();
  }

  _key(side, filePath) {
    const normSide = (side ?? "").trim() || "head";
    const normPath = normalizePosixPath(filePath);
    return `${normSide}\0${normPath}`;
  }

  record(side, filePath, start, end, turn, withComments = true) {
    if (start < 1 || end < start || turn < this._minActiveTurn) return;
    const key = this._key(side, filePath);
    let list = this._entries.get(key);
    if (!list) {
      list = [];
      this._entries.set(key, list);
    }
    list.push({ start, end, turn, withComments });
  }

  markCompacted(compactionTurn) {
    if (compactionTurn <= this._minActiveTurn) return;
    this._minActiveTurn = compactionTurn;
    for (const [key, ivs] of this._entries.entries()) {
      const kept = ivs.filter((iv) => iv.turn >= compactionTurn);
      if (kept.length === 0) {
        this._entries.delete(key);
      } else {
        this._entries.set(key, kept);
      }
    }
  }

  isCovered(side, filePath, start, end, requireComments = false) {
    if (start < 1 || end < start) return { covered: false, turn: 0 };
    const raw = this._entries.get(this._key(side, filePath));
    if (!raw || raw.length === 0) return { covered: false, turn: 0 };

    const relevant = raw.filter(
      (iv) =>
        iv.turn >= this._minActiveTurn &&
        (!requireComments || iv.withComments) &&
        !(iv.end < start || iv.start > end),
    );
    if (relevant.length === 0) return { covered: false, turn: 0 };

    relevant.sort((a, b) => (a.start !== b.start ? a.start - b.start : a.end - b.end));
    let coveredEnd = start - 1;
    let latestTurn = 0;
    for (const iv of relevant) {
      if (iv.start > coveredEnd + 1) return { covered: false, turn: 0 };
      if (iv.end > coveredEnd) coveredEnd = iv.end;
      if (iv.turn > latestTurn) latestTurn = iv.turn;
      if (coveredEnd >= end) return { covered: true, turn: latestTurn };
    }
    return { covered: false, turn: 0 };
  }
}

/**
 * Formats the normative ren-dedup/1.0 interior elision marker.
 */
export function formatElisionStub(start, end, turn) {
  if (start === end) {
    return `[line ${start} already shown in Turn ${turn} — re-request explicitly if needed]`;
  }
  return `[lines ${start}-${end} already shown in Turn ${turn} — re-request explicitly if needed]`;
}
