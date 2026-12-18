# BUG-REFUND-001/002/003 — uang refund hilang dan dobel

Status: **FIXED** (test regresi ada, sebagian terverifikasi terhadap Postgres nyata)

## Akar masalah

### BUG-REFUND-001 — refund yang sama dikreditkan dua kali (duplikasi pembayaran)

`ProcessPendingRefunds` memanggil `GetPendingRefunds`, yang **hanya membaca**:

```sql
SELECT ... FROM refunds WHERE status = 'pending' ORDER BY created_at ASC
```

Tidak ada klaim, tidak ada locking. Dua pemanggil (dua worker, atau worker + jalur
permintaan) membaca himpunan yang sama lalu memindahkan uang untuk refund yang sama. Keduanya
melaporkan "berhasil", sehingga tidak ada yang menandainya sebagai anomali.

Diperparah oleh dua hal:

- query itu membaca dari `readDb` (replika). Replika bisa tertinggal beberapa detik, jadi baris
  yang sudah diproses masih terlihat `pending` dari sisi replika.
- `UpdateRefundStatus` dipanggil di luar transaksi klaim, jadi ada celah antara "melihat
  pending" dan "menandai selesai".

### BUG-REFUND-002 — refund kedua pada satu order tidak pernah sampai ke penumpang

`ProcessPendingRefunds` mengirim **order ID** sebagai reference ke provider:

```go
ref, gatewayErr = moneyGateway.ProcessRefundMoney(ctx, r.OrderID.String(), paymentRef, money, r.Reason)
```

Satu order dapat memiliki beberapa refund (mis. refund sebagian item, lalu sisanya). Karena
reference-nya sama, provider menganggap refund kedua sebagai replay refund pertama dan
mengembalikan referensi lama tanpa memindahkan uang. Refund kedua berstatus `processed` tetapi
uangnya tidak pernah berpindah — kegagalan yang tidak terlihat dari dalam sistem.

### BUG-REFUND-003 — kegagalan mencatat status ditelan setelah uang berpindah

```go
_ = s.refundRepo.UpdateRefundStatus(ctx, r.ID, status, &ref, errReason)
```

Pada titik ini uang mungkin sudah dipindahkan provider. Kalau UPDATE gagal, refund tetap
`processing` dan tidak pernah diproses lagi — uang penumpang hilang tanpa jejak. Pola yang sama
dipakai pada `_ = s.ProcessPendingRefunds(ctx)` di jalur pembuatan refund, menelan kegagalan
seluruh proses.

## Perbaikan

| Berkas | Perubahan |
|---|---|
| `domain/refund.go` | antarmuka `RefundRepository` menambah `ClaimPendingRefunds` dan `RequeueRefund` |
| `repository/refund_repo.go` | klaim `FOR UPDATE SKIP LOCKED` + UPDATE status dalam satu transaksi, **dibaca dari primary** (`r.db`); `RequeueRefund` hanya mengembalikan baris `processing` |
| `service/refund_service.go` | memakai klaim; reference provider = **refund ID**; kegagalan `UpdateRefundStatus` dilaporkan lewat `slog.Error` dengan `money_moved` dan diteruskan ke pemanggil; requeue saat gagal sebelum uang berpindah |

Alasan memakai refund ID, bukan order ID: idempotensi menjadi per **refund**, sehingga refund
berbeda pada satu order sama-sama dikreditkan, sedangkan refund yang sama yang diulang tetap
dikreditkan sekali.

## BUG-REFUND-004 (ditemukan saat menulis test integrasi) — NULL mematahkan SEMUA pembacaan refund

Tiga kolom `text` nullable (`cancellation_policy_version`, `tax_rule_version`,
`tax_jurisdiction`) dipetakan ke `string` polos di Go. Satu baris refund tanpa policy version
membuat pembacaan gagal:

```
sql: Scan error ... converting NULL to string is unsupported
```

Itu bukan hanya jalur klaim baru: `GetRefundsByOrder` dan `GetPendingRefunds` sama-sama
memakai `refundColumns`, jadi **seluruh** pembacaan refund rusak untuk baris seperti itu.
Diperbaiki dengan `COALESCE(..., '') AS <nama_kolom>` (alias wajib; tanpa alias sqlx gagal
memetakan). Kolom yang di Go bertipe `*string` sengaja tidak di-COALESCE karena `NULL` bermakna
"belum ada".

## Bukti

Test unit (mock yang benar-benar mengklaim, bukan hanya membaca):

```
--- PASS: TestProcessPendingRefundsConcurrentProcessorsCreditExactlyOnce
--- PASS: TestProcessPendingRefundsCreditsTwoRefundsOnOneOrderSeparately
--- PASS: TestProcessPendingRefundsIsIdempotentAcrossRuns
ok  tembus/order-service/internal/service  0.208s
```

Test ini dibuktikan **menangkap** bug lama: dengan perilaku lama dipulihkan sementara
(`GetPendingRefunds` + reference order ID), dua test gagal:

```
--- FAIL: TestProcessPendingRefundsConcurrentProcessorsCreditExactlyOnce
--- FAIL: TestProcessPendingRefundsCreditsTwoRefundsOnOneOrderSeparately
```

Test integrasi Postgres (klaim + requeue, `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL`):

```
--- PASS: TestClaimPendingRefundsTakesEachRowOnce          (0.06s)
--- PASS: TestRequeueRefundReturnsProcessingToPendingOnly  (0.07s)
ok  tembus/order-service/internal/repository  0.345s
```

## Yang belum terbukti

- **Race detector belum dijalankan — dan CI pun tidak menjalankannya.** `go test -race` gagal di
  mesin ini karena `CGO_ENABLED=0` dan `gcc` tidak ada di PATH (`-race requires cgo`).

  Yang saya temukan 2026-12-16 lebih buruk daripada soal mesin lokal: **`staging.yml` tidak punya
  job test untuk order-service maupun payment-service sama sekali.** Keduanya hanya muncul di
  langkah docker build/push. Langkah `-race` di berkas itu hanya ada untuk auth-service,
  datalake-worker, routing-service, dan developer-platform-service — empat service yang bukan
  jalur uang. Coverage Gate menjalankan test order/payment, tetapi **tanpa `-race`**
  (`go test -count=1 -timeout 15m -coverprofile=...`).

  Artinya seluruh uji konkurensi refund — klaim baris, idempotensi per-refund, saldo wallet vs
  ledger — tidak pernah dieksekusi dengan race detector di mana pun, termasuk di CI. Klaim
  "bebas race" karena itu tidak pernah punya bukti, bukan sekadar belum sempat dibuktikan.

  **Perbaikan (2026-12-16):** dua job baru di `staging.yml` — `Order Service Test (race)` dan
  `Payment Service Test (race)` — dengan Postgres service, `go test -race`, dan variabel
  `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL`/`TEMBUS_PAYMENT_TEST_DATABASE_URL` yang mengubah tes
  ber-DB dari SKIP menjadi dijalankan. YAML divalidasi (25 job, kedua job ada).

  **Bukti CI (2026-12-16).** Percobaan pertama gagal, dan kegagalannya **bukan race melainkan
  setup saya sendiri**: job diberi Postgres kosong tanpa migrasi, sehingga log berbunyi
  `relation "users" does not exist`, `customer_otp_challenges`, `ledger_journals`. Diperbaiki
  dengan mengikuti pola Coverage Gate (image `postgis/postgis:15-3.4` + langkah `goose ... up`).

  Percobaan kedua, pada commit `9079fc78`:

  ```text
  run id   : 49787813006
  sha      : 9079fc78
  Payment Service Test (race) : success
  Order Service Test (race)   : success
  ```

  Artinya suite penuh kedua layanan jalur uang — termasuk uji konkurensi refund, klaim baris,
  idempotensi per-refund, dan saldo wallet vs ledger — kini dijalankan **dengan race detector**,
  sesuatu yang belum pernah terjadi sebelumnya di repo ini. **Status butir `-race`: TERBUKTI
  untuk kedua layanan**, dengan batas yang dinyatakan di bawah.

  **Batas yang tetap berlaku, dan tidak diklaim:** race detector membuktikan tidak ada data race
  pada jalur yang dieksekusi oleh suite. Ia tidak membuktikan bebas race pada jalur yang tidak
  tercakup test, dan tidak menggantikan uji beban nyata.

  Perintah untuk pemilik bila ingin menjalankan sendiri di mesin ber-gcc:
  `CGO_ENABLED=1 go test -race ./internal/service -run "ProcessPendingRefunds|Refund|Settlement" ./...`
  dari `backend/order-service`, dan
  `CGO_ENABLED=1 go test -race ./...` dari `backend/payment-service`.

  **Verifikasi ulang (2026-12-18), pada commit `761d5992`:**

  ```text
  sha        : 761d59926b95a1c8e11c4c0b13519906e8da579a
  run id     : 50256279770  (CI/CD Staging, completed/success)
  job Order Service Test (race)   : id 155003527071  success
  job Payment Service Test (race) : id 155003527196  success
  ```

  Job order-service menjalankan `go test -race -timeout 20m ./...` dengan
  `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL` dan `REDIS_URL` terisi, sehingga test ber-DB
  **dijalankan** dan tidak di-skip. Ini verifikasi kedua untuk commit yang berbeda, jadi
  hijau di `9079fc78` bukan kebetulan satu run.
- **Pemindahan uang dua kali antar-worker belum diuji dengan dua proses nyata**; yang diuji
  adalah dua pemanggil terhadap database yang sama.
