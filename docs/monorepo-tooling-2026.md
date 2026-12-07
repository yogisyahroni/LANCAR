# Monorepo Tooling — TEMBUS (DX-2026-001)

## Rekomendasi: Turborepo (ringan, cocok untuk 26 service mixed Go/Node)

## Action Items
- [ ] Evaluasi Nx vs Turborepo (Turborepo lebih ringan, cukup untuk build/test caching).
- [ ] Implementasi turbo.json dengan pipeline build/test/lint.
- [ ] Shared library extraction: types, utils, contracts.
- [ ] Evidence: build time comparison + config.

## Catatan
- Go services tetap pakai go.mod; Turborepo orchestrates via tasks.