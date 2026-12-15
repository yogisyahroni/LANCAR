# BUG-AUD008 — repository wallet menyamarkan error database

Status: **FIXED** (5 fungsi, 5 test regresi)

## Akar masalah

`backend/payment-service/internal/repository/postgres_repository.go` mencari wallet di
`customer_wallets` lalu, bila tidak ketemu, di `courier_wallets`. Percabangannya memakai
`if err == nil`, sehingga **error database diperlakukan sama dengan "tidak ada baris"**:

| Fungsi | Perilaku lama |
|---|---|
| `UpdateBalance` | error pada UPDATE customer → lanjut UPDATE courier |
| `UpdateHold` | idem |
| `UpdateHoldMinimum` | idem |
| `CreateTransaction` | `EXISTS` gagal → dianggap "milik courier" → INSERT ke tabel transaksi courier |
| `GetTransactions` | kegagalan baca tabel customer → lanjut baca tabel courier |

Akibat nyatanya bermacam-macam, dan yang paling berbahaya bukan soal pesan error:

1. **Error koneksi hilang.** Pemanggil menerima `"wallet not found"` atau
   `"concurrent update detected"` untuk kegagalan jaringan. Investigasi jadi menyesatkan.
2. **Tulis ke tabel yang salah.** Pada `UpdateBalance`/`UpdateHold`, error saat membaca tabel
   customer membuat saldo/hold ditulis ke tabel wallet courier. Kalau kebetulan ada wallet dengan
   UUID yang sama di sana (atau query kedua juga mengenai baris lain), uang berpindah ke pemilik
   yang salah.
3. **Transaksi tercatat di buku milik wallet lain.** `CreateTransaction` menebak tabel dari
   `EXISTS` yang gagal. Transaksi itulah yang dipakai rekonsiliasi saldo, jadi kesalahannya
   menjalar ke pembukuan.
4. **Rekonsiliasi membaca "tidak ada transaksi".** `GetTransactions` yang gagal di tabel customer
   lalu membaca tabel courier akan melaporkan daftar kosong, dan "kosong" adalah kesimpulan yang
   salah ketika sumbernya error.

Catatan penting: preseden yang **benar** sudah ada di berkas yang sama —
`GetTransactionByReferenceID` hanya fallback ketika `errors.Is(err, sql.ErrNoRows)`. Jadi
perbaikan ini menyamakan lima fungsi dengan pola yang sudah dipakai repo, bukan memilih desain
baru.

## Perbaikan

Fallback ke tabel courier hanya sah ketika tabel customer benar-benar tidak punya barisnya:

```go
res, err := r.execContext(ctx, query, ...)
if err != nil {
    return fmt.Errorf("update customer wallet balance %s: %w", walletID, err)
}
if count, rowsErr := res.RowsAffected(); rowsErr == nil && count > 0 {
    return nil
}
// baru di sini fallback ke courier
```

`CreateTransaction` meneruskan kegagalan `EXISTS` dan hanya menebak courier ketika `!exists`.
`GetTransactions` meneruskan kegagalan baca tabel customer tanpa membaca tabel kedua.

## Bukti test — termasuk kegagalan proses saya sendiri

Test pertama yang saya tulis memakai database yang tidak bisa dijangkau. **Kelima kasus LULUS pada
kode yang cacat.** Sebabnya: dengan database mati, query kedua juga gagal, sehingga perilaku
fallback tidak pernah terbedakan. Test seperti itu tidak membuktikan apa pun, dan kalau saya
melaporkannya sebagai bukti, itu klaim palsu.

Test ditulis ulang dengan `go-sqlmock` (sudah dipakai order-service; ditambahkan ke
payment-service dari module cache) memakai skenario yang benar-benar membedakan: query
`customer_wallets` **GAGAL**, dan tidak ada ekspektasi untuk `courier_wallets`.

Pada kode lama, kelima test **gagal**:

```
--- FAIL: TestUpdateBalanceDoesNotFallBackToCourierOnDatabaseError
        error database ditelan: UpdateBalance melaporkan sukses padahal UPDATE customer gagal
--- FAIL: TestUpdateHoldDoesNotFallBackToCourierOnDatabaseError
--- FAIL: TestUpdateHoldMinimumDoesNotFallBackToCourierOnDatabaseError
--- FAIL: TestCreateTransactionDoesNotGuessTableOnDatabaseError
--- FAIL: TestGetTransactionsDoesNotFallBackToCourierOnDatabaseError
        error database ditelan: pembacaan melaporkan sukses dengan 0 transaksi
```

Setelah perbaikan, kelima test lulus:

```
--- PASS: TestUpdateBalanceDoesNotFallBackToCourierOnDatabaseError
--- PASS: TestUpdateHoldDoesNotFallBackToCourierOnDatabaseError
--- PASS: TestUpdateHoldMinimumDoesNotFallBackToCourierOnDatabaseError
--- PASS: TestCreateTransactionDoesNotGuessTableOnDatabaseError
--- PASS: TestGetTransactionsDoesNotFallBackToCourierOnDatabaseError
ok  tembus/payment-service/internal/repository  0.961s
```

Kegagalan perantara yang juga saya catat: setelah perbaikan, test sempat gagal dengan
"there is a remaining expectation which was not matched: UPDATE courier_wallets …". Itu justru
bukti perbaikannya bekerja — kode berhenti menyentuh tabel courier — sementara test saya masih
mendaftarkan ekspektasi untuk perilaku cacat. Ekspektasi itu dihapus; dengan begitu test lulus pada
kode benar dan tetap menangkap bila fallback cacat kembali (error asli akan hilang dari pesan
pemanggil).

## Verifikasi

```
go build ./...                        exit 0
go vet ./internal/repository/         bersih
go test ./internal/repository -run …  ok 0.961s (5/5 PASS)
```

## Yang belum

`GetByUserID` dan `GetByID` memakai pola fallback serupa (`customer` lalu `courier`). Keduanya
tidak termasuk daftar lokasi AUD-008 dan tidak saya ubah, supaya pekerjaan ini tetap pada lingkup
yang diminta. Kalau pola yang sama ingin disamakan, itu pekerjaan terpisah dengan test-nya sendiri.
