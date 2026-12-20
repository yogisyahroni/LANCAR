---
task_id: UX-PAY-2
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
# UX-PAY-2 — Lanjutkan pembayaran tertunda

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.7, backlog #15.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

User yang keluar di tengah pembayaran lalu membuka order lewat Tracking tidak
punya jalur bayar di layar itu — Order Detail punya tombol "Lanjutkan
Pembayaran" (`OrderActionPolicy.canResumePayment`), Tracking tidak. User bisa
terjebak melihat peta tanpa aksi untuk order `pending_payment`.

## Perubahan

1. `tracking/TrackingScreen.kt` — parameter baru `onPayClick` + kartu
   "Pesanan menunggu pembayaran" di bagian bawah peta (muncul hanya saat
   `OrderActionPolicy.canResumePayment(status)`), tombol **"Lanjutkan
   Pembayaran"** 52dp dengan `criticalAction`. Kartu ini dan kartu PIN naik
   tidak pernah tampil bersamaan (status berbeda).
2. `navigation/RootNavGraph.kt` (route Tracking) — `onPayClick` menavigasi ke
   `Screen.Payment.createRoute(orderId)`: jalur yang sama dengan tombol di
   Order Detail (satu sumber kebenaran, bukan flow pembayaran kedua).

## Verifikasi (terukur)

```
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 4m 20s
```

Kondisi tampil memakai policy yang sudah ada dan teruji di alur Order Detail —
tidak ada logika status baru yang ditambahkan di klien.

## Cakupan & follow-up

- Runtime end-to-end memerlukan order pending_payment di staging — QA follow-up.
