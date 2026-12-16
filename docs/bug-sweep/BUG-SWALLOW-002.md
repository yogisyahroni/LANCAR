# BUG-SWALLOW-002 — 14 tulisan database yang masih menelan error di seluruh backend

Status: **FIXED** (14 lokasi, sapuan ulang bersih)

## Lanjutan dari BUG-SWALLOW-001

Ronde sebelumnya menutup 11 lokasi di jalur uang **order-service**. Item 2 goal menuntut seluruh
backend, dan sapuan yang sama dengan pola `_, _ =` (bukan hanya `_ =`) menemukan **14 lokasi lain**
di empat layanan. Sapuan itu kini nol.

## Lokasi dan akibatnya

### payment_service.go (order-service) — 7× `UpdateWebhookAuditEvent`

```go
_ = auditRepo.UpdateWebhookAuditEvent(ctx, auditEventID, "processed", nil)   // 340, 380, 499
_ = auditRepo.UpdateWebhookAuditEvent(ctx, auditEventID, "failed", ...)      // 312, 355, 429
_ = auditRepo.UpdateWebhookAuditEvent(ctx, auditEventID, "ignored", ...)     // 318
```

Audit webhook adalah jejak yang dipakai saat transaksi dipertanyakan. Kegagalannya dibuang berarti
sebuah notifikasi pembayaran bisa tercatat "received" selamanya meski pemrosesannya gagal, tanpa
satu pun tanda bahwa status akhirnya tidak pernah tersimpan.

Diperbaiki dengan pembungkus `updateWebhookAudit` yang mencatat kegagalan lewat `slog.ErrorContext`
berkonteks (id peristiwa, status yang seharusnya ditulis, kode error). Kegagalannya **tidak**
menggagalkan webhook, dan itu keputusan yang disengaja: pada titik-titik itu uang sudah berpindah,
dan mengembalikan error akan membuat provider mengirim ulang notifikasi untuk transaksi yang sudah
selesai — jauh lebih berbahaya daripada satu baris audit yang hilang.

### postgres_order_transition_boarding_pin.go:44 — event PIN berhasil

```go
_, _ = tx.ExecContext(ctx, `INSERT INTO ride_boarding_pin_events ... 'pin_verified' ...`)
```

Berbeda dari jalur lain di berkas itu (yang semuanya sudah mengembalikan error): di sini PIN-nya
**sudah benar** dan pemanggil berhak memulai perjalanan. Menolak transisi karena satu baris audit
gagal akan mengunci driver di titik jemput karena masalah penyimpanan yang tidak ada hubungannya
dengan keamanan. Diperbaiki dengan mencatat kegagalannya, bukan membuangnya.

### postgres_merchant_staff_repository.go:103 — CACAT PERILAKU, bukan hanya penelanan

```go
_, _ = tx.ExecContext(ctx, `UPDATE merchant_staff SET status = 'revoked' ...`)
return nil, errors.New("undangan sudah kedaluwarsa")
```

Dua cacat sekaligus, dan yang kedua lebih serius:

1. error-nya dibuang `_, _ =`;
2. UPDATE itu berjalan **di dalam transaksi yang selalu di-rollback** — fungsi mengembalikan error
   di baris berikutnya, jadi `defer tx.Rollback()` membatalkan penandaan `revoked`. Undangan yang
   sudah kedaluwarsa **tidak pernah** benar-benar ditandai, dan pemeriksaan berikutnya tetap
   melihatnya `pending`.

Diperbaiki: UPDATE dipindah ke `r.db` (di luar transaksi) dengan kegagalan dicatat. Sekarang
penandaannya benar-benar tersimpan.

### chargeback_handler.go:121 & refund_event_handler.go:135 — exception regresi state

Keduanya menyisipkan `payment_reconciliation_exceptions` saat transisi chargeback/refund ditolak.
Insert itu ikut ter-commit, jadi kegagalannya berarti tidak ada baris yang bisa ditelusuri ketika
penolakan itu dipertanyakan. Diperbaiki dengan mencatat kegagalannya; keputusan bisnisnya (409)
tidak berubah.

### postgres_repository.go:601 — log rekonsiliasi wallet

```go
_, _ = r.execContext(ctx, logQuery, walletType, walletID, balanceIDR, ledgerSumIDR, mismatch, status)
```

Baris log ini **adalah bukti** bahwa rekonsiliasi pernah dijalankan. Membuang errornya berarti
rekonsiliasi bisa melaporkan hasil — termasuk penemuan selisih — tanpa meninggalkan satu baris pun
yang dapat diaudit. Rekonsiliasi yang tidak tercatat sama saja dengan yang tidak pernah terjadi.
Diperbaiki: kegagalannya kini dikembalikan sebagai error.

### ads-service postgres_repository.go:446-447 — CACAT PERILAKU juga

Penandaan `budget_exhausted` dan insert event `'rejected'` saat budget habis, keduanya menelan error.

**Catatan jujur yang tidak boleh disembunyikan:** kedua tulisan itu berada di dalam transaksi yang
**selalu di-rollback**, karena fungsi mengembalikan `ErrBudgetExhausted` di baris berikutnya sehingga
`defer tx.Rollback()` berjalan. Artinya penandaan budget dan baris `'rejected'` tidak pernah
tersimpan. Itu cacat perilaku terpisah dari penelanan error, dan **tidak saya ubah** di sini:
mengubahnya berarti mengubah alur penagihan iklan (kapan kampanye berhenti, baris apa yang
dianggap final), dan itu keputusan produk. Yang saya perbaiki: kegagalannya kini terlihat.

## Bukti

Sapuan sebelum: **14** lokasi di 4 layanan. Sapuan sesudah: **0**.

```text
$ grep -rn --include='*.go' -E '_ = \w+\.(Exec|ExecContext|Commit|Update|Create|Credit|Debit|Settle|Refund|Insert|Delete)|_, _ = \w+\.(Exec|ExecContext)' \
    backend --exclude='*_test.go'
(kosong)
```

Test layanan yang tersentuh:

```text
ads-service    : ok internal/auth 0.744s, ok internal/service 0.542s
merchant-service: ok cmd/api, internal/domain, internal/handler, internal/middleware,
                   internal/repository 1.464s, internal/service 1.141s, internal/util, internal/worker
payment-service : ok domain, handler, middleware, provider, provider/bnpl, repository 1.243s, service
order-service   : ok internal/service 0.856s, ok internal/handler 0.256s
```

`go build ./...` hijau di keempat layanan; tidak ada galat yang tercetak.

## Yang masih terbuka

Dua cacat perilaku ditemukan tetapi **tidak** diperbaiki karena mengubah alur, bukan sekadar
menutup penelanan:

1. **Ads:** penandaan `budget_exhausted` dan baris `'rejected'` di-rollback bersama transaksi.
2. **Merchant staff:** sudah diperbaiki di sini karena perbaikannya tidak mengubah alur (penandaan
   pindah ke luar transaksi, keputusan tetap "undangan kedaluwarsa").

Ads sengaja ditinggalkan dengan catatan: memperbaikinya menuntut keputusan apakah kampanye
`budget_exhausted` harus commit terpisah dari penolakan event, dan itu keputusan pemilik.

---

## Lanjutan: penjaganya sendiri rusak, dan itu membuka empat temuan baru

Setelah 14 lokasi di atas diperbaiki, saya memperluas target `lint-money-path` agar mencakup seluruh
backend. Di situ ditemukan dua cacat pada penjaga yang sudah ada sejak sebelumnya:

1. **Cakupannya hanya order-service**, padahal 13 dari 14 temuan berada di payment-service,
   merchant-service, dan ads-service. Penjaga yang tidak menjangkau tempat bug itu muncul tidak
   menjaga apa pun.
2. **Lebih serius: penjaganya SELALU hijau di mesin ini.** Resep Makefile memakai `grep`, sedangkan
   `grep` tidak ada di PATH pada Windows. Perintahnya gagal, lalu klausa `|| echo "✅ tidak ada
   tulisan DB yang ditelan"` mencetak hijau **tanpa memindai satu berkas pun**. Sebuah audit yang
   tidak bisa gagal bukan audit.

Penjaganya dipindah ke `scripts/check-money-path-swallow.sh` yang:

- gagal keras (exit 2) bila `grep` tidak tersedia, alih-alih melaporkan bersih;
- memindai seluruh `backend`, bukan satu layanan;
- menangkap pola `_, _ =` — bentuk yang justru menyembunyikan keempat belas tulisan, karena
  `ExecContext` mengembalikan dua nilai. Target lama hanya mengenali `_ = `.

Penjaga baru itu langsung menemukan **empat lokasi lagi** yang sapuan manual sebelumnya lewatkan,
karena regex ad-hoc saya hanya cocok dengan pemanggilan seperti `x.Exec`/`x.Update` polos:

| Lokasi | Apa yang hilang |
|---|---|
| `auth-service/internal/service/auth_service.go:1174` | `SuspendCourier` mengubah status kurir menjadi suspended lalu menelan kegagalan suspend **akun pengguna**. Hasilnya keadaan setengah jadi: profil kurir tersuspend, akses akun masih aktif — orangnya masih bisa login. Ini yang paling berbahaya dari keempatnya. |
| `developer-platform-service/internal/store.go:501` | `CleanupRateWindows` membuang error pembersihan dan tidak mengembalikan apa pun, sehingga tabel rate-limit bisa menumpuk tanpa ada yang tahu. Kini mengembalikan error dan pemanggilnya mencatatnya. |
| `developer-platform-service/internal/store.go:59` | `last_used_at` diperbarui di goroutine; error-nya dibuang sehingga kolom yang tak pernah terisi terbaca sebagai "kunci ini tidak pernah dipakai". Kini dicatat. |
| `merchant-service/internal/service/merchant_menu_service.go:469,473` | Dua *compensating delete*: bila penyiapan gambar/jadwal gagal, item yang baru dibuat dihapus. Kegagalan penghapusan ditelan, sehingga item setengah jadi tetap tersimpan tanpa jejak. Kini dicatat lewat `cleanupMenuItemAfterFailedCreate` tanpa mengganti error aslinya. |

### Bukti penjaga itu benar-benar bisa gagal

Karena cacat aslinya adalah "penjaga yang selalu hijau", penjaga baru diuji dengan cara yang sama
seperti test AUD-008 dan RH-031: menanamkan cacat.

```text
# kode bersih                        -> exit 0, "✅ tidak ada tulisan DB yang ditelan"
# cacat ditanam (_ = / _, _ =)       -> exit 1, menunjuk berkas dan baris
# cacat dihapus                      -> menunjuk temuan nyata berikutnya
```

Percobaan menanam cacat justru berujung pada ditemukannya temuan nyata, karena penjaga barunya
mencakup pola dan direktori yang tidak dijangkau audit lama.

### Status akhir

```text
$ bash scripts/check-money-path-swallow.sh
✅ tidak ada tulisan DB yang ditelan (seluruh backend, pola '_ =' dan '_, _ =')   exit 0

build + test:
  auth-service               build OK, 6 paket ok, 0 fail
  developer-platform-service build OK, 1 paket ok, 0 fail
  merchant-service           build OK, 8 paket ok, 0 fail
  payment-service            build OK, 7 paket ok, 0 fail
  order-service              build OK, 13 paket ok, 0 fail (3 run berturut-turut)
  ads-service                build OK, 2 paket ok, 0 fail
```

Catatan kejujuran tentang order-service: satu run awal melaporkan **2 FAIL** tanpa nama test yang
tertangkap, lalu tiga run berikutnya bersih. Penyebabnya flake integrasi yang berbagi satu database —
keadaan yang sudah tercatat di evidence RH-009 ("suite penuh `internal/repository` flaky 2/5 run"),
bukan regresi dari perubahan di sini. Saya mencatatnya alih-alih melaporkan "hijau" seolah tidak
pernah terjadi.

### `make lint` masih gagal di Windows, dan penyebabnya satu kelas dengan cacat di atas

`make lint` (target penuh) **gagal** di mesin ini dengan `npm error Missing script: "lint"`. Itu bukan
akibat perubahan di berkas ini: target yang saya sentuh lulus sendiri-sendiri —

```text
$ make check-line-budget
OK: every hand-written order-service .go file is within 650 lines.        exit 0

$ bash scripts/check-money-path-swallow.sh
✅ tidak ada tulisan DB yang ditelan (seluruh backend)                      exit 0
```

Penyebabnya cacat lama yang bentuknya sama persis dengan cacat penjaga yang saya perbaiki di atas:
resep `cd backend/admin-service && npm run lint || true`. Di cmd.exe Windows, `true` bukan perintah,
jadi penjaga `|| true` tidak menyelamatkan apa pun dan justru menggagalkannya. Di Linux (CI) resep itu
berjalan normal — itulah sebabnya CI hijau sementara `make lint` lokal tidak.

Saya **tidak** memperbaiki target npm itu di sini: itu lint infra di luar lingkup item errcheck, dan
mengubahnya menyentuh semua layanan Node. Yang saya lakukan: memastikan penjaga yang menjadi tanggung
jawab item ini berjalan dan bisa gagal, lalu mencatat sisa cacatnya dengan bukti supaya tidak
terbaca sebagai "lint sudah hijau".
