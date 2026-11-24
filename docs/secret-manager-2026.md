# Secret Manager Integration — TEMBUS (SEC-2026-102)

## Rekomendasi: HashiCorp Vault (self-hosted di Docker) atau AWS Secrets Manager

Mulai dengan Vault self-hosted (compose profile) untuk dev/staging; migrasi ke cloud SM untuk production.

## Action Items
- [ ] Provision Vault container (compose profile vault).
- [ ] Migrasi secret dari `.env` ke Vault (JWT_SECRET, MIDTRANS_*, TOMTOM_*, FIREBASE_*, AWS_*, XENDIT_*, FLIP_*).
- [ ] Inject via env di runtime (Vault agent sidecar atau init container).
- [ ] Secret rotation automation (Vault lease + renewal).
- [ ] Evidence: Vault config + rotation test + audit log.

## Catatan
- Jangan commit secret. Pakai `.env.example` dengan placeholder.
- Vault seal/unseal procedure didokumentasikan.