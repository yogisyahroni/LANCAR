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

📌 **Klaim ini kini TERBUKTI, bukan lagi INFERRED (2026-12-27).** Lihat "Hasil eksekusi
migrasi" di bawah: tanpa index, PostgreSQL menolak klausa yang sama dengan galat
`there is no unique or exclusion constraint matching the ON CONFLICT specification`.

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

## Hasil eksekusi migrasi (PostgreSQL 16.16, 2026-12-27)

Dijalankan pada container sekali pakai (image lokal `postgres:16`, port terpisah 55432),
**bukan** instance milik pemilik dan **bukan** stack `tembus-*`. Container dihapus setelah
uji; port 55432 sudah tertutup. Prasyarat tabel dibuat mengikuti bentuk
`002_separate_wallet_tables.sql` (enum `transaction_type`/`transaction_status`,
`reference_id VARCHAR(100)` nullable), lalu berkas migrasi dijalankan **apa adanya** lewat
`psql -f`, bukan versi yang ditulis ulang di prompt.

**Migrasi itu sendiri:**

| Langkah | Hasil |
|---|---|
| `psql -f 20261226175317_wallet_tx_unique_reference.sql` | `CREATE INDEX` ×2, exit 0 |
| Index yang ada | `uq_courier_wallet_tx_reference`, `uq_customer_wallet_tx_reference` |
| Dijalankan **dua kali** | `NOTICE: relation "..." already exists, skipping` → exit 0 (idempoten) |

**Perilaku index (delapan kasus):**

| # | Kasus | Hasil terukur |
|---|---|---|
| 1 | Insert pertama, referensi baru | LOLOS (`INSERT 0 1`) |
| 2 | Insert kedua, wallet/type/referensi sama | **DITOLAK** — lihat kutipan di bawah |
| 3 | Tipe berbeda (`REFUND`) pada referensi sama | LOLOS — satu referensi sah dipakai beberapa tipe |
| 4 | Dua baris `reference_id` NULL | LOLOS keduanya |
| 5 | Dua baris `reference_id` string kosong | LOLOS keduanya |
| 6 | `ON CONFLICT (wallet_id, type, reference_id) WHERE ... DO NOTHING` pada duplikat | `INSERT 0 0`, `RETURNING` 0 baris, **tanpa galat** |
| 7 | `ON CONFLICT` yang sama untuk referensi baru | `INSERT 0 1`, satu id dikembalikan |
| 8 | Hitungan akhir per referensi | `(order-A,PAYMENT)=1`, `(order-A,REFUND)=1`, `(order-B,PAYMENT)=1`, NULL=2, kosong=2 |

Kutipan galat kasus 2, apa adanya:

```
ERROR:  duplicate key value violates unique constraint "uq_customer_wallet_tx_reference"
DETAIL:  Key (wallet_id, type, reference_id)=(22222222-2222-2222-2222-222222222222, PAYMENT, order-A) already exists.
```

**Bukti urutan deploy (index dilepas, klausa kode diulang):**

```
ERROR:  there is no unique or exclusion constraint matching the ON CONFLICT specification
```

Jadi peringatan "migrasi dulu, kode kemudian" bukan dugaan: tanpa index, **setiap**
penulisan transaksi wallet gagal. Index dipasang kembali setelah uji
(`CREATE INDEX`, exit 0).

## Hasil uji konkurensi (PostgreSQL 16.16, 2026-12-27)

Dijalankan pada container PostgreSQL sekali pakai (image lokal `postgres:16`, port terpisah),
bukan instance pemilik dan bukan stack `tembus-*`. Prasyarat tabel disiapkan lebih dulu dengan
menjalankan `002_separate_wallet_tables.sql`, lalu migrasi asli diterapkan lewat `psql -f`.
Container dihapus setelah uji dan port ditutup.

**1. Sesi B menunggu baris yang ditahan sesi A, lalu tidak menulis apa pun.**

Sesi A membuka transaksi dan menahan baris selama 5 dtk (`pg_sleep`). Sekitar 1,5 dtk kemudian
sesi B menjalankan `INSERT` referensi yang sama dengan klausa `ON CONFLICT` milik kode.

```
elapsed_B_seconds = 3.54
INSERT 0 0
rows_for_reference = 1
```

B memblokir 3,54 dtk — sisa `pg_sleep` milik A — dan setelah A commit ia menerima `INSERT 0 0`,
bukan baris kedua. Hitungan akhir referensi itu tetap **1**.

**2. Delapan penulis paralel pada satu referensi baru.**

```
workers_with_1_row = 1
workers_with_0_rows = 7
```

Tepat satu penyisipan menghasilkan baris, tujuh sisanya menerima `INSERT 0 0`.

**3. Jalur tanpa klausa `ON CONFLICT` pada referensi yang sudah ada.**

```
ERROR:  duplicate key value violates unique constraint "uq_customer_wallet_tx_reference"
DETAIL:  Key (wallet_id, type, reference_id)=(22222222-…, PAYMENT, order-A) already exists.
```

Artinya index benar-benar yang menahan duplikat, bukan hanya pemeriksaan `SELECT` di kode.

**Percobaan pertama tidak dipakai sebagai bukti, dan sebabnya dicatat.** Run awal melaporkan
`elapsed_B_seconds = 0.04` dan `workers_with_1_row/0_rows = 0/0`. Dua hal berbeda salah di sana:
baris referensi sudah tertinggal dari percobaan sebelumnya sehingga `ON CONFLICT` selesai tanpa
pernah menunggu, dan `Start-Process -ArgumentList` menggabungkan argumen tanpa tanda kutip sehingga
path repo yang ber-spasi (`E:\antigraviti google\…`) memotong `-f` dan `psql` tidak pernah jalan.
Run yang dipakai di atas menyalin SQL ke `%TEMP%` dan mengklasifikasikan tiap worker dari berkas
yang benar-benar dihasilkannya.

## Yang belum ditutup, dan tidak diklaim selesai

- ~~**Migrasi `NOT_RUN`.**~~ **Sudah dijalankan 2026-12-27** terhadap PostgreSQL 16.16
  sungguhan di container sekali pakai — lihat bagian "Hasil eksekusi migrasi" di bawah.
- ~~**Belum ada test konkurensi sungguhan.**~~ **Sudah dibuktikan 2026-12-27** terhadap
  PostgreSQL 16 hidup — lihat bagian "Hasil uji konkurensi" di bawah.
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
| Migrasi sudah dijalankan di PostgreSQL 16.16 sungguhan | VERIFIED | `psql -f` pada container probe: `CREATE INDEX` ×2, exit 0; diulang → `already exists, skipping` |
| Index menolak duplikat (wallet/type/referensi sama) | VERIFIED | `ERROR: duplicate key value violates unique constraint "uq_customer_wallet_tx_reference"` |
| Tipe berbeda pada referensi sama tetap lolos | VERIFIED | kasus 3 → `INSERT 0 1`; hitungan akhir `(order-A,PAYMENT)=1`, `(order-A,REFUND)=1` |
| Baris tanpa referensi (NULL maupun string kosong) boleh lebih dari satu | VERIFIED | kasus 4 dan 5 → masing-masing `INSERT 0 1` dua kali |
| Klausa `ON CONFLICT` milik kode diterima PostgreSQL | VERIFIED | kasus 6 `INSERT 0 0` tanpa galat; kasus 7 `INSERT 0 1` |
| Urutan deploy migrasi-dulu wajib | VERIFIED | index dilepas → `ERROR: there is no unique or exclusion constraint matching the ON CONFLICT specification` |
| Penanda `gofmt` berasal dari CRLF seluruh berkas | VERIFIED | hitung byte: `crlf=634 lf_only=0`; diff gofmt menulis ulang seluruh berkas tanpa perubahan isi |
