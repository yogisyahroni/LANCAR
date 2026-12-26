# REVIEW — invarian debit = kredit kini ditegakkan di titik tulis bersama

**Tag:** `[REVIEW:money]`
**Tanggal:** 2026-12-26
**Pemicu:** perubahan pada jalur uang (`payment-service`), §14.10.

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `internal/domain/ledger.go` | sentinel baru `ErrLedgerUnbalanced` |
| `internal/repository/postgres_ledger_repository.go` | `validateJournalBalance` dipanggil di `CreateJournalWithEntries`, setelah pemeriksaan transaksi |
| `internal/repository/postgres_ledger_balance_test.go` | 3 test baru |
| `internal/repository/postgres_ledger_repository_test.go` | fixture satu test lama diseimbangkan |

## Mengapa ini P0

Invarian debit = kredit hanya ditegakkan di jalur BNPL (`domain/bnpl.go:320`, dipanggil
`bnpl_service.go:187,308,378,569`). Kesebelas jurnal wallet di `wallet_service.go`
(`:347,522,695,771,845,928,1040,1149,1299,1375,1485`) menulis lewat
`CreateJournalWithEntries` yang tidak memeriksa keseimbangan sama sekali. Satu angka salah
di salah satu daftar itu menjadi buku besar tidak seimbang yang permanen, dan baru ketahuan
saat rekonsiliasi bulanan.

## Yang perlu diperiksa pengulas

1. **Tafsir larangan `ledger_entries`.** Goal melarang "menyentuh `ledger_entries`".
   Perubahan ini tidak menjalankan migrasi, tidak mengubah skema, dan tidak menulis ulang
   atau menghapus baris. Yang berubah: syarat agar penulisan boleh terjadi. Bila larangan itu
   dimaksudkan mencakup perilaku penulisan, putusan ada di tangan pemilik.
2. **Lingkup penjagaan.** Penjaga dipilih di repository (bukan di tiap fungsi wallet) supaya
   jalur tulis baru tidak bisa lolos. Konsekuensinya BNPL kini melewati dua pemeriksaan:
   validator domainnya sendiri, lalu penjaga repository. Keduanya sepakat; belum ada test
   yang sengaja membuat BNPL gagal di lapisan repository.
3. **Nol entri ditolak.** Jurnal tanpa entri memberi debit 0 = kredit 0 dan akan lolos
   pemeriksaan kesamaan naif. Ia ditolak di sini. Kalau ada alur sah yang memang menulis
   jurnal kosong sebagai penanda, alur itu belum ditemukan di sebelas jalur wallet.
4. **Satu fixture test lama diubah.** `TestCreateJournalWithEntriesFailsWhenJournalInsertFails`
   dulu memakai entri tunggal tidak seimbang karena niatnya menguji galat insert, bukan
   keseimbangan. Fixture-nya kini seimbang; tidak ada asersi yang dilonggarkan.

## Bukti yang dijalankan

```
go test ./internal/repository/ -v -run 'TestCreateJournalWithEntries'   -> 7/7 PASS
go test ./...   (payment-service)                                       -> 8 paket ok
```

Sebelum penjaga dipasang, dua test baru gagal dengan pesan
"was not expected, want ErrLedgerUnbalanced" — jurnal tidak seimbang memang menulis SQL.

## Tidak diuji (NOT_RUN)

Test end-to-end terhadap PostgreSQL yang membuktikan kesebelas jurnal wallet seimbang saat
dijalankan dengan data sungguhan. Kesimpulan "semuanya seimbang sekarang" berasal dari
pembacaan kode, bukan eksekusi.
