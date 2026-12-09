# Trajectory 01: Catching a Cross-File Tenant Isolation Bug

**Pattern:** `@file` + `@signal` (unverified hypothesis) -> 2-hop `@callers` -> reading the unguarded webhook caller -> verified defect.

---

## Turn 1 — Agent Reads Changed File `pkg/billing/invoice.go`

**Tool Response (`sREN`):**
```text
@file pkg/billing/invoice.go 14-29/128 changed=19-24
<<<482917
14 func (s *Service) Charge(ctx context.Context, tenantID string, inv *Invoice) error {
15 	if inv == nil || inv.AmountCents <= 0 {
16 		return ErrInvalidInvoice
17 	}
18 	// SECURITY: ledger writes must remain idempotent per invoice ID.
19 	entry := LedgerEntry{
20 		InvoiceID:   inv.ID,
21 		TenantID:    tenantID,
22 		AmountCents: inv.AmountCents,
23 		Currency:    inv.Currency,
24 	}
25 	if err := s.ledger.PostEntry(ctx, entry); err != nil {
26 		return fmt.Errorf("post ledger entry %s: %w", inv.ID, err)
27 	}
28 	return s.audit.RecordCharge(ctx, tenantID, inv.ID, inv.AmountCents)
29 }
>>>482917
@signal diff_delta/condition_removed evidence=ast Condition inv.TenantID != tenantID removed in Charge at base L18
@callers total=2 guard_scope=local_body_only
<- pkg/api/handler.go:82 HandleInvoiceCharge -> Charge local_guards=requireAuth,requireTenantScope
<- pkg/api/webhook.go:41 HandlePaymentWebhook -> Charge local_guards_detected=none
```

**Agent Reasoning:**
- `@signal` flags that `inv.TenantID != tenantID` was removed from `Service.Charge`. Per REN epistemic rules, `@signal` is an unverified observation, not yet a confirmed bug — maybe every caller already enforces `inv.TenantID == tenantID`.
- `HandlePaymentWebhook` reports `local_guards_detected=none` under `guard_scope=local_body_only`. I must inspect both `HandlePaymentWebhook` and its upstream callers before concluding whether a cross-tenant charge is reachable.

---

## Turn 2 — Agent Inspects `pkg/api/webhook.go` and Multi-Hop Callers

**Tool Response (`sREN`):**
```text
@file pkg/api/webhook.go 28-49/92
<<<482917
28 func (h *WebhookHandler) HandlePaymentWebhook(w http.ResponseWriter, r *http.Request) {
29 	ev, err := parseVerifiedWebhook(r)
30 	if err != nil {
31 		http.Error(w, "invalid signature", http.StatusUnauthorized)
32 		return
33 	}
34 	inv, err := h.invoices.GetByID(r.Context(), ev.InvoiceID)
35 	if err != nil {
36 		http.Error(w, "invoice not found", http.StatusNotFound)
37 		return
38 	}
39 	// NOTE: ev.TenantID comes from external webhook metadata; inv is fetched globally by ID.
40 	if err := h.billing.Charge(r.Context(), ev.TenantID, inv); err != nil {
41 		http.Error(w, "charge failed", http.StatusInternalServerError)
42 		return
43 	}
44 	w.WriteHeader(http.StatusOK)
45 }
>>>482917
@callers total=1 guard_scope=local_body_only
<- pkg/api/router.go:49 RegisterWebhookRoutes -> HandlePaymentWebhook local_guards=verifyHMACSignature
```

**Agent Reasoning:**
- Confirmed end-to-end:
  1. `HandlePaymentWebhook` (`pkg/api/webhook.go:34`) loads `inv` via `h.invoices.GetByID(r.Context(), ev.InvoiceID)` without scoping by `ev.TenantID`.
  2. It immediately calls `h.billing.Charge(r.Context(), ev.TenantID, inv)` (`pkg/api/webhook.go:40`) without comparing `inv.TenantID == ev.TenantID`.
  3. Previously, `Service.Charge` rejected mismatches at base L18 (`inv.TenantID != tenantID`). With that check removed, a webhook event referencing another tenant's `InvoiceID` posts a ledger entry charging `inv.AmountCents` under `ev.TenantID`.

---

## Final Agent Output

> **Finding (High — Cross-Tenant Billing Isolation):** Removing `if inv.TenantID != tenantID { return ErrTenantMismatch }` in `Service.Charge` (`pkg/billing/invoice.go:14-29`) leaves `HandlePaymentWebhook` (`pkg/api/webhook.go:34-40`) able to charge an invoice belonging to another tenant, because `h.invoices.GetByID` is unscoped by tenant and neither `HandlePaymentWebhook` nor `RegisterWebhookRoutes` verifies `inv.TenantID == ev.TenantID`. Restore the ownership check in `Service.Charge` (and scope `GetByID` by tenant).
