# PAKET 02: Fondasi Ride Backend: konfigurasi, katalog, vertikal, tarif (Fase C dan D)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-001, RH-002, RH-003, RH-004, RH-013

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

RH-001 dan RH-002 boleh dikerjakan paralel dengan paket 01. RH-003, RH-004, dan RH-013 menunggu AUD-001 sampai AUD-003 (paket 01) berstatus COMPLETE. RH-004 membutuhkan RH-001.

**Blocker untuk:** Closed Beta. Paket 03, 04, dan 05 bergantung pada paket ini.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.1 | Batas komisi platform untuk motor | `commission_rate_motor <= 8%` (validasi keras di config) | Default dipakai: divalidasi di domain dan `CHECK` database (RH-001). `UNVERIFIED` secara hukum |
| 2.2 | Komisi untuk mobil | Konfigurasi terpisah, **tanpa** asumsi 8%. Wajib dicek hukum | Struktur terpisah disiapkan, nilainya belum ditetapkan. `UNVERIFIED` |
| 2.3 | Apakah tarif resmi per km (batas bawah/atas) sudah **termasuk** biaya aplikasi atau belum | Flag `tariff_includes_app_fee=false`. Bila false, tarif customer = `net / (1 - commission_rate)` dibulatkan half up | Default dipakai dan diuji gross-up (RH-004). `UNVERIFIED` |
| 2.4 | Zona dan kota beta pertama | Zona II (Jabodetabek) sebagai fixture saja. Kota final belum ditentukan | Fixture Zona II dipakai (RH-004). Kota final belum diputuskan |
| 2.5 | Nilai tabel tarif resmi (lihat 3.3) | Nilai fixture bertanda `UNVERIFIED`, wajib diganti dari dokumen resmi Kemenhub terbaru sebelum Closed Beta | Fixture dipakai dan ditandai `is_fixture=true`, hanya boleh aktif di dev/test (RH-001, RH-004) |
| 2.11 | Driver kelas atas boleh menerima order kelas bawah | `false` secara default. Konfigurasi opt-in per driver | Default `false`; override hanya lewat admin dengan alasan tercatat (RH-002). `UNVERIFIED` |

## Lampiran: definisi domain (salinan bagian 3)

#### 3.1 Kelas layanan (`service_class`)

Kelas diturunkan dari **atribut kendaraan**, bukan daftar merek. Model contoh di bawah hanya ilustrasi untuk test dan seed katalog, bukan whitelist.

| Kode | Kategori | Contoh kendaraan | Aturan atribut (konfigurasi) | Posisi tarif dalam rentang | Aktif di MVP |
|---|---|---|---|---|---|
| `RH_MOTOR_HEMAT` | Motor Hemat | Bebek/matic kecil: Honda Supra X 125, Revo, BeAT; Yamaha Jupiter Z, Mio | `vehicle_type=MOTOR`, `powertrain=ICE`, `engine_cc < 150` | 0% (batas bawah) | Ya |
| `RH_MOTOR_NYAMAN` | Motor Nyaman | Matic besar: Honda PCX 160, Vario 160, ADV 160; Yamaha NMAX, Aerox | `MOTOR`, `ICE`, `engine_cc >= 150` | 100% (batas atas) | Ya |
| `RH_MOTOR_EV` | Motor Listrik (Go Green) | Gesits, Polytron Fox-R, United E-Motor, Viar, Alva One, Honda EM1 e: | `MOTOR`, `powertrain=EV` | Dalam rentang, tidak di bawah batas bawah | Tidak |
| `RH_CAR_HEMAT` | Mobil Hemat | LCGC: Toyota Agya, Daihatsu Ayla, Honda Brio Satya, Suzuki Karimun Wagon R | `CAR`, `ICE`, 4–5 kursi, `tier_hint=HEMAT` | Batas bawah rentang mobil | Tidak |
| `RH_CAR_NYAMAN` | Mobil Nyaman | Avanza, Xenia, Veloz, Xpander, Ertiga, Rush, Raize | `CAR`, 6–7 kursi atau SUV kecil, `tier_hint=NYAMAN` | Tengah rentang | Tidak |
| `RH_CAR_XL` | Mobil XL | Innova Reborn/Zenix, Stargazer | `CAR`, 7 kursi lega, `tier_hint=XL` | Atas rentang | Tidak |
| `RH_CAR_EV` | Mobil Listrik | Wuling Air ev/Binguo, BYD Dolphin/Atto 3/M6, Hyundai Ioniq 5, VinFast VF 5 | `CAR`, `powertrain=EV` | Sesuai rentang mobil | Tidak |

Kelas Premium (Alphard, Camry, dan sejenisnya) **tidak** termasuk dan ditunda sampai ada data permintaan.

Contoh model berasal dari pengetahuan pasar sampai pertengahan 2026. Katalog harus bisa diperbarui admin tanpa deploy.

#### 3.2 Aturan penting tarif

- **Motor:** harga terkunci dalam rentang sempit per zona. Diferensiasi antar kelas motor lewat **posisi tarif** dan **layanan**, bukan pengali besar.
- **Mobil:** rentang lebar, diferensiasi harga lebih leluasa.
- `per_km = min_per_km + (max_per_km - min_per_km) * position_pct` (hitung dengan `big.Rat`, bulatkan half up ke Rupiah).
- Tarif minimal untuk 4 km pertama juga berupa rentang. Posisi yang sama dipakai untuk memilih nilainya.
- Quote **ditolak** bila hasil akhir berada di luar rentang tabel tarif.

#### 3.3 Tabel tarif (`tariff_bands`), nilai fixture

Semua nilai berikut **`UNVERIFIED`**. Berasal dari pemberitaan tentang KP 667/2022. Sumber lain menyebut Zona II Rp2.650–2.750/km, sehingga wajib diganti dari dokumen resmi Kemenhub terbaru (termasuk bila sudah ada revisi).

| `vehicle_type` | Zona | `min_per_km` | `max_per_km` | Biaya minimal 4 km pertama |
|---|---|---|---|---|
| MOTOR | I (Sumatera, Bali, Jawa non-Jabodetabek) | 2000 | 2500 | 8000–10000 |
| MOTOR | II (Jabodetabek) | 2550 | 2800 | 10200–11200 |
| MOTOR | III (Kalimantan, Sulawesi, Nusa Tenggara, Maluku, Papua) | 2300 | 2750 | 9200–11000 |
| CAR | (belum ada angka resmi tervalidasi) | | | wajib diisi dari dokumen resmi |

Kolom wajib: `effective_from`, `effective_to`, `source_ref` (URL/nomor keputusan), `verified_by`, `verified_at`.

---

## TASK

### RH-001: Konfigurasi tarif, komisi, dan insentif (berversi)

- **Lingkup:** tabel baru `tariff_bands` (3.3), konfigurasi komisi per `vehicle_type`, parameter insentif, dan anggaran promo. Gunakan pola `system_configs` yang sudah ada bila cocok. Migrasi goose baru dengan `+goose Down`.
- **Konfigurasi minimal:**
  - `commission_rate` per `vehicle_type` (motor: validasi keras `<= 8%`, lihat 2.1)
  - `tariff_includes_app_fee` (2.3)
  - `commission_floor_rate` dan `commission_floor_amount_idr`
  - `max_subsidy_per_order_idr`
  - `pickup_threshold_km`, `pickup_incentive_rate_per_km_idr`
  - `chain_max_dropoff_to_pickup_km`, `chain_max_remaining_minutes`, `chain_reservation_ttl_seconds`
  - `promo_budget_monthly_idr` dan saldo terpakai
  - `driver_insurance_cost_idr` (2.8)
- **Aturan:** setiap perubahan konfigurasi menaikkan versi dan tidak mengubah order yang sedang berjalan (lihat RH-005 snapshot).
- **Acceptance criteria:**
  - [x] Migrasi naik dan turun bersih. Bukti: `database/migrations/20261203000003_ride_tariff_and_pricing_config.sql` dijalankan Up, Down, Up ke PostgreSQL 17 lokal, ketiganya `EXIT=0` tanpa sisa objek (`docs/task-evidence/RH-001.md` baris 110-112).
  - [x] Menyimpan `commission_rate` motor di atas 8% ditolak. Bukti: `TestRidePricingPolicyValidateRejectsMotorCommissionAboveCap` PASS, ditambah `CHECK (vehicle_type <> 'MOTOR' OR rate_bps <= 800)` di migrasi sehingga database ikut menolak.
  - [x] Tarif tanpa `source_ref` atau `verified_by` tidak bisa dipakai di lingkungan non-dev (hanya fixture). Bukti: `TestRideTariffBandRequiresSourceAndVerifierUnlessFixture` dan `TestRideTariffBandFixtureOnlyUsableInDevelopment` PASS; di runtime `RidePricingEnvironmentAllowsFixture` mengembalikan `ErrRideFixtureTariff` di luar `development|dev|local|test`.
  - [x] Test: tidak ada nilai negatif atau pecahan pada konfigurasi nominal. Bukti: `TestRidePricingPolicyValidateRejectsNegativeNominals` dan `TestRidePricingPolicyJSONRejectsFractionalNominal` PASS; semua kolom nominal `BIGINT`, tidak ada `float64` di jalur nominal.

**Status: COMPLETE** (bukti: `docs/task-evidence/RH-001.md`, commit `30c74341`).

- Tabel: `ride_tariff_bands` (UUID PK, `effective_from`/`effective_to`, `source_ref`, `verified_by`, `verified_at`, `is_fixture`, unique `uq_ride_tariff_bands_scope`), `ride_pricing_policies`, `ride_commission_rates`, `ride_promo_budgets`, `ride_pricing_config_audit` (append-only trigger).
- Nominal `BIGINT`; jarak meter; `CHECK` menolak nilai negatif; komisi motor `CHECK (vehicle_type <> 'MOTOR' OR rate_bps <= 800)` menolak lebih dari 8% di level database dan domain.
- `RidePricingEnvironmentAllowsFixture` membuat band `is_fixture` tidak bisa dipakai di luar `development|dev|local|test`; error `ErrRideFixtureTariff` dan `ErrRideTariffUnavailable`.
- Bukti: migrasi `20261203000003` Up/Down/Up EXIT=0, 7 unit test domain + 5 test sqlmock repository PASS, `docker build` order-service EXIT=0.

### RH-002: Katalog kendaraan dan klasifikasi `service_class`

- **Lingkup (tabel baru):**
  - `vehicle_catalog` (`brand`, `model`, `vehicle_type`, `body_type`, `engine_cc`, `powertrain`, `seat_count`, `tier_hint`, `active`)
  - `driver_vehicles` (`driver_id`, `catalog_id`, `plate_number`, `model_year`, `service_class`, `verification_status`, dokumen)
  - `service_class_rules` (aturan atribut dari 3.1, berversi)
- **Perilaku:**
  - `service_class` diturunkan otomatis dari atribut lewat aturan, dengan **override manual admin** setelah verifikasi dokumen dan inspeksi fisik.
  - Dokumen minimal ditentukan legal. Placeholder: STNK, SIM yang sesuai jenis kendaraan, foto kendaraan, dan untuk mobil bukti uji berkala (nama dan syarat final dikonfirmasi legal).
  - Driver hanya melayani kelas hasil klasifikasinya. Opsi turun kelas mengikuti 2.11.
- **Acceptance criteria:**
  - [x] Test tabel: tiap kombinasi atribut menghasilkan tepat satu kelas. Bukti: `TestClassifyVehiclePicksExactlyOneClassPerCatalogModel` (6 model katalog, hasil dibaca dari database), `TestClassifyVehicleRejectsAmbiguousRules`, `TestClassifyVehicleRejectsUnmatchedVehicle`, `TestClassifyVehicleIgnoresInactiveRules` PASS.
  - [x] Driver `verification_status != VERIFIED` tidak pernah masuk kandidat dispatch. Bukti: `TestRideEligibleVehiclesFiltersApprovedVehicleAndProfile` PASS (query kandidat mensyaratkan `verification_status='approved'`); `TestNormalizeRideVerificationStatusMapsVerifiedToApproved` memetakan input `VERIFIED` ke nilai kanonis `approved`, jadi tidak ada lagi dua ejaan status.
  - [x] Admin dapat menambah model katalog tanpa deploy. Bukti: endpoint `ride_vehicle_admin_handler.go` dengan `TestRideVehicleAdminCreateDefaultsActive`, `TestRideVehicleAdminCreateRejectsInvalidBody`, dan `TestRideVehicleAdminListCatalogModels` PASS; migrasi seed `catalog=6`, jadi data awal pun masuk lewat jalur data, bukan kode.
  - [x] Perubahan kelas oleh admin tercatat di audit log (siapa, kapan, sebelum/sesudah). Bukti: `TestClassifyAndStoreDerivesServiceClassFromCatalog` dan `TestSetVerificationStatusStoresApprovedForVerified` memverifikasi `INSERT INTO audit_logs` di dalam transaksi yang sama; `TestOverrideServiceClassRequiresReason` memaksa alasan pada override manual sehingga payload before/after plus alasan lengkap.

**Status: COMPLETE** (bukti: `docs/task-evidence/RH-002.md`, commit `02bb1622`).

- Reuse `courier_vehicles` dengan tambahan `catalog_id`, `service_class`, `service_class_source`, `documents`, `verified_by`, `verified_at`; tabel baru `ride_vehicle_catalog` dan `ride_service_class_rules` (berversi) dengan 7 kelas seed.
- Klasifikasi otomatis dari atribut lewat `ride_service_class_rules`, override manual admin tercatat di `audit_logs` action `ride.driver_vehicle.class_changed`.
- Filter kandidat dispatch menolak `verification_status != 'approved'`.
- Admin menambah model katalog lewat endpoint `ride_vehicle_admin_handler.go` tanpa deploy.
- Bukti: migrasi `20261203000004` Up/Down/Up EXIT=0 (`catalog=6`, `rules=7`), 9 unit test domain + 8 repository + 5 handler PASS, `docker build` EXIT=0.

### RH-003: Vertikal `ride_hailing` dan state machine

- **Lokasi acuan:** `backend/order-service/internal/domain/order_contract.go` (kategori kanonis), `order_state_machine.go`, `repository/postgres_order_transition_repository.go` (`TransitionOrder`).
- **Lingkup:**
  - Tambah kategori kanonis `ride_hailing`.
  - Tabel transisi **sendiri**, jangan memakai ulang status paket. Status: `searching`, `accepted`, `driver_arrived`, `on_trip`, `completed`, `cancelled_by_customer`, `cancelled_by_driver`, `cancelled_no_driver`. Definisikan edge dan kebijakan aktor mengikuti pola yang ada.
  - Semua transisi lewat `TransitionOrder` (`FOR UPDATE`, state machine, idempotency key). **Dilarang** memakai `UpdateStatus` lama.
  - Capability `can_ride` pada driver, terpisah dari kurir paket. Periksa dulu bagaimana capability/eligibility layanan dimodelkan saat ini dan perluas pola itu.
  - Semua endpoint tulis memakai `RequireIdempotencyKey`.
  - Pool driver ride dan pool kurir paket tidak saling menawar order di MVP.
- **Acceptance criteria:**
  - [x] Test state machine: transisi ilegal ditolak, status terminal tidak bisa hidup kembali. Bukti: `TestValidateRideTransitionAllowsRideLifecycle` (jalur sah 7 status), `TestValidateRideTransitionRejectsPackageEdgesAndWrongActors` (edge paket dan aktor salah ditolak), `TestRideTerminalStatusesCannotMoveBackward` PASS.
  - [x] Test konkurensi: dua driver accept bersamaan, tepat satu menang. Cancel bersamaan dengan start trip menghasilkan status akhir konsisten. Bukti: `TestPostgresRideTransitionConcurrentAcceptHasSingleWinner` dan `TestPostgresRideTransitionCancelVersusStartTrip` dijalankan ke PostgreSQL nyata dan PASS (bukan mock).
  - [x] Test regresi: seluruh test vertikal lain tetap lolos dan tidak ada perubahan tabel transisi mereka. Bukti: `TestRideStateMachineDoesNotLeakIntoPackageVertical` PASS, ditambah `go test ./... -count=1` order-service hijau; migrasi `20261203000005` hanya menambah status ride, tabel transisi paket/makanan tidak diubah.

**Status: COMPLETE** (bukti: `docs/task-evidence/RH-003.md`, commit `e9e3e93f`, perbaikan test `bab0cebc`, evidence `e08ae664`).

- Kategori kanonis `ride_hailing` di `order_contract.go`; status ride `searching`, `accepted`, `driver_arrived`, `on_trip`, `completed`, `cancelled_by_customer`, `cancelled_by_driver`, `cancelled_no_driver`.
- State machine terpisah di `order_state_machine_ride.go`, seluruh transisi lewat `TransitionOrder` (`FOR UPDATE`, state machine, idempotency key); `UpdateStatus` lama tidak dipakai.
- Capability `can_ride` terpisah dari kurir paket; ride tidak menulis `service_sub_type`.
- Migrasi `20261203000005` menambah status ride tanpa mengubah tabel transisi vertikal lain.
- Bukti: 4 test state machine + 2 test konkurensi PASS, migrasi Up/Down/Up EXIT=0, `docker build` EXIT=0.

### RH-004: Tarif customer (quote)

- **Lokasi acuan:** `internal/service/pricing_service.go` (pembuatan quote dan breakdown), `domain/pricing_policy.go` (`PricingBreakdown`), `domain/money.go`.
- **Lingkup:** strategi pricing khusus `ride_hailing`:
  - Jarak dari **server** (routing-service), bukan dari klien.
  - `customer_fare = min_fare_first_4km + max(0, km - 4) * per_km`, `per_km` dari 3.2, dengan `position_pct` per `service_class`.
  - Bila `tariff_includes_app_fee=false`: terapkan gross-up `net / (1 - commission_rate)` dengan round half up.
  - Quote ditolak bila di luar rentang `tariff_bands`.
  - Tarif customer **terkunci saat booking** dan **tidak pernah** berubah oleh dispatch, insentif, atau perubahan konfigurasi sesudahnya.
  - Quote menyimpan versi konfigurasi dan `tariff_band_id` yang dipakai.
- **Tidak ada** komponen jemput di tarif customer (2.6).
- **Surge dan dynamic pricing wajib di-clamp** ke batas atas `tariff_bands`: lihat RH-013.
- **Acceptance criteria:**
  - [x] Test tabel dengan fixture 3.3: hasil sesuai rumus dan di dalam rentang. Bukti: `TestRideEstimate_ZonaII10KM` (Hemat 25500, Nyaman 28000, keduanya di dalam band Zona II) dan `TestRideEstimate_ZoneResolverIsUsed` PASS.
  - [x] Test: klien mengirim field harga/jarak diabaikan atau ditolak. Bukti: `TestRideEstimate_ClientFieldsDoNotChangePrice` PASS; jarak diambil dari routing-service, bukan payload klien.
  - [x] Test: ubah konfigurasi setelah booking, quote lama tidak berubah. Bukti: `TestRideEstimate_IssuedQuoteIsImmutableAcrossConfigChange` (policy versi 3 ke 4, quote lama tetap) dan `TestRideEstimate_PolicyVersionIsReportedPerQuote` PASS.
  - [x] Test pembulatan: tidak ada `float64` pada jalur nominal. Bukti: `TestRideEstimate_GrossUpWhenTariffExcludesAppFee` (round half up lewat `big.Rat`) dan `TestRideEstimate_RejectsBadInput` PASS; seluruh nominal `int64` minor unit.

**Status: COMPLETE** (bukti: `docs/task-evidence/RH-004.md`, commit `2474dc8a`, migrasi `20261203000006` Up/Down/Up EXIT=0, `docker build` order-service EXIT=0).

- `computeRideEstimate` di `internal/service/pricing_ride.go` dipanggil dari `computeEstimate` setelah gate kategori `ride_hailing` dan feature flag `ride_hailing` (default MATI), sebelum `GetDeliveryServiceByCode`.
- `per_km` dan min-fare diinterpolasi dari rentang band memakai `position_pct` kelas dengan `big.Rat` round half up; `customer_fare = min_fare_first_4km + max(0, km-4) * per_km`.
- Gross-up `net / (1 - commission_rate)` saat `tariff_includes_app_fee=false`; quote ditolak di luar rentang band, band fixture di luar dev/test, dan policy tidak valid.
- Quote menyimpan `tariff_band_id`, `ride_pricing_policy_version`, `service_class`, `SnapshotHash`; reissue memakai snapshot tersimpan sehingga perubahan konfigurasi tidak mengubah quote lama.
- Migrasi `20261203000006` menyelaraskan band dengan kode zona nyata (`JKT-*`) dan menambah `position_pct` pada aturan kelas.
- Bukti: 8 test RH-004 PASS (termasuk immutability lintas perubahan policy 3 ke 4), seluruh `go test ./internal/service` PASS, `go build`/`go vet`/`gofmt` bersih, migrasi Up/Down/Up EXIT=0, `docker build` EXIT=0.
- Catatan `UNVERIFIED`: seluruh band motor masih fixture Zona II sebagai baseline Jakarta dan wajib diganti tarif resmi sebelum Closed Beta; band CAR belum ada sehingga quote mobil gagal tertutup; seed feature flag `ride_hailing` masih follow-up.

**Contoh fixture (hanya untuk test, bukan klaim hukum):** Zona II, motor, 10 km. Hemat (posisi 0%): `10200 + 6 * 2550 = 25500` (net). Nyaman (posisi 100%): `11200 + 6 * 2800 = 28000` (net).

### RH-013: Surge dan dynamic pricing tidak boleh melewati tarif resmi (P0)

- **Lokasi acuan:** `backend/order-service/internal/service/dynamic_pricing.go` (`defaultDynamicPricingPolicy`, `resolveDynamicPricingPolicy`), `internal/worker/surge_worker.go` (`boundedMultiplier`, `surge_max_multiplier`), migrasi `20260711000002_seed_pricing_surge_configs.sql`, `backend/admin-service/src/validators.ts`.
- **Kondisi saat ini:** kebijakan dinamis ditentukan per kode layanan dengan kebijakan default, dan `surge_max_multiplier` bernilai 2,5. Kode layanan baru `ride_hailing` otomatis memakai default tersebut, sehingga tarif motor bisa melewati batas atas `tariff_bands`.
- **Lingkup:**
  1. Kebijakan eksplisit untuk `ride_hailing`. Jangan bergantung pada default.
  2. Untuk kelas motor: surge dimatikan, atau hasil akhir di-clamp ke `max_per_km` zona. Clamp diterapkan **setelah** pengali.
  3. Untuk mobil: keputusan terpisah (batas atas rentang mobil juga berlaku). Default: clamp.
  4. Validator admin menolak konfigurasi yang bisa menghasilkan tarif di luar rentang.
  5. `pricing_recommendations` tidak boleh merekomendasikan tarif di luar rentang.
- **Acceptance criteria:**
  - [x] Test tabel: pengali surge 1,0 sampai 2,5 pada tiap kelas aktif menghasilkan tarif di dalam rentang. Bukti: `TestRideEstimate_SurgeScalesAndClampsToBand` (surge 1,0 / 1,1 / 2,5 pada band Zona II 10 km -> 25500 / 28000 / 28000, semuanya di dalam band) dan `TestDefaultDynamicPricingPolicyRideSurgeCeiling` PASS.
  - [x] Test: konfigurasi admin yang melanggar rentang ditolak. Bukti: `economicPolicyControlPlane.test.ts` di admin-service, test `rejects a protected cap above the service-specific consumer boundary` (protected cap 1,51 ditolak) dan `caps ride-hailing surge at the consumer-protection ceiling` (`applied_multiplier <= 1,5`), keduanya PASS dalam 155 suite / 764 test.
  - [x] Test regresi: perilaku surge vertikal lain tidak berubah. Bukti: `TestDefaultDynamicPricingPolicyRideSurgeCeiling` mengunci `tambal_ban`/`towing` 1,20, `food_delivery` 1,40, default 1,50/1,10; `TestValidateDynamicPricingQuoteRideUsesTriggerContextVersion` PASS; `go test ./... -count=1` order-service hijau.

**Status: COMPLETE** (bukti: `docs/task-evidence/RH-013.md`, commit `58cb3a6c`, `docker build` order-service EXIT=0, CI SHA `58cb3a6c` hijau).

- `defaultDynamicPricingPolicy` di `internal/service/dynamic_pricing.go` mendapat case eksplisit `ride_hailing` (ceiling 1,5, peak 1,10), sehingga ride tidak lagi bergantung pada default generik. `tambal_ban`/`towing` tetap 1,20, `food_delivery` tetap 1,40, dan default tetap 1,50/1,10.
- `computeRideEstimate` di `internal/service/pricing_ride.go` memanggil `evaluateDynamicPricing` untuk `ride_hailing` sebelum tarif dibentuk, lalu `rideApplySurge` mengalikan `per_km`/min-fare dan meng-clamp hasilnya ke `band.MaxPerKMIDR`/`band.MinFareFirst4KMIDRMax`. Clamp terjadi setelah pengali, sehingga pengali 2,5 pun tidak bisa melewati batas band. Pemeriksaan pertahanan berlapis (hasil di dalam band) tetap berjalan.
- `SurgeMultiplier` dan `PricingBreakdown.TriggerContext` diisi dari keputusan pricing (`policy_version`, `service_code`, `effective_multiplier`); log quote menambahkan `surge=%.4f`.
- `validateDynamicPricingQuote` sadar ride: kode layanan diambil dari `rideServiceCodeForBill` saat `ServiceCategory=ride_hailing` (karena `Model` berisi kelas kendaraan), dan versi policy dibaca dari `PricingBreakdown.TriggerContext["policy_version"]` bila ada, fallback ke `PricingRuleVersion`.
- `protectedCapForService` di `backend/admin-service/src/services/economicPolicyControlPlane.ts` mendapat case eksplisit `ride_hailing` -> 1,5; validator menolak `protected_cap_multiplier` 1,51 dan `ceiling_multiplier` 1,6, dan `buildExampleQuotes` dijaga `applied_multiplier <= 1,5`.
- Bukti: `TestRideEstimate_SurgeScalesAndClampsToBand` (surge 1,0 / 1,1 / 2,5 pada band Zona II 10 km -> 25500 / 28000 / 28000, semuanya di dalam band, `TriggerContext` terisi), `TestDefaultDynamicPricingPolicyRideSurgeCeiling`, `TestValidateDynamicPricingQuoteRideUsesTriggerContextVersion`; seluruh `go test ./internal/service` PASS; `npm test` admin-service 155 suite / 764 test PASS; `go build`/`go vet` bersih; line budget OK; `docker build` EXIT=0.
- Catatan `UNVERIFIED`: band motor masih fixture Zona II; kelas CAR belum punya band sehingga quote mobil gagal tertutup; feature flag `ride_hailing` belum di-seed; `surge_worker` masih memakai `surge_max_multiplier` global 2,5 (tidak berbahaya karena hasil ride di-clamp ke band).

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 03: RH-005

---

## Definition of Done paket

- [x] Seluruh task (RH-001, RH-002, RH-003, RH-004, RH-013) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [x] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).

**Status: COMPLETE** untuk kelima task (RH-001, RH-002, RH-003, RH-004, RH-013).

Catatan jujur untuk DoD ketiga: di mesin Windows ini `make test` berhenti di langkah `npm test` karena `make` memakai `/bin/bash` yang tidak menemukan `npm` (`/bin/bash: C:/Program Files/nodejs/npm: No such file or directory`, `make: *** [Makefile:92: test] Error 127`). Komponen yang sama dijalankan langsung dan semuanya hijau:

| Perintah pengganti | Hasil |
|---|---|
| `go test ./... -count=1` (order-service) | semua package `ok`, `ORDER_TEST_EXIT=0` |
| `go test ./... -count=1` (auth-service) | semua package `ok`, `AUTH_TEST_EXIT=0` |
| `go test ./... -count=1` (routing-service) | semua package `ok`, `ROUTING_TEST_EXIT=0` |
| `npm test -- --runInBand` (admin-service) | 155 suite / 764 test PASS |
| `make lint` | `LINT_EXIT=0`; langkah Node di Makefile memakai `npm run lint \|\| true` dan admin-service tidak punya script `lint`, jadi gate sebenarnya adalah `go vet` (bersih) plus line budget (OK) |
| `bash scripts/check-order-service-line-budget.sh` | `OK: every hand-written order-service .go file is within 650 lines.` |

`graphify update --no-description --no-label` dijalankan setelah perubahan RH-013 dan hasilnya dicatat di laporan sesi.

---

## Status PAKET 02

| TASK-ID | Status | Evidence | Commit | Ringkasan bukti |
|---|---|---|---|---|
| RH-001 | COMPLETE | `docs/task-evidence/RH-001.md` | `30c74341` | tabel tarif ber-versi + audit; 7 domain test + 5 sqlmock PASS; migrasi Up/Down/Up EXIT=0 |
| RH-002 | COMPLETE | `docs/task-evidence/RH-002.md` | `02bb1622` | katalog kendaraan + kelas layanan; 9 domain + 8 repo + 5 handler PASS; migrasi EXIT=0 |
| RH-003 | COMPLETE | `docs/task-evidence/RH-003.md` | `e9e3e93f` (+ `bab0cebc`, evidence `e08ae664`) | kategori `ride_hailing`, 7 status, state machine, migrasi `20261203000005`; 4 domain + 2 konkurensi PASS |
| RH-004 | COMPLETE | `docs/task-evidence/RH-004.md` | `2474dc8a` | 8 test quote PASS (termasuk immutability policy), migrasi `20261203000006` Up/Down/Up EXIT=0 |
| RH-013 | COMPLETE | `docs/task-evidence/RH-013.md` | `58cb3a6c` | surge 1,0/1,1/2,5 -> 25500/28000/28000 di dalam band; validator admin menolak > 1,5; regresi vertikal lain terkunci |

### Nilai `UNVERIFIED` yang masih terbuka

1. Seluruh band tarif motor masih fixture Zona II (`is_fixture=true`, `UNVERIFIED`); wajib diganti tarif resmi Kemenhub sebelum Closed Beta.
2. Band tarif mobil belum ada; quote mobil gagal tertutup.
3. Seed feature flag `ride_hailing` belum ada; gate ride MATI secara default.
4. Komisi mobil (pertanyaan 2.2) belum ditetapkan.
5. Surge `surge_worker` masih memakai `surge_max_multiplier` global 2,5; aman untuk ride karena hasil di-clamp ke band.

### Pertanyaan terbuka (bagian 2 indeks)

Pertanyaan 2.1, 2.2, 2.3, 2.4, 2.5, dan 2.11 masih memakai default dan belum diputuskan pemilik produk. Tidak ada yang menghalangi kelima task backend ini, tetapi semuanya wajib dijawab sebelum Closed Beta.
