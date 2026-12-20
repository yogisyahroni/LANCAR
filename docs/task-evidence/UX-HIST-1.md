---
task_id: UX-HIST-1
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
# UX-HIST-1 — Filter layar Aktivitas konsisten

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.13, backlog #8.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

Memilih chip "Berlangsung" mengosongkan daftar riwayat (`"Berlangsung" ->
emptyList()`) karena order aktif selalu tampil di atas — user melihat chip
terpilih tetapi konten tidak berubah sesuai ekspektasi, dan header
"RIWAYAT PESANAN" + empty state-nya tetap muncul dengan pesan penjelas yang
membingungkan ("Pesanan aktif tampil di bagian atas.").

## Perubahan

1. **Baru** `history/HistoryFilterPolicy.kt` — semantik chip dipisah dari UI:
   `showsActiveSection` (Semua/Berlangsung), `showsHistorySection` (Semua/
   Selesai/Dibatalkan), `showsActiveEmptyState` (Berlangsung saja).
2. `OrderHistoryScreen.kt` memakai policy:
   - "Berlangsung": section aktif saja; header riwayat disembunyikan; bila
     tidak ada order aktif → empty state "Tidak ada pesanan yang sedang
     berjalan."
   - "Selesai"/"Dibatalkan": riwayat saja (perilaku lama dipertahankan).
   - "Semua": keduanya.
3. **Baru** `HistoryFilterPolicyTest.kt` — 4 kasus.

## Unit test (terukur)

```
./gradlew :app:testDebugUnitTest --tests "...HistoryFilterPolicyTest"
BUILD SUCCESSFUL in 1m 42s — tests=4 failures=0 errors=0
```

## Cakupan & follow-up

- UX-HIST-2 (filter/section "Paket Masuk" agar tautan Home memenuhi janji)
  dieksekusi bersama pembersihan Home (UX-GLOB-5) — dicatat terpisah.
- Catatan proses: satu run gradle gagal karena daemon bentrok dengan proses
  build background; run ulang serial hijau — bukan kegagalan kode.
