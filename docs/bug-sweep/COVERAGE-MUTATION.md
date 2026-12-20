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

## 2026-12-20 — `payment-service/internal/service/disbursement_service.go`

Pengiriman payout ke integration-gateway. Invarian uang: payout yang ditolak gateway
wajib dilaporkan sebagai galat — menelannya menandai penarikan "selesai" padahal uang
tidak pernah keluar. Provider dipilih lewat feature flag, dengan fallback midtrans bila
flag mati atau tidak terbaca, supaya gangguan flag tidak membuat payout macet.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Telan penolakan gateway (`>=400`) | Penolakan harus jadi galat, bukan sukses senyap | **TERBUNUH** |
| 2 | Abaikan feature flag (selalu midtrans) | Provider mengikuti flag | **TERBUNUH** |
| 3 | Gagalkan payout saat flag gagal dibaca | Flag error harus fallback, bukan menggagalkan payout | **TERBUNUH** |
| 4 | Selalu kirim `X-Internal-Api-Key` walau kosong | Header kredensial hanya dikirim bila diset | **TERBUNUH** |
| 5 | Telan galat transport | Gateway tak terjangkau harus jadi galat | **TERBUNUH** |

Hasil: **5 terbunuh, 0 hidup.**

### Dua cacat pada test/harness yang ditemukan di ronde ini

1. **Helper test menerima `*stubFlagReader`, bukan antarmuka.** `nil` yang dioper ke
   parameter bertipe pointer menjadi antarmuka **tidak** nil, sehingga `flagReader != nil`
   bernilai benar dan metodenya memanggil pointer nil → panic. Jalur "tanpa flag reader"
   tidak pernah benar-benar teruji; test-nya gagal dengan `nil pointer dereference`.
   Diperbaiki dengan menerima `featureflags.FlagReader` sehingga `nil` adalah antarmuka nil.
2. **Mutasi ke-5 awalnya memakai `old == new`**, sehingga tidak mengubah kode apa pun dan
   akan dilaporkan HIDUP secara palsu. Mutasi harus benar-benar mengubah kode atau
   dilaporkan SKIP — tidak ada jalan tengah.

## 2026-12-20 — `payment-service/internal/domain/wallet.go`

Aritmetika saldo: `AvailableBalance` (yang boleh dipakai/ditarik) dan
`HoldShortfall` (kekurangan jaminan). Invarian uangnya: saldo tersedia tidak
pernah negatif, dan kekurangan hold nol begitu jaminan tercukupi.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Izinkan `AvailableBalance` negatif | Saldo tersedia tidak boleh negatif saat hold melebihi saldo | **TERBUNUH** |
| 2 | Abaikan hold | Hold harus mengurangi saldo tersedia | **TERBUNUH** |
| 3 | `HoldShortfall` selalu nol | Kekurangan jaminan harus dihitung, bukan dianggap cukup | **TERBUNUH** |
| 4 | `HoldShortfall` arah terbalik | Selisih harus `minimum - hold`, bukan sebaliknya | **TERBUNUH** |

Hasil: **4 terbunuh, 0 hidup.**

Catatan jujur: grup `payment/wallet` hanya naik 25.03 → 25.73 karena grup itu
mencakup tiga berkas (`domain` 179 baris, `handler` 644, `service` 1478) dan test
baru hanya menyentuh dua fungsi murni di `domain`. Floor-nya dinaikkan sebesar
kenaikan yang terbukti, tidak lebih.

## 2026-12-20 — `merchant-service/internal/repository/merchant_enforcement_repository.go`

Fungsi `scanMerchantEnforcementAction` dan `scanMerchantEnforcementAppeal` mengubah
kolom SQL nullable menjadi policy overlay yang dilihat merchant: cabang/menu mana yang
dibatasi, alasannya, dan apakah banding dimungkinkan. Diuji tanpa database memakai
scanner palsu. Invarian: NULL menjadi nilai **absen** (bukan string kosong), kolom
terisi terbawa apa adanya, beberapa field opsional tetap **independen**, dan galat scan
tidak boleh berubah menjadi hasil kosong — hasil kosong terbaca sebagai "tidak ada
pembatasan" bagi merchant yang mungkin sedang disuspend.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Abaikan `Valid` pada `TargetBranchID` | NULL harus jadi pointer nil, bukan string kosong | **TERBUNUH** |
| 2 | Satukan variabel scan (aliasing pointer) | Setiap field opsional harus menunjuk nilainya sendiri | **TERBUNUH** |
| 3 | Telan galat scan action | Galat scan tidak boleh jadi action kosong | **TERBUNUH** |
| 4 | Telan galat scan appeal | Galat scan tidak boleh jadi appeal kosong | **TERBUNUH** |
| 5 | Abaikan `Valid` pada `RevokedBy` | NULL harus jadi nil | **TERBUNUH** |

Hasil: **5 terbunuh, 0 hidup.** Grup `merchant/enforcement` naik 0.00 → 38.46%.

## 2026-12-20 — `order-service/internal/service/roadside_settlement_tax.go`

Potongan PPh 21 kurir untuk settlement roadside. Invarian uang: konfigurasi yang hilang
atau lookup NPWP yang gagal **tidak boleh** dibaca sebagai "tanpa potongan"; tarif lebih
tinggi berlaku saat profil pajak tidak dapat dipercaya.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Konfigurasi hilang dianggap nol | Repo nil harus galat, bukan potongan nol | **TERBUNUH** |
| 2 | Telan galat lookup NPWP | Galat lookup harus diteruskan | **TERBUNUH** |
| 3 | Tukar tarif default NPWP/non-NPWP | 2.5% ber-NPWP, 3% tanpa NPWP | **TERBUNUH** |
| 4 | Abaikan tarif dari konfigurasi | Tarif dari config harus menang atas default | **TERBUNUH** |
| 5 | `FromRate` melakukan lookup ulang | Rate immutable dari finalizer tidak boleh di-lookup ulang | **TERBUNUH** |

Hasil: **5 terbunuh, 0 hidup.**

Catatan lingkungan: coverage order-service **lokal** (33.79%) jauh di bawah CI karena
test ber-DB di-skip tanpa `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL`. Angka lokal itu
**tidak dipakai** untuk ratchet; floor hanya bergerak dari angka run CI.

## 2026-12-20 — `order-service/internal/infrastructure/payment_gateway/wallet_gateway.go`

Tip kurir, refund tip, dan refund wallet. Invarian uang: nominal nol/negatif ditolak
sebelum HTTP apa pun, `reference_id` wajib (itu yang membuat transfer idempoten), status
**202 diterima** karena berarti "diantrikan" — menganggapnya gagal membuat pemanggil
mengulang tip yang sudah diterima — dan penolakan gateway harus menyebut alasannya.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Tolak status 202 | 202 = diantrikan, bukan gagal | **TERBUNUH** |
| 2 | Izinkan nominal tip nol/negatif | Nominal harus positif | **TERBUNUH** |
| 3 | Abaikan alasan galat dari gateway | Alasan gateway harus diteruskan | **TERBUNUH** (setelah test refund ditambahkan) |
| 4 | Refund tip menembak path tip biasa | Arah uang: refund ke path refund | **TERBUNUH** |
| 5 | Abaikan `reference_id` refund tip | Idempotensi wajib | **TERBUNUH** |

Hasil: **5 terbunuh, 0 hidup.**

### Mutasi yang sempat hidup, dan cacat alat yang menyebabkannya

Mutasi 3 awalnya HIDUP. Dua sebab berlapis:

1. Mutasi itu mengenai `ProcessRefund`, dan saat itu **belum ada test untuk
   `ProcessRefund`** — hanya `ProcessTip`/`RefundTip`.
2. Setelah test `ProcessRefund` ditulis, mutasi **masih** HIDUP karena skrip mutasi
   memakai pola `TestProcessTip|TestRefundTip` yang tidak memuat `TestProcessRefund`.
   Mutasi yang diuji oleh himpunan test yang salah akan selalu memberi hasil palsu.

Ini cacat yang **sama** dengan yang sudah dicatat pada `postgres_ledger_repository.go`
(2026-12-20): sekali pola per-mutasi, sekali konstanta yang tidak dipakai. Pelajaran yang
saya terapkan sekarang: **pola test mutasi harus memuat seluruh test paket yang relevan**,
dan diperiksa setiap kali test baru ditambahkan.

## 2026-12-20 — `merchant-service/internal/repository/postgres_report_repository.go`

Pembangun filter dan konversi NULL untuk laporan uang merchant. Salah di sini tidak
membuat apa pun crash — laporannya hanya menyebut bisnis yang salah: filter cabang yang
gagal berlaku menampilkan pendapatan satu outlet sebagai pendapatan semua outlet, dan
jendela periode yang melebar membuat laporan harian mengutip pendapatan sebulan.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Semua periode jadi seminggu | `weekly` tujuh hari, lainnya hari ini | **TERBUNUH** |
| 2 | Filter cabang keluar walau branch kosong | Tanpa cabang berarti semua outlet | **TERBUNUH** |
| 3 | Scope args tidak menambah branch | Jumlah argumen harus cocok dengan `$2` | **TERBUNUH** |
| 4 | Abaikan alias pada filter periode | Alias tabel dari pemanggil dipakai | **TERBUNUH** |
| 5 | NULL diperlakukan sebagai nol | Nilai hilang tampil sebagai fallback, bukan 0 | **TERBUNUH** |

Hasil: **5 terbunuh, 0 hidup.**

### Ekspektasi test yang salah, bukan bug kode

Test pertama saya menuntut `nullStringValue` mempertahankan string kosong. Implementasinya
memakai `value.Valid && strings.TrimSpace(value.String) != ""`, dan itu **disengaja**:
kolom status dibaca sebagai `COALESCE(ms.status, rf.status, wr.status, '')`, sehingga `''`
justru berarti "semua sumber NULL". Test dikoreksi untuk mengunci perilaku itu beserta
alasannya; kode produksi tidak diubah.

## 2026-12-20 — `merchant_finance_statement_integration_test.go` + skor kualitas

Dua asersi yang **dulu tidak memeriksa apa pun**, ditemukan saat membuka DSN finance di CI.

### 1. Entri statement: jumlah total → jumlah per tipe

`TestMerchantFinanceStatementIntegration` menuntut tepat **8** entri baru dan gagal dengan 9.
Dump membuktikan entri kesembilan adalah `tax` / `debit` / 3500 / **`affects_balance=false`** /
`order_tax_snapshot` / "Order tax snapshot (informational)" — dihasilkan trigger settlement
saat `orders.ppn_idr > 0` (fixture: 3500). Net balance 17500 memang sudah mengecualikannya,
jadi **bukan bug uang**. Test diubah menjadi peta per tipe + asersi bahwa entri pajak tidak
mengubah saldo.

| # | Mutasi (pada fungsi DB) | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Entri `tax` dikirim `affects_balance=TRUE` | Pajak informasional tidak boleh memotong saldo | **TERBUNUH** |
| 2 | Trigger tidak mengirim entri `tax` | Entri uang tidak boleh hilang diam-diam | **TERBUNUH** |
| 3 | Peta tipe tidak memuat `tax` | Jalur "tipe tak terduga" harus aktif | **TERBUNUH** |

### 2. Skor kualitas: asersi tautologis → agregat berbobot

Asersinya: `CustomerReview == 100 && Score == CustomerReview`. Fixture punya **nol bukti**
(`total_orders: 0`, `rating_count: 0`) tetapi semua komponen 100, sehingga asersi itu
**selalu gagal** dan sama sekali tidak membedakan "skor hanya rating" dari "agregat berbobot".
Diganti invarian `Score == Σ(komponen × bobot kebijakan)`, bobot dibaca dari DB (bukan
hard-code) dengan pemeriksaan jumlah bobot ≈ 1.0.

| # | Mutasi (pada `merchant_quality_calculate`) | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 4 | `score = customer_review` saja | Skor bukan rating bintang | **TERBUNUH** |
| 5 | Suku `safety_policy` dibuang | Review keselamatan ikut dihitung | **TERBUNUH** |
| 6 | Semua bobot diganti rata (1/6) | Pembobotan kebijakan dihormati | **TERBUNUH** |

Hasil: **6 terbunuh, 0 hidup.**

**Cacat alat yang ketiga kali terulang:** percobaan pertama saya memutasi *asersi test*
(menghapus pengecekan) dan melaporkan 2 HIDUP — mutasi seperti itu tidak mengubah perilaku
yang dijaga, jadi kode yang benar tetap lulus. Pelajaran yang sama sudah tercatat dua kali
sebelumnya: **mutasi harus menyentuh kode yang menghasilkan keadaan, bukan asersinya.**
Pada skor kualitas, mengubah tabel bobot juga tidak sah, karena test membaca bobot dari
tabel yang sama — mutasinya harus pada badan fungsi hitung.

### Temuan sampingan: test kualitas bergantung pada fixture menu item

Setelah asersi tautologis diperbaiki, test gagal pada `SELECT ... FROM merchant_menu_items`
(`sql: no rows`) karena merchant fixture tidak punya menu item. Test kini membuat itemnya
sendiri (dengan cleanup) alih-alih bergantung baris fixture bersama — jalan di lokal maupun CI.

## 2026-12-20 — `postgres_merchant_order_repository.go` (BUG-MERCHANT-TRANSITION-001)

Ditemukan saat mengaktifkan test lifecycle: setiap transisi order oleh merchant gagal
dengan `42P08 inconsistent types deduced for parameter $1`. Bug ini **tidak pernah bisa
berjalan**, tetapi tetap terlihat hijau karena satu-satunya test yang menyentuhnya
di-skip di CI.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Cabut cast `$1::text` pada `SET status` | Transisi merchant benar-benar dieksekusi | **TERBUNUH** (42P08 muncul kembali) |

Akar masalah, perbaikan, empat test regresi, dan peta dampak lintas lapisan ada di
`docs/bug-sweep/BUG-MERCHANT-TRANSITION-001.md`.

**Dua mutasi dikeluarkan sebagai tidak sah** (bukan HIDUP, bukan TERBUNUH): mencabut
cast pada satu pembanding `CASE WHEN $1 = ...` atau pada `NULLIF($2,'')` tidak
menciptakan ambiguitas selama `SET status = $1::text` masih ada — Postgres tetap
menyimpulkan `text`, jadi bug-nya tidak kembali. Melaporkannya sebagai HIDUP akan
menyesatkan; yang benar adalah menyatakannya tidak sah dan tidak dihitung.

**Cacat alat yang keempat kalinya** (pola sama): percobaan pertama saya memutasi
asersi test alih-alih kode yang menghasilkan keadaan, lalu melaporkan dua HIDUP palsu.
Aturan yang kini dipegang: mutasi harus mengembalikan kode produksi ke bentuk yang
benar-benar bug, dan bila tidak bisa, ia tidak dihitung.

## 2026-12-20 — `payment-service/internal/handler/refund_event_handler.go`

Jalur `Ingest` (callback refund dari provider) sebelumnya **nol** tercakup: sembilan test
yang ada hanya menguji fungsi status murni, sehingga seluruh badan transaksi ber-DB tidak
pernah dieksekusi. Delapan test HTTP ber-sqlmock di
`refund_ingest_test.go` menutup cabang-cabang uang itu.

| # | Mutasi | Perilaku yang dijaga | Hasil |
|---|---|---|---|
| 1 | Replay provider tidak dikenali sebagai duplikat | Callback berulang = `duplicate: true`, tanpa entri ledger kedua | **TERBUNUH** |
| 2 | Cek transisi refund dicabut | Refund terminal tidak boleh mundur | **TERBUNUH** |
| 3 | Refund `SUCCEEDED` tanpa referensi diterima | Payout wajib punya jejak provider | **TERBUNUH** |
| 4 | Galat commit ditelan | Klien tidak boleh diberi 200 saat transaksi gagal | **TERBUNUH** |

Hasil: **4 terbunuh, 0 hidup.**

Catatan metode: `sqlmock` dipakai alih-alih DSN nyata karena `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`
sengaja tidak diisi di CI (dua test payment ber-DSN gagal bila diisi, lihat `SKIPS.md`).
Mengisinya untuk menaikkan angka akan memerah kanari - jadi jalur kode diuji tanpa itu.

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
