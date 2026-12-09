# Changelog

All notable changes to the **Repository Evidence Notation (REN)** specification, conformance suite, and reference SDKs will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the specification adheres to semantic versioning (`MAJOR.MINOR.PATCH`).

## [1.0.0-draft] — 2026-12-09

### Added
- **Normative Specification (`SPECIFICATION.md`, `REN-SPEC-1.0`)** defining:
  - Semantic REN (`sREN`, `ren/1.0`) as the default wire profile and `REN-Compact` (`ren-compact/1.0`) as the lossless 1:1 shorthand profile.
  - Collision-verified 6-digit numeric nonce fencing (`<<<NNNNNN` ... `>>>NNNNNN`) with deterministic coprime rotation stride `107921`.
  - Single-line untrusted metadata sanitization, 12-rune Unicode BiDi (Trojan Source) stripping, and `~ ` prose isolation with column-0 token neutralization (`\@`, `\#`, `\<<<`, `\>>>`).
  - Default-omitting epistemic provenance (`side=head`, `role=prod`, `resolution=ast`, `coverage=complete`) and four mandatory epistemic guardrails.
  - Truthful byte-budget truncation & fence closure protocol (`capNonceOutputCleanly`) supporting both space-separated and colon-joined `@file` headers.
  - Optional compaction-aware stateful session deduplication extension (`ren-dedup/1.0`).
  - LLM prompt disclosure ladder (`K0`–`K4`) with strict KV-cache invariance.
- **Formal Grammar (`grammar/ren-1.0.abnf`)**: Standalone RFC 5234 ABNF grammar.
- **Prompt Templates (`prompts/`)**: Ready-to-use `K1`, `K2`, `K3`, and `K4` system prompt blocks.
- **Machine-Readable Discovery Index (`llms.txt`)**: Canonical reading order and 25-line dense reference sheet.
- **Polyglot Example Corpus (`examples/`)**: Validated `.ren` payloads spanning Go, TypeScript/TSX, Python, Rust, SQL, Terraform, YAML, and Shell, plus 5 end-to-end multi-turn agent reasoning trajectories.
- **Cross-Language Conformance Suite (`conformance/vectors.json`)**: 12 normative test vectors (`TV-01`..`TV-12`).
- **Zero-Dependency Reference SDKs**:
  - Go (`sdks/go`)
  - Python (`sdks/python`)
  - TypeScript / Node.js (`sdks/typescript`)
- **Continuous Integration (`.github/workflows/ci.yml`)**: Automated cross-SDK conformance and example-corpus validation.
