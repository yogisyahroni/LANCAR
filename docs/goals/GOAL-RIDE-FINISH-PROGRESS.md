# GOAL — Ride Finish: refund, swallowed errors, task inti

Branch dasar: `staging`. Berkas ini diperbarui setelah tiap item.

## Status ringkas

| Item | Status | Bukti |
|---|---|---|
| 1. Refund P0 (klaim, idempotensi, error) | IN_PROGRESS | — |
| 2. Error ditelan (P0/P1) | TODO | — |
| 3. CI `-race` + kanari | TODO | — |
| 4. Task inti RH/AUD/L8–L17 | TODO | — |

## 1. Refund (P0)

Akar masalah yang ditemukan saat membaca kode (`refund_service.go`, `refund_repo.go`):

1. `GetPendingRefunds` membaca dari `readDb` (replika) tanpa klaim baris. Dua worker bisa
   mengambil baris yang sama dan sama-sama mengkredit penumpang.
2. `ProcessPendingRefunds` memakai **order ID** sebagai `reference_id` ke provider. Dua refund
   berbeda pada satu order menjadi idempotensi yang sama, sehingga refund kedua dianggap replay
   dan tidak pernah dikreditkan.
3. `_ = s.refundRepo.UpdateRefundStatus(...)` menelan kegagalan tepat setelah uang berpindah.
   Refund yang berhasil di provider bisa tetap berstatus `pending` lalu diproses ulang, atau
   uang berpindah tanpa catatan.
4. `_ = s.ProcessPendingRefunds(ctx)` pada jalur pembuatan refund menelan kegagalan seluruh
   proses.

## Protokol

- Awal sesi: `git status`, `git log -20`, baca berkas ini.
- Jangan menyentuh berkas agent lain yang belum ter-commit.
- Dilarang fitur F-series baru; F1/F5/F6/F9 hanya perbaikan bug.
- Jangan menurunkan ambang coverage atau melemahkan test.
- Tiap item: test gagal dulu → perbaikan akar → regresi → evidence → commit kecil.
