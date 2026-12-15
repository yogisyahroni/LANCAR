# GOAL — Ride Finish: refund, swallowed errors, task inti

Branch dasar: `staging`. Berkas ini diperbarui setelah tiap item.

## Status ringkas

| Item | Status | Bukti |
|---|---|---|
| 1. Refund P0 (klaim, idempotensi, error) | DONE | `a0cea7b4`, `docs/bug-sweep/BUG-REFUND-001.md` |
| 2. Error ditelan (P0/P1) | DONE | `docs/bug-sweep/BUG-SWALLOW-001.md` (11 lokasi) |
| 3. CI `-race` + kanari | TODO | — |
| 4. Task inti RH/AUD/L8–L17 | TODO | — |

## 2. Error ditelan (DONE)

Empat lokasi dari goal diperbaiki, lalu sapuan mandiri (`make money-path-swallow-audit`) menemukan
**tujuh lokasi tambahan**, dua di antaranya lebih berbahaya daripada daftar awal:

- `payout_service.go:176` jurnal akrual payout — utang courier tanpa catatan di buku besar
- `payout_service.go:321` jurnal pencairan SETELAH dana terkirim — buku besar melaporkan saldo
  lebih tinggi dari kenyataan
- `order_read.go:142` finalisasi leg — courier berhenti menerima offer baru tanpa error apa pun
- plus alasan DISPUTED/CHARGEBACK (2), expiry payment link, dan `delivery_confirmed_at`

Audit sekarang bersih: tidak ada `_ = <repo>.<Write>` di jalur uang order-service.
Test regresi (gagal sebelum perbaikan, lulus sesudah): `TestMarkFailedRequeuesOncePerFailure`,
`TestMarkFailedSurfacesUpdateFailure`, `TestMarkFailedSurfacesRequeueFailure`,
`TestMarkFailedPermanentFailureSurfacesUpdateError`.

Aturan lint baru: `make lint-money-path` (errcheck gagal keras, tanpa `|| echo OK` seperti
`check-lint` yang lama) dan `make money-path-swallow-audit`.

## Catatan lingkungan yang memblokir sebagian kriteria

- `go test -race` TIDAK BISA dijalankan di mesin ini: `CGO_ENABLED=0` dan `gcc` tidak ada di PATH
  (`-race requires cgo`). Uji konkurensi dijalankan tanpa `-race`. Perintah untuk mesin ber-gcc:
  `CGO_ENABLED=1 go test ./internal/service -run ProcessPendingRefunds -race`.
- `go test ./internal/repository` gagal pada `TestListPendingRideAbuseAppealsFiltersAndOrders`,
  tetapi test itu **juga gagal di HEAD tanpa perubahan saya** — bukan regresi pekerjaan ini.
- Insiden: `git stash pop` yang salah pernah menerapkan stash milik orang lain ke pohon kerja (14
  berkas ter-staged, 4 konflik). Sudah dikembalikan seluruhnya ke HEAD; stash aslinya tetap utuh.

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
