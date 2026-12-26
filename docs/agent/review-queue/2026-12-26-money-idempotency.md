# REVIEW — idempotensi jalur uang: Refund dan DeductFromHold

**Tag:** `[REVIEW:money]`
**Tanggal:** 2026-12-26
**Pemicu:** perubahan pada jalur uang (`payment-service`), §14.10.

## Apa yang berubah

`backend/payment-service/internal/service/wallet_service.go`

| Fungsi | Sebelum | Sesudah |
|---|---|---|
| `Refund` | Pemeriksaan replay hanya bila `orderID != ""`; tanpa penjaga jumlah | Referensi wajib, `amount > 0` wajib, replay selalu diperiksa |
| `DeductFromHold` | Pemeriksaan replay hanya bila `referenceID != ""` | Referensi wajib, replay selalu diperiksa |
| baru | — | `ErrMoneyReferenceRequired` (sentinel level paket) |

## Mengapa ini P0, bukan kerapian

Saat referensi kosong, kedua fungsi **tetap** menjalankan
`WithTx → UpdateBalance`. Retry webhook pembayaran atau double-submit internal
karena itu bisa menggerakkan saldo dua kali. `Refund` juga menulis kunci ledger
`LEDGER-REFUND-` (akhiran kosong), sehingga refund tanpa referensi tidak dapat
dibedakan satu sama lain lewat kunci idempotensi.

Celah kedua ketemu saat menulis test: `Refund` tidak menolak `amount <= 0`,
padahal `Deposit` dan `DeductFromHold` menolaknya. Pada jalur kredit, jumlah
negatif berarti mendebit saldo nasabah.

## Yang perlu diperiksa pengulas

1. **Apakah menolak referensi kosong memutus pemanggil sah?** Pemanggil yang ada
   hanya dua, keduanya meneruskan referensi dari body request:
   `wallet_handler.go:224` (`Refund`) dan `:390` (`DeductFromHold`). Periksa
   apakah ada jalur operator/admin yang selama ini sengaja mengirim string kosong.
2. **Bentuk galatnya.** `ErrMoneyReferenceRequired` dikembalikan apa adanya, jadi
   handler meneruskannya sebagai galat internal/`500`-an yang ada. Kalau kontrak
   API menginginkan `400 ERR_INVALID_INPUT`, itu perubahan terpisah yang belum
   saya lakukan.
3. **Idempotensi konkurensi.** Dua permintaan bersamaan dengan referensi sama
   masih bergantung pada `IsRefundProcessed`/`GetTransactionByReferenceID` yang
   membaca sebelum menulis. Perbaikan ini menutup jalur "referensi kosong", bukan
   balapan baca-tulis. Itu butuh unique constraint atau `SELECT … FOR UPDATE`, dan
   belum dikerjakan.

## Bukti yang dijalankan

```
go test ./internal/service/ -run 'TestRefundRejectsEmptyReference|TestDeductFromHoldRejectsEmptyReference|TestRefundStillRejectsNonPositiveAmount' -v
  --- PASS (3/3)
go test ./...          # payment-service, 8 paket
  ok  semuanya
```

Sebelum perbaikan ketiganya gagal dengan panic nil-pointer di
`wallet_service.go:720`, bukan dengan asersi — lihat `BUG-MONEY-IDEMPOTENCY.md`.

## Tidak diuji (NOT_RUN)

Replay dan konkurensi terhadap PostgreSQL sungguhan: butuh database berjalan.
