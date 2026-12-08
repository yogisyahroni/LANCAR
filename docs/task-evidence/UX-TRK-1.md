# UX-TRK-1 — State kurir diam lama + jalur bantuan

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.8, backlog #13.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Verifikasi kondisi awal

- **Sudah ada**: badge data tracking basi (`staleTrackingReason` + label
  freshness) di `CourierStatusCard`, banner jaringan lambat, dan tombol
  bantuan (chat/call) di kartu status yang sama.
- **Belum ada**: pesan proaktif ketika kurir **tidak bergerak** melewati batas
  waktu (GPS basi ≠ kurir diam).

## Perubahan

1. **Baru** `tracking/CourierStallPolicy.kt` — policy murni: hint hanya muncul
   bila ada posisi kurir, ada timestamp perubahan posisi, dan diam ≥10 menit.
   Copy tidak menyimpulkan penyebab (kebenaran operasional tetap di server).
2. `TrackingViewModel` — field `courierPositionChangedAtMs` baru; timestamp
   diperbarui hanya saat koordinat kurir berubah (polling yang sama tidak
   menggeser timer).
3. `TrackingDetailSections.CourierStatusCard` — parameter `stallHint`; badge
   hint render di atas tombol bantuan (chat/call) yang sudah ada di kartu.

## Unit test (terukur)

`CourierStallPolicyTest.kt` — 5 kasus: tanpa posisi kurir; tanpa timestamp;
sebelum threshold; tepat threshold (copy eksak); posisi baru/waktu mundur.

```
./gradlew :app:testDebugUnitTest --tests "...CourierStallPolicyTest"
BUILD SUCCESSFUL in 1m 9s — tests=5 failures=0 errors=0
```

## Catatan proses

Dua run gradle sebelumnya gagal karena daemon JVM crash (`hs_err_pid9872.log`,
tekanan memori mesin) — bukan kegagalan kode; run serial berikutnya hijau.

## Cakupan & follow-up

- Threshold 10 menit konfigurasi awal; nilai final idealnya dari konfigurasi
  server per layanan (follow-up opsional).
