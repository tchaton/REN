# REN v1.0 Conformance Suite

[`vectors.json`](vectors.json) contains the **12 normative cross-language test vectors (`TV-01`–`TV-12`)** that every conforming REN v1.0 parser, emitter, sanitizer, and byte-budget truncator MUST pass.

## Vector Categories

| Category | Vectors | What It Verifies |
| :--- | :--- | :--- |
| **`parse`** | `TV-01`, `TV-03`, `TV-07`, `TV-08`, `TV-09`, `TV-10`, `TV-11` | Streaming 3-state parsing, zero-escape JSX/generics/backticks, multi-hop caller indent depths `[1, 2, 3]`, quoted paths & attributes, forward-compatibility with `@x-*` / `x_*`, `REN-Compact` profile parsing, and strict unclosed-fence error rejection (`TV-10`). |
| **`nonce`** | `TV-02` | Collision-free seed preservation (`482917`), deterministic coprime rotation (`107921 mod 900000` -> `590838`) on both `>>>482917` and `<<<482917` collisions, and opaque parse round-trip preventing injected `@signal` directives. |
| **`sanitize`** | `TV-04` | Stripping all 12 Unicode BiDi control runes (CVE-2021-42574), collapsing `\r`/`\n`/`\t` to single spaces, removing ASCII CTL (`< 0x20`, `0x7F`), and neutralizing leading `@`, `#`, `<<<`, `>>>` with `\`. |
| **`truncate`** | `TV-05`, `TV-06`, `TV-12` | Truthful mid-fence header rewrite for space-separated `@file path S-E/T` (`TV-05`) and colon-joined `@file path:S-E/T [prod]` (`TV-06`), mandatory `[truncated]\n>>>NNNNNN\n` fence closure, and outside-fence `[truncated]` termination (`TV-12`). |

## Running Conformance Tests Across All Reference SDKs

```bash
(cd ../sdks/go && go test -race -v ./...)
(cd ../sdks/python && python3 -m unittest discover -s tests -v)
(cd ../sdks/typescript && node --test test/conformance.test.mjs)
```
