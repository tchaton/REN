"""Cross-language conformance & example corpus tests for ren_spec."""

from __future__ import annotations

import json
from pathlib import Path
import unittest

from ren_spec import (
    ReadIntervalLedger,
    RenSyntaxError,
    cap_nonce_output_cleanly,
    format_elision_stub,
    format_untrusted_line,
    parse_edge_depth,
    parse_ren,
    pick_safe_nonce,
    sanitize_single_line_value,
    sanitize_untrusted_single_line,
    write_nonce_block,
)

REPO_ROOT = Path(__file__).resolve().parents[3]
VECTORS_PATH = REPO_ROOT / "conformance" / "vectors.json"
EXAMPLES_ROOT = REPO_ROOT / "examples"


class TestConformanceVectors(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        with VECTORS_PATH.open("r", encoding="utf-8") as fh:
            cls.vectors = json.load(fh)["vectors"]

    def test_vector_count(self) -> None:
        self.assertEqual(len(self.vectors), 12)

    def test_all_vectors(self) -> None:
        for vec in self.vectors:
            with self.subTest(id=vec["id"], name=vec["name"]):
                kind = vec["kind"]
                if kind == "parse":
                    self._check_parse(vec)
                elif kind == "nonce":
                    self._check_nonce(vec)
                elif kind == "sanitize":
                    self._check_sanitize(vec)
                elif kind == "truncate":
                    self._check_truncate(vec)
                else:
                    self.fail(f"Unknown vector kind: {kind}")

    def _check_parse(self, vec: dict) -> None:
        expect = vec["expect"]
        if expect.get("expect_error"):
            with self.assertRaises(RenSyntaxError) as ctx:
                parse_ren(vec["input"])
            if expect.get("error_contains"):
                self.assertIn(expect["error_contains"], str(ctx.exception))
            return

        blocks = parse_ren(vec["input"])
        self.assertEqual([b.directive for b in blocks], expect["directives"])
        for be in expect.get("blocks", []):
            b = blocks[be["index"]]
            if "directive" in be:
                self.assertEqual(b.directive, be["directive"])
            if "positionals" in be:
                self.assertEqual(b.positionals, be["positionals"])
            for k, v in be.get("attrs", {}).items():
                self.assertEqual(b.attrs.get(k), v)
            if "fence_count" in be:
                self.assertEqual(len(b.fences), be["fence_count"])
            if "first_fence_nonce" in be:
                self.assertEqual(b.fences[0].nonce, be["first_fence_nonce"])
            if "first_fence_lines" in be:
                self.assertEqual(b.fences[0].lines, be["first_fence_lines"])
            if "line_count" in be:
                self.assertEqual(len(b.lines), be["line_count"])
            if "edge_depths" in be:
                got_depths = []
                for ln in b.lines:
                    edge = parse_edge_depth(ln)
                    self.assertIsNotNone(edge, f"expected edge line, got: {ln!r}")
                    got_depths.append(edge[1])
                self.assertEqual(got_depths, be["edge_depths"])

    def _check_nonce(self, vec: dict) -> None:
        for tc in vec["cases"]:
            with self.subTest(case=tc["name"]):
                got = pick_safe_nonce(tc["body"], tc["seed"])
                self.assertEqual(got, tc["expected_nonce"])
                payload = "@file pkg/test.go 1-2/2\n" + write_nonce_block(tc["body"], tc["seed"])
                if tc.get("verify_roundtrip_blocks"):
                    blocks = parse_ren(payload)
                    self.assertEqual(len(blocks), tc["verify_roundtrip_blocks"])
                    self.assertEqual(blocks[0].fences[0].nonce, tc["expected_nonce"])
                    self.assertEqual(blocks[0].fences[0].lines, tc["verify_roundtrip_fence_lines"])

    def _check_sanitize(self, vec: dict) -> None:
        for tc in vec["cases"]:
            with self.subTest(case=tc["name"]):
                self.assertEqual(sanitize_single_line_value(tc["input"]), tc["expected_single_line"])
                self.assertEqual(sanitize_untrusted_single_line(tc["input"]), tc["expected_untrusted"])
                self.assertEqual(format_untrusted_line(tc["input"]), tc["expected_formatted"])

    def _check_truncate(self, vec: dict) -> None:
        got = cap_nonce_output_cleanly(vec["input"], vec["max_bytes"])
        self.assertEqual(got, vec["expected"])
        self.assertLessEqual(len(got.encode("utf-8")), vec["max_bytes"])
        blocks = parse_ren(got)
        self.assertGreater(len(blocks), 0)


class TestExamplesCorpus(unittest.TestCase):
    def test_parse_all_ren_examples(self) -> None:
        ren_files = sorted(EXAMPLES_ROOT.rglob("*.ren"))
        self.assertGreaterEqual(len(ren_files), 18)
        for path in ren_files:
            rel = path.relative_to(REPO_ROOT).as_posix()
            with self.subTest(example=rel):
                text = path.read_text(encoding="utf-8")
                blocks = parse_ren(text)
                self.assertGreater(len(blocks), 0)


class TestReadIntervalLedger(unittest.TestCase):
    def test_four_state_lifecycle(self) -> None:
        ledger = ReadIntervalLedger()
        ledger.record("", "./pkg/auth/validator.go", 1, 25, turn=1, with_comments=False)
        ledger.record("head", "pkg/auth/validator.go", 20, 50, turn=2, with_comments=True)

        self.assertEqual(ledger.is_covered("head", "pkg/auth/validator.go", 10, 45), (True, 2))
        self.assertEqual(
            ledger.is_covered("head", "pkg/auth/validator.go", 10, 45, require_comments=True),
            (False, 0),
        )
        self.assertEqual(
            ledger.is_covered("head", "pkg/auth/validator.go", 20, 45, require_comments=True),
            (True, 2),
        )
        self.assertEqual(ledger.is_covered("base", "pkg/auth/validator.go", 20, 45), (False, 0))

        ledger.mark_compacted(2)
        self.assertEqual(ledger.is_covered("head", "pkg/auth/validator.go", 10, 45), (False, 0))
        self.assertEqual(ledger.is_covered("head", "pkg/auth/validator.go", 20, 50), (True, 2))

        self.assertEqual(
            format_elision_stub(11, 44, 2),
            "[lines 11-44 already shown in Turn 2 — re-request explicitly if needed]",
        )
        self.assertEqual(
            format_elision_stub(11, 11, 2),
            "[line 11 already shown in Turn 2 — re-request explicitly if needed]",
        )


if __name__ == "__main__":
    unittest.main()
