---
task_id: UX-TRK-1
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
