# PREPARE semua literal SQL

**Tanggal:** 2026-12-21
**Gate:** `scripts/ci/prepare-all-guard.mjs` + `scripts/ci/prepare-all-guard.test.mjs`
**Dijalankan di CI sebagai:** langkah `PREPARE every static SQL literal`, setelah migrasi database.

## Mengapa gate ini ada

Gate sebelumnya (`sql-placeholder-guard.mjs`) hanya mencari satu pola: satu
placeholder yang dipakai sebagai nilai kolom **dan** pembanding teks. Pola itu
menemukan lima query yang gagal 42P08 — tetapi secara prinsip tidak akan pernah
menemukan query yang menyebut kolom atau tabel yang tidak ada, tipe yang tidak
cocok pada cast, atau parameter yang tipenya tak dapat disimpulkan.

Gate ini lebih luas: **setiap** literal SQL statis di `backend/**/*.go`
diekstrak, lalu Postgres diminta mem-parsing-nya lewat `PREPARE` pada database
yang sudah dimigrasi penuh. Kode galat yang dianggap bug:

| Kode | Arti |
|---|---|
| `42P08` | tipe parameter tidak konsisten |
| `42P18` | tipe parameter tidak dapat disimpulkan |
| `42804` | tipe kolom vs ekspresi tidak cocok |
| `42703` | kolom tidak ada |
| `42P01` | tabel tidak ada |
| `42601` | galat sintaks (termasuk `42702` ambigu, `42803` GROUP BY, `42725` operator) |

## Angka

| Ukuran | Nilai |
|---|---:|
| Literal SQL diekstrak | 1.943 |
| Di-PREPARE | 1.748 |
| Dikecualikan (tertulis) | 195 |
| Masih gagal (baseline) | **0** |
| Entri baseline unik | **0** |

## Pengecualian — tertulis, bukan diabaikan

| Alasan | Jumlah |
|---|---:|
| Fragmen konkatenasi (literal menempel pada operator `+`) | 103 |
| DDL/transaction (tidak dapat di-PREPARE) | 45 |
| Matcher sqlmock (regex untuk mock, bukan query) | 36 |
| Fragmen literal (daftar kolom terpotong tanpa FROM) | 6 |
| Fragmen literal (berakhir dengan koma) | 2 |
| Multi-statement literal | 1 |
| Fragmen `strings.Builder` (dirakit belakangan) | 1 |
| Regex Go (`regexp.MustCompile`, bukan query) | 1 |

Tiga kelas pertama adalah **artefak alat**, bukan SQL yang pernah mencapai
Postgres: `sqlmock.ExpectExec` mencocokkan regex dan tidak menyentuh database;
DDL memang tidak diterima `PREPARE`; dan fragmen konkatenasi baru lengkap setelah
disambung kode.

Parameter bernama sqlx **tidak lagi ada di tabel ini**, dan itu perbaikan, bukan
penghapusan temuan. Sebelumnya 36 literal ber-`:name` dilewati gate dengan alasan
"sqlx menulis ulang sendiri" - padahal justru karena itu gate bisa menirunya.
Sekarang gate menerjemahkan `:name` menjadi `$n` (satu nomor per nama, `::` cast
serta string/komentar/dollar-quote dilewati) dan ikut mem-PREPARE hasilnya:
**36 dari 36** literal sqlx kini terperiksa, termasuk
`UpdatePreferences` (`notification_repo.go:140`). Hasilnya nol galat baru -
celahnya memang celah verifikasi, bukan bug query yang tersembunyi.

## Bukti gate benar-benar menyala

Gate yang tidak pernah menyala tidak membuktikan apa pun. Empat kegagalan
sengaja disuntikkan dan semuanya tertangkap dengan kode yang benar:

| Kasus suntikan | Kode | Tertangkap |
|---|---|---|
| `SET status = $1` + `CASE WHEN $1 = 'x'` | 42P08 | ya |
| `SELECT no_such_column_xyz` | 42703 | ya |
| `SELECT ... FROM no_such_table_xyz` | 42P01 | ya |
| `SELECT FROM WHERE (` | 42601 | ya |

Test permanen (`prepare-all-guard.test.mjs`, 12 kasus) mengunci dua arah: SQL sah
harus lolos, dan setiap kelas artefak harus dikecualikan **dengan alasan**.

### Tiga cacat gate yang ditemukan oleh test-nya sendiri

1. **Membaca stdout saja.** `psql` menulis `ERROR` ke stderr dan tetap keluar 0
   dengan `ON_ERROR_STOP=0`, sehingga `execFileSync` tidak pernah throw dan gate
   "lulus" karena tidak melihat apa pun. Diganti `spawnSync` yang membaca
   keduanya.
2. **Penanda di aliran yang salah.** `\echo` menulis ke stdout sementara error ke
   stderr; setelah digabung, semua galat menumpuk di akhir dan tampak milik
   literal terakhir. Diganti `\warn` (stderr) dan `VERBOSITY=verbose` agar
   SQLSTATE terbaca.
3. **Mengecualikan berdasarkan tebakan isi.** Aturan "berakhir dengan `$1` dan
   tanpa titik koma = fragmen konkatenasi" diam-diam melewatkan 42P08 yang justru
   harus ditangkap. Diganti penanda `concatenated` dari **posisi** literal di
   sumber.

Ditambah satu kelas positif palsu besar: pesan galat Go seperti
`"insert POS order delivery: %w"` diawali kata kunci SQL dan ikut dianggap query
(**159 dari 202 temuan pertama**). Sekarang literal wajib punya bukti struktural
(`UPDATE`+`SET`, `INSERT`+`INTO`, `DELETE`+`FROM`) dan ditolak bila memuat verb
format Go.

## Bug nyata yang sudah diperbaiki

| # | Berkas | Galat | Akibat bagi pengguna |
|---|---|---|---|
| 1 | `order-service/.../food_substitution_repository.go` (2 query) | 42P08 `integer versus bigint` | Substitusi yang disetujui tidak pernah menerapkan harga pengganti |
| 2 | `auth-service/.../postgres_repository.go` (4 query) + `order-service/.../payment_link_repository.go` | 42703 `users.store_name`, `default_pickup_address` | Login, registrasi, dan pembacaan payment link selalu gagal pada database yang dibangun dari migrasi |
| 3 | `merchant-service/.../postgres_merchant_repository.go` (`UpdateBankAccount`) | 42703 `created_at`/`updated_at` pada `merchant_documents`, lalu `ON CONFLICT` tanpa unique index | Unggah foto buku tabungan merchant selalu gagal |
| 4 | `auth-service/.../agreement_repo.go` (2 query) | 42703 `u.name` | Pembacaan perjanjian pengguna selalu gagal |
| 5 | `merchant-service/.../postgres_merchant_staff_repository.go`, `order-service/.../tracking_repo.go` (2 query), `sos_repo.go`, `food_batch_repository.go` | 42703 `users.name`, `courier_profiles.last_active_at`, `orders.dropoff_lng`; 42P01 `user_devices` | Nama staf kosong, heartbeat & deteksi kurir idle gagal, token FCM SOS tidak terkirim, pencarian batch food gagal |
| 6 | `auth-service/.../google_auth_repository.go` (`RecordOTPDelivery`) | 42601 `RETURNING` sebelum `ON CONFLICT`, lalu 42703 `updated_at` | Pencatatan setiap pengiriman OTP selalu gagal |
| 7 | `order-service/.../sos_repo.go` (`SetPriorityMultiplier`), `availability_repository.go`, `internal/worker/tier_evaluator.go` | 42P01 `couriers`; 42703 `orders.courier_id` | Pengali prioritas SOS tidak pernah diterapkan, sisa waktu order aktif gagal dihitung, evaluasi tier kurir gagal |
| 8 | `auth-service/.../postgres_repository.go` (`LogLocalSecurityEvent`), `order-service/.../notification_repo.go` (`GetPreferences`, `UpdatePreferences`) | 42P01 `courier_local_security_logs`, `user_notification_preferences` | Jejak audit aksi keamanan kurir tidak pernah tercatat; preferensi notifikasi pengguna tidak pernah tersimpan |

Bug #2 diperbaiki lewat migrasi
`20261221000001_users_store_name_and_default_pickup_address.sql`: kedua kolom
dipakai kode tetapi tidak pernah dibuat migrasi mana pun.

Test regresinya (`backend/auth-service/internal/repository/postgres_users_store_name_test.go`)
dibuktikan dua arah: **PASS** dengan migrasi, dan **FAIL** `42703` ketika kolomnya
dihapus. Rincian: `docs/bug-sweep/BUG-USERS-STORE-NAME-001.md`.

Setelah perbaikan, **42P08 hilang sepenuhnya** dari laporan dan 42703 turun
30 → 24. Gate merespons perbaikan, bukan sekadar melaporkan angka statis.

Bug #3 adalah contoh batas gate ini, dan penting dicatat: cacat pertamanya
(nama kolom) tertangkap PREPARE, tetapi cacat keduanya — `ON CONFLICT
(merchant_id, doc_type)` tanpa unique index — **lolos PREPARE** karena parse-nya
sah dan baru ditolak saat eksekusi. Diperbaiki dengan migrasi
`20261221000002`, dan test regresinya memanggil jalur nyata dua kali untuk
membuktikan baris diperbarui, bukan digandakan. Rincian:
`docs/bug-sweep/BUG-MERCHANT-DOCUMENT-UPSERT-001.md`.

Bug #4 hanya `u.name`: `users` tidak punya kolom `name`, hanya `full_name`.

Bug #5 adalah satu kelas cacat yang sama di lima query (`docs/bug-sweep/BUG-SCHEMA-DRIFT-001.md`).
Yang paling perlu dicatat: pada `postgres_merchant_staff_repository`, galatnya
**ditelan `continue`**, sehingga daftar staf tetap tampil dengan nama kosong tanpa
jejak apa pun. Statusnya PARTIAL — perbaikannya terverifikasi lewat gate dan suite
yang tidak regresi, tetapi kelima query itu belum punya test integrasi sendiri.

Bug #6 adalah contoh paling jelas bahwa PREPARE saja tidak cukup: ia
menangkap cacat pertama (`RETURNING` sebelum `ON CONFLICT`), tetapi cacat kedua
(`DO UPDATE ... updated_at`, kolom yang tidak ada) baru muncul ketika
pernyataannya benar-benar **dieksekusi**. Karena itu setiap perbaikan di ronde ini
ikut dibuktikan lewat eksekusi, bukan hanya parse.

Bug #7 menutup tiga query yang memakai `orders.courier_id` atau tabel `couriers`
yang tidak ada; sumber yang benar adalah `courier_profiles` dan
`order_legs.courier_id`.

**Hasil akhir ronde: 31 → 20 kegagalan (16 identitas unik).** Sisa 20 itu masih
nyata dan belum diperbaiki; daftarnya ada di bagian "Sisa" di bawah. Tidak ada
yang ditandai selesai sebelum benar-benar beres.

### Bug ketiga: gate menangkap kesalahan pada test baru saya sendiri

Run CI pertama dengan gate ini (`8bae4677`) **merah**, dan penyebabnya bukan kode
produksi melainkan test smoke ride yang baru saya tulis: blok cleanup-nya menyebut
`ride_lost_item_cases`, `ride_audio_uploads`, dan `ride_audio_sessions` yang **tidak
pernah ada di skema**. Galatnya ditelan `_, _ =` di lokal sehingga cleanup gagal
diam-diam dan baris sisa tidak pernah terhapus.

Itu tepat kelas kesalahan yang gate ini ada untuk menangkap, hanya kali ini
sasarannya test saya sendiri. Nama tabel yang benar: `disputes` (lost item) dan
`ride_audio_recordings` (audio). Diperbaiki, dan gate kembali hijau secara lokal.

Penyebab merah kedua bukan bug, melainkan identitas baseline yang tidak stabil:
pesan galat memuat nama PREPARE `p<N>`, dan nomor itu bergeser setiap kali literal
ditambah. Satu entri tampak "sudah diperbaiki" dan entri lain tampak "baru" pada
run yang sama. Identitas kini menormalkan `p<N>` menjadi `pN`.

## Ratchet terhadap sisa kegagalan

Masih ada 7 kegagalan yang diketahui, dan itu tidak disembunyikan. Gate memakai
baseline tertulis `ci/prepare-all-baseline.json`:

- kegagalan yang **sudah diketahui** → dicatat, gate lulus, pesannya
  `OK (ratchet): tidak ada kegagalan BARU`;
- kegagalan **baru** → gate gagal dan menyebutkan lokasinya;
- baseline **hanya boleh menyusut**: entri yang sudah tidak gagal dilaporkan
  agar dihapus, dan gate merah bila ada kegagalan baru menyamar sebagai entri lama
  (identitas memuat nama kolom, bukan hanya nomor baris).

Identitas kegagalan sengaja **tidak** memuat nomor baris: menyunting berkas akan
menggeser semua baris dan membuat baseline palsu.

## Ronde 2: lima bug nyata ditutup, baseline 20 → 7

| Bug | Berkas | Galat | Akar masalah | Perbaikan |
|---|---|---|---|---|
| 1 | `merchant-service/.../postgres_merchant_order_repository.go` | 42703 | `o.merchant_promo_discount_idr` tidak ada di `orders` (kolom itu milik `merchant_settlements`, migrasi `20260808000002`) | subquery `SUM(merchant_promo_discount_idr)` dari `merchant_settlements` |
| 2 | `order-service/.../aggregator_finance_repo.go` | 42601 `INSERT has more target columns than expressions` | 18 kolom, 17 ekspresi (`$15` lalu dua `NOW()`) | ditambah `$16` untuk `provider_claim_reference` |
| 3 | `order-service/.../merchant_settlement_repository.go` | 42703 `column "awb" does not exist` | kolomnya `awb_number` | `SELECT`/`WHERE` memakai `awb_number` |
| 4 | `order-service/.../notification_repo.go` | 42702 `read_at` ambigu | `read_at` ada di dua tabel yang di-join | dikualifikasikan `d.read_at` |
| 5 | `order-service/.../service_report_repository.go` | 42702 `service_duration_minutes` ambigu | kolom ada di `orders` dan `tambal_ban_reports` | dikualifikasikan `t.service_duration_minutes` |

Rincian reproduksi dan perbaikannya: `docs/bug-sweep/BUG-SQL-PREPARE-002.md`.

**Dua cacat gate yang ikut diperbaiki** (keduanya positif palsu, bukan bug SQL):

- `looksLikeSql` menganggap prefiks sqlmock (`UPDATE x SET balance` tanpa `=`, `INSERT INTO t`
tanpa `VALUES`/`SELECT`) sebagai SQL utuh → 42601 palsu. Kini `UPDATE` butuh assignment dan
`INSERT` butuh sumber data.
- Titik koma penutup yang menempel pada literal berakhir dengan komentar `--` tertelan komentar,
sehingga psql menggabungkan pernyataan berikutnya dan melaporkan `syntax error at or near pN`.
Titik koma kini ditulis di baris baru.

Efeknya pada angka: 1.943 literal diekstrak, 1.748 di-PREPARE, 195 dikecualikan
tertulis, dan **0 masih gagal**.

## Sisa kegagalan: tidak ada

Baseline kini **kosong**. Setiap kegagalan baru langsung memerahkan gate tanpa
perlu diperbarui manual. Dua temuan terakhir — tabel `courier_local_security_logs`
dan `user_notification_preferences` yang dipakai kode tetapi tidak pernah dibuat
migrasi — ditutup lewat migrasi `20261221000003`, dengan test regresi yang
dibuktikan dua arah: PASS dengan migrasi, FAIL `42P01` saat tabelnya dihapus.
Rincian: `docs/bug-sweep/BUG-MISSING-TABLES-001.md`.

Bagian di bawah ini menyimpan catatan historis temuan saat baseline masih berisi
7 kegagalan, supaya cara menemukannya tetap terbaca.

| Kode | Lokasi | Sisa masalah |
|---|---|---|
| 42P01 | `auth-service/internal/repository/postgres_repository.go` | tabel `courier_local_security_logs` belum ada di migrasi |
| 42P01 | `order-service/internal/repository/notification_repo.go` | tabel `user_notification_preferences` belum ada di migrasi |
| 42803 | `order-service/internal/repository/food_favorite_repository.go` | `cfm.created_at` tidak masuk `GROUP BY` |
| 42725 | `order-service/internal/repository/insurance_repo.go` | `operator is not unique: date + unknown` (butuh cast tipe interval/int) |
| 22P02 | `order-service/internal/repository/merchant_settlement_repository.go` | literal json tidak valid saat di-PREPARE |
| 42601 | `order-service/internal/repository/tracking_repo.go` | galat sintaks di sekitar `;` |
| 42703 | `payment-service/internal/handler/refund_ingest_test.go` | kolom `intent_id` tidak ada pada query test |

Setiap perbaikan menghapus entrinya dari baseline. Tidak ada yang ditandai
selesai tanpa migrasi dan test.
