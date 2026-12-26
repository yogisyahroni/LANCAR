# REVIEW — idempotensi transaksi wallet lewat partial unique index

**Tag:** `[REVIEW:money]` `[REVIEW:migration]`
**Tanggal:** 2026-12-27
**Pemicu:** perubahan pada jalur uang dan penambahan migrasi skema (§14.10).

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `migrations/20261226175317_wallet_tx_unique_reference.sql` | 2 partial unique index pada kedua tabel transaksi wallet |
| `internal/repository/postgres_repository.go` | `CreateTransaction` memakai `ON CONFLICT ... DO NOTHING` + baca balik baris tersimpan |
| `internal/repository/wallet_transaction_idempotency_test.go` | 2 test kontrak (keduanya merah lebih dulu) |

## Yang perlu diperiksa pengulas

1. **⚠️ Urutan deploy.** Kode baru memakai
   `ON CONFLICT (wallet_id, type, reference_id)`, dan PostgreSQL menolak klausa itu bila
   belum ada index unik yang cocok. Bila kode naik sebelum migrasi, **setiap** penulisan
   transaksi wallet gagal. Ini INFERRED dari semantik PostgreSQL, belum saya amati
   langsung di sini — mohon dipastikan di staging dan jadikan migrasi langkah pertama.
2. **Tiga kolom, bukan `reference_id` saja.** Satu referensi sah dipakai beberapa tipe
   transaksi (mis. PAYMENT lalu REFUND pada order yang sama), jadi index pada
   `reference_id` saja akan menolak alur yang sah.
3. **Parsial, bukan UNIQUE biasa.** `reference_id` boleh NULL, dan baris tanpa referensi
   harus tetap boleh lebih dari satu.
4. **Audit duplikat wajib sebelum index dipasang di environment berisi data.**
   `CREATE UNIQUE INDEX` gagal bila duplikat sudah ada; query auditnya ada di kepala
   migrasi dan di `BUG-WALLET-TX-IDEMPOTENCY.md`. Kegagalan itu sinyal, bukan gangguan
   yang perlu dilewati — tapi pemilik perlu tahu bahwa memeriksanya bisa memakan waktu.
5. **Pola replay memakai tiga kolom yang sama** saat membaca balik, bukan hanya
   `reference_id`, supaya tidak mengembalikan baris wallet atau tipe lain.
6. **`GetTransactionByReferenceID` tidak di-scope** wallet/type (`:383-392`). Saya tidak
   mengubahnya di commit ini; tercatat di bukti sebagai celah terpisah.

## Bukti yang dijalankan

```
sebelum: --- FAIL: TestCreateTransactionReturnsStoredRowOnDuplicateReference
             replay of an already stored reference was reported as an error: sql: no rows in result set
         --- FAIL: TestCreateTransactionInsertTargetsTheUniqueIndex
             could not match actual sql: "INSERT INTO customer_wallet_transactions ..."
sesudah: go test ./internal/repository -run 'TestCreateTransactionReturnsStoredRow|TestCreateTransactionInsertTargets'
                                                      -> 2/2 PASS
         go test ./internal/repository               -> ok
         go build ./...                              -> exit 0
         go test ./...   (payment-service)           -> 8 paket ok
```

## Tidak diuji (NOT_RUN)

- Migrasi terhadap PostgreSQL hidup (database kosong maupun berisi data).
- Race dua koneksi nyata yang berebut index yang sama; dua test di atas menguji kontrak
  replay lewat `sqlmock`, bukan konkurensi sungguhan.
- `gofmt -l` menandai `postgres_repository.go`, tetapi berkas itu seluruhnya CRLF
  (634 CRLF, 0 LF) sehingga `gofmt` menulis ulang seluruh berkas tanpa perubahan isi.
  Line ending sengaja tidak saya ubah.
