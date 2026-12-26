# BUG-LEDGER-BALANCE — invarian debit = kredit tidak ditegakkan di jalur wallet

**Tingkat:** P0 (jalur uang / integritas buku besar)
**Status:** DIPERBAIKI, menunggu pengulas
**Tanggal temuan:** 2026-12-26
**Berkas terdampak:** `backend/payment-service/internal/repository/postgres_ledger_repository.go`, `internal/domain/ledger.go`

---

## Yang salah

Invarian paling dasar akuntansi — **total debit harus sama dengan total kredit** — hanya
ditegakkan di satu dari dua jalur uang.

**Yang sudah dijaga (BNPL).** `domain.ValidateBalancedLedger` (`internal/domain/bnpl.go:320`)
menolak jurnal yang tidak seimbang, dan dipanggil di empat titik:
`bnpl_service.go:187,308,378,569`.

**Yang tidak dijaga (wallet).** Kesebelas jurnal wallet dibangun langsung di
`wallet_service.go` dan ditulis lewat satu metode repository:

| Baris | Jurnal |
|---|---|
| `:347` | Deposit |
| `:522` | Withdraw (+ biaya admin) |
| `:695` | Pembayaran order dari wallet |
| `:771` | Refund |
| `:845` | Penalti SOS |
| `:928` | Hadiah SOS |
| `:1040` | Tip |
| `:1149` | Hold anti-ghosting |
| `:1299` | Callback topup Xendit |
| `:1375` | Refund disbursement gagal |
| `:1485` | Refund tip |

Sebelum perbaikan, `CreateJournalWithEntries` (`postgres_ledger_repository.go:19-73`) hanya
memeriksa bahwa penulisan terjadi di dalam transaksi. Ia lalu menulis jurnal dan setiap
entri **tanpa memeriksa apakah debit sama dengan kredit**.

Akibatnya satu angka yang salah di salah satu daftar entri itu akan menghasilkan buku besar
yang tidak seimbang **secara permanen**. Tidak ada yang gagal, tidak ada yang memberi tahu;
selisihnya baru muncul saat rekonsiliasi bulanan, ketika uang sudah berpindah dan
penyebabnya sudah sulit dilacak ke satu commit.

## Perbaikan

1. `internal/domain/ledger.go` — sentinel baru `ErrLedgerUnbalanced`, sejajar dengan
   `ErrBnplLedgerUnbalanced` yang sudah ada.
2. `internal/repository/postgres_ledger_repository.go` — `validateJournalBalance` dipanggil
   di `CreateJournalWithEntries` **setelah** pemeriksaan transaksi:

```go
tx, ok := ctx.Value(txKey{}).(*sql.Tx)
if !ok {
    return fmt.Errorf("CreateJournalWithEntries must be called within a transaction context")
}
if err := validateJournalBalance(entries); err != nil {
    return err
}
```

Urutannya disengaja: pemanggil yang lupa `WithTx` harus diberi tahu bahwa ia lupa `WithTx`,
bukan disuruh mengejar bug keseimbangan yang tidak ada.

`validateJournalBalance` menolak tiga keadaan: jumlah entri nol (debit 0 = kredit 0 lolos
pemeriksaan naif padahal tidak mencatat apa pun), nominal negatif, dan debit ≠ kredit.

Karena ini satu-satunya titik tulis jurnal, penjagaan berlaku untuk wallet **dan** BNPL
sekaligus, dan jalur tulis baru di masa depan tidak bisa lolos tanpa pemeriksaan.

## Hubungannya dengan larangan "jangan menyentuh `ledger_entries`"

Perubahan ini **tidak** menjalankan migrasi, **tidak** mengubah skema, **tidak** menulis ulang
atau menghapus baris mana pun di `ledger_entries`, dan tidak menyentuh tabel paralel. Yang
berubah hanya syarat agar sebuah penulisan boleh dilakukan. FASE 2 sendiri mensyaratkan
"ledger seimbang", sehingga penegakan ini adalah bagian dari tugas, bukan penyimpangan.
Bila pemilik memaksudkan larangan itu sebagai "jangan mengubah perilaku penulisan
`ledger_entries` sama sekali", perubahan ini perlu ditinjau dengan kacamata itu — dan itu
tercatat di review-queue.

## Bukti

**Test gagal lebih dulu.** Sebelum penjaga dipasang, kedua test baru gagal karena jurnal
tidak seimbang **tetap** menulis SQL — bukan karena galat kompilasi:

```
--- FAIL: TestCreateJournalWithEntriesRejectsUnbalancedJournal
    error = failed to insert ledger_journal: ...
    ... was not expected, want ErrLedgerUnbalanced
--- FAIL: TestCreateJournalWithEntriesRejectsEmptyJournal
    error = failed to insert ledger_journal: ...
    ... was not expected, want ErrLedgerUnbalanced
```

**Setelah perbaikan:**

```
go test ./internal/repository/ -v -run 'TestCreateJournalWithEntries'
--- PASS: TestCreateJournalWithEntriesRejectsUnbalancedJournal
--- PASS: TestCreateJournalWithEntriesRejectsEmptyJournal
--- PASS: TestCreateJournalWithEntriesStillRequiresTransactionFirst
--- PASS: TestCreateJournalWithEntriesRequiresTransaction
--- PASS: TestCreateJournalWithEntriesWritesJournalThenEntries
--- PASS: TestCreateJournalWithEntriesStopsOnEntryFailure
--- PASS: TestCreateJournalWithEntriesFailsWhenJournalInsertFails
ok  tembus/payment-service/internal/repository
```

Seluruh suite: `go test ./...` → 8 paket `ok`.

**Satu fixture test lama disesuaikan, dan alasannya.** `TestCreateJournalWithEntriesFailsWhenJournalInsertFails`
(`postgres_ledger_repository_test.go:185-188`) memakai satu entri `DebitIDR: 1000` tanpa
pasangan kredit. Niat test itu adalah membuktikan galat *insert jurnal* tidak ditelan — bukan
tentang keseimbangan — sehingga fixture-nya kini seimbang (debit 1000 + kredit 1000). Yang
diuji tetap sama; yang berubah hanya agar test itu sampai ke jalur yang dimaksud. Tidak ada
asersi yang dilonggarkan.

## Yang belum diuji (`NOT_RUN`)

- Penjagaan ini **belum** membuktikan bahwa setiap jurnal wallet hari ini benar-benar
  seimbang saat dijalankan terhadap data sungguhan. Audit manual atas sebelas blok entri
  menunjukkan semuanya seimbang sekarang, tetapi itu bacaan kode, bukan hasil eksekusi.
  Test end-to-end terhadap PostgreSQL (yang akan menangkap jurnal tidak seimbang sebagai
  kegagalan nyata) belum ada.
- BNPL kini melewati dua pemeriksaan (validator domainnya sendiri, lalu penjaga repository).
  Keduanya sepakat, tetapi tidak ada test yang sengaja membuat BNPL gagal di lapisan
  repository.
