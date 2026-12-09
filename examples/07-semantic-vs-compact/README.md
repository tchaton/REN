# Semantic REN (`sREN`) vs Compact REN (`REN-Compact`)

REN v1.0 defines two wire-compatible profiles that share identical framing, security, truncation, and parser rules:

- **[`semantic.ren`](semantic.ren)** — **`sREN` (`ren/1.0`, Normative Default):** Self-documenting labels (`total=18 shown=2 truncated`, `local_guards=`, `local_guards_detected=none`, `guard_scope=local_body_only`, `omitted_comments=1-5`, `returns_error`, `evidence=ast`). Achieves **100% zero-shot (`K0`) LLM comprehension** and cuts LLM reasoning tokens by `-32.7%` at just `+0.22%` wire token cost.
- **[`compact.ren`](compact.ren)** — **`REN-Compact` (`ren-compact/1.0`, Optional):** Lossless 1:1 shorthand (`2/18 truncated`, `g=`, `g=none`, `scope=local_body_only`, `c-`, `ret=err`, positional evidence) for bandwidth-constrained pipelines that supply `>= K2` prompt documentation.

Both files encode the **exact same semantic payload** and parse cleanly with the same zero-dependency REN v1.0 parser.
