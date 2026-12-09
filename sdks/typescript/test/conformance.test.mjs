import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
  ReadIntervalLedger,
  RenSyntaxError,
  capNonceOutputCleanly,
  formatElisionStub,
  formatUntrustedLine,
  parseEdgeDepth,
  parseRen,
  pickSafeNonce,
  sanitizeSingleLineValue,
  sanitizeUntrustedSingleLine,
  writeNonceBlock,
} from "../src/index.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "..", "..", "..");
const VECTORS_PATH = path.join(REPO_ROOT, "conformance", "vectors.json");
const EXAMPLES_ROOT = path.join(REPO_ROOT, "examples");

const vectorData = JSON.parse(fs.readFileSync(VECTORS_PATH, "utf8"));

test("conformance suite has 12 normative vectors", () => {
  assert.equal(vectorData.vectors.length, 12);
});

for (const vec of vectorData.vectors) {
  test(`conformance ${vec.id}: ${vec.name}`, () => {
    if (vec.kind === "parse") {
      const expect = vec.expect;
      if (expect.expect_error) {
        assert.throws(
          () => parseRen(vec.input),
          (err) => {
            assert.ok(err instanceof RenSyntaxError);
            if (expect.error_contains) {
              assert.ok(err.message.includes(expect.error_contains));
            }
            return true;
          },
        );
        return;
      }

      const blocks = parseRen(vec.input);
      assert.deepEqual(
        blocks.map((b) => b.directive),
        expect.directives,
      );

      for (const be of expect.blocks ?? []) {
        const b = blocks[be.index];
        assert.ok(b, `missing block at index ${be.index}`);
        if (be.directive !== undefined) assert.equal(b.directive, be.directive);
        if (be.positionals !== undefined) assert.deepEqual(b.positionals, be.positionals);
        if (be.attrs !== undefined) {
          for (const [k, v] of Object.entries(be.attrs)) {
            assert.equal(b.attrs[k], v);
          }
        }
        if (be.fence_count !== undefined) assert.equal(b.fences.length, be.fence_count);
        if (be.first_fence_nonce !== undefined) assert.equal(b.fences[0].nonce, be.first_fence_nonce);
        if (be.first_fence_lines !== undefined) assert.deepEqual(b.fences[0].lines, be.first_fence_lines);
        if (be.line_count !== undefined) assert.equal(b.lines.length, be.line_count);
        if (be.edge_depths !== undefined) {
          const gotDepths = b.lines.map((ln) => {
            const parsed = parseEdgeDepth(ln);
            assert.ok(parsed, `expected edge line, got ${JSON.stringify(ln)}`);
            return parsed.depth;
          });
          assert.deepEqual(gotDepths, be.edge_depths);
        }
      }
      return;
    }

    if (vec.kind === "nonce") {
      for (const tc of vec.cases) {
        const got = pickSafeNonce(tc.body, tc.seed);
        assert.equal(got, tc.expected_nonce);
        const payload = `@file pkg/test.go 1-2/2\n${writeNonceBlock(tc.body, tc.seed)}`;
        if (tc.verify_roundtrip_blocks) {
          const blocks = parseRen(payload);
          assert.equal(blocks.length, tc.verify_roundtrip_blocks);
          assert.equal(blocks[0].fences[0].nonce, tc.expected_nonce);
          assert.deepEqual(blocks[0].fences[0].lines, tc.verify_roundtrip_fence_lines);
        }
      }
      return;
    }

    if (vec.kind === "sanitize") {
      for (const tc of vec.cases) {
        assert.equal(sanitizeSingleLineValue(tc.input), tc.expected_single_line);
        assert.equal(sanitizeUntrustedSingleLine(tc.input), tc.expected_untrusted);
        assert.equal(formatUntrustedLine(tc.input), tc.expected_formatted);
      }
      return;
    }

    if (vec.kind === "truncate") {
      const got = capNonceOutputCleanly(vec.input, vec.max_bytes);
      assert.equal(got, vec.expected);
      assert.ok(Buffer.byteLength(got, "utf8") <= vec.max_bytes);
      const blocks = parseRen(got);
      assert.ok(blocks.length > 0);
      return;
    }

    assert.fail(`Unknown vector kind: ${vec.kind}`);
  });
}

function collectRenFiles(dir) {
  const results = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...collectRenFiles(full));
    } else if (entry.isFile() && entry.name.endsWith(".ren")) {
      results.push(full);
    }
  }
  return results.sort();
}

test("examples corpus: every .ren file parses cleanly", () => {
  const files = collectRenFiles(EXAMPLES_ROOT);
  assert.ok(files.length >= 18, `expected >= 18 .ren files, found ${files.length}`);
  for (const file of files) {
    const raw = fs.readFileSync(file, "utf8");
    const blocks = parseRen(raw);
    assert.ok(blocks.length > 0, `${file} produced 0 blocks`);
  }
});

test("ReadIntervalLedger 4-state compaction lifecycle", () => {
  const ledger = new ReadIntervalLedger();
  ledger.record("", "./pkg/auth/validator.go", 1, 25, 1, false);
  ledger.record("head", "pkg/auth/validator.go", 20, 50, 2, true);

  assert.deepEqual(ledger.isCovered("head", "pkg/auth/validator.go", 10, 45), {
    covered: true,
    turn: 2,
  });
  assert.deepEqual(ledger.isCovered("head", "pkg/auth/validator.go", 10, 45, true), {
    covered: false,
    turn: 0,
  });
  assert.deepEqual(ledger.isCovered("head", "pkg/auth/validator.go", 20, 45, true), {
    covered: true,
    turn: 2,
  });
  assert.deepEqual(ledger.isCovered("base", "pkg/auth/validator.go", 20, 45), {
    covered: false,
    turn: 0,
  });

  ledger.markCompacted(2);
  assert.deepEqual(ledger.isCovered("head", "pkg/auth/validator.go", 10, 45), {
    covered: false,
    turn: 0,
  });
  assert.deepEqual(ledger.isCovered("head", "pkg/auth/validator.go", 20, 50), {
    covered: true,
    turn: 2,
  });

  assert.equal(
    formatElisionStub(11, 44, 2),
    "[lines 11-44 already shown in Turn 2 — re-request explicitly if needed]",
  );
  assert.equal(
    formatElisionStub(11, 11, 2),
    "[line 11 already shown in Turn 2 — re-request explicitly if needed]",
  );
});
