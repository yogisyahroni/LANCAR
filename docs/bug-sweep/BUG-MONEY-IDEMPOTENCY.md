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
