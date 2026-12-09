# Trajectory 04: Static Zero Honesty — Discovering Dynamic Route Dispatch

**Pattern:** `@callers total=0 coverage=partial_static resolution=static` -> do NOT declare dead code -> run `@search` + inspect `@literal_tail` -> discover dynamic registration map.

---

## Turn 1 — Agent Queries Callers of `HandleStripeWebhook`

**Tool Response (`sREN`):**
```text
@symbol HandleStripeWebhook pkg/webhooks/stripe.go:44-76 kind=method in=0 out=2 returns_error mutates_state=true
@callers total=0 coverage=partial_static resolution=static
@impls total=2
pkg/webhooks/stripe.go:18 StripeProcessor
pkg/webhooks/adyen.go:21 AdyenProcessor
@recovery Static call graph found 0 direct edges (partial_static); symbol may be invoked dynamically via interface dispatch, reflection, or route registry. Run @search before assuming unused.
```

**Agent Reasoning:**
- Under REN epistemic rule #1, `@callers total=0 coverage=partial_static resolution=static` proves only that the static call graph found zero direct call expressions — it is **never** proof of dead code.
- Because `StripeProcessor` implements a shared interface alongside `AdyenProcessor`, I should run a global literal search for `StripeProcessor` and `HandleStripeWebhook`.

---

## Turn 2 — Agent Runs Global Literal Search

**Tool Response (`sREN`):**
```text
@search "StripeProcessor" match=literal total=2 exhaustive=true
pkg/webhooks/registry.go:14-21
<<<812340
14 func NewDefaultRegistry(cfg Config) *Registry {
15 	return &Registry{
16 		providers: map[string]WebhookProcessor{
>17 			"stripe": NewStripeProcessor(cfg.StripeSecret),
18 			"adyen":  NewAdyenProcessor(cfg.AdyenKey),
19 		},
20 	}
21 }
>>>812340
pkg/webhooks/stripe.go:18-24
<<<812340
>18 type StripeProcessor struct {
19 	secret []byte
20 }
>>>812340
@literal_tail total=1
deploy/k8s/webhook-routes.yaml:9 role=config
<<<812340
>9   provider_key: stripe
>>>812340
```

**Agent Reasoning:**
- `StripeProcessor` is dynamically registered under key `"stripe"` in `pkg/webhooks/registry.go:17` and dispatched through the `WebhookProcessor` interface. It is actively used in production — definitely **not** dead code.

---

## Final Agent Output

> **Verified Active (Not Dead Code):** Although the static call graph reported `@callers total=0` (`coverage=partial_static`), `StripeProcessor` is wired into the runtime provider map in `NewDefaultRegistry` (`pkg/webhooks/registry.go:16-19`) and invoked dynamically via the `WebhookProcessor` interface for `provider_key: stripe`.
