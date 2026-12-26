# BUG-WALLET-TX-LOOKUP-SCOPE — pembacaan referensi tanpa scope dompet

**Status:** fungsi ber-scope SUDAH ADA dan terbukti; pemindahan 11 pemanggil BELUM.
**Ditemukan:** 2026-12-26, saat menutup `BUG-SOS-CROSS-WALLET-REFERENCE.md`.
**Klasifikasi:** jalur uang (`[REVIEW:money]`).

## Masalahnya

`GetTransactionByReferenceID` (`payment-service/internal/repository/postgres_repository.go:397`) hanya
menerima `reference_id`. Karena itu implementasinya harus menebak baris mana yang dimaksud: ia mencari
di `customer_wallet_transactions` lebih dulu, lalu — bila tidak ada — di `courier_wallet_transactions`,
keduanya `LIMIT 1`.

Tebakan itu tidak bisa benar, karena index unik transaksi wallet adalah
`(wallet_id, type, reference_id)` — bukan `reference_id` saja. Satu referensi **sah** muncul di beberapa
dompet. Referensi insiden SOS adalah contoh nyata: penalti korban dan hadiah penolong memakai
`reference_id` insiden yang sama pada dua dompet berbeda.

Akibatnya pembacaan tanpa scope mengembalikan baris dompet lain seolah-olah milik pemanggil. Di jalur
SOS efeknya sudah tercatat: hadiah penolong menemukan baris milik korban, menyimpulkan "sudah dibayar",
lalu berhenti **tanpa galat dan tanpa log** — penolong tidak pernah menerima uangnya
(`BUG-SOS-CROSS-WALLET-REFERENCE.md`).

## Kenapa tidak cukup menambal pemanggil

Dua pemanggil SOS diperbaiki dengan membandingkan `WalletID` setelah baris terbaca. Itu benar tetapi
terlambat: keputusan "sudah pernah ditangani?" seharusnya dijawab oleh query, bukan diperiksa setelah
baris dompet lain terlanjur dikembalikan. Fungsi itu dipakai di **11 titik** `wallet_service.go` —
penomoran **sebelum** perubahan ini: (`:168`, `:256`, `:808`, `:866`, `:894`, `:949`, `:977`, `:1102`,
`:1257`, `:1332`, `:1422`) — dan setiap pemanggil baru harus ingat memeriksanya sendiri.

## Perbaikannya

Fungsi baru `GetTransactionByReferenceIDScoped(ctx, walletID, referenceID)`:

```sql
SELECT … FROM customer_wallet_transactions
 WHERE wallet_id = $1 AND reference_id = $2
UNION ALL
SELECT … FROM courier_wallet_transactions
 WHERE wallet_id = $1 AND reference_id = $2
LIMIT 1
```

Tiga sifat yang disengaja:

1. **`wallet_id` disaring di kedua tabel**, jadi jawabannya tidak bergantung pada urutan tabel dan tidak
   bisa mengembalikan dompet lain.
2. **Satu query, bukan `EXISTS` lalu query kedua.** `wallet_id` adalah UUID unik lintas kedua tabel,
   jadi menebak tabel tidak diperlukan; jalur baca ini dipanggil 11 kali dan tidak perlu dua round trip.
3. **Tidak ditemukan bukan galat.** `(nil, nil)` berarti dompet ini belum pernah menangani referensi
   itu — jawaban normal bagi pemanggil idempoten. Galat hanya untuk kegagalan query.

Kontraknya ditulis di `domain/wallet.go` tepat pada deklarasi interface, supaya pemanggil berikutnya
tidak perlu membaca implementasi untuk tahu arti `nil`.

## Bukti yang dijalankan

Merah lebih dulu — bentuk query lama tidak menyaring `wallet_id`, sehingga referensi milik dompet lain
terbaca sebagai milik pemanggil. Tiga test di
`internal/repository/wallet_tx_lookup_scope_test.go`:

| Test | Yang dibuktikan |
|---|---|
| `TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow` | baris milik dompet lain **tidak** dikembalikan (`nil`), dan query benar-benar memuat `wallet_id = $1` di kedua cabang |
| `TestGetTransactionByReferenceIDScopedReturnsOwnRow` | kontrol positif: baris dompet sendiri tetap terbaca |
| `TestGetTransactionByReferenceIDScopedRejectsEmptyReference` | referensi kosong adalah galat pemanggil, bukan query |

Hijau:

```
go test ./internal/repository/ -run TestGetTransactionByReferenceIDScoped -v
--- PASS: TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow
--- PASS: TestGetTransactionByReferenceIDScopedReturnsOwnRow
--- PASS: TestGetTransactionByReferenceIDScopedRejectsEmptyReference
ok  	tembus/payment-service/internal/repository
```

**Uji mutasi (AGENTS.md §15.8).** Melepas `wallet_id = $1 AND` dari cabang pertama membuat dua test
gagal; berkas dipulihkan lalu hijau kembali. Tanpa langkah ini, test hanya menemani kode, bukan menjaga:

```
--- FAIL: TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow
--- FAIL: TestGetTransactionByReferenceIDScopedReturnsOwnRow
FAIL	tembus/payment-service/internal/repository
--- pulih ---
ok  	tembus/payment-service/internal/repository
```

Seluruh paket: `go build ./...` exit 0, `go vet ./internal/...` exit 0, `go test ./... -count=1`
8 paket `ok`.

## Yang belum ditutup, dan tidak diklaim

- **Empat titik SOS sudah dipindah 2026-12-27.** `DeductFakeSosPenalty` dan
  `CreditSosHelperReward` — pre-check di dalam transaksi maupun replay setelah `23505` — kini memakai
  `GetTransactionByReferenceIDScoped`. Dompet korban/penolong ditangkap keluar closure
  (`victimWalletID`, `helperWalletID`) supaya jalur replay memakai dompet yang sama, bukan menebak dari
  `reference_id`. Bukti: delapan `TestSos*` hijau, dan uji mutasi — mengembalikan pre-check penalti ke
  lookup tanpa scope membuat **empat** test gagal, lalu hijau setelah dipulihkan.
- **`CreateTopUp` sudah dipindah juga (2026-12-27).** Dompetnya memang sudah diketahui dari
  `GetBalance` sebelum lookup, jadi scoping tidak menambah round trip. Test regresinya
  (`internal/service/topup_reference_scope_test.go`) memakai fake yang mengimplementasikan **kedua**
  lookup dan menghitung pemanggilannya, sehingga ia membuktikan fungsi mana yang benar-benar dipakai —
  bukan hanya hasil akhirnya. Uji mutasi: mengembalikan `CreateTopUp` ke lookup tanpa scope membuat test
  gagal dengan `top up idempotency key was reused with a different request`, lalu hijau setelah
  dipulihkan.
- **Enam pemanggil lain masih memakai fungsi tanpa scope:** `depositReplay` (`:256`), `ProcessTip`
  (`:985`), `DeductFromHold` (`:1110`), `HandleTopUpCallback` (`:1257`), `HandleDisbursementCallback`
  (`:1332`), `RefundTip` (`:1422`). Selama itu belum, celah yang mendasari bug SOS masih bisa muncul di
  jalur tersebut.
- **Dua dari enam itu tidak bisa di-scope apa adanya:** `HandleTopUpCallback` dan
  `HandleDisbursementCallback` hanya menerima `referenceID` dari provider webhook dan belum tahu
  dompetnya saat memanggil — keduanya butuh lookup yang mengembalikan dompet lalu diperiksa, bukan
  scoped lookup. Ini keputusan desain yang belum diambil.
- **`UNION ALL` belum diukur rencananya di PostgreSQL sungguhan.** Tidak ada `EXPLAIN` yang dijalankan;
  index `(wallet_id, type, reference_id)` seharusnya melayani kedua cabang, tetapi itu INFERRED dari
  definisi index, bukan VERIFIED dengan `EXPLAIN ANALYZE`.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Lookup lama menebak tabel dengan `LIMIT 1` tanpa `wallet_id` | VERIFIED | `postgres_repository.go:397-420` (sebelum perubahan) |
| Index unik adalah `(wallet_id, type, reference_id)`, bukan `reference_id` | VERIFIED | `migrations/20261226175317_wallet_tx_unique_reference.sql` |
| Referensi yang sama sah dipakai dua dompet berbeda (SOS) | VERIFIED | `BUG-SOS-CROSS-WALLET-REFERENCE.md`; `sos_cross_wallet_reference_test.go` |
| Fungsi ber-scope menyaring `wallet_id` di kedua tabel | VERIFIED | `postgres_repository.go`; regex `wallet_id = \$1 AND reference_id = \$2` di tiga test |
| Test menangkap pelepasan scope | VERIFIED | uji mutasi: dua test FAIL, lalu `ok` setelah dipulihkan |
| Seluruh `payment-service` tetap hijau | VERIFIED | `go test ./...` 8 paket `ok`; `go vet` exit 0 |
| Empat titik SOS memakai lookup ber-scope | VERIFIED | `wallet_service.go` — `GetTransactionByReferenceIDScoped` di pre-check dan replay kedua fungsi SOS; delapan `TestSos*` hijau |
| Jalur SOS dijaga test terhadap regresi scoping | VERIFIED | uji mutasi: pre-check penalti dikembalikan ke lookup tanpa scope → 4 test FAIL, lalu `ok` setelah dipulihkan |
| `CreateTopUp` memakai lookup ber-scope | VERIFIED | `wallet_service.go:168`; `topup_reference_scope_test.go` hijau, memanggil lookup ber-scope dan tidak memanggil yang tanpa scope |
| Test `CreateTopUp` menangkap pelepasan scope | VERIFIED | uji mutasi: lookup dikembalikan tanpa scope → FAIL `top up idempotency key was reused with a different request`, lalu `ok` |
| Enam pemanggil lain masih memakai lookup tanpa scope | VERIFIED | `grep GetTransactionByReferenceID` pada `wallet_service.go`: `:256`, `:985`, `:1110`, `:1257`, `:1332`, `:1422` |
| Dua pemanggil webhook tidak bisa di-scope apa adanya | INFERRED | `HandleTopUpCallback`/`HandleDisbursementCallback` hanya menerima `referenceID`; dompet baru diketahui setelah baris terbaca |
| `UNION ALL` memakai index pada kedua cabang | INFERRED | definisi index; belum ada `EXPLAIN` yang dijalankan |
