# REN v1.0 Polyglot Example Corpus

Every `.ren` file in this directory is a **100% synthetic, real-world-style repository evidence payload** that is continuously parsed and validated across all three reference SDKs (Go, Python, and TypeScript).

## Directory Index

| Directory | Focus | Files |
| :--- | :--- | :--- |
| [`01-file-reads/`](01-file-reads/) | `@file` windows across Go, TSX, Python, Rust, SQL, Terraform, YAML, Shell | 5 `.ren` payloads |
| [`02-call-graphs-and-symbols/`](02-call-graphs-and-symbols/) | Multi-hop `@callers`, `@tree` + `@snippet`, `@callees` traits, static-zero honesty & `@impls`/`@state` | 3 `.ren` payloads |
| [`03-refs-and-search/`](03-refs-and-search/) | Semantic `@refs` (`@defs`/`@writers`/`@readers`/`@tests`) and `@search` + `@recovery` + `@literal_tail` + `@ambiguous` | 2 `.ren` payloads |
| [`04-diffs-and-history/`](04-diffs-and-history/) | `@diff`/`@hunk` unified hunks and `@history`/`@commit`/`@prior_revert` with `~ ` untrusted prose | 2 `.ren` payloads |
| [`05-repo-layout-and-batches/`](05-repo-layout-and-batches/) | `@tree`, `@files`, `@dir`, `@outline`, `@next`, and `@batch` multi-tool envelopes | 2 `.ren` payloads |
| [`06-security-and-edge-cases/`](06-security-and-edge-cases/) | Nonce collision rotation, BiDi/prose neutralization, mid-fence truncation, `ren-dedup/1.0`, quoted paths & `@x-` extensions | 5 `.ren` payloads |
| [`07-semantic-vs-compact/`](07-semantic-vs-compact/) | Lossless 1:1 translation between `sREN` (`ren/1.0`) and `REN-Compact` (`ren-compact/1.0`) | `README.md` + 2 `.ren` payloads |
| [`08-agent-trajectories/`](08-agent-trajectories/) | Complete multi-turn agent reasoning walkthroughs (bugs, false-positive avoidance, injection immunity, dynamic dispatch, truncation recovery) | `README.md` + 5 `.md` trajectories |
