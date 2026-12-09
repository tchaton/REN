package ren

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type vectorFile struct {
	SpecVersion string   `json:"spec_version"`
	Vectors     []vector `json:"vectors"`
}

type vector struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Kind     string         `json:"kind"`
	Input    string         `json:"input"`
	MaxBytes int            `json:"max_bytes"`
	Expected string         `json:"expected"`
	Expect   *parseExpect   `json:"expect"`
	Cases    []vectorCase   `json:"cases"`
}

type parseExpect struct {
	ExpectError   bool          `json:"expect_error"`
	ErrorContains string        `json:"error_contains"`
	Directives    []string      `json:"directives"`
	Blocks        []blockExpect `json:"blocks"`
}

type blockExpect struct {
	Index           int               `json:"index"`
	Directive       string            `json:"directive"`
	Positionals     []string          `json:"positionals"`
	Attrs           map[string]string `json:"attrs"`
	FenceCount      *int              `json:"fence_count"`
	FirstFenceNonce string            `json:"first_fence_nonce"`
	FirstFenceLines []string          `json:"first_fence_lines"`
	LineCount       *int              `json:"line_count"`
	EdgeDepths      []int             `json:"edge_depths"`
}

type vectorCase struct {
	Name                      string   `json:"name"`
	Seed                      int      `json:"seed"`
	Body                      string   `json:"body"`
	ExpectedNonce             string   `json:"expected_nonce"`
	VerifyRoundtripBlocks     int      `json:"verify_roundtrip_blocks"`
	VerifyRoundtripFenceLines []string `json:"verify_roundtrip_fence_lines"`
	Input                     string   `json:"input"`
	ExpectedSingleLine        string   `json:"expected_single_line"`
	ExpectedUntrusted         string   `json:"expected_untrusted"`
	ExpectedFormatted         string   `json:"expected_formatted"`
}

func TestConformanceVectors(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "conformance", "vectors.json"))
	if err != nil {
		t.Fatalf("read conformance vectors: %v", err)
	}
	var vf vectorFile
	if err := json.Unmarshal(data, &vf); err != nil {
		t.Fatalf("unmarshal conformance vectors: %v", err)
	}
	if len(vf.Vectors) != 12 {
		t.Fatalf("expected 12 conformance vectors, got %d", len(vf.Vectors))
	}

	for _, v := range vf.Vectors {
		t.Run(v.ID+"_"+v.Name, func(t *testing.T) {
			switch v.Kind {
			case "parse":
				runParseVector(t, v)
			case "nonce":
				runNonceVector(t, v)
			case "sanitize":
				runSanitizeVector(t, v)
			case "truncate":
				runTruncateVector(t, v)
			default:
				t.Fatalf("unknown vector kind %q", v.Kind)
			}
		})
	}
}

func runParseVector(t *testing.T, v vector) {
	t.Helper()
	blocks, err := Parse(v.Input)
	if v.Expect.ExpectError {
		if err == nil {
			t.Fatalf("expected parse error containing %q, got nil", v.Expect.ErrorContains)
		}
		if v.Expect.ErrorContains != "" && !strings.Contains(err.Error(), v.Expect.ErrorContains) {
			t.Fatalf("expected error containing %q, got %q", v.Expect.ErrorContains, err.Error())
		}
		return
	}
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	var gotDirs []string
	for _, b := range blocks {
		gotDirs = append(gotDirs, b.Directive)
	}
	if !reflect.DeepEqual(gotDirs, v.Expect.Directives) {
		t.Fatalf("directives mismatch: got %v, want %v", gotDirs, v.Expect.Directives)
	}

	for _, be := range v.Expect.Blocks {
		if be.Index >= len(blocks) {
			t.Fatalf("block index %d out of range (%d)", be.Index, len(blocks))
		}
		b := blocks[be.Index]
		if be.Directive != "" && b.Directive != be.Directive {
			t.Errorf("block[%d].Directive = %q, want %q", be.Index, b.Directive, be.Directive)
		}
		if len(be.Positionals) > 0 && !reflect.DeepEqual(b.Positionals, be.Positionals) {
			t.Errorf("block[%d].Positionals = %v, want %v", be.Index, b.Positionals, be.Positionals)
		}
		for k, want := range be.Attrs {
			if got := b.Attrs[k]; got != want {
				t.Errorf("block[%d].Attrs[%q] = %q, want %q", be.Index, k, got, want)
			}
		}
		if be.FenceCount != nil && len(b.Fences) != *be.FenceCount {
			t.Errorf("block[%d] fence count = %d, want %d", be.Index, len(b.Fences), *be.FenceCount)
		}
		if be.FirstFenceNonce != "" {
			if len(b.Fences) == 0 || b.Fences[0].Nonce != be.FirstFenceNonce {
				t.Errorf("block[%d] first fence nonce = %v, want %q", be.Index, b.Fences, be.FirstFenceNonce)
			}
		}
		if len(be.FirstFenceLines) > 0 {
			if len(b.Fences) == 0 || !reflect.DeepEqual(b.Fences[0].Lines, be.FirstFenceLines) {
				t.Errorf("block[%d] first fence lines = %q, want %q", be.Index, b.Fences[0].Lines, be.FirstFenceLines)
			}
		}
		if be.LineCount != nil && len(b.Lines) != *be.LineCount {
			t.Errorf("block[%d] line count = %d, want %d", be.Index, len(b.Lines), *be.LineCount)
		}
		if len(be.EdgeDepths) > 0 {
			var gotDepths []int
			for _, ln := range b.Lines {
				_, depth, _, ok := ParseEdgeDepth(ln)
				if !ok {
					t.Errorf("expected edge line, got %q", ln)
					continue
				}
				gotDepths = append(gotDepths, depth)
			}
			if !reflect.DeepEqual(gotDepths, be.EdgeDepths) {
				t.Errorf("block[%d] edge depths = %v, want %v", be.Index, gotDepths, be.EdgeDepths)
			}
		}
	}
}

func runNonceVector(t *testing.T, v vector) {
	t.Helper()
	for _, tc := range v.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			seedStr := strconv.Itoa(tc.Seed)
			got, err := PickSafeNonce(tc.Body, seedStr)
			if err != nil {
				t.Fatalf("PickSafeNonce error: %v", err)
			}
			if got != tc.ExpectedNonce {
				t.Fatalf("PickSafeNonce = %q, want %q", got, tc.ExpectedNonce)
			}
			var sb strings.Builder
			sb.WriteString("@file pkg/test.go 1-2/2\n")
			emittedNonce := WriteNonceBlock(&sb, tc.Body, seedStr)
			if emittedNonce != tc.ExpectedNonce {
				t.Fatalf("WriteNonceBlock returned nonce %q, want %q", emittedNonce, tc.ExpectedNonce)
			}
			if tc.VerifyRoundtripBlocks > 0 {
				blocks, err := Parse(sb.String())
				if err != nil {
					t.Fatalf("roundtrip Parse error: %v", err)
				}
				if len(blocks) != tc.VerifyRoundtripBlocks {
					t.Fatalf("roundtrip blocks = %d, want %d", len(blocks), tc.VerifyRoundtripBlocks)
				}
				if !reflect.DeepEqual(blocks[0].Fences[0].Lines, tc.VerifyRoundtripFenceLines) {
					t.Fatalf("roundtrip fence lines = %q, want %q", blocks[0].Fences[0].Lines, tc.VerifyRoundtripFenceLines)
				}
			}
		})
	}
}

func runSanitizeVector(t *testing.T, v vector) {
	t.Helper()
	for _, tc := range v.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			if got := SanitizeSingleLineValue(tc.Input); got != tc.ExpectedSingleLine {
				t.Errorf("SanitizeSingleLineValue = %q, want %q", got, tc.ExpectedSingleLine)
			}
			if got := SanitizeUntrustedSingleLine(tc.Input); got != tc.ExpectedUntrusted {
				t.Errorf("SanitizeUntrustedSingleLine = %q, want %q", got, tc.ExpectedUntrusted)
			}
			if got := FormatUntrustedLine(tc.Input); got != tc.ExpectedFormatted {
				t.Errorf("FormatUntrustedLine = %q, want %q", got, tc.ExpectedFormatted)
			}
		})
	}
}

func runTruncateVector(t *testing.T, v vector) {
	t.Helper()
	got := CapNonceOutputCleanly(v.Input, v.MaxBytes)
	if got != v.Expected {
		t.Fatalf("CapNonceOutputCleanly mismatch:\ngot:\n%q\nwant:\n%q", got, v.Expected)
	}
	if len(got) > v.MaxBytes {
		t.Fatalf("output length %d exceeds maxBytes %d", len(got), v.MaxBytes)
	}
	if _, err := Parse(got); err != nil {
		t.Fatalf("truncated output failed to parse cleanly: %v\noutput:\n%s", err, got)
	}
}

func TestParseAllExamples(t *testing.T) {
	examplesRoot := filepath.Join("..", "..", "examples")
	count := 0
	err := filepath.WalkDir(examplesRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".ren") {
			return nil
		}
		count++
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("read %s: %v", path, readErr)
			}
			blocks, parseErr := Parse(string(raw))
			if parseErr != nil {
				t.Fatalf("Parse(%s) failed: %v", path, parseErr)
			}
			if len(blocks) == 0 {
				t.Fatalf("Parse(%s) returned 0 blocks", path)
			}
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk examples dir: %v", err)
	}
	if count < 18 {
		t.Fatalf("expected at least 18 .ren example files, found %d", count)
	}
}

func TestReadIntervalLedger(t *testing.T) {
	ledger := NewReadIntervalLedger()
	ledger.Record("", "./pkg/auth/validator.go", 1, 25, 1, false)
	ledger.Record("head", "pkg/auth/validator.go", 20, 50, 2, true)

	if ok, turn := ledger.IsCovered("head", "pkg/auth/validator.go", 10, 45, false); !ok || turn != 2 {
		t.Fatalf("expected [10,45] covered at turn 2, got (%v, %d)", ok, turn)
	}
	if ok, _ := ledger.IsCovered("head", "pkg/auth/validator.go", 10, 45, true); ok {
		t.Fatalf("expected [10,45] with requireComments=true NOT covered because [1,25] lacked comments")
	}
	if ok, turn := ledger.IsCovered("head", "pkg/auth/validator.go", 20, 45, true); !ok || turn != 2 {
		t.Fatalf("expected [20,45] with requireComments=true covered at turn 2, got (%v, %d)", ok, turn)
	}
	if ok, _ := ledger.IsCovered("base", "pkg/auth/validator.go", 20, 45, false); ok {
		t.Fatalf("side=base must not collide with side=head")
	}

	// Compaction at Turn 2 evicts Turn 1 interval [1,25], keeping Turn 2 [20,50].
	ledger.MarkCompacted(2)
	if ok, _ := ledger.IsCovered("head", "pkg/auth/validator.go", 10, 45, false); ok {
		t.Fatalf("expected Turn 1 lines [10,19] to be evicted after MarkCompacted(2)")
	}
	if ok, turn := ledger.IsCovered("head", "pkg/auth/validator.go", 20, 50, false); !ok || turn != 2 {
		t.Fatalf("expected Turn 2 lines [20,50] to remain active, got (%v, %d)", ok, turn)
	}

	wantStub := "[lines 11-44 already shown in Turn 2 — re-request explicitly if needed]"
	if got := FormatElisionStub(11, 44, 2); got != wantStub {
		t.Fatalf("FormatElisionStub = %q, want %q", got, wantStub)
	}
	wantSingle := "[line 11 already shown in Turn 2 — re-request explicitly if needed]"
	if got := FormatElisionStub(11, 11, 2); got != wantSingle {
		t.Fatalf("FormatElisionStub(single) = %q, want %q", got, wantSingle)
	}
}
