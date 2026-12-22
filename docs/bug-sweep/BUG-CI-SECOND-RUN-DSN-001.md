# BUG-CI-SECOND-RUN-DSN-001 — run kedua gagal karena DSN tidak diwarisi antar-step

## Gejala

Job `Per-service coverage gate` merah **empat siklus CI berturut-turut** pada
langkah `Integration suites, second run on the same database`, selalu dengan
pesan yang sama:

```
##[error]backend/order-service MERAH pada run kedua - sisa data dari run pertama
FAIL TestPassengerRatingRepository
FAIL TestRideAbuseAppealRepositorySmoke
FAIL TestRideAudioRepository
FAIL TestRideAudioRepositorySmoke
FAIL TestRideBookedPassengerRepositorySmoke
FAIL TestRideLostItemRepositorySmoke
FAIL TestRidePricingRepositorySmoke
FAIL TestRideVehicleRepositorySmoke
FAIL TestSetVerificationStatusExecutesAgainstPostgres
FAIL TestUpdateFoodOrderItemPriceAppliesReplacementAndSubtotal
FAIL TestUpdateStatusOptimisticExecutesAgainstPostgres
FAIL TestUpdateStatusOptimisticReportsStaleVersion
FAIL TestUserNotificationPreferencesRoundTrip
```

Daftarnya **identik huruf demi huruf** di setiap siklus, termasuk setelah
pembersihan fixture berkas-berkas terkait diperbaiki. Run pertama selalu hijau.
Reproduksi lokal dengan DSN ter-set selalu hijau dua kali berturut-turut, jadi
kegagalan tampak seperti "sisa data" yang tidak bisa ditangkap di mesin lokal.

Pesan gate sendiri menyesatkan ke arah yang salah: ia menyuruh memperbaiki
`testdb.Cleanup`, padahal tidak ada satu pun galat constraint yang tercetak
(meski gate sudah menyaring `duplicate key|violates|does not exist|deadlock`).

## Akar masalah

DSN umum dideklarasikan pada level **step** di langkah `Measure Go statement
coverage`:

```yaml
    env:
      TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL: postgres://.../tembus_ci?sslmode=disable
      TEMBUS_TEST_DATABASE_URL: postgres://.../tembus_ci?sslmode=disable
```

Langkah `Integration suites, second run on the same database` adalah **step
terpisah** dan hanya membawa `MERCHANT_FIXTURE_DSN`. GitHub Actions tidak
mewarisi variabel `env` antar-step, sehingga di step run kedua kedua DSN itu
kosong. Setiap test ber-DB lalu berhenti di pagar DSN-nya:

```
booker_verification_repository_integration_test.go:97: TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset
```

Itu `t.Fatalf`, bukan kegagalan SQL: tidak ada baris sisa, tidak ada
constraint yang dilanggar. Kesimpulan "sisa data dari run pertama" yang
dicetak gate adalah label yang salah.

Petunjuk yang mengarah ke sini sudah ada sejak awal tetapi tidak dibaca: run
kedua di CI selesai dalam **13 detik**, sedangkan run yang benar-benar
menjalankan test ber-DB memerlukan **44-49 detik**. Kegagalan cepat berarti
test berhenti sebelum menyentuh database.

## Perbaikan

`TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL` dan `TEMBUS_TEST_DATABASE_URL`
ditambahkan ke `env:` langkah `Integration suites, second run on the same
database` (commit `155f0515`).

## Bukti dua arah

Dijalankan lokal di `backend/order-service` dengan `GOWORK=off` dan
`CI=true`, sehingga pagar "DSN wajib di CI" aktif seperti di runner.

**MERAH tanpa DSN** (`TEMBUS_*` dibersihkan):

```
exit=1
jumlah_gagal=13
TestUpdateFoodOrderItemPriceAppliesReplacementAndSubtotal
TestUserNotificationPreferencesRoundTrip
TestUpdateStatusOptimisticExecutesAgainstPostgres
TestUpdateStatusOptimisticReportsStaleVersion
TestSetVerificationStatusExecutesAgainstPostgres
TestRideAudioRepository
TestPassengerRatingRepository
TestRideAbuseAppealRepositorySmoke
TestRidePricingRepositorySmoke
TestRideVehicleRepositorySmoke
TestRideAudioRepositorySmoke
TestRideBookedPassengerRepositorySmoke
TestRideLostItemRepositorySmoke
```

Tiga pesan pertama yang tercetak:

```
booker_verification_repository_integration_test.go:97: TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset
booker_verification_repository_integration_test.go:116: TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset
booker_verification_repository_integration_test.go:138: TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset
```

Daftar 13 test ini **sama persis** dengan yang dilaporkan CI, dan pesannya
membuktikan penyebabnya env, bukan data.

**HIJAU dengan DSN** (database `tembus_repro3`, `CI=true`, dua run berturut-turut
pada database yang sama tanpa reset):

```
=== run-1 dengan DSN, CI=true ===
ok  	tembus/order-service/internal/repository	44.917s
run1=0
=== run-2 database sama ===
ok  	tembus/order-service/internal/repository	48.508s
run2=0
```

## Pencegahan

1. Gate sekarang mencetak keluaran test yang gagal (`_test.go:baris`), bukan
   hanya nama test (commit `464cd140`). Tanpa itu, kelas cacat ini tidak
   terbedakan dari "sisa data".
2. Saat menambah step CI baru yang menjalankan test ber-DB, DSN harus
   dideklarasikan **di step itu sendiri** atau di level job - bukan diwarisi
   dari step lain, karena `env` tidak mengalir antar-step.
3. Durasi adalah sinyal murah: run kedua yang jauh lebih cepat daripada run
   pertama yang hijau berarti test berhenti sebelum menyentuh database.

## Berkas terkait

- `.github/workflows/coverage-gate.yml` — langkah `Integration suites, second
  run on the same database` dan `Measure Go statement coverage`.
- `docs/bug-sweep/BUG-CLEANUP-AFTER-CLOSE-001.md` — cacat pembersihan yang
  memang nyata, tetapi bukan penyebab kegagalan yang dilaporkan di sini.
