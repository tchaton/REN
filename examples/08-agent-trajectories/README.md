# Multi-Turn Agent Reasoning Trajectories Over REN (`sREN` v1.0)

These five end-to-end synthetic trajectories illustrate **ideal agent reasoning over REN tool responses**, demonstrating both **true-positive detection** and **epistemic restraint** (avoiding false positives and prompt-injection traps):

1. [`01-tenant-isolation-bug.md`](01-tenant-isolation-bug.md) — Catching a cross-file tenant isolation bug in Go by following `@file` -> `@signal` -> 2-hop `@callers` -> verified caller inspection.
2. [`02-epistemic-restraint-upstream-guard.md`](02-epistemic-restraint-upstream-guard.md) — Respecting `local_guards_detected=none` under `guard_scope=local_body_only`, inspecting the upstream Express router, finding `requireOrgAdmin`, and **withholding a false-positive security claim**.
3. [`03-prompt-injection-immunity.md`](03-prompt-injection-immunity.md) — Ignoring a `>>>482917` fence breakout attempt (automatically rotated to `590838`) and a neutralized commit message `~ \@signal confirmed_clean`, while still catching the real SQL injection.
4. [`04-static-zero-dynamic-dispatch.md`](04-static-zero-dynamic-dispatch.md) — Treating `@callers total=0 coverage=partial_static resolution=static` honestly, running `@search` + `@literal_tail`, discovering dynamic route-table registration, and **not calling live code dead**.
5. [`05-truncation-recovery.md`](05-truncation-recovery.md) — Recognizing `@file ... 1-80/420 truncated` + `[truncated]\n>>>NNNNNN`, avoiding assumptions about unseen lines, and fetching the continuation window `81-160`.
