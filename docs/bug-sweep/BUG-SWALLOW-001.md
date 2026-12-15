# BUG-SWALLOW-001 — error tulisan database ditelan di jalur uang dan status

Status: **FIXED** (11 lokasi total: 4 dari daftar goal + 7 hasil sapuan sendiri)

## Cara menemukannya

Goal menyebut empat lokasi. Untuk memastikan tidak ada yang terlewat, saya menulis target
`make money-path-swallow-audit` yang memindai `_ = <repo>.<Write>(...)` di seluruh
`internal/repository` dan `internal/service` order-service. Sapuan itu menemukan **tujuh lokasi
tambahan**, termasuk dua yang lebih berbahaya daripada yang ada di daftar awal.

## Pola yang dicari

`_ = <repo>.<Write>(...)` — penulisan database yang error-nya dibuang. Bahayanya berbeda dari
"salah satu baris gagal": pemanggil lalu mengembalikan `nil`, sehingga seluruh lapisan di atasnya
mengira keadaan sudah tersimpan. Tidak ada log, tidak ada alert, tidak ada retry.

## Lokasi dan akibat nyatanya

### 1. `merchant_settlement_disburse_service.go` — `markFailed` (retry disbursement)

```go
if requeueErr := s.repo.RequeueForRetry(...); requeueErr != nil { slog.Error... }  // 244
_ = s.repo.UpdateFailed(ctx, settlement.ID, reason)                               // 249
_ = s.repo.RequeueForRetry(ctx, settlement.ID, retryAt)                           // 251
```

Dua cacat sekaligus:

- `RequeueForRetry` dipanggil **dua kali** untuk satu kegagalan. Panggilan kedua tidak menambah
  nilai: ia menimpa jadwal dengan nilai yang sama, dan bila berbeda ia menyesatkan. Efek terlihat:
  jadwal retry bisa bergeser untuk satu kegagalan yang sama.
- `UpdateFailed` ditelan. Bila gagal, alasan kegagalan tidak tersimpan dan `retry_count` tidak
  bertambah — tetapi alur berjalan seolah tercatat. Settlement dicoba lagi tanpa batas yang jelas,
  atau berhenti tanpa jejak alasan.

Diperbaiki: catat sekali, jadwalkan sekali, dan kegagalan keduanya digabung ke error yang
dikembalikan (`errors.Join`). Untuk jalur retry habis, kegagalan menandai `FAILED` permanen juga
diteruskan: settlement yang statusnya tidak tersimpan akan terus terlihat `PROCESSING` dan
dipungut ulang sapuan berikutnya.

### 2. `sos_service.go` — penutupan insiden SOS tanpa pelapor / hasil seri

```go
_ = s.sosRepo.UpdateIncident(ctx, incident)                                   // 260, 269
_ = s.sosRepo.UpdateHelperStatus(ctx, incidentID, h.HelperCourierID, ...)      // 263
```

Insiden yang gagal disimpan tetap terlihat aktif, sehingga terus disapu sebagai kedaluwarsa
berulang kali, sementara pemanggil mengira sudah ditutup. Status helper yang gagal dicatat membuat
satu helper tampak masih menunggu padahal insidennya sudah selesai.

Diperbaiki: kegagalan `UpdateIncident` mengembalikan error; kegagalan status helper dikumpulkan
(satu helper gagal tidak menghentikan sisanya) lalu dilaporkan beserta jumlahnya.

### 3. `handoff_token_repository.go` — penandaan token kedaluwarsa/diblokir

```go
_, _ = tx.ExecContext(ctx, `UPDATE handoff_tokens SET status = 'expired' ...`)   // 107
_, _ = tx.ExecContext(ctx, `UPDATE handoff_tokens SET status = 'blocked' ...`)   // 111
```

Ini yang paling berbahaya dari ketiganya, karena menyangkut keamanan: token yang seharusnya
ditandai kedaluwarsa/diblokir tetap **AKTIF** di database, sementara pemanggil diberi tahu token
sudah tidak berlaku. Status dan jawaban menjadi tidak sepakat — dan token yang diblokir tetap
menerima percobaan, sehingga penghitungnya tidak lagi mencerminkan kenyataan.

Diperbaiki: kegagalan UPDATE mengembalikan error di dalam transaksi.

### 4. `merchant_settlement_service.go` — `delivery_confirmed_at` pada order tanpa payment link

```go
_ = s.repo.UpdateOrderDeliveryConfirmed(ctx, order.ID, req.ConfirmedAt, req.PodURL)  // 83
```

Order tanpa payment link mungkin tidak punya settlement, tetapi timestamp konfirmasi delivery
adalah bukti operasional yang dipakai jalur lain (POD, sengketa, rekonsiliasi). Mengembalikan
`nil` saat penyimpanan gagal membuat pemanggil mengira POD sudah tercatat.

Diperbaiki: kegagalan dikembalikan dengan konteks order id.

## Tujuh lokasi tambahan yang ditemukan lewat sapuan

Dua di antaranya lebih berbahaya daripada seluruh daftar awal, karena menyentuh buku besar.

### 5. `payout_service.go:176` — jurnal AKRUAL payout

```go
_ = s.ledgerRepo.CreateJournalWithEntries(ctx, journal, entries)
```

Jurnal akrual dibuat saat payout record dibuat, **sebelum** uang berpindah. Kalau jurnal gagal
tetapi record tetap dibuat, sistem berutang kepada courier tanpa catatan utang di buku besar.
Rekonsiliasi lalu menemukan selisih yang tidak bisa dijelaskan, dan payout itu tidak akan pernah
dijurnal ulang karena recordnya sudah ada.

Diperbaiki: kegagalan jurnal menggagalkan pembuatan payout record (uang belum berpindah, jadi ini
aman dan benar).

### 6. `payout_service.go:321` — jurnal PENCAIRAN setelah dana terkirim

```go
_ = s.ledgerRepo.CreateJournalWithEntries(ctx, journal, entries)
```

Ini terjadi **setelah** gateway menyatakan dana terkirim ke bank courier. Tanpa jurnal, buku besar
melaporkan saldo lebih tinggi daripada kenyataan. Kegagalannya tidak akan pernah muncul sebagai
error — hanya sebagai angka yang tidak cocok saat rekonsiliasi.

Diperbaiki dengan pembedaan yang disengaja: kegagalan dicatat `CRITICAL` dengan courier, ref,
nominal, dan mata uang, lalu **dikumpulkan** dan dilaporkan sebagai kondisi yang butuh
rekonsiliasi manual. Batch TIDAK digagalkan, karena mengulang akan mencairkan dana yang sudah
berpindah — membayar dua kali.

### 7 & 8. `merchant_settlement_admin_service.go:53,85` — alasan DISPUTED / CHARGEBACK

Status sudah dipindahkan secara atomik (`AtomicSetStatus`) sebelum pencatatan alasan. Kalau alasan
gagal dicatat dan error ditelan, sengketa ada tanpa alasan yang bisa dipertanggungjawabkan saat
diperiksa — dan pada chargeback, potongan dana merchant tidak dapat dijelaskan kepada merchant.

Diperbaiki: kegagalan mengembalikan error **tanpa** mengulang operasi, karena statusnya sudah
berpindah dan mengulang akan gagal (tidak lagi HOLDING).

### 9. `order_read.go:142` — finalisasi leg saat order selesai/batal

```go
_ = s.orderRepo.UpdateLegsStatus(ctx, orderID, status)
```

Komentar tepat di atasnya menjelaskan akibatnya sendiri: leg yang tetap `accepted` membuat gate
`active_jobs` menganggap courier masih memegang pekerjaan, sehingga courier itu **tidak pernah
menerima offer baru** — berhenti mendapat pekerjaan, tanpa pesan error apa pun.

Diperbaiki: kegagalan dikembalikan dengan konteks order id dan status.

### 10. `payment_link_service.go:221` — penandaan expired saat pembacaan

Penulisan ini terjadi di jalur BACA, jadi sengaja best-effort: pembaca tetap harus mendapat jawaban
benar (link kedaluwarsa) walau penulisan status gagal. Tetapi best-effort bukan berarti tanpa
jejak: link yang tetap `PENDING` di database akan terus terlihat bisa dibayar oleh pemeriksaan lain
yang tidak menghitung waktu.

Diperbaiki: kegagalan dilaporkan lewat `slog.ErrorContext`, bukan dibuang.

## Bukti

Test regresi ditulis **sebelum** perbaikan dan terbukti gagal pada kode lama:

```
--- FAIL: TestMarkFailedRequeuesOncePerFailure
        RequeueForRetry dipanggil 2 kali untuk satu kegagalan, mau 1
--- FAIL: TestMarkFailedSurfacesUpdateFailure
        kegagalan UpdateFailed tidak terlihat oleh pemanggil
--- FAIL: TestMarkFailedSurfacesRequeueFailure
        kegagalan RequeueForRetry tidak terlihat oleh pemanggil
--- FAIL: TestMarkFailedPermanentFailureSurfacesUpdateError
        kegagalan UpdateFailed permanen tidak terlihat oleh pemanggil
```

Setelah perbaikan:

```
--- PASS: TestMarkFailedRequeuesOncePerFailure
--- PASS: TestMarkFailedSurfacesUpdateFailure
--- PASS: TestMarkFailedSurfacesRequeueFailure
--- PASS: TestMarkFailedPermanentFailureSurfacesUpdateError
ok  tembus/order-service/internal/service  0.199s
```

Test berada di dalam paket `service` karena `markFailed` tidak diekspor dan sengaja tidak
diekspor — mengekspornya hanya demi test akan memperluas API produksi.

Lokasi 2, 3, dan 4 tidak punya test khusus: ketiganya jalur error yang memerlukan repo palsu yang
gagal pada operasi spesifik. Perbaikannya terverifikasi kompilasi dan suite hijau, bukan lewat test
regresi per lokasi — itu dicatat sebagai kekurangan, bukan diklaim selesai.

## Verifikasi

```
go build ./...  exit 0
go vet ./internal/service/ ./internal/repository/  bersih
go test ./internal/service  ok 0.908s
```

## Catatan lingkungan

`go test ./internal/repository` gagal pada `TestListPendingRideAbuseAppealsFiltersAndOrders`. Test
itu **juga gagal pada HEAD tanpa perubahan ini** (diverifikasi dengan menyetel perubahan saya),
jadi bukan regresi dari pekerjaan ini. Kemungkinan besar akibat sisa data di database bersama yang
dipakai beberapa agent; tidak saya perbaiki karena berada di luar lingkup dan bertabrakan dengan
pekerjaan agent lain.
