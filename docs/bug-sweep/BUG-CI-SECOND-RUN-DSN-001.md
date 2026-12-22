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


## Regression gate (ronde DX-2026-005)

Perbaikan sekali jalan di atas sempat dianggap selesai, padahal yang membuatnya
kembali adalah ketiadaan penjaga: penghapusan satu baris `env:` akan
mereproduksi 13 FAIL yang sama tanpa satu pun pesan yang menunjuk env.

### Apa yang ditambahkan

`Integration suites, second run on the same database` kini memeriksa DSN-nya
sendiri sebelum menjalankan test, dengan dua lapis:

1. **Assertion kehadiran** (`coverage-gate.yml:322-323`):
   `: "${TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL:?DSN untuk order-service tidak diset pada run kedua}"`
   dan pasangan untuk `TEMBUS_TEST_DATABASE_URL`. DSN kosong menghentikan step
   dengan satu kalimat yang menyebut variabelnya, bukan 13 kegagalan test.
2. **Probe konektivitas** (`coverage-gate.yml:324-330`): DSN dijalankan lewat
   `scripts/ci/dsnprobe`. Alasannya berbeda dari assertion: DSN yang terisi
   tetapi tidak terjangkau membuat setiap suite ber-DB berhenti di `t.Skip`, dan
   gate akan melaporkan "lulus dua kali" tanpa satu test pun menyentuh database.
   Kehadiran env tidak membuktikan konektivitas.

Keduanya sengaja **diduplikasi** dari step pengukuran coverage, bukan dijadikan
satu job-level `env:`. Env job-level pernah dicoba dan dibatalkan karena
order-service membaca nama variabel fixture merchant yang sama, sehingga fixture
merchant ikut menyala di paket yang salah dan gate merah karena alasan yang tidak
berhubungan dengan layanan yang diukur (tercatat di run 50600564645, komentar
`coverage-gate.yml:141-150`). Duplikasi dua baris adalah harga yang lebih murah
daripada kebocoran env lintas layanan.

### Bukti dua arah

Guard dijalankan sebagai skrip berdiri sendiri sebelum dipasang ke workflow:

```text
=== DSN kosong (harus GAGAL) ===
.git/guard.sh: line 4: !dsn_name: DSN TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset di run kedua
merah_exit=1
=== DSN terisi (harus LULUS) ===
GUARD LULUS: kedua DSN tersedia
hijau_exit=0
```

Workflow setelah ditambal tetap sah:

```text
python -c "import yaml; yaml.safe_load(open('.github/workflows/coverage-gate.yml'))"
yaml_ok jobs= 1                                  yaml_exit=0
scripts/ci/dsnprobe/main.go                      True
```

## Local skip policy — sudah ada sebelum ronde ini, bukan hasil patch

Hipotesis awal goal menyebut `t.Fatalf` unconditional pada DSN kosong "mematikan
suite lokal". Itu **terbantahkan** oleh enam pembacaan berkas:

| Berkas | Perilaku saat DSN kosong |
|---|---|
| `order-service/.../postgres_ride_audio_integration_test.go:329-334` | `CI=true` -> `t.Fatalf`; di luar CI -> `t.Skip` berpesan |
| `order-service/.../postgres_ride_passenger_rating_integration_test.go:119-124` | idem |
| `developer-platform-service/.../webhook_delivery_fixture_test.go:52-61` | `DisposableDBEnv=true` -> `t.Fatalf`; selain itu `t.Skipf` |
| `auth-service/.../postgres_phone_verified_test.go:26` | `t.Skip` menyebut kedua nama variabel |
| `merchant-service/...` (5 suite) | `t.Skip` menyebut variabel fixture yang kurang |

Dari 482 berkas `*_test.go`, 58 membaca DSN dan mayoritas sudah memakai pola
skip-berpesan. Tidak ada `t.Fatalf` yang membunuh suite lokal tanpa syarat, jadi
tidak ada yang perlu diubah — dan mengubahnya justru akan melemahkan aturan
"DSN kosong di CI harus FAIL".

## Koreksi premis: validator tidak membaca output test

Goal menyebut `validate_task_evidence.py` harus "membedakan SKIP lokal vs CI".
Pencarian pada validator tidak menemukan istilah `SKIP` sama sekali. Yang ada
adalah `ALLOWED_GATE = {"PASS", "PARTIAL", "FAIL", "NOT_RUN", "N/A"}`, yaitu
status untuk **field evidence di dokumen**, bukan hasil test. Validator tidak
pernah mem-parse keluaran `go test`.

Kebijakan skip yang sebenarnya sudah ditegakkan di tempat lain:

- `scripts/ci/go-skip-count.py` menghitung test yang di-skip dari `-json`
  (`coverage-gate.yml:283`), lalu
- `scripts/ci/coverage-gate.mjs:152-178` membandingkannya dengan `maxSkips` per
  layanan, dan
- perilakunya dikunci `coverage-gate.behavior.test.mjs:124-141`
  ("fails when skips exceed maxSkips", "passes when skips equal maxSkips
  exactly", dan kasus `skip-counts.json` tidak ada yang berarti "belum diperiksa",
  bukan "nol skip").

Menambah konsep SKIP ke validator karena itu akan menduplikasi gate yang sudah
lebih ketat, dan `maxSkips` tidak boleh dinaikkan. Tidak ada perubahan validator
di ronde ini; premisnya dicatat sebagai terbantahkan.

## Gate lokal ronde ini

```text
make lint     0 errors, 510 warnings lama                       lint_exit=0
make test     seluruh suite                                    test_exit=0
```

## Regression gate ronde 61

Perbaikan DSN di atas sudah benar, tetapi kebenarannya bergantung pada dua hal
yang bisa hilang tanpa suara: baris env di step kedua, dan assertion
`: "${VAR:?}"` di step yang sama. Yang kedua justru yang paling mudah hilang,
karena menghapusnya tidak mengubah perilaku apa pun hari itu juga — dan gejala
yang kembali bukan "env hilang", melainkan 13 FAIL yang terlihat seperti sisa
data.

Guard baru: `scripts/ci/dsn-second-run-guard.mjs` dan test-nya, dipanggil dari
step PREPARE di `coverage-gate.yml` (pola sama dengan ratchet pembersihan
fixture). Guard membaca teks workflow sebagai data — repo belum punya parser
YAML, dan menambah dependensi hanya untuk ini tidak sepadan.

Yang dituntut guard, untuk **kedua** step test:

1. `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL` dan `TEMBUS_TEST_DATABASE_URL`
   benar-benar diset;
2. assertion `: "${VAR:?...}"` ada untuk keduanya;
3. step yang diperiksa masih ada (pergantian nama step tidak boleh membuat
   guard lolos karena "tidak ditemukan" dianggap wajar).

Guard juga mengunci policy skip lokal: berkas helper yang memakai `t.Fatalf`
soal DSN wajib punya gerbang `os.Getenv("CI")` **dan** jalur `t.Skip`, sehingga
suite lokal tetap bisa dijalankan tanpa database.

### Bukti guard menggigit

Mutasi dilakukan pada `.github/workflows/coverage-gate.yml` yang sebenarnya,
bukan pada string di dalam test:

```text
$ node --test scripts/ci/dsn-second-run-guard.test.mjs
# pass 9 / fail 0                                       guard_test_exit=0

hapus baris 312 (DSN run kedua):
not ok 1 - workflow nyata lolos: kedua step membawa DSN dan assertion
# pass 8 / fail 1                                       mutasi_exit=1

setelah dipulihkan:
# pass 9 / fail 0                                       pulih_exit=0
```

Diff akhir workflow hanya berisi sisipan guard (4 baris), dengan kedua DSN utuh
di baris 144 dan 312.
