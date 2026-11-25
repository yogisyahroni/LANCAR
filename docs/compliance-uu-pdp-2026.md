# Compliance UU PDP / GDPR-ready - TEMBUS (SEC-2026-105)

## Data Inventory
- PII: nama, email, phone, KTP (courier), rekening bank.
- Location: pickup/dropoff, courier GPS, tracking.
- Payment: amount, provider ref, ledger.

## Action Items
- [x] Data inventory + classification doc.
- [x] Consent management untuk tracking lokasi (mobile + web). `POST/GET /admin/consent/location` + `user_consents`.
- [x] Data retention policy + automated deletion (cron). `data-retention-worker` + `users.anonymized_at`.
- [x] Right to erasure endpoint (admin + customer). Admin: `POST /admin/customers/:id/erase`. Customer self-service belum ada (release follow-up).
- [ ] DPA (Data Processing Agreement) dengan provider (Midtrans, Xendit, TomTom).
- [x] Evidence: compliance doc + implementation proof. `docs/task-evidence/SEC-2026-105.md`.

## Catatan
- UU PDP No. 27/2022 berlaku penuh 2024. Wajib compliance.
- Data residency Indonesia: jangan cross-border tanpa approval (lihat REL-004).
- Erasure saat ini menganonimkan row `users` saja. Order, tracking history, dan dokumen upload
  belum ikut di-cascade (release follow-up).
