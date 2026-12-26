# BUG-MONEY-IDEMPOTENCY — idempotensi dan penjaga jumlah pada `Refund` dan `DeductFromHold`

**Tingkat:** P0 (jalur uang)
**Status:** DIPERBAIKI, belum diverifikasi pengulas
**Tanggal temuan:** 2026-12-26
**Berkas terdampak:** `backend/payment-service/internal/service/wallet_service.go`

---

## Yang salah

Dua fungsi uang menegakkan idempotensi secara **opsional** — pemeriksaan replay
hanya berjalan bila referensi kebetulan tidak kosong, lalu eksekusi tetap lanjut:

```go
// Refund, sebelum perbaikan (wallet_service.go:709-718)
if orderID != "" {
    processed, err := s.repo.IsRefundProcessed(ctx, orderID)
    ...
    if processed { return nil }
}
// lanjut: WithTx → UpdateBalance(+amount) → CreateTransaction → ledger
```

```go
// DeductFromHold, sebelum perbaikan (wallet_service.go:1071-1082)
if referenceID != "" {
    alreadyProcessed, err := s.repo.GetTransactionByReferenceID(ctx, referenceID)
    ...
}
// lanjut: WithTx → UpdateBalance(-amount) → UpdateHold
```

Akibatnya, saat referensi kosong:

1. **Tidak ada pemeriksaan replay sama sekali.** Webhook pembayaran yang retry, atau
   permintaan internal yang dikirim dua kali, akan mengkredit (`Refund`) atau
   mendebit (`DeductFromHold`) saldo dua kali.
2. **Kunci ledger menjadi kosong.** `Refund` menulis
   `IdempotencyKey: fmt.Sprintf("LEDGER-REFUND-%s", orderID)` → `LEDGER-REFUND-`.
   Dua refund tanpa referensi memakai kunci ledger yang sama, sehingga yang
   membedakan hanya kolom lain — bukan jaminan keunikan.

Perbandingan dengan fungsi uang lain di berkas yang sama menunjukkan ini
inkonsistensi, bukan desain: `Deposit` (`:284-286`), `DeductFakeSosPenalty`
(`:774-777`), dan `ProcessTip` (`:948-951`) semuanya menolak referensi kosong
lebih dulu.

## Celah kedua yang ditemukan saat menguji

`Refund` juga **tidak punya penjaga jumlah**. `Deposit` (`:289-291`) dan
`DeductFromHold` (`:1072-1074`) menolak `amount <= 0`; `Refund` meneruskannya ke
`UpdateBalance`. Karena `Refund` adalah jalur kredit, jumlah negatif akan
**mendebit** saldo nasabah tanpa jejak yang jelas.

## Perbaikan

`backend/payment-service/internal/service/wallet_service.go`:

- Sentinel baru `ErrMoneyReferenceRequired` (level paket, di akhir berkas).
- `Refund`: `strings.TrimSpace(orderID)`, tolak kosong, tolak `amount <= 0`,
  lalu jalankan pemeriksaan replay tanpa syarat.
- `DeductFromHold`: `strings.TrimSpace(referenceID)`, tolak kosong, lalu jalankan
  pemeriksaan replay tanpa syarat.

Tidak ada perubahan pada `ledger_entries` (sesuai larangan goal), tidak ada tabel
baru, tidak ada perubahan skema.

## Bukti

Test regresi baru: `backend/payment-service/internal/service/wallet_money_reference_test.go`

```
go test ./internal/service/ -run 'TestRefundRejectsEmptyReference|TestDeductFromHoldRejectsEmptyReference|TestRefundStillRejectsNonPositiveAmount' -v
--- PASS: TestRefundRejectsEmptyReference
--- PASS: TestDeductFromHoldRejectsEmptyReference
--- PASS: TestRefundStillRejectsNonPositiveAmountBeforeTouchingMoney
ok  tembus/payment-service/internal/service
```

Sebelum perbaikan, ketiganya gagal — dan kegagalannya bukan asersi, melainkan
**panic nil-pointer** saat `Refund` dengan referensi kosong masuk `WithTx`:

```
panic: runtime error: invalid memory address or nil pointer dereference
tembus/payment-service/internal/service.(*walletService).Refund(...)
    .../wallet_service.go:720
```

Itu memperlihatkan masalahnya: tanpa referensi, tidak ada yang menahan eksekusi.

Seluruh suite layanan tetap hijau: `go test ./...` → 8 paket `ok`.

## Yang belum diuji (`NOT_RUN`)

- Replay nyata terhadap PostgreSQL: butuh database berjalan. Test di atas menguji
  kontrak tingkat layanan, bukan isolasi transaksi antarkoneksi.
- Konkurensi dua permintaan bersamaan dengan referensi yang sama: belum ada test
  konkurensi untuk dua fungsi ini. Ini utang yang harus ditutup sebelum uang
  sungguhan bergerak — dicatat, tidak diklaim selesai.

## Balapan baca-tulis: kini terbukti di skema, bukan lagi dugaan

Perbaikan di atas menutup jalur "referensi kosong". Jalur kedua masih terbuka:
dua permintaan **bersamaan** dengan referensi yang sama-sama sah.

`Refund` memeriksa replay lewat `s.repo.IsRefundProcessed` lalu menulis di
transaksi terpisah. Tidak ada yang menahan dua koneksi melewati pemeriksaan itu
sekaligus, dan **database tidak punya constraint unik untuk menahannya**. Yang
ada hanya indeks biasa pada `reference_id`:

| Berkas migrasi | Baris | Isi |
|---|---|---|
| `backend/payment-service/migrations/001_create_wallet_tables.sql` | 46 | `CREATE INDEX IF NOT EXISTS idx_wallet_transactions_reference_id ON wallet_transactions(reference_id);` |
| `backend/payment-service/migrations/002_separate_wallet_tables.sql` | 72-73 | indeks yang sama untuk `customer_wallet_transactions` dan `courier_wallet_transactions` |
| `backend/payment-service/migrations/004_add_wallet_tx_indexes.sql` | 6-7 | mengulang dua indeks di atas |

Indeks mempercepat pencarian; ia **tidak** menolak baris duplikat. Lima berkas
migrasi `payment-service` sudah dibaca seluruhnya dan tidak satu pun memakai
`UNIQUE` pada `reference_id`, dan tidak ada kolom `idempotency_key` di skema
wallet sama sekali.

**Keputusan yang saya ambil, dan alasannya.** Menambahkan `UNIQUE` bukan tambalan
cepat yang aman:

1. Constraint akan **gagal dipasang** bila di staging sudah ada baris duplikat —
   perlu audit data lebih dulu, dan audit itu butuh database hidup (`NOT_RUN`).
2. Satu referensi bisa sah dipakai lebih dari satu baris untuk **tipe transaksi
   berbeda** (mis. tip dan refund pada order yang sama). Constraint naif pada
   `reference_id` saja akan memutus alur yang benar.
3. `wallet_transactions` adalah tabel bersama; AGENTS.md §14.9 mewajibkan handoff
   sebelum perubahan skema pada tabel bersama.

Karena itu bentuk penutupnya harus `UNIQUE (wallet_id, type, reference_id)` —
bukan `reference_id` tunggal — didahului query audit duplikat di staging. Itu
pekerjaan tersendiri dan **belum dikerjakan**; statusnya tetap terbuka dengan
bentuk perbaikan yang sudah ditentukan, bukan dibiarkan kabur.
