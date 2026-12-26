# [REVIEW:money] Pembacaan referensi transaksi wallet kini ber-scope dompet

- **Tanggal:** 2026-12-27 (UTC)
- **Area:** B (payment-service)
- **Klasifikasi review:** money
- **Berkas yang berubah:**
  - `backend/payment-service/internal/domain/wallet.go`
  - `backend/payment-service/internal/repository/postgres_repository.go`
  - `backend/payment-service/internal/repository/wallet_tx_lookup_scope_test.go` (baru)
  - `docs/bug-sweep/BUG-WALLET-TX-LOOKUP-SCOPE.md` (baru)
  - `docs/PRODUCTION-READINESS-MATRIX.md`

## Apa yang berubah

`GetTransactionByReferenceID` hanya menerima `reference_id`, sehingga implementasinya menebak baris
yang dimaksud: cari di tabel customer, lalu courier, keduanya `LIMIT 1`. Index unik transaksi wallet
adalah `(wallet_id, type, reference_id)`, bukan `reference_id` saja — jadi satu referensi sah muncul di
beberapa dompet, dan pembacaan tanpa scope mengembalikan baris dompet lain seolah milik pemanggil.

Fungsi baru `GetTransactionByReferenceIDScoped(ctx, walletID, referenceID)` menyaring `wallet_id` di
kedua tabel dalam satu query `UNION ALL`. `wallet_id` unik lintas kedua tabel, jadi menebak tabel tidak
diperlukan: satu round trip, dan jawabannya tidak bergantung urutan tabel. Kontrak `(nil, nil)` =
"dompet ini belum pernah menangani referensi itu" ditulis pada deklarasi interface.

## Mengapa ini bukan menambal pemanggil

Dua pemanggil SOS sebelumnya diperbaiki dengan membandingkan `WalletID` **setelah** baris terbaca. Itu
benar tetapi terlambat: pertanyaan "sudah pernah ditangani?" harus dijawab query, bukan diperiksa
setelah baris dompet lain terlanjur dikembalikan. Fungsi tanpa scope dipakai di 11 titik
`wallet_service.go`, dan setiap pemanggil baru harus ingat memeriksanya sendiri.

## Bukti yang dijalankan

Tiga test di `internal/repository/wallet_tx_lookup_scope_test.go` — baris dompet lain tidak
dikembalikan, baris dompet sendiri tetap terbaca, referensi kosong ditolak:

```
--- PASS: TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow
--- PASS: TestGetTransactionByReferenceIDScopedReturnsOwnRow
--- PASS: TestGetTransactionByReferenceIDScopedRejectsEmptyReference
ok  	tembus/payment-service/internal/repository
```

Uji mutasi (AGENTS.md §15.8) — melepas `wallet_id = $1 AND` dari cabang pertama:

```
--- FAIL: TestGetTransactionByReferenceIDScopedDoesNotReturnAnotherWalletsRow
--- FAIL: TestGetTransactionByReferenceIDScopedReturnsOwnRow
FAIL	tembus/payment-service/internal/repository
--- pulih ---
ok  	tembus/payment-service/internal/repository
```

Seluruh paket: `go build ./...` exit 0, `go vet ./internal/...` exit 0, `go test ./... -count=1`
8 paket `ok`.

## Yang tidak diklaim

- **11 pemanggil `wallet_service.go` belum dipindah** ke fungsi ber-scope. Selama itu, lookup tanpa
  scope masih bisa mengembalikan baris dompet lain di jalur yang belum dipindah; dua pemanggil SOS
  masih bergantung pada perbandingan `WalletID` setelah baca.
- Jalur replay unique-violation SOS masih memakai lookup tanpa scope.
- Rencana eksekusi `UNION ALL` belum diukur dengan `EXPLAIN`; dukungan index pada kedua cabang adalah
  INFERRED dari definisi index, bukan VERIFIED.
