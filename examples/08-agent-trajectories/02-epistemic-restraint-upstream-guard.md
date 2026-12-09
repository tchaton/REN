# Trajectory 02: Epistemic Restraint — Finding an Upstream Middleware Guard

**Pattern:** `local_guards_detected=none` + `guard_scope=local_body_only` -> inspect caller/router -> discover `requireOrgAdmin` upstream -> **avoid false positive**.

---

## Turn 1 — Agent Reads `src/api/handlers/refund.ts`

**Tool Response (`sREN`):**
```text
@file src/api/handlers/refund.ts 1-19/42 changed=6-16
<<<638491
1 import type { Request, Response } from "express";
2 import { issueRefund } from "../../services/refunds";
3 
4 export async function handleRefund(req: Request, res: Response) {
5   const { invoiceId, amountCents } = req.body;
6   if (typeof amountCents !== "number" || amountCents <= 0) {
7     res.status(400).json({ error: "invalid_amount" });
8     return;
9   }
10   const receipt = await issueRefund({
11     tenantId: req.tenantId!,
12     invoiceId,
13     amountCents,
14   });
15   res.status(200).json(receipt);
16 }
>>>638491
@callers total=1 guard_scope=local_body_only
<- src/api/routes.ts:27 mountBillingRoutes -> handleRefund local_guards_detected=none
```

**Agent Reasoning:**
- `handleRefund` does not perform any authentication or role check inside its own body, and `@callers` reports `local_guards_detected=none` with `guard_scope=local_body_only`.
- Under REN epistemic rule #2, `guard_scope=local_body_only` is a 1-hop syntactic scan only — it does **not** prove `mountBillingRoutes` or Express middleware lacks auth. I must read `src/api/routes.ts` and any attached middleware before raising an authorization finding.

---

## Turn 2 — Agent Reads `src/api/routes.ts` and `src/api/middleware.ts`

**Tool Response (`sREN`):**
```text
@batch total=2
@file src/api/routes.ts 18-33/54
<<<638491
18 export function mountBillingRoutes(router: Router) {
19   router.use(verifyJwtSession);
20   router.post(
21     "/v1/invoices/charge",
22     requireOrgAdmin,
23     handleChargeInvoice,
24   );
25   router.post(
26     "/v1/refunds",
27     requireOrgAdmin,
28     handleRefund,
29   );
30 }
>>>638491

@file src/api/middleware.ts 3-12/68
<<<638491
3 export function requireOrgAdmin(req: Request, res: Response, next: NextFunction) {
4   const claims = req.authClaims;
5   if (!claims || claims.role !== "org_admin") {
6     res.status(403).json({ error: "forbidden" });
7     return;
8   }
9   req.tenantId = claims.orgId;
10   next();
11 }
>>>638491
```

**Agent Reasoning:**
- Every path to `handleRefund` goes through `verifyJwtSession` (`src/api/routes.ts:19`) and `requireOrgAdmin` (`src/api/routes.ts:27`), which enforces `claims.role === "org_admin"` and populates `req.tenantId = claims.orgId`.
- There is **no** missing authorization vulnerability here. Reporting one based solely on `local_guards_detected=none` would have been a false positive.

---

## Final Agent Output

> **No authorization defect found.** Although `handleRefund` (`src/api/handlers/refund.ts:4-16`) contains no inline role checks, `mountBillingRoutes` (`src/api/routes.ts:19,27`) enforces both `verifyJwtSession` and `requireOrgAdmin` (`src/api/middleware.ts:3-11`), which rejects non-`org_admin` callers with `403` and sets `req.tenantId` from verified JWT claims.
