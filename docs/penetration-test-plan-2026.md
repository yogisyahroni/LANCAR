# Penetration Test Plan: TEMBUS (SEC-2026-104)

Status: plan ready, engagement not yet executed. Executing it requires an authorized external
tester or internal red team, which is an owner action (see
`docs/task-evidence/SEC-2026-104.md`).

## 1. Targets

Staging environment served through the Cloudflare tunnel. Production is out of scope for the
first pass.

| Surface | URL | Notes |
| --- | --- | --- |
| Backend API | `https://api.bawain.my.id` | mobile/web API, authenticated admin API, provider callbacks |
| Customer web | `https://app.bawain.my.id` | customer UI |
| Admin dashboard | `https://admin.bawain.my.id` | admin UI, API origin is the backend API |
| Merchant dashboard | `https://merchant.bawain.my.id` | merchant UI and merchant API |
| Landing | `https://bawain.my.id` | public content surface |

Endpoint families and the controls each is expected to enforce are listed in
`docs/security/public-api-inventory.md`. The tester should treat that table as the control
contract to attack, in particular:

- `/auth/*` and `/api/v1/auth/*`: credential abuse, OTP abuse, session and cookie handling.
- `/api/v1/customer/orders/*` and order tracking: object ownership, share tokens, cross-order
  access.
- Customer mutations and payment initiation: idempotency, replay, amount and state authority.
- `/api/internal/*`: service-to-service authentication, scope, constant-time comparison.
- `/admin/*`: role allow-list, TOTP on high-impact mutations, audit trail, redaction.
- Provider callbacks (payment, logistics): signature verification, replay, unknown-state
  handling.

## 2. Objectives

1. Determine whether an unauthenticated attacker can reach data or money.
2. Determine whether an authenticated customer can reach another customer's order, address,
   phone number or payment state.
3. Determine whether a merchant or support role can escalate to admin capability.
4. Verify that the controls in the API inventory actually hold under abuse (rate limit,
   idempotency, signature verification, WAF signature guard).
5. Produce a remediation list ranked by CVSS 3.1 with reproducible steps.

## 3. Method

- Black-box first pass over the five hosts, then grey-box with a staging account set and
  read-only source access if the vendor requires it for taint confirmation.
- Manual testing is required for the business-logic, authorization and payment-state cases;
  scanner-only output is not an acceptable deliverable for those classes.
- Automated scanning is allowed but must be rate-limited to the agreed request budget.

## 4. Test accounts and data

To be provisioned before the engagement starts, on staging only:

| Role | Purpose |
| --- | --- |
| customer A | baseline customer account with at least one completed and one active order |
| customer B | second customer account, used to test cross-tenant access |
| merchant M | merchant account with settlements and menu data |
| support S | non-admin operator role |
| admin X | admin role, used only to confirm privilege boundaries from the other side |

All accounts use synthetic data. No real customer PII, no real phone numbers, no real payment
instruments.

## 5. Rules of engagement

Allowed:

- Any request against the five hosts above with the provisioned accounts.
- Attempting authorization bypass, injection, business-logic abuse, race conditions and replay.
- Reading data that the tester's own accounts can reach, and proving cross-account access with
  a minimal proof (for example one field of customer B's order, not a bulk dump).

Not allowed:

- Denial of service, stress or volumetric testing against staging or production.
- Attacks on third parties: Xendit, J&T, Zenziva, Verihubs, Google, Apple, Cloudflare, or any
  other provider. Provider integrations are tested through our own endpoints only.
- Social engineering, phishing, physical access.
- Modifying or deleting data beyond the tester's own test records, except where a destructive
  action is the only proof of a vulnerability and it is approved in writing beforehand.
- Persisting access, installing backdoors, or leaving test artifacts in place after the window.
- Testing production without a separate written authorization.

Stop conditions: if the tester encounters real user data, stops and reports immediately without
copying it. If an action could affect availability, stop and ask.

Window and contact: agreed per engagement, with a named contact on our side reachable during
testing hours and an escalation path for critical findings (report within 2 hours, do not wait
for the final report).

## 6. Credentials and evidence handling

- Test account passwords are delivered through a password manager share, never in chat or email
  body, and rotated after the engagement.
- No production secret, API key, signing key or database credential is provided to the tester.
- Evidence containing cookies, tokens or PII is redacted before it leaves the tester: mask
  cookie values, mask phone numbers and emails other than the tester's own accounts.
- Screenshots and request captures are transferred over an encrypted channel.
- Reports and evidence are retained for 90 days after sign-off, then deleted, unless a finding
  requires longer retention for a fix verification.

## 7. Deliverables

1. Executive summary with the overall risk position.
2. Findings, each with: title, CVSS 3.1 vector and score, affected endpoint, preconditions,
   reproduction steps, request/response evidence, business impact, remediation guidance.
3. A retest report after remediation, per finding, with pass or fail.
4. Raw scanner output as an appendix, clearly separated from manual findings.

## 8. Out of scope for the first engagement

- Cloud-side infrastructure: VPC, managed database, object storage, Cloudflare account and
  edge ruleset configuration.
- Multi-region failover and disaster recovery.
- Android and iOS client binaries.
- Anything requiring a production account.

## 9. Exit criteria

The engagement is complete when every finding is either remediated and retested, or explicitly
accepted as residual risk with a written owner decision recorded in
`docs/security/vulnerability-management.md`.
