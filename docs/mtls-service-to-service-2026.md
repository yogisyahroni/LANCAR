# mTLS Service-to-Service — TEMBUS (SEC-2026-103)

## Scope
mTLS antara admin-service (Node) dan Go services (auth, order, routing, payment).

## Action Items
- [ ] Generate internal CA + service certs (cfssl atau openssl).
- [ ] Konfigurasi TLS di Go services (http.Server TLSConfig) dan admin-service (https agent).
- [ ] Cert rotation automation (cert-manager atau cron).
- [ ] Monitoring expiry (alert 30 hari sebelum expiry).
- [ ] Evidence: mTLS handshake test + cert expiry monitoring.

## Catatan
- Mulai dengan staging. Production butuh CA yang trusted.
- Simpan CA key di secret manager (SEC-002).