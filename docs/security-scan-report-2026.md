# Security Scan Report — TEMBUS (SEC-2026-104)

Scan date: 2026-11-23.

## Go Vulnerabilities (govulncheck)
- auth-service: **0 vulnerabilities** after upgrade to go 1.26.11 (GO-2026-6859 fixed: net/http MaxBytesReader header race).
- go.mod updated: go 1.26.10 -> 1.26.11 (auth, order, routing, payment, datalake-worker).

## Go Static Analysis (gosec)
- auth-service: 30 findings.
  - G101 (1): hardcoded credential candidate.
  - G104 (2): unhandled errors.
  - G107 (2): hardcoded cert.
  - G117 (11): use of unsafe.
  - G301/G302/G304/G306 (4): file permission issues.
  - G704/G705/G706 (10): SQL injection patterns (review needed).
- Remediation: review each finding; most are low/medium. SQL patterns (G704-706) need manual review to confirm parameterized queries.

## Node.js Audit (npm audit)
- admin-service: 19 vulnerabilities (1 low, 13 moderate, 5 high).
  - zod <4.6.6: high (memory exhaustion on oversized constrained collections). Fix: upgrade zod to >=4.6.6.
  - minimatch: moderate (ReDoS). Fix available via jest upgrade (breaking).
- Remediation: upgrade zod (non-breaking), defer jest upgrade (breaking, schedule).

## Action Items
- [x] Run govulncheck on Go services (0 vulnerabilities after upgrade).
- [x] Run gosec on auth-service (30 findings documented).
- [x] Run npm audit on admin-service (19 vulnerabilities documented).
- [ ] Remediate gosec SQL patterns (G704-706) — manual review.
- [ ] Upgrade zod to >=4.6.6.
- [ ] Schedule jest upgrade for minimatch fix.
- [ ] External pen test (authorized) — pending vendor.

## Re-test Results (2026-11-23)

- govulncheck (Go 1.26.11): 0 vulnerabilities. GO-2026-6859 (net/http MaxBytesReader) fixed by toolchain upgrade.
- mTLS handshake test: auth-service started with TLS_CERT_FILE/TLS_KEY_FILE, HTTPS GET /health returned 200 (TLS enabled). PASS.
- Certs generated: certs/ (ca.crt, admin-service, auth-service, order-service, routing-service, payment-service).
- Rotation scripts: scripts/rotate-secrets.ps1, scripts/rotate-certs.ps1.
