# Contributing to REN

Thank you for contributing to **Repository Evidence Notation (REN)**! REN is designed to be a minimal, durable, vendor-neutral standard for delivering repository evidence to LLMs and automated software engineering agents.

---

## Ways to Contribute

1. **Conformance Test Vectors (`conformance/vectors.json`)**
   - Add edge-case inputs for parsing, nonce collision rotation, BiDi/prose sanitization, or byte-budget truncation.
   - Every new vector must be verified against **all** reference SDKs in `sdks/`.

2. **New Language SDKs (`sdks/<language>/`)**
   - Community SDKs in Rust (`ren-core`), Java, Ruby, C++, Swift, C#, or Zig are strongly encouraged.
   - Reference SDK requirements:
     - **Zero third-party runtime dependencies** (standard library only).
     - Implement the full core surface: `parse`, `pickSafeNonce`, `writeNonceBlock`, `sanitizeSingleLineValue`, `sanitizeUntrustedSingleLine`, `capNonceOutputCleanly`, `parseHeaderTokens`, and `ReadIntervalLedger`.
     - Run and pass **100%** of `conformance/vectors.json` AND parse every `.ren` file under `examples/`.
     - Add a CI job in `.github/workflows/ci.yml`.

3. **Polyglot Examples & Agent Trajectories (`examples/`)**
   - All examples must use 100% synthetic, original code (no proprietary codebases, real private repo names, or private identifiers).
   - Every `.ren` file must parse cleanly under all reference SDKs.

4. **Standard & Extension Proposals**
   - **Experimental / Vendor Directives:** Always prototype custom directives under `@x-<namespace>-<name>` (e.g., `@x-acme-coverage`, `@x-sec-taint`) and custom attributes under `x_<name>` (e.g., `x_sha=...`).
   - **Core Spec Changes:** Open an issue describing the motivation, BPE token impact, epistemic implications, and backward-compatibility impact against `REN-SPEC-1.0`. Breaking changes to nonce fencing (`<<<NNNNNN`/`>>>NNNNNN`), `~ ` untrusted prose rules, or column-0 `@` anchoring require a major version bump (`2.0`).

---

## Local Verification

Run all three reference conformance suites before opening a pull request:

```bash
# Go SDK
(cd sdks/go && go vet ./... && go test -race -v ./...)

# Python SDK
(cd sdks/python && python3 -m unittest discover -s tests -v)

# TypeScript / Node.js SDK
(cd sdks/typescript && node --test test/conformance.test.mjs)
```

---

## Licensing

All contributions are submitted under the [Apache License 2.0](LICENSE).
