"""Compaction-aware 4-state session deduplication ledger (ren-dedup/1.0)."""

from __future__ import annotations

from dataclasses import dataclass
import posixpath


@dataclass(frozen=True)
class Interval:
    """Closed 1-indexed line span delivered in a specific conversation turn."""

    start: int
    end: int
    turn: int
    with_comments: bool


class ReadIntervalLedger:
    """Session-scoped line-interval ledger implementing ren-dedup/1.0."""

    def __init__(self) -> None:
        self._min_active_turn: int = 0
        self._entries: dict[tuple[str, str], list[Interval]] = {}

    @staticmethod
    def _key(side: str, file_path: str) -> tuple[str, str]:
        norm_side = side.strip() or "head"
        norm_path = posixpath.normpath(file_path.strip())
        if norm_path.startswith("./"):
            norm_path = norm_path[2:]
        return (norm_side, norm_path)

    def record(
        self,
        side: str,
        file_path: str,
        start: int,
        end: int,
        turn: int,
        with_comments: bool = True,
    ) -> None:
        if start < 1 or end < start or turn < self._min_active_turn:
            return
        key = self._key(side, file_path)
        self._entries.setdefault(key, []).append(
            Interval(start=start, end=end, turn=turn, with_comments=with_comments)
        )

    def mark_compacted(self, compaction_turn: int) -> None:
        if compaction_turn <= self._min_active_turn:
            return
        self._min_active_turn = compaction_turn
        for key in list(self._entries.keys()):
            kept = [iv for iv in self._entries[key] if iv.turn >= compaction_turn]
            if kept:
                self._entries[key] = kept
            else:
                del self._entries[key]

    def is_covered(
        self,
        side: str,
        file_path: str,
        start: int,
        end: int,
        require_comments: bool = False,
    ) -> tuple[bool, int]:
        if start < 1 or end < start:
            return (False, 0)
        raw = self._entries.get(self._key(side, file_path))
        if not raw:
            return (False, 0)

        relevant = [
            iv
            for iv in raw
            if iv.turn >= self._min_active_turn
            and (not require_comments or iv.with_comments)
            and not (iv.end < start or iv.start > end)
        ]
        if not relevant:
            return (False, 0)

        relevant.sort(key=lambda iv: (iv.start, iv.end))
        covered_end = start - 1
        latest_turn = 0
        for iv in relevant:
            if iv.start > covered_end + 1:
                return (False, 0)
            if iv.end > covered_end:
                covered_end = iv.end
            if iv.turn > latest_turn:
                latest_turn = iv.turn
            if covered_end >= end:
                return (True, latest_turn)
        return (False, 0)


def format_elision_stub(start: int, end: int, turn: int) -> str:
    """Format the normative ren-dedup/1.0 interior elision marker."""
    if start == end:
        return f"[line {start} already shown in Turn {turn} — re-request explicitly if needed]"
    return f"[lines {start}-{end} already shown in Turn {turn} — re-request explicitly if needed]"
