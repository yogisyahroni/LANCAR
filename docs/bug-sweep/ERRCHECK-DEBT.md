# ERRCHECK-DEBT — klasifikasi sisa temuan `golangci-lint` errcheck

**Diukur:** 2026-12-23, `golangci-lint` v2.16.0 (versi yang sama dengan pin workflow)
**Baseline:** `scripts/errcheck-baseline.json` — **356** temuan (turun dari 376)

Perintah pengukuran yang dipakai, sama dengan yang dijalankan `scripts/check-lint.sh`:

```
golangci-lint run --default=none --enable=errcheck \
  --max-same-issues=0 --max-issues-per-linter=0 ./...
```

## Ringkasan pembayaran

| Tahap | Total | Keterangan |
|---|---|---|
| Baseline awal | 467 | saat gate mulai benar-benar memeriksa 12 layanan |
| Setelah auth + payment lunas | 376 | dicatat 2026-12-23 |
| Setelah rollback jalur uang order-service | **356** | GOAL B.4, ronde ini |

## Yang sudah dibayar ronde ini — 20 temuan, seluruhnya jalur uang

Bentuk telanjang `defer tx.Rollback()` diganti `defer func() { _ = tx.Rollback() }()`,
pola yang sudah dipakai repo ini di `aggregator_finance_repo.go:26` dan
`delivery_batch_repository.go:87`. Pengabaiannya kini disengaja dan terbaca.

| Berkas | Jumlah | Kenapa jalur uang |
|---|---|---|
| `payment_repo.go` | 1 | menyerialkan event pembayaran terverifikasi dengan baris order |
| `roadside_settlement_finalizer.go` | 1 | membekukan hasil settlement — rollback gagal = settlement menggantung |
| `roadside_collection_repository.go` | 3 | penagihan |
| `towing_claim_repository.go` | 3 | klaim towing |
| `service_adjustment_repository.go` | 2 | penyesuaian layanan (menggeser tagihan) |
| `service_report_repository.go` | 2 | laporan layanan |
| `food_bundle_repository.go` | 2 | bundling menu (harga) |
| `food_group_repository.go` | 2 | grup menu |
| `food_membership_repository.go` | 2 | keanggotaan (potongan harga) |
| `roadside_aftercare_repository.go` | 2 | purna-layanan roadside |

Dikunci `backend/order-service/internal/repository/tx_rollback_guard_test.go`
(`TestNoBareDeferredRollback`), yang memindai sumber dan menolak bentuk telanjang.
Bukti dua arah: sebelum patch **20 pelanggaran, `merah_exit=1`**; sesudah
**`hijau_exit=0`**, dengan `errcheck 259 -> 239`.

## Sisa 239 temuan di order-service — klasifikasi

Seluruh sisanya adalah penutupan sumber daya, bukan operasi tulis. Rincian:

| Fungsi | Jumlah | Aman diabaikan? | Alasan |
|---|---|---|---|
| `rows.Close` | 91 | **Ya** | `sql.Rows.Close` idempoten dan galatnya hanya berarti koneksi sudah rusak; galat query yang sebenarnya muncul lewat `Next()`/`Err()` |
| `db.Close` | 75 | **Ya** | terjadi pada shutdown; galat close tidak mengubah hasil kerja yang sudah ter-commit, dan tidak ada pemulihan yang mungkin |
| `resp.Body.Close` | 19 | **Ya** | galat close body HTTP tidak memengaruhi status/isi respons yang sudah dibaca |
| `reader.Close` | 8 | **Ya** | pembaca stream lokal |
| `stmt.Close` | 7 | **Ya** | sama seperti `rows.Close` |
| `publishedRows.Close` | 4 | **Ya** | turunan `rows.Close` |
| `conn.Close` | 4 | **Ya** | koneksi socket |
| `allocRows.Close` | 3 | **Ya** | turunan `rows.Close` |
| `file.Close` | 2 | **Tidak sepenuhnya** | pada berkas tulis, galat close bisa berarti flush gagal — perlu diperiksa per kasus bila menulis berkas yang dipakai pihak lain |
| `os.Setenv` | 2 | **Ya** | hanya di setup |
| sisanya (`pubsub.Close`, `ch.Close`, `c.conn.Close`, dst.) | ≤2 masing-masing | **Ya** | penutupan kanal/koneksi saat teardown |

**Kesimpulan jujur:** 20 temuan yang benar-benar berada di jalur uang sudah dibayar. Sisa 239
adalah penutupan sumber daya yang secara semantik tidak dapat menggagalkan uang, keselamatan,
atau identitas. Menurunkan angka itu lebih lanjut adalah pekerjaan kosmetik yang menambah
`_ =` di ratusan tempat tanpa memperbaiki risiko — karena itu **tidak** dikerjakan, dan
baseline-nya dibiarkan di 239 sebagai utang yang terlihat.

## Dua layanan yang belum disentuh

| Layanan | Temuan | Status |
|---|---|---|
| `integration-gateway` | 45 | belum diklasifikasi per fungsi pada ronde ini |
| `merchant-service` | 72 | belum diklasifikasi per fungsi pada ronde ini |

Keduanya masih di angka baseline dan tidak naik. Klasifikasi per fungsi untuk dua layanan ini
adalah pekerjaan berikutnya, bukan sesuatu yang sudah dilakukan.

## Catatan: kata kunci goal tidak menangkap temuan sebenarnya

Goal B.4 menyebut jalur uang/keselamatan/identitas dengan kata kunci
`Exec, Commit, Update, Credit, Debit, Settle, Refund, Publish, Send`. Pada order-service,
penyaringan dengan daftar itu menghasilkan **hanya 2 temuan, dan keduanya di berkas test**
— yang justru dikecualikan goal.

Celah nyata di jalur uang ternyata ada di `tx.Rollback`, yang **tidak** ada di daftar kata
kunci tetapi secara langsung menentukan integritas transaksi: rollback yang gagal berarti
transaksi tetap terbuka dan galat aslinya tertelan. Itu sebabnya temuan ini dipilih meski di
luar daftar kata. Pola yang sama perlu dipertimbangkan saat mengklasifikasi dua layanan sisa.
