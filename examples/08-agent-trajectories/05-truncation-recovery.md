# Trajectory 05: Truthful Byte-Budget Truncation Recovery

**Pattern:** Tool response hits `maxBytes` mid-fence -> producer rewrites `@file` range to `1-80/420 truncated` and emits `[truncated]\n>>>NNNNNN` -> agent notices truncation and requests continuation window `81-160`.

---

## Turn 1 — Agent Requests `pkg/ledger/reconcile.go` and Receives a Byte-Capped Response

**Tool Response (`sREN`):**
```text
@file pkg/ledger/reconcile.go 1-80/420 changed=65-118 truncated
<<<482917
1 package ledger
2 
...
78 func (r *Reconciler) ApplyAdjustment(ctx context.Context, adj Adjustment) error {
79 	r.mu.Lock()
80 	if adj.AmountCents == 0 {
[truncated]
>>>482917
```

**Agent Reasoning:**
- Notice two clear structural cues:
  1. Line 0 says `1-80/420 changed=65-118 truncated`, while the changed span extends to line `118`.
  2. The nonce fence closed cleanly with `[truncated]` followed by `>>>482917`.
- I cannot see whether `r.mu.Unlock()` is deferred or released on the early-return path at lines `81-118`! Guessing a deadlock without reading lines `81-160` would be irresponsible. I will request the continuation window `81-160`.

---

## Turn 2 — Agent Requests Lines `81-160` of `pkg/ledger/reconcile.go`

**Tool Response (`sREN`):**
```text
@file pkg/ledger/reconcile.go 81-120/420 changed=65-118
<<<482917
81 		return ErrZeroAdjustment
82 	}
83 	defer r.mu.Unlock()
84 	return r.store.InsertAdjustment(ctx, adj)
85 }
>>>482917
```

**Agent Reasoning:**
- Now the defect is 100% verified:
  - `r.mu.Lock()` executes at line `79`.
  - If `adj.AmountCents == 0`, line `81` returns `ErrZeroAdjustment` **before** `defer r.mu.Unlock()` at line `83` is ever registered, permanently deadlocking `r.mu`!

---

## Final Agent Output

> **Finding (High — Mutex Leak / Deadlock on Early Return):** In `Reconciler.ApplyAdjustment` (`pkg/ledger/reconcile.go:79-83`), `r.mu.Lock()` is acquired on line 79, but `defer r.mu.Unlock()` is not registered until line 83. When `adj.AmountCents == 0` (lines 80–82), the function returns `ErrZeroAdjustment` without unlocking `r.mu`, permanently deadlocking subsequent calls. Move `defer r.mu.Unlock()` immediately after `r.mu.Lock()` on line 80.
