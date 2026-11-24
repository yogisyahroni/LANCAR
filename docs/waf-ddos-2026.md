# WAF & DDoS Protection — TEMBUS (SEC-2026-101)

## Rekomendasi: Cloudflare WAF (tunnel sudah Cloudflare)

Karena traffic sudah lewat Cloudflare tunnel (bawain.my.id), aktifkan Cloudflare WAF + DDoS.

## Action Items
- [ ] Aktifkan Cloudflare WAF Managed Rules (OWASP Core Ruleset).
- [ ] Custom rules: rate limit per IP (100 req/min), block SQLi/XSS patterns, geo-block (non-ID untuk admin).
- [ ] DDoS protection: Under Attack mode otomatis + alert.
- [ ] Bot management: challenge suspicious bots.
- [ ] Evidence: WAF config export + penetration test report (SEC-004).

## Catatan
- Jangan double rate-limit (in-app rate limiter tetap untuk defense-in-depth).
- Test WAF rules di staging sebelum production.