# BUG-WEBHOOK-AMBIGUOUS-REFERENCE — webhook provider memilih dompet dengan menebak

**Status:** DITUTUP untuk kedua callback. Penjagaan baru terbukti lewat uji mutasi.
**Ditemukan:** 2026-12-27, saat menutup sisa pemanggil `BUG-WALLET-TX-LOOKUP-SCOPE.md`.
**Klasifikasi:** jalur uang (`[REVIEW:money]`).

## Masalahnya

`HandleTopUpCallback` dan `HandleDisbursementCallback` hanya menerima `reference_id` dari provider.
Keduanya lalu membaca transaksi lewat `GetTransactionByReferenceID`
(`internal/repository/postgres_repository.go`), yang mencari dengan `reference_id` saja: tabel
customer dulu, kalau kosong tabel courier, keduanya `LIMIT 1`.

Baris hasil bacaan itu **dipakai untuk memindahkan saldo**:

| Callback | Baris dipakai untuk |
|---|---|
| `HandleTopUpCallback` | `UpdateBalance(tx.WalletID, +tx.Amount)` — mengkredit dompet |
| `HandleDisbursementCallback` (FAILED) | `UpdateBalance(tx.WalletID, +tx.Amount+tx.Fee)` — mengembalikan dana ke dompet |

Jadi salah-baca di sini bukan "operasi dilewati" seperti pada jalur SOS. Ia **mengkredit dompet orang
lain**, atau mengembalikan dana penarikan ke dompet yang bukan pemiliknya.

Referensinya memang bisa bertabrakan. `CreateTopUp` membentuk
`referenceID := fmt.Sprintf("TOPUP-%s", idempotencyKey)` (`wallet_service.go`), dan `idempotencyKey`
berasal dari header yang dikirim klien (`handler/wallet_handler.go`), hanya divalidasi panjang dan
karakternya. Dua pengguna berbeda yang mengirim kunci sama menghasilkan dua baris `PENDING` dengan
`reference_id` identik di dua dompet — dan index uniknya memang hanya
`(wallet_id, type, reference_id)`, bukan `reference_id` saja.

Penarikan lebih aman secara struktur: `refID` menyertakan milidetik
(`WD-<prefix>-<UnixMilli>`), jadi tabrakan di sana jauh lebih kecil kemungkinannya. Tetap tidak nol,
dan penyaringannya gratis karena memakai penjagaan yang sama.

## Bukti merah sebelum perbaikan

Test baru di `internal/service/webhook_callback_ambiguity_test.go` memodelkan satu referensi yang
tercatat di dua dompet berbeda. Sebelum perbaikan, callback memprosesnya tanpa galat:

```
--- FAIL: TestTopUpCallbackRefusesAmbiguousReference (0.00s)
    webhook_callback_ambiguity_test.go:119: webhook memproses referensi ambigu tanpa galat;
    saldo dompet A=0 B=75000
FAIL	tembus/payment-service/internal/service
```

`B=75000` adalah jumlah baris dompet **lain** — dompet yang tidak berhak menerima dana itu bertambah.

## Perbaikannya

1. **Lookup yang jujur.** `GetTransactionsByReferenceID(ctx, referenceID)` mengembalikan **semua**
   baris untuk referensi itu (`UNION ALL` kedua tabel, tanpa `LIMIT`). Kontraknya ditulis di
   `domain/wallet.go`: daftar kosong berarti referensi belum pernah dicatat, bukan galat.
2. **Gagal tertutup.** `walletService.resolveWebhookTransaction` memakai daftar itu dan menolak
   memproses bila hasilnya nol atau lebih dari satu. Galatnya menyebut jumlah dompet yang bertabrakan
   tanpa mencetak isi transaksi:

   ```
   ambiguous reference <ref>: tercatat di 2 dompet, perlu tinjauan manual
   ```

   Pilihan ini disengaja: webhook yang gagal bisa ditinjau operator, sedangkan saldo yang sudah masuk
   ke dompet salah jauh lebih mahal untuk dibatalkan. Webhook provider umumnya mengulang kiriman,
   jadi penolakan tidak menghilangkan notifikasi.
3. **Kedua callback memakainya**, bukan hanya top-up: keduanya sama-sama memindahkan saldo dengan
   baris hasil bacaan.

## Bukti hijau sesudah perbaikan

```
ok  tembus/payment-service/internal/service
```

Tiga test, bukan satu:

| Test | Yang dibuktikan |
|---|---|
| `TestTopUpCallbackRefusesAmbiguousReference` | referensi di dua dompet ditolak; tidak ada saldo berubah, status tidak disentuh |
| `TestDisbursementCallbackRefusesAmbiguousReference` | jalur FAILED tidak mengembalikan dana ke dompet mana pun saat referensi ambigu |
| `TestTopUpCallbackProcessesUnambiguousReference` | kontrol positif: referensi tunggal tetap diproses dan **dompet pemiliknya** yang dikredit |

Kontrol positif itu penting. Tanpa dia, penjagaan bisa "lulus" hanya karena menolak semuanya.

## Uji mutasi (AGENTS.md §15.8)

Penjagaan diganti menjadi menebak baris pertama (`return candidates[0], nil`); kedua test ambigu harus
merah:

```
--- FAIL: TestTopUpCallbackRefusesAmbiguousReference
    webhook_callback_ambiguity_test.go:119: webhook memproses referensi ambigu tanpa galat;
    saldo dompet A=50000 B=0
--- FAIL: TestDisbursementCallbackRefusesAmbiguousReference
    webhook_callback_ambiguity_test.go:147: callback disbursement memproses referensi ambigu tanpa galat;
    saldo dompet A=52500 B=0
--- pulih ---  8 paket ok
```

Mutan pertama saya **gagal membuktikan apa pun**: here-string PowerShell multi-baris tidak cocok
dengan line ending berkas sehingga `MUTATION_NOT_APPLIED` dan test tetap hijau. Saya ulang dengan
target satu baris yang unik, dan itulah hasil di atas.

Seluruh paket: `go build ./...` exit 0, `go vet ./internal/...` exit 0,
`go test ./... -count=1` 8 paket `ok`.

## Yang tidak diklaim

- **Belum ada keputusan bisnis untuk referensi ambigu.** Saat ini ia ditolak. Bila operator
  menemukannya di produksi, tidak ada endpoint admin untuk memilih dompet yang benar; penyelesaiannya
  masih manual. Itu pekerjaan terpisah dan belum dikerjakan.
- **Pencegahan di hulu belum dilakukan.** Referensi top-up masih bisa bertabrakan antar pengguna
  karena dibentuk dari kunci idempotensi kiriman klien. Alternatifnya adalah menurunkan kunci itu
  per-dompet, tetapi itu mengubah perilaku replay klien dan belum diputuskan pemilik.
- **Tidak ada test terhadap PostgreSQL sungguhan** untuk query `UNION ALL` baru; dukungan index
  adalah INFERRED dari definisi index, belum diukur dengan `EXPLAIN ANALYZE`.
- **Provider sungguhan tidak diuji** (butuh kunci Xendit milik pemilik) — `NOT_RUN`.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Callback webhook memakai baris hasil lookup untuk memindahkan saldo | VERIFIED | `wallet_service.go` — `UpdateBalance(txCtx, wallet.ID, ...)` pada kedua callback |
| Lookup lama memilih satu baris (`LIMIT 1`) tanpa memberi tahu ada baris lain | VERIFIED | `postgres_repository.go:437` (sebelum perubahan) |
| Referensi top-up dibentuk dari kunci idempotensi kiriman klien | VERIFIED | `wallet_service.go` `referenceID := fmt.Sprintf("TOPUP-%s", idempotencyKey)`; `wallet_handler.go` membaca header `Idempotency-Key` |
| Referensi ambigu membuat callback mengkredit dompet lain | VERIFIED | test merah: `saldo dompet A=0 B=75000` |
| Penjagaan baru menolak referensi ambigu | VERIFIED | `resolveWebhookTransaction`; dua test ambigu hijau |
| Penjagaan dijaga terhadap regresi | VERIFIED | uji mutasi: `candidates[0]` → 2 test FAIL, lalu `ok` setelah dipulihkan |
| Referensi tunggal tetap diproses seperti sebelumnya | VERIFIED | `TestTopUpCallbackProcessesUnambiguousReference` hijau |
| Referensi penarikan menyertakan milidetik sehingga lebih kecil kemungkinan tabrakan | VERIFIED | `wallet_service.go` `refID = fmt.Sprintf("WD-%s-%d", ..., time.Now().UnixMilli())` |
| Query `UNION ALL` baru memakai index pada kedua cabang | INFERRED | definisi index; belum ada `EXPLAIN` |
| Channel notifikasi provider mengulang kiriman sehingga penolakan aman | ASSUMED | dokumentasi provider tidak dibaca di sesi ini; perlu VERIFIED sebelum rilis |
