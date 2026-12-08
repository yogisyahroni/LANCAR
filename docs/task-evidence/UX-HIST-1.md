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
