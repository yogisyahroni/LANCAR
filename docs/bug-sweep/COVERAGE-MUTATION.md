# COVERAGE-MUTATION.md — uji mutasi untuk test jalur uang

Setiap test yang menaikkan coverage di berkas jalur uang diuji dengan mutasi: logika
yang dijaga dipatahkan, test dijalankan, dan mutasi dicatat **terbunuh** bila test gagal.
Mutasi yang hidup berarti test hanya mengeksekusi baris tanpa memeriksa apa pun, dan test
seperti itu harus diperkuat atau dibuang.

## 2026-12-20 — `payment-service/internal/repository/postgres_ledger_repository.go`

Berkas ini menulis jurnal dan entri ledger. Sebelum ronde ini ia **0.00%** coverage:
tidak ada satu test pun. Test baru ada di `postgres_ledger_repository_test.go`.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Hapus penolakan "harus dipanggil di dalam transaksi" | Ledger tidak boleh ditulis di luar transaksi, atau uang berpindah tanpa jejak saat crash | **TERBUNUH** |
| 2 | Telan galat `INSERT ledger_journals` | Kegagalan jurnal harus dilaporkan, bukan dianggap sukses | **TERBUNUH** (setelah test ditambahkan, lihat di bawah) |
| 3 | Telan galat `INSERT ledger_entries` | Jurnal parsial tidak boleh ditulis sementara pemanggil diberi tahu "sukses" | **TERBUNUH** |
| 4 | Kirim `wrong_account` alih-alih `entry.AccountName` | Test harus memeriksa DATA yang dikirim, bukan hanya jumlah pemanggilan | **TERBUNUH** |

Hasil akhir: **4 terbunuh, 0 hidup.**

### Mutasi yang sempat hidup, dan apa yang diperbaiki

Mutasi 2 awalnya HIDUP: tidak ada test yang memeriksa kegagalan `INSERT ledger_journals`,
sehingga menelan galat itu tidak menggagalkan test apa pun. `TestCreateJournalWithEntriesFailsWhenJournalInsertFails`
ditambahkan: ia memaksa insert jurnal gagal, menuntut galat yang menyebut `ledger_journal`,
dan menuntut tidak ada entri yang ditulis setelahnya.

### Dua cacat pada alat uji mutasinya sendiri

Dicatat karena keduanya sempat menghasilkan kesimpulan palsu:

1. **Skrip mutasi menerima pola test per-mutasi.** Akibatnya mutasi "telan galat insert
   journal" hanya menjalankan test happy-path, dan dilaporkan HIDUP padahal test yang
   menangkapnya ada. Mutasi yang menjalankan subset test akan selalu melaporkan hasil palsu.
   Skrip kini selalu menjalankan seluruh himpunan `TestCreateJournalWithEntries`.
2. **Perbaikan pertama hanya kosmetik**: sebuah konstanta `ALL_LEDGER_TESTS` ditambahkan
   tetapi pemanggilan tetap mengirim nama test tunggal. Mutasi tetap melaporkan HIDUP.
   Baru setelah pemanggilan benar-benar memakai himpunan penuh, mutasi 2 terbunuh.

### Urutan rollback pada test

`TestCreateJournalWithEntriesFailsWhenJournalInsertFails` sempat gagal dengan
"unmet expectations: ExpectedRollback". Penyebabnya urutan di test, bukan kode: ekspektasi
diperiksa sebelum `tx.Rollback()` dipanggil, sehingga ekspektasi rollback masih menggantung.
Diperbaiki dengan membalik urutan (rollback dulu, baru periksa ekspektasi).

## 2026-12-20 — `payment-service/internal/handler/refund_event_handler.go`

Logika transisi status refund: `validRefundStatus` (daftar status tertutup) dan
`canTransitionRefund` (aturan perpindahan). Invarian uangnya: refund yang sudah
`SUCCEEDED` atau `FAILED` bersifat terminal — menghidupkannya lagi membuka jalan
kredit ganda.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Izinkan `SUCCEEDED`/`FAILED` pindah ke status lain | Refund terminal tidak boleh hidup lagi (kredit ganda) | **TERBUNUH** |
| 2 | Izinkan `PROCESSING`/`UNKNOWN` mundur ke `REQUESTED` | Refund tidak boleh berjalan mundur | **TERBUNUH** |
| 3 | Tambahkan `CANCELLED` ke daftar status sah | Hanya lima status resmi yang diterima; typo provider tidak boleh menggerakkan status | **TERBUNUH** |
| 4 | Hapus izin replay (`from == to`) | Callback yang diulang provider harus idempoten, bukan ditolak | **TERBUNUH** |

Hasil: **4 terbunuh, 0 hidup.**

## Target berikutnya

Grup jalur uang yang masih terendah setelah ronde ini (angka run CI `50613358788`):

| Grup | Coverage |
|---|---:|
| `payment-service` / disbursement | 13.79% |
| `payment-service` / refund | 9.35% |
| `merchant-service` / enforcement | 0.00% |
| `merchant-service` / finance-report | 13.29% |

Grup-grup ini belum mendapat test baru; floor-nya masih di angka terukur lama dan akan
dinaikkan setelah run CI hijau membuktikan angka yang lebih tinggi.
