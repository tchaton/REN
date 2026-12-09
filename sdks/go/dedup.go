package ren

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// Interval records a closed 1-indexed line span delivered to the model context
// during a specific conversation turn (ren-dedup/1.0).
type Interval struct {
	Start        int
	End          int
	Turn         int
	WithComments bool
}

type ledgerKey struct {
	side string
	path string
}

// ReadIntervalLedger implements the 4-state compaction-aware session deduplication
// model defined by ren-dedup/1.0. A ledger MUST remain scoped to a single
// conversation and never be shared across isolated sub-agents.
type ReadIntervalLedger struct {
	minActiveTurn int
	entries       map[ledgerKey][]Interval
}

// NewReadIntervalLedger creates an empty session-scoped interval ledger.
func NewReadIntervalLedger() *ReadIntervalLedger {
	return &ReadIntervalLedger{
		entries: map[ledgerKey][]Interval{},
	}
}

// Record stores a delivered closed line interval [start, end] for (side, filePath).
func (l *ReadIntervalLedger) Record(side, filePath string, start, end, turn int, withComments bool) {
	if start < 1 || end < start || turn < l.minActiveTurn {
		return
	}
	key := makeLedgerKey(side, filePath)
	l.entries[key] = append(l.entries[key], Interval{
		Start:        start,
		End:          end,
		Turn:         turn,
		WithComments: withComments,
	})
}

// MarkCompacted evicts every interval delivered prior to compactionTurn so lines
// dropped by context compaction are never falsely elided.
func (l *ReadIntervalLedger) MarkCompacted(compactionTurn int) {
	if compactionTurn <= l.minActiveTurn {
		return
	}
	l.minActiveTurn = compactionTurn
	for key, ivs := range l.entries {
		kept := ivs[:0]
		for _, iv := range ivs {
			if iv.Turn >= compactionTurn {
				kept = append(kept, iv)
			}
		}
		if len(kept) == 0 {
			delete(l.entries, key)
		} else {
			l.entries[key] = kept
		}
	}
}

// IsCovered reports whether every line in [start, end] is currently active in
// context for (side, filePath). When requireComments is true, only intervals
// delivered with comments intact count as coverage. Returns the most recent turn
// among covering intervals.
func (l *ReadIntervalLedger) IsCovered(side, filePath string, start, end int, requireComments bool) (bool, int) {
	if start < 1 || end < start {
		return false, 0
	}
	key := makeLedgerKey(side, filePath)
	raw := l.entries[key]
	if len(raw) == 0 {
		return false, 0
	}

	var relevant []Interval
	for _, iv := range raw {
		if iv.Turn < l.minActiveTurn {
			continue
		}
		if requireComments && !iv.WithComments {
			continue
		}
		if iv.End < start || iv.Start > end {
			continue
		}
		relevant = append(relevant, iv)
	}
	if len(relevant) == 0 {
		return false, 0
	}

	sort.Slice(relevant, func(i, j int) bool {
		if relevant[i].Start != relevant[j].Start {
			return relevant[i].Start < relevant[j].Start
		}
		return relevant[i].End < relevant[j].End
	})

	coveredEnd := start - 1
	latestTurn := 0
	for _, iv := range relevant {
		if iv.Start > coveredEnd+1 {
			return false, 0
		}
		if iv.End > coveredEnd {
			coveredEnd = iv.End
		}
		if iv.Turn > latestTurn {
			latestTurn = iv.Turn
		}
		if coveredEnd >= end {
			return true, latestTurn
		}
	}
	return false, 0
}

// FormatElisionStub formats the normative ren-dedup/1.0 interior elision marker.
func FormatElisionStub(start, end, turn int) string {
	if start == end {
		return fmt.Sprintf("[line %d already shown in Turn %d — re-request explicitly if needed]", start, turn)
	}
	return fmt.Sprintf("[lines %d-%d already shown in Turn %d — re-request explicitly if needed]", start, end, turn)
}

func makeLedgerKey(side, filePath string) ledgerKey {
	s := strings.TrimSpace(side)
	if s == "" {
		s = "head"
	}
	p := path.Clean(strings.TrimSpace(filePath))
	p = strings.TrimPrefix(p, "./")
	return ledgerKey{side: s, path: p}
}
