---
task_id: UX-FOOD-1
status: COMPLETE

# frontmatter_added_retroactively: 2026-12-20 — status disalin dari badan dokumen, bukan diverifikasi ulang.

reality_2026_003: PARTIAL
reality_2026_011: PARTIAL
implementation_ref: NONE
tests: PARTIAL
integration: PARTIAL
e2e: PARTIAL
migration: N/A
migration_na_reason: "Tidak ada perubahan skema yang diklaim berkas ini."
observability: PARTIAL
security_privacy: PARTIAL
rollback_recovery: NOT_RUN
task_scope_external_proof_required: false
external_runtime_validation: PARTIAL
unproven_requirements: "Lihat bagian bukti di badan dokumen; berkas ini tidak memisahkan secara eksplisit mana yang terbukti dan mana yang belum."
known_blockers: "Tidak dicatat sebagai blocker terpisah di berkas ini."
locally_actionable_remaining: "Lihat badan dokumen; sisa pekerjaan disebut dalam narasi, bukan sebagai daftar terpisah."
unblock_condition: "Tidak dinyatakan."
dependency_chain_blocked: false
next_eligible_task: NONE
updated_at: 2026-12-20
---
# UX-FOOD-1 — Pisah filter vs urutan chip Food discovery

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.6, backlog #7.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

`FoodFilterRow` mencampur tiga konsep dalam satu row chip:
`Semua/Halal` (filter set merchant), `Terdekat/Rating/Favorit` (urutan daftar).
User tidak bisa tahu apakah "Rating" menyaring atau mengurutkan.

## Perubahan

1. **Baru** `FoodDiscoveryControls` (`food/FoodHomeScreen.kt`) — deklarasi
   eksplisit dua grup opsi: `filterOptions` (Semua, Halal) dan `sortOptions`
   (Terdekat, Rating, Favorit; whitelist sama dengan `setDiscoverySort` di
   `FoodViewModel`).
2. `FoodFilterRow` dirender sebagai dua kontrol terpisah: baris filter chip,
   lalu baris "Urutkan" + chip urutan. Perilaku state ViewModel tidak berubah —
   hanya IA presentasi.
3. **Baru** `FoodDiscoveryControlsTest.kt` — 3 kasus: nilai sort dalam whitelist
   server; filter dan sort tidak tumpang tindih; halal adalah filter set, bukan
   urutan ("favorites" tidak boleh ada di filter).

## Unit test (terukur)

```
./gradlew :app:testDebugUnitTest --tests "...FoodDiscoveryControlsTest"
BUILD SUCCESSFUL — tests=3 failures=0 errors=0
```

## Cakupan & follow-up

- "Favorit" tetap di grup urutan karena server mengartikannya sebagai nilai
  `sort` (`setDiscoverySort` whitelist) — mengubahnya jadi filter set memerlukan
  perubahan API dan masuk roadmap, bukan task UI ini.
- Verifikasi visual dua baris chip di layar sempit → QA visual follow-up.
