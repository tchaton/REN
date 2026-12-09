"""O(N) 3-state streaming parser for REN v1.0 (sREN and REN-Compact)."""

from __future__ import annotations

from dataclasses import dataclass, field
import re

NONCE_OPEN_RE = re.compile(r"^<<<([1-9][0-9]{5})$")
DIRECTIVE_RE = re.compile(r"^@([a-z][a-z0-9_-]*)(?: +(.*))?$")
ATTR_KEY_RE = re.compile(r"^[a-z][a-z0-9_-]*$")


class RenSyntaxError(ValueError):
    """Raised when a REN stream violates framing rules (e.g., unclosed nonce fence)."""


@dataclass
class RenFence:
    """One opaque collision-verified nonce-fenced payload block."""

    nonce: str
    lines: list[str] = field(default_factory=list)


@dataclass
class RenBlock:
    """One parsed column-0 @directive section and its body lines and fences."""

    directive: str
    raw_header: str
    positionals: list[str] = field(default_factory=list)
    attrs: dict[str, str] = field(default_factory=dict)
    lines: list[str] = field(default_factory=list)
    fences: list[RenFence] = field(default_factory=list)


def _read_quoted(text: str, start: int) -> tuple[str, int, bool]:
    if start >= len(text) or text[start] != '"':
        return "", start, False
    out: list[str] = []
    i = start + 1
    n = len(text)
    while i < n:
        ch = text[i]
        if ch == "\\" and i + 1 < n and text[i + 1] in ('"', "\\"):
            out.append(text[i + 1])
            i += 2
            continue
        if ch == '"':
            return "".join(out), i + 1, True
        out.append(ch)
        i += 1
    return "", start, False


def parse_header_tokens(raw: str) -> tuple[list[str], dict[str, str]]:
    """Split a directive's raw header into positional arguments and key=value attributes."""
    positionals: list[str] = []
    attrs: dict[str, str] = {}

    n = len(raw)
    i = 0
    while i < n:
        while i < n and raw[i] in (" ", "\t"):
            i += 1
        if i >= n:
            break

        if raw[i] == '"':
            val, nxt, ok = _read_quoted(raw, i)
            if ok:
                positionals.append(val)
                i = nxt
                continue

        start = i
        eq_idx = -1
        while i < n and raw[i] not in (" ", "\t"):
            if raw[i] == "=" and eq_idx < 0:
                eq_idx = i
                break
            i += 1

        if eq_idx > start and ATTR_KEY_RE.match(raw[start:eq_idx]):
            key = raw[start:eq_idx]
            val_start = eq_idx + 1
            if val_start < n and raw[val_start] == '"':
                val, nxt, ok = _read_quoted(raw, val_start)
                if ok:
                    attrs[key] = val
                    i = nxt
                    continue
            i = val_start
            while i < n and raw[i] not in (" ", "\t"):
                i += 1
            attrs[key] = raw[val_start:i]
            continue

        while i < n and raw[i] not in (" ", "\t"):
            i += 1
        positionals.append(raw[start:i])

    return positionals, attrs


def parse_edge_depth(line: str) -> tuple[str, int, str] | None:
    """Parse a call-graph edge line ('<- ' or '-> ') into (direction, depth, body).

    Depth is 1-indexed (0 spaces = hop 1, 2 spaces = hop 2, 4 spaces = hop 3).
    Returns None if line is not a valid call-graph edge.
    """
    spaces = 0
    while spaces < len(line) and line[spaces] == " ":
        spaces += 1
    if spaces % 2 != 0:
        return None
    rest = line[spaces:]
    if rest.startswith("<- "):
        return ("<-", (spaces // 2) + 1, rest[3:])
    if rest.startswith("-> "):
        return ("->", (spaces // 2) + 1, rest[3:])
    return None


def parse_ren(text: str) -> list[RenBlock]:
    """Parse a REN v1.0 document (sREN or REN-Compact) in strict O(N) time."""
    blocks: list[RenBlock] = []
    cur: RenBlock | None = None
    open_nonce: str | None = None
    fence_lines: list[str] = []

    for raw_line in text.split("\n"):
        # State 1: Inside an open nonce fence (opaque verbatim payload)
        if open_nonce is not None:
            if raw_line == f">>>{open_nonce}":
                if cur is None:
                    cur = RenBlock(directive="_anonymous", raw_header="")
                    blocks.append(cur)
                cur.fences.append(RenFence(nonce=open_nonce, lines=fence_lines))
                open_nonce = None
                fence_lines = []
            else:
                fence_lines.append(raw_line)
            continue

        # State 2: Outside fence — check for nonce fence open
        m_open = NONCE_OPEN_RE.match(raw_line)
        if m_open:
            open_nonce = m_open.group(1)
            fence_lines = []
            continue

        # State 3: Outside fence — check for column-0 @directive
        m_dir = DIRECTIVE_RE.match(raw_line)
        if m_dir:
            raw_header = m_dir.group(2) or ""
            positionals, attrs = parse_header_tokens(raw_header)
            cur = RenBlock(
                directive=m_dir.group(1),
                raw_header=raw_header,
                positionals=positionals,
                attrs=attrs,
            )
            blocks.append(cur)
            continue

        if raw_line == "":
            continue
        if cur is None:
            cur = RenBlock(directive="_preamble", raw_header="")
            blocks.append(cur)
        cur.lines.append(raw_line)

    if open_nonce is not None:
        raise RenSyntaxError(f"REN syntax error: unclosed nonce fence <<<{open_nonce} at EOF")
    return blocks
