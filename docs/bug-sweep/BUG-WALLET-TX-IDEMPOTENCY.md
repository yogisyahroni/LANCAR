# BUG-WALLET-TX-IDEMPOTENCY — referensi yang sama bisa menulis dua transaksi wallet

**Tingkat:** P0 (jalur uang)
**Status:** DIPERBAIKI, migrasi BELUM diterapkan ke database hidup
**Tanggal temuan:** 2026-12-27
**Berkas terdampak:** `backend/payment-service/internal/repository/postgres_repository.go`,
`backend/payment-service/migrations/20261226175317_wallet_tx_unique_reference.sql`

---

## Ringkasan

`CreateTransaction` adalah satu-satunya jalur tulis transaksi wallet, dan ia hanya
menjalankan `INSERT` polos tanpa penjaga keunikan. Kedua tabel transaksi hanya punya
index **biasa** pada `reference_id` — tidak ada satu pun `UNIQUE`:

```
002_separate_wallet_tables.sql:72  CREATE INDEX idx_customer_wallet_tx_ref ON customer_wallet_transactions(reference_id);
002_separate_wallet_tables.sql:73  CREATE INDEX idx_courier_wallet_tx_ref  ON courier_wallet_transactions(reference_id);
```

Pemeriksaan "referensi ini sudah ada?" dilakukan sebagai `SELECT` terpisah sebelum
menulis, sehingga dua permintaan bersamaan sama-sama lolos pemeriksaan itu dan
sama-sama menulis. Yang membuat ini bukan sekadar duplikasi kosmetik: baris-baris
inilah yang dijumlahkan `ReconcileWalletLedger`
(`postgres_repository.go:566-579`) untuk membandingkan saldo dengan ledger. Dua baris
untuk satu peristiwa ekonomi berarti rekonsiliasi melaporkan uang yang tidak ada.

Pemicu nyatanya rutin: webhook provider yang terkirim dua kali, retry setelah timeout,
dua instance yang berlomba pada order yang sama.

## Bukti bahwa ini nyata, bukan bacaan kode

Test merah lebih dulu, dan pesannya menyebut perilakunya:

```
--- FAIL: TestCreateTransactionReturnsStoredRowOnDuplicateReference
    replay of an already stored reference was reported as an error: sql: no rows in result set
--- FAIL: TestCreateTransactionInsertTargetsTheUniqueIndex
    could not match actual sql: "INSERT INTO customer_wallet_transactions ... VALUES ($1,...)
    RETURNING id, created_at, updated_at"
```

Yang kedua sekaligus membuktikan `INSERT` tidak membawa conflict target sama sekali.

## Perbaikan

1. **Partial unique index** pada kedua tabel
   (`migrations/20261226175317_wallet_tx_unique_reference.sql`):
   `(wallet_id, type, reference_id) WHERE reference_id IS NOT NULL AND reference_id <> ''`.
   Parsial karena `reference_id` boleh NULL/string kosong dan baris tanpa referensi
   (penyesuaian internal, payout tanpa referensi provider) harus tetap boleh lebih dari
   satu. Tiga kolom, bukan `reference_id` saja, karena satu referensi sah bisa dipakai
   pada tipe transaksi berbeda.
2. **`CreateTransaction`** memakai
   `ON CONFLICT (wallet_id, type, reference_id) WHERE reference_id IS NOT NULL AND reference_id <> '' DO NOTHING`,
   lalu bila `RETURNING` tidak menghasilkan baris, membaca balik baris tersimpan dengan
   scope tiga kolom yang sama dan mengembalikannya ke pemanggil.
3. Baca-balik memakai `walletTransactionColumns` dan `scanWalletTransaction` yang sudah
   ada, bukan daftar kolom baru.

## Risiko deploy yang wajib dibaca sebelum rilis

⚠️ **Urutannya tidak boleh dibalik.** Kode baru memakai
`ON CONFLICT (wallet_id, type, reference_id)`, dan PostgreSQL menolak klausa itu bila
tidak ada index unik yang cocok — galatnya
`there is no unique or exclusion constraint matching the ON CONFLICT specification`.
Bila kode ini naik sebelum migrasi diterapkan, **setiap** penulisan transaksi wallet
gagal. Terapkan migrasi lebih dulu, verifikasi index ada, baru naikkan kode.

Sebelum migrasi dijalankan di environment berisi data, audit duplikat lebih dulu;
`CREATE UNIQUE INDEX` akan gagal bila duplikat sudah ada, dan kegagalan itu memang
sinyal yang diinginkan, bukan gangguan yang perlu dilewati:

```sql
SELECT wallet_id, type, reference_id, COUNT(*)
FROM customer_wallet_transactions
WHERE reference_id IS NOT NULL AND reference_id <> ''
GROUP BY wallet_id, type, reference_id HAVING COUNT(*) > 1;
-- ulangi untuk courier_wallet_transactions
```

## Yang belum ditutup, dan tidak diklaim selesai

- **Migrasi `NOT_RUN`.** Belum pernah dijalankan terhadap PostgreSQL sungguhan, baik di
  database kosong maupun berisi data. Yang terbukti baru perilaku Go terhadap `sqlmock`.
- **Belum ada test konkurensi sungguhan.** Dua test di atas menguji kontrak replay lewat
  mock; race dua koneksi nyata yang berebut index yang sama belum diuji dan baru bisa
  dibuktikan dengan PostgreSQL hidup.
- **`GetTransactionByReferenceID` tidak di-scope wallet/type** (`:383-392`): ia mencari
  referensi hanya dengan `reference_id LIMIT 1`, sehingga referensi yang dipakai dua
  tipe transaksi bisa mengembalikan baris yang salah. Catatan terpisah, tidak diubah di
  sini.
- **`gofmt -l` menandai `postgres_repository.go`, tetapi bukan karena perubahan ini.**
  Berkas itu seluruhnya CRLF (634 baris CRLF, 0 baris LF saja) sehingga `gofmt` menulis
  ulang seluruh berkas tanpa perubahan isi. Line ending tidak saya ubah karena akan
  menghasilkan diff 634 baris yang tidak berhubungan dengan perbaikan ini; repo memang
  memakai CRLF.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Tidak ada `UNIQUE` pada kedua tabel transaksi wallet, hanya index biasa | VERIFIED | `002_separate_wallet_tables.sql:72-73`; `001_create_wallet_tables.sql:45-46` |
| `CreateTransaction` dulu `INSERT` polos tanpa conflict target | VERIFIED | merahnya: `TestCreateTransactionInsertTargetsTheUniqueIndex` |
| Replay referensi yang sama dulu dilaporkan sebagai galat | VERIFIED | merahnya: `TestCreateTransactionReturnsStoredRowOnDuplicateReference` → `sql: no rows in result set` |
| Replay kini mengembalikan baris tersimpan | VERIFIED | `go test ./internal/repository -run TestCreateTransactionReturnsStoredRow` → PASS |
| `INSERT` kini membawa conflict target | VERIFIED | `go test ./internal/repository -run TestCreateTransactionInsertTargets` → PASS |
| Seluruh paket `payment-service` tetap hijau | VERIFIED | `go build ./...` exit 0; `go test ./...` 8 paket `ok` |
| Migrasi belum dijalankan di PostgreSQL | NOT_RUN | — (tidak ada database hidup di sesi ini) |
| Urutan deploy migrasi-dulu wajib | INFERRED | Semantik `ON CONFLICT` PostgreSQL: butuh index unik yang cocok; kegagalannya belum saya amati langsung di sini |
| Penanda `gofmt` berasal dari CRLF seluruh berkas | VERIFIED | hitung byte: `crlf=634 lf_only=0`; diff gofmt menulis ulang seluruh berkas tanpa perubahan isi |
