// Package ren implements the Repository Evidence Notation (REN v1.0 / sREN)
// streaming parser, collision-verified nonce fence emitter, untrusted prose
// sanitizer, and truthful byte-budget truncator with zero external dependencies.
package ren

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultNonceSeed is the fallback 6-digit decimal seed used when an invalid
	// or out-of-range seed is supplied to PickSafeNonce.
	DefaultNonceSeed = 482917

	nonceMin    = 100000
	nonceMax    = 999999
	nonceSpace  = 900000 // nonceMax - nonceMin + 1
	nonceStride = 107921 // gcd(107921, 900000) == 1

	closingReserveBytes = 40 // >= len("\n[truncated]\n>>>999999\n") + 16
)

// Fence represents one opaque collision-verified nonce-fenced payload block.
type Fence struct {
	Nonce string
	Lines []string
}

// Block represents a parsed column-0 @directive section and its body lines and fences.
type Block struct {
	Directive   string
	RawHeader   string
	Positionals []string
	Attrs       map[string]string
	Lines       []string
	Fences      []Fence
}

// Parse parses a REN v1.0 document (either sREN or REN-Compact) using an O(N)
// 3-state streaming machine. It rejects unclosed nonce fences at EOF.
func Parse(input string) ([]Block, error) {
	var blocks []Block
	curIdx := -1
	openNonce := ""
	var fenceLines []string

	lines := strings.Split(input, "\n")
	for _, rawLine := range lines {
		// State 1: Inside an open nonce fence (strictly opaque verbatim payload).
		if openNonce != "" {
			if rawLine == ">>>"+openNonce {
				if curIdx < 0 {
					blocks = append(blocks, Block{
						Directive: "_anonymous",
						Attrs:     map[string]string{},
					})
					curIdx = len(blocks) - 1
				}
				blocks[curIdx].Fences = append(blocks[curIdx].Fences, Fence{
					Nonce: openNonce,
					Lines: fenceLines,
				})
				openNonce = ""
				fenceLines = nil
			} else {
				fenceLines = append(fenceLines, rawLine)
			}
			continue
		}

		// State 2: Outside fence — check for nonce fence open (<<<NNNNNN).
		if nonce, ok := parseNonceOpen(rawLine); ok {
			openNonce = nonce
			fenceLines = []string{}
			continue
		}

		// State 3: Outside fence — check for column-0 @directive.
		if dir, rawHeader, ok := parseDirectiveLine(rawLine); ok {
			pos, attrs := ParseHeaderTokens(rawHeader)
			blocks = append(blocks, Block{
				Directive:   dir,
				RawHeader:   rawHeader,
				Positionals: pos,
				Attrs:       attrs,
			})
			curIdx = len(blocks) - 1
			continue
		}

		if rawLine == "" {
			continue
		}
		if curIdx < 0 {
			blocks = append(blocks, Block{
				Directive: "_preamble",
				Attrs:     map[string]string{},
			})
			curIdx = len(blocks) - 1
		}
		blocks[curIdx].Lines = append(blocks[curIdx].Lines, rawLine)
	}

	if openNonce != "" {
		return nil, fmt.Errorf("REN syntax error: unclosed nonce fence <<<%s at EOF", openNonce)
	}
	return blocks, nil
}

// ParseHeaderTokens splits a directive's raw header into positional arguments
// and key=value attributes, honoring double-quoted strings with \" and \\ escapes.
func ParseHeaderTokens(raw string) ([]string, map[string]string) {
	var positionals []string
	attrs := map[string]string{}

	n := len(raw)
	i := 0
	for i < n {
		for i < n && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}

		// Quoted positional argument.
		if raw[i] == '"' {
			val, next, ok := readQuoted(raw, i)
			if ok {
				positionals = append(positionals, val)
				i = next
				continue
			}
		}

		// Scan until whitespace or '='.
		start := i
		eqIdx := -1
		for i < n && raw[i] != ' ' && raw[i] != '\t' {
			if raw[i] == '=' && eqIdx < 0 {
				eqIdx = i
				break
			}
			i++
		}

		if eqIdx > start && isAttrKey(raw[start:eqIdx]) {
			key := raw[start:eqIdx]
			valStart := eqIdx + 1
			if valStart < n && raw[valStart] == '"' {
				if val, next, ok := readQuoted(raw, valStart); ok {
					attrs[key] = val
					i = next
					continue
				}
			}
			i = valStart
			for i < n && raw[i] != ' ' && raw[i] != '\t' {
				i++
			}
			attrs[key] = raw[valStart:i]
			continue
		}

		// Bare positional token (advance past any '=' if key wasn't valid).
		for i < n && raw[i] != ' ' && raw[i] != '\t' {
			i++
		}
		positionals = append(positionals, raw[start:i])
	}

	return positionals, attrs
}

// ParseEdgeDepth parses a call-graph edge line (`<- ` or `-> ` with optional
// 2-space hop indentation). Depth is 1-indexed (0 leading spaces = hop 1,
// 2 spaces = hop 2, 4 spaces = hop 3).
func ParseEdgeDepth(line string) (direction string, depth int, body string, ok bool) {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' {
		spaces++
	}
	if spaces%2 != 0 {
		return "", 0, "", false
	}
	rest := line[spaces:]
	switch {
	case strings.HasPrefix(rest, "<- "):
		return "<-", (spaces / 2) + 1, rest[3:], true
	case strings.HasPrefix(rest, "-> "):
		return "->", (spaces / 2) + 1, rest[3:], true
	default:
		return "", 0, "", false
	}
}

// PickSafeNonce selects a 6-digit decimal nonce (100000..999999) verified not to
// appear with either "<<<" or ">>>" anywhere in body. On collision it rotates
// deterministically using coprime stride 107921 across the 900,000-element space.
func PickSafeNonce(body, seed string) (string, error) {
	seedNum := DefaultNonceSeed
	if parsed, err := strconv.Atoi(strings.TrimSpace(seed)); err == nil && parsed >= nonceMin && parsed <= nonceMax {
		seedNum = parsed
	}

	cand := strconv.Itoa(seedNum)
	if !hasNonceCollision(body, cand) {
		return cand, nil
	}

	base := seedNum - nonceMin
	for step := 1; step <= nonceSpace; step++ {
		num := nonceMin + (base+step*nonceStride)%nonceSpace
		cand = strconv.Itoa(num)
		if !hasNonceCollision(body, cand) {
			return cand, nil
		}
	}
	return "", errors.New("exhausted all 900,000 6-digit REN nonces")
}

// WriteNonceBlock writes a collision-verified nonce-fenced block into b and
// returns the chosen 6-digit nonce.
func WriteNonceBlock(b *strings.Builder, body, seed string) string {
	nonce, err := PickSafeNonce(body, seed)
	if err != nil {
		nonce = strconv.Itoa(DefaultNonceSeed)
	}
	b.WriteString("<<<")
	b.WriteString(nonce)
	b.WriteByte('\n')
	if body != "" {
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteByte('\n')
		}
	}
	b.WriteString(">>>")
	b.WriteString(nonce)
	b.WriteByte('\n')
	return nonce
}

// SanitizeSingleLineValue strips all 12 Unicode BiDi control runes (CVE-2021-42574),
// collapses \r/\n/\t/space runs into single ASCII spaces, removes remaining ASCII
// control bytes (< 0x20 and 0x7F), and trims leading/trailing spaces.
func SanitizeSingleLineValue(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if isBidiRune(r) {
			continue
		}
		if r == '\r' || r == '\n' || r == '\t' || r == ' ' {
			if b.Len() > 0 && !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if r < 0x20 || r == 0x7F {
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return strings.TrimRight(b.String(), " ")
}

// SanitizeUntrustedSingleLine applies SanitizeSingleLineValue and neutralizes
// leading structural/fence tokens (@, #, <<<, >>>) by prepending a backslash.
func SanitizeUntrustedSingleLine(s string) string {
	out := SanitizeSingleLineValue(s)
	if strings.HasPrefix(out, "@") ||
		strings.HasPrefix(out, "#") ||
		strings.HasPrefix(out, "<<<") ||
		strings.HasPrefix(out, ">>>") {
		return "\\" + out
	}
	return out
}

// FormatUntrustedLine returns a sanitized REN untrusted prose line prefixed with "~ ".
func FormatUntrustedLine(s string) string {
	return "~ " + SanitizeUntrustedSingleLine(s)
}

// CapNonceOutputCleanly enforces a UTF-8 byte budget on a REN payload while
// guaranteeing that no nonce fence is ever left unclosed and that any truncated
// primary @file header truthfully reflects the last delivered source line.
func CapNonceOutputCleanly(out string, maxBytes int) string {
	if maxBytes <= 0 || len(out) <= maxBytes {
		return out
	}

	cutBudget := maxBytes - closingReserveBytes
	if cutBudget <= 0 {
		return "[truncated]"
	}

	// Slice safely on a UTF-8 rune boundary at or before cutBudget.
	cutIdx := cutBudget
	if cutIdx > len(out) {
		cutIdx = len(out)
	}
	for cutIdx > 0 && !utf8.RuneStart(out[cutIdx]) {
		cutIdx--
	}

	prefix := out[:cutIdx]
	if lastNL := strings.LastIndexByte(prefix, '\n'); lastNL >= 0 {
		prefix = prefix[:lastNL]
	}

	lines := strings.Split(prefix, "\n")
	openNonce := ""
	sawFirstFence := false
	inPrimaryFence := false
	lastDeliveredLine := 0

	for _, ln := range lines {
		if openNonce == "" {
			if nonce, ok := parseNonceOpen(ln); ok {
				openNonce = nonce
				if !sawFirstFence {
					sawFirstFence = true
					inPrimaryFence = true
				}
			}
			continue
		}
		if ln == ">>>"+openNonce {
			openNonce = ""
			inPrimaryFence = false
			continue
		}
		if inPrimaryFence {
			if lineNo, ok := parseSourceLineNumber(ln); ok {
				lastDeliveredLine = lineNo
			}
		}
	}

	primaryOpenAtCut := inPrimaryFence && openNonce != ""
	if primaryOpenAtCut && lastDeliveredLine > 0 && len(lines) > 0 && strings.HasPrefix(lines[0], "@file ") {
		lines[0] = rewriteFileWindowHeader(lines[0], lastDeliveredLine)
	}

	rebuilt := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	if openNonce != "" {
		return rebuilt + "\n[truncated]\n>>>" + openNonce + "\n"
	}
	return rebuilt + "\n[truncated]"
}

func hasNonceCollision(body, nonce string) bool {
	return strings.Contains(body, ">>>"+nonce) || strings.Contains(body, "<<<"+nonce)
}

func parseNonceOpen(line string) (string, bool) {
	if len(line) != 9 || !strings.HasPrefix(line, "<<<") {
		return "", false
	}
	nonce := line[3:]
	if nonce[0] < '1' || nonce[0] > '9' {
		return "", false
	}
	for i := 1; i < 6; i++ {
		if nonce[i] < '0' || nonce[i] > '9' {
			return "", false
		}
	}
	return nonce, true
}

func parseDirectiveLine(line string) (dir, rawHeader string, ok bool) {
	if len(line) < 2 || line[0] != '@' {
		return "", "", false
	}
	if line[1] < 'a' || line[1] > 'z' {
		return "", "", false
	}
	i := 2
	for i < len(line) {
		c := line[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			i++
			continue
		}
		break
	}
	dir = line[1:i]
	if i == len(line) {
		return dir, "", true
	}
	if line[i] != ' ' {
		return "", "", false
	}
	j := i
	for j < len(line) && line[j] == ' ' {
		j++
	}
	return dir, line[j:], true
}

func isAttrKey(s string) bool {
	if len(s) == 0 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func readQuoted(s string, start int) (string, int, bool) {
	if start >= len(s) || s[start] != '"' {
		return "", start, false
	}
	var b strings.Builder
	i := start + 1
	for i < len(s) {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			next := s[i+1]
			if next == '"' || next == '\\' {
				b.WriteByte(next)
				i += 2
				continue
			}
		}
		if c == '"' {
			return b.String(), i + 1, true
		}
		b.WriteByte(c)
		i++
	}
	return "", start, false
}

func isBidiRune(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2066 && r <= 0x2069) ||
		r == 0x200E || r == 0x200F || r == 0x061C
}

func parseSourceLineNumber(line string) (int, bool) {
	s := line
	if strings.HasPrefix(s, ">") {
		s = s[1:]
	}
	if len(s) == 0 || s[0] < '1' || s[0] > '9' {
		return 0, false
	}
	i := 1
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i >= len(s) || s[i] != ' ' {
		return 0, false
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseWindowToken(tok string) (start, end, total int, ok bool) {
	dash := strings.IndexByte(tok, '-')
	slash := strings.IndexByte(tok, '/')
	if dash <= 0 || slash <= dash+1 || slash >= len(tok)-1 {
		return 0, 0, 0, false
	}
	s, err1 := strconv.Atoi(tok[:dash])
	e, err2 := strconv.Atoi(tok[dash+1 : slash])
	t, err3 := strconv.Atoi(tok[slash+1:])
	if err1 != nil || err2 != nil || err3 != nil || s <= 0 || e <= 0 || t <= 0 {
		return 0, 0, 0, false
	}
	return s, e, t, true
}

func rewriteFileWindowHeader(header string, lastDeliveredLine int) string {
	const prefix = "@file "
	if !strings.HasPrefix(header, prefix) {
		return header
	}
	rest := header[len(prefix):]
	rewritten := header

	// Skip past the first positional token (quoted or bare path).
	i := 0
	for i < len(rest) && rest[i] == ' ' {
		i++
	}
	if i < len(rest) && rest[i] == '"' {
		if _, next, ok := readQuoted(rest, i); ok {
			// Quoted path -> check next space-separated token for S-E/T.
			j := next
			for j < len(rest) && rest[j] == ' ' {
				j++
			}
			k := j
			for k < len(rest) && rest[k] != ' ' {
				k++
			}
			if start, _, total, ok := parseWindowToken(rest[j:k]); ok {
				newEnd := lastDeliveredLine
				if newEnd < start {
					newEnd = start
				}
				rewritten = prefix + rest[:j] + fmt.Sprintf("%d-%d/%d", start, newEnd, total) + rest[k:]
			}
		}
	} else {
		// Bare first token: either colon-joined path:S-E/T or space-separated path S-E/T.
		tok1End := i
		for tok1End < len(rest) && rest[tok1End] != ' ' {
			tok1End++
		}
		tok1 := rest[i:tok1End]
		if colon := strings.LastIndexByte(tok1, ':'); colon > 0 {
			if start, _, total, ok := parseWindowToken(tok1[colon+1:]); ok {
				newEnd := lastDeliveredLine
				if newEnd < start {
					newEnd = start
				}
				rewritten = prefix + rest[:i+colon+1] + fmt.Sprintf("%d-%d/%d", start, newEnd, total) + rest[tok1End:]
			}
		}
		if rewritten == header {
			j := tok1End
			for j < len(rest) && rest[j] == ' ' {
				j++
			}
			k := j
			for k < len(rest) && rest[k] != ' ' {
				k++
			}
			if start, _, total, ok := parseWindowToken(rest[j:k]); ok {
				newEnd := lastDeliveredLine
				if newEnd < start {
					newEnd = start
				}
				rewritten = prefix + rest[:j] + fmt.Sprintf("%d-%d/%d", start, newEnd, total) + rest[k:]
			}
		}
	}

	pos, _ := ParseHeaderTokens(strings.TrimPrefix(rewritten, prefix))
	hasTruncated := false
	for _, tok := range pos {
		if tok == "truncated" {
			hasTruncated = true
			break
		}
	}
	if !hasTruncated {
		rewritten += " truncated"
	}
	return rewritten
}
