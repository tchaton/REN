"""Collision-verified nonce fencing, BiDi/prose sanitization, and truthful byte truncation."""

from __future__ import annotations

import re

from .parser import NONCE_OPEN_RE, _read_quoted, parse_header_tokens

DEFAULT_NONCE_SEED = 482917
_NONCE_MIN = 100000
_NONCE_MAX = 999999
_NONCE_SPACE = 900000
_NONCE_STRIDE = 107921  # gcd(107921, 900000) == 1
_CLOSING_RESERVE_BYTES = 40

BIDI_RUNES: frozenset[str] = frozenset(
    {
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
    }
)

_SOURCE_LINE_RE = re.compile(r"^>?([1-9][0-9]*) ")
_WINDOW_TOKEN_RE = re.compile(r"^([1-9][0-9]*)-([1-9][0-9]*)/([1-9][0-9]*)$")


def pick_safe_nonce(body: str, seed: int | str = DEFAULT_NONCE_SEED) -> str:
    """Select a 6-digit nonce verified absent (with <<< or >>>) from body."""
    try:
        seed_num = int(str(seed).strip())
    except ValueError:
        seed_num = DEFAULT_NONCE_SEED
    if not (_NONCE_MIN <= seed_num <= _NONCE_MAX):
        seed_num = DEFAULT_NONCE_SEED

    cand = str(seed_num)
    if f">>>{cand}" not in body and f"<<<{cand}" not in body:
        return cand

    base = seed_num - _NONCE_MIN
    for step in range(1, _NONCE_SPACE + 1):
        num = _NONCE_MIN + (base + step * _NONCE_STRIDE) % _NONCE_SPACE
        cand = str(num)
        if f">>>{cand}" not in body and f"<<<{cand}" not in body:
            return cand
    raise RuntimeError("exhausted all 900,000 6-digit REN nonces")


def write_nonce_block(body: str, seed: int | str = DEFAULT_NONCE_SEED) -> str:
    """Wrap body in a collision-verified <<<NNNNNN ... >>>NNNNNN fence."""
    nonce = pick_safe_nonce(body, seed)
    if not body:
        return f"<<<{nonce}\n>>>{nonce}\n"
    if not body.endswith("\n"):
        body = body + "\n"
    return f"<<<{nonce}\n{body}>>>{nonce}\n"


def sanitize_single_line_value(text: str) -> str:
    """Strip Unicode BiDi control runes, collapse whitespace, and drop ASCII CTL bytes."""
    cleaned: list[str] = []
    prev_space = False
    for ch in text:
        if ch in BIDI_RUNES:
            continue
        if ch in ("\r", "\n", "\t", " "):
            if cleaned and not prev_space:
                cleaned.append(" ")
                prev_space = True
            continue
        code = ord(ch)
        if code < 0x20 or code == 0x7F:
            continue
        cleaned.append(ch)
        prev_space = False
    return "".join(cleaned).rstrip(" ")


def sanitize_untrusted_single_line(text: str) -> str:
    """Sanitize untrusted single-line text and neutralize leading @, #, <<<, >>>."""
    out = sanitize_single_line_value(text)
    if out.startswith(("@", "#", "<<<", ">>>")):
        return "\\" + out
    return out


def format_untrusted_line(text: str) -> str:
    """Format an untrusted repository prose line prefixed with '~ '."""
    return "~ " + sanitize_untrusted_single_line(text)


def _utf8_prefix(text: str, max_bytes: int) -> str:
    raw = text.encode("utf-8")
    if len(raw) <= max_bytes:
        return text
    cut = raw[:max_bytes]
    # Walk back over any incomplete trailing UTF-8 continuation bytes.
    while cut:
        try:
            return cut.decode("utf-8")
        except UnicodeDecodeError:
            cut = cut[:-1]
    return ""


def _rewrite_file_window_header(header: str, last_delivered_line: int) -> str:
    prefix = "@file "
    if not header.startswith(prefix):
        return header
    rest = header[len(prefix) :]
    rewritten = header

    i = 0
    while i < len(rest) and rest[i] == " ":
        i += 1

    if i < len(rest) and rest[i] == '"':
        _, nxt, ok = _read_quoted(rest, i)
        if ok:
            j = nxt
            while j < len(rest) and rest[j] == " ":
                j += 1
            k = j
            while k < len(rest) and rest[k] != " ":
                k += 1
            m = _WINDOW_TOKEN_RE.match(rest[j:k])
            if m:
                start = int(m.group(1))
                total = int(m.group(3))
                new_end = max(start, last_delivered_line)
                rewritten = f"{prefix}{rest[:j]}{start}-{new_end}/{total}{rest[k:]}"
    else:
        tok1_end = i
        while tok1_end < len(rest) and rest[tok1_end] != " ":
            tok1_end += 1
        tok1 = rest[i:tok1_end]
        colon = tok1.rfind(":")
        if colon > 0:
            m = _WINDOW_TOKEN_RE.match(tok1[colon + 1 :])
            if m:
                start = int(m.group(1))
                total = int(m.group(3))
                new_end = max(start, last_delivered_line)
                rewritten = f"{prefix}{rest[: i + colon + 1]}{start}-{new_end}/{total}{rest[tok1_end:]}"

        if rewritten == header:
            j = tok1_end
            while j < len(rest) and rest[j] == " ":
                j += 1
            k = j
            while k < len(rest) and rest[k] != " ":
                k += 1
            m = _WINDOW_TOKEN_RE.match(rest[j:k])
            if m:
                start = int(m.group(1))
                total = int(m.group(3))
                new_end = max(start, last_delivered_line)
                rewritten = f"{prefix}{rest[:j]}{start}-{new_end}/{total}{rest[k:]}"

    pos, _ = parse_header_tokens(rewritten[len(prefix) :])
    if "truncated" not in pos:
        rewritten += " truncated"
    return rewritten


def cap_nonce_output_cleanly(out: str, max_bytes: int) -> str:
    """Enforce a UTF-8 byte budget while guaranteeing fence closure and truthful @file headers."""
    if max_bytes <= 0 or len(out.encode("utf-8")) <= max_bytes:
        return out

    cut_budget = max_bytes - _CLOSING_RESERVE_BYTES
    if cut_budget <= 0:
        return "[truncated]"

    prefix = _utf8_prefix(out, cut_budget)
    last_nl = prefix.rfind("\n")
    if last_nl >= 0:
        prefix = prefix[:last_nl]

    lines = prefix.split("\n")
    open_nonce: str | None = None
    saw_first_fence = False
    in_primary_fence = False
    last_delivered_line = 0

    for ln in lines:
        if open_nonce is None:
            m_open = NONCE_OPEN_RE.match(ln)
            if m_open:
                open_nonce = m_open.group(1)
                if not saw_first_fence:
                    saw_first_fence = True
                    in_primary_fence = True
            continue
        if ln == f">>>{open_nonce}":
            open_nonce = None
            in_primary_fence = False
            continue
        if in_primary_fence:
            m_src = _SOURCE_LINE_RE.match(ln)
            if m_src:
                last_delivered_line = int(m_src.group(1))

    primary_open_at_cut = in_primary_fence and open_nonce is not None
    if primary_open_at_cut and last_delivered_line > 0 and lines and lines[0].startswith("@file "):
        lines[0] = _rewrite_file_window_header(lines[0], last_delivered_line)

    rebuilt = "\n".join(lines).rstrip("\n")
    if open_nonce is not None:
        return f"{rebuilt}\n[truncated]\n>>>{open_nonce}\n"
    return f"{rebuilt}\n[truncated]"
