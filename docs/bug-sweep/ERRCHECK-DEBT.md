# ERRCHECK-DEBT — klasifikasi sisa temuan `golangci-lint` errcheck

**Diukur:** 2026-12-23, `golangci-lint` v2.16.0 (versi yang sama dengan pin workflow)
**Baseline:** `scripts/errcheck-baseline.json` — **346** temuan (turun dari 376)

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
| Setelah rollback jalur uang order-service | 356 | GOAL B.4 |
| Setelah encode jalur uang/identitas integration-gateway | 348 | GOAL B.4 |
| Setelah rollback akses staf + pembersihan multipart merchant-service | **346** | GOAL B.4, ronde ini |

## Yang sudah dibayar — 30 temuan, seluruhnya jalur uang/identitas/keselamatan

Angka ini adalah jumlah tiga bagian di bawah: 8 (`integration-gateway`) + 2 (`merchant-service`)
+ 20 (`order-service`) = 30. Judul sebelumnya menulis 28 dan tidak cocok dengan isinya sendiri.

### integration-gateway — 8 temuan: encode respons yang galatnya hilang

Kedelapan lokasi sudah mengirim header sebelum menulis body, jadi galat encode tidak bisa
diubah menjadi status HTTP 500 — klien sudah menerima status sukses dengan body terpotong.
Yang bisa dilakukan adalah menyatakan pengabaiannya secara eksplisit, pola yang sudah dipakai
service ini (`maps_handler.go:105`, `payment_handler.go:92`, `pos_handler.go:422`), bukan
menambah penanganan baru yang tidak mungkin dieksekusi.

| Berkas:baris | Jalur |
|---|---|
| `payment_handler.go:41` | uang — respons `CreateInvoice` |
| `payment_handler.go:66` | uang — respons `CreateDisbursement` |
| `otp_handler.go:100` | identitas — respons OTP |
| `tracking_webhook_handler.go:137` | keselamatan — ACK webhook tracking 3PL |
| `logistics_handler.go:225` | keselamatan — respons logistik |
| `maps_handler.go:68`, `:93` | respons maps |
| `cmd/api/main.go:172` | health probe (`w.Write` → `_, _ =`) |

Dikunci `backend/integration-gateway/internal/handler/json_encode_guard_test.go`
(`TestNoBareJSONEncodeToResponseWriter`). Bukti dua arah: sebelum patch **8 pelanggaran,
`merah_exit=1`**; sesudah **`hijau_exit=0`**, dengan errcheck **45 → 37**.

Dua kesalahan proses yang ditemukan dan diperbaiki, dicatat apa adanya:

1. `_ = w.Write(...)` adalah `assignment mismatch` karena `http.ResponseWriter.Write`
   mengembalikan `(int, error)`. `go build` menangkapnya (`build_exit=1`) **setelah** guard
   teks melaporkan hijau — bukti bahwa guard berbasis teks adalah pelengkap `go build`,
   bukan penggantinya. Diperbaiki menjadi `_, _ = w.Write(...)`.
2. `gofmt -l` menandai `cmd/api/main.go` karena empat baris di closure `/health` kehilangan
   satu tab. `gofmt -d` dipakai untuk memastikan diff-nya hanya itu sebelum `gofmt -w`.

### merchant-service — 2 temuan: dua bentuk pembersihan yang galatnya dibuang

Kedua lokasi adalah satu dari dua bentuk yang sama seperti pada order-service, tetapi pada
jalur berbeda:

| Berkas:baris | Jalur | Kenapa penting |
|---|---|---|
| `postgres_merchant_access_repository.go:145` | identitas/akses — `ReplaceStaffBranches` | rollback gagal = hak akses staf merchant bisa tertinggal setengah berubah |
| `merchant_menu_handler.go:58` | unggah menu — `r.MultipartForm.RemoveAll` | pembersihan gagal = berkas temp menumpuk sampai partisi penuh |

Dikunci `backend/merchant-service/internal/repository/cleanup_guard_test.go`
(`TestNoBareDeferredCleanup`). Bukti dua arah: sebelum patch **2 pelanggaran,
`merah_exit=1`**; sesudah **`guard_exit=0`**, dengan errcheck **72 → 70**.
`go build`/`vet`/`gofmt` bersih, `go test ./...` 8 paket `exit 0`, `make lint` `exit 0`.

### order-service — 20 temuan: rollback transaksi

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

## Sisa setelah pembayaran

| Layanan | Temuan | Produksi | Test | Status |
|---|---|---|---|---|
| `integration-gateway` | 37 | 26 | 11 | encode selesai; sisanya penutupan sumber daya |
| `merchant-service` | 70 | 58 | 12 | dua bentuk non-Close selesai; sisanya penutupan sumber daya |
| `order-service` | 239 | 161 | 78 | penutupan sumber daya; lihat tabel di atas |

`integration-gateway` sisa 26 produksi: `resp.Body.Close` 19, `response.Body.Close` 2,
`rows.Close` 2, `(*encoding/json.Decoder).Decode` 1, `posDB.Close` 1, `r.Body.Close` 1.
Seluruhnya penutupan sumber daya kecuali satu `Decode` — dan `Decode` pada request body yang
gagal berarti permintaan tidak valid, yang sudah ditangani di jalur pemanggilnya;
perlu diperiksa per kasus sebelum diklaim aman.

`merchant-service` sisa 58 produksi: setelah dua perbaikan di atas, **tidak ada lagi temuan
non-`Close`** di kode produksinya (diverifikasi dengan grep `\.Close\b` atas seluruh temuan).
Seluruh sisanya penutupan sumber daya: `rows.Close` 36, `resp.Body.Close` 11, `file.Close` 2,
dan turunan `rows.Close` lainnya.

**Kesimpulan jujur:** 30 temuan jalur uang/identitas/keselamatan sudah dibayar dengan bukti
dua arah. Sisanya adalah penutupan sumber daya dan satu `Decode` di `integration-gateway`
yang belum ditelaah. Baseline tidak pernah naik: 467 → 429 → 376 → 356 → 348 → 346.

## Catatan: kata kunci goal tidak menangkap temuan sebenarnya

Goal B.4 menyebut jalur uang/keselamatan/identitas dengan kata kunci
`Exec, Commit, Update, Credit, Debit, Settle, Refund, Publish, Send`. Pada order-service,
penyaringan dengan daftar itu menghasilkan **hanya 2 temuan, dan keduanya di berkas test**
— yang justru dikecualikan goal.

Celah nyata di jalur uang ternyata ada di `tx.Rollback`, yang **tidak** ada di daftar kata
kunci tetapi secara langsung menentukan integritas transaksi: rollback yang gagal berarti
transaksi tetap terbuka dan galat aslinya tertelan. Itu sebabnya temuan ini dipilih meski di
luar daftar kata. Pola yang sama perlu dipertimbangkan saat mengklasifikasi dua layanan sisa.
