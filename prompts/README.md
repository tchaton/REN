# REN LLM Prompt Disclosure Levels (`K0`–`K4`)

Semantic REN (`sREN`, `ren/1.0`) is designed to be readable zero-shot (`K0`) by frontier models, while allowing agent builders to tune the amount of explicit grammar, security, and epistemic guidance placed in the static system prompt.

## Disclosure Ladder

| Level | Approx. Cost | File | When to Use |
| :--- | ---: | :--- | :--- |
| **`K0`** | `0` tokens | *(none)* | Zero-shot frontier models consuming `sREN` |
| **`K1`** | ~`35` tokens | [`k1.md`](k1.md) | Ultra-tight prompt budgets; minimum security + epistemic rules |
| **`K2`** *(Default)* | ~`120` tokens | [`k2.md`](k2.md) | **Recommended production default** — best accuracy/reasoning-token balance |
| **`K3`** | ~`240` tokens | [`k3.md`](k3.md) | Smaller, distilled, or non-code-specialized models (`K2` + 1 canonical example) |
| **`K4`** | ~`380` tokens | [`k4.md`](k4.md) | High-assurance security, compliance, or audit loops (`K3` + 5-item misinterpretation guardrails) |

## Critical Invariant: Cross-Session KV-Cache Preservation

> **NEVER embed a runtime 6-digit nonce value (e.g., `482917`) inside your static system prompt.**

Runtime nonces are generated per session or per block and rotate automatically on collision. Putting a dynamic nonce into the system prompt invalidates prefix KV-caching across sessions and tasks. Always keep the static placeholder `<<<N`...`>>>N` verbatim as written in `k1.md`–`k4.md`.
