# SKIPS.md — test yang di-skip, dan keputusannya

Dibuat 2026-12-20 saat mengaktifkan test integrasi jalur uang (GOAL: coverage jalur uang).

**Sumber data, bukan tebakan.** Daftar ini dihasilkan dari `go test -json` yang mencatat
event `Action:"skip"` dengan field `Test`, lalu setiap nama dipetakan ke berkasnya dengan
mencari `func TestX(` di `*_test.go`. Pesan alasan diambil dari `t.Skip` di dalam fungsi
yang sama. Metode yang sama dipakai gate (`scripts/ci/go-skip-count.py`).

Angka `maxSkips` per service pada manifest (`ci/coverage-thresholds.json`) berasal dari run
CI `50598009288`. Batas hanya boleh turun.

## Ringkasan

| Service | Skip 2026-12-20 | Keterangan |
|---|---:|---|
| merchant-service | 10 | semua bisa diaktifkan secara teknis; 4 masih terblokir rantai fixture |
| order-service | 7–8 | sebagian butuh merchant fixture; sebagian butuh layanan luar (ML, Redis GEO) |
| search-service | 5 | butuh `SEARCH_TEST_DSN` + data sesi |
| payment-service | 2 | butuh DSN pembayaran + fixture customer/order |
| integration-gateway | 1 | butuh `TEMBUS_POS_INTEGRATION_DATABASE_URL` + fixture merchant/order/branch |
| **total** | **25** | |

## Keputusan per berkas

### merchant-service

Fixture: `ci/seed_merchant_fixtures.sql` (UUID tetap, idempoten). Hasil ukur lokal dengan
seed + env lengkap pada 2026-12-20:

| Test | Berkas | Keputusan | Bukti |
|---|---|---|---|
| `TestMerchantAdsIntegration` | `merchant_ads_integration_test.go` | **AKTIF di CI** | PASS lokal + hijau CI `50640364822` |
| `TestMerchantFinanceStatementIntegration` | `merchant_finance_statement_integration_test.go` | **AKTIF di CI** | selisih 9 vs 8 terbukti entri `tax` informasional (`affects_balance=false`); asersi kini per tipe + saldo |
| `TestMerchantBankAccountLifecycleIntegration` | sama | **AKTIF di CI** | PASS lokal + hijau CI `50640364822` |
| `TestMerchantFinanceDiscrepancyQueueIntegration` | sama | **AKTIF di CI** | PASS lokal + hijau CI `50640364822` |
| `TestMerchantFinanceStatementAppendOnlyIntegration` | sama | **AKTIF di CI** | PASS lokal + hijau CI `50640364822` |
| `TestMerchantFinanceMarketCurrencyBoundaryIntegration` | sama | **AKTIF di CI** | PASS lokal + hijau CI `50640364822` |
| `TestMerchantBranchScopedReportsIntegration` | sama | **AKTIF di CI** | PASS lokal + hijau CI `50640364822` |
| `TestMerchantQualityScoreIntegration` | `merchant_quality_integration_test.go` | **AKTIF di CI** | asersi tautologis diganti agregat berbobot; test membuat menu item sendiri |
| `TestMerchantEnforcementIntegration` | `merchant_enforcement_integration_test.go` | **AKTIF di CI** | order fixture dibuat lewat urutan yang dituntut `enforce_order_leg_lifecycle`: status terminal dulu, `order_legs` leg 1, baru status hidup. Simulasi "order selesai" juga pindah status ke `completed` sebelum leg dihapus, karena trigger menolak menghapus leg saat order masih aktif. Hijau CI `50651038880` |
| `TestMerchantLifecycleReleaseGateIntegration` | `merchant_lifecycle_release_gate_integration_test.go` | **AKTIF di CI** | rantai aktivasi ditambahkan ke seed (`merchant_legal_profiles` + `merchant_market_verification_requirements` + `merchant_documents` + transisi lewat `transition_merchant_onboarding`); branch fixture jadi `MAIN`; hijau CI `50648044017` |

Sisa skip merchant-service karena itu **0**: kesepuluh test integrasinya berjalan di CI.
`maxSkips` diturunkan 9 → 2 dari run `50640364822`, 2 → 1 dari run `50648044017`
(SHA `e356d1a4`), lalu 1 → **0** dari run `50651038880` (SHA `fec39993`) setelah
enforcement ikut aktif. Batas itu sekarang berarti "tidak boleh ada test merchant yang
di-skip lagi"; menambahkan skip baru akan memerahkan gate.

Angka 79.49% pada grup `enforcement` (dari 38.46%) berasal dari seluruh alur enforcement
yang akhirnya benar-benar dieksekusi: keempat scope (merchant/branch/item/ads), penundaan
aksi ke `pending_safe_completion` selama order aktif, penolakan menonaktifkan branch saat
order berjalan, aktivasi setelah order selesai, serta invariant appeal unik.

`TestMerchantQualityScoreIntegration` dulu dinyatakan "tetap skip karena skor hanya
berasal dari rating bintang". Itu **kesimpulan yang salah dari asersi yang salah**:
fixture memang belum punya bukti (`total_orders: 0`, `rating_count: 0`) sehingga semua
komponen 100, dan asersi lama (`score == customer_review`) adalah tautologi yang selalu
gagal tanpa membedakan "skor hanya rating" dari "agregat berbobot". Skor sebenarnya
dihitung sebagai jumlah berbobot enam komponen oleh `merchant_quality_calculate`;
asersi kini memeriksa `score == Σ(komponen × bobot)` dan tiga mutasi pada fungsi DB
terbukti membunuhnya.

### order-service

| Test | Berkas | Keputusan | Alasan |
|---|---|---|---|
| `TestETADispatchModelAgainstLiveGateway` | `infrastructure/mlclient/dispatch_model_test.go` | tetap skip | butuh `ML_INTEGRATION_URL`, layanan ML hidup di luar CI |
| `TestTrackingLiveIndexRoundTripAgainstRealServices` | `repository/tracking_live_index_integration_test.go` | tetap skip | butuh Redis dengan dukungan GEO (`GEO >= 3.2`) dan fixture courier |
| `TestFoodRepositoryReadsCanonicalOperatingState` | `repository/merchant_operating_state_integration_test.go` | tetap skip | butuh `TEMBUS_OPERATING_STATE_TEST_MERCHANT_ID` yang lolos syarat discovery |
| `TestMerchantAdsBoundaryIntegration` | `repository/merchant_ads_boundary_integration_test.go` | tetap skip | butuh env ads/merchant tersendiri yang belum diekspor untuk order-service |
| `TestMerchantBranchCheckoutBoundaryIntegration` | `repository/merchant_enforcement_integration_test.go` | **AKTIF di CI** | memakai `TEMBUS_MERCHANT_ENFORCEMENT_*`, yang kini diekspor untuk iterasi order-service juga (bukan hanya merchant-service). Bukti: PASS lokal dengan env, dan suite order-service hijau di DB bersih dari migrasi+seed |
| `TestMerchantDiscoveryCheckoutReleaseGateIntegration` | `repository/merchant_discovery_checkout_release_gate_integration_test.go` | tetap skip | butuh fixture discovery yang belum ada di seed CI |
| `TestMerchantQualityDiscoveryEligibilityIntegration` | `repository/merchant_quality_discovery_integration_test.go` | tetap skip | butuh fixture quality-score di side order-service, belum di-seed |

### search-service

| Test | Berkas | Keputusan | Alasan |
|---|---|---|---|
| `TestHybrid*` (4 test) | `repository/retrieval_test.go` | tetap skip | butuh `SEARCH_TEST_DSN` dan korpus data retrieval; bukan jalur uang |
| `TestPersonalizationIsScopedToTheRequestingUser` | sama | tetap skip | idem |
| `TestExplicitFavoriteMerchantFeedsPersonalization` | sama | tetap skip | idem |

### payment-service

| Test | Berkas | Keputusan | Alasan |
|---|---|---|---|
| `TestCompensationGuardAgainstStagingPostgres` | `repository/compensation_guard_integration_test.go` | tetap skip sementara | butuh `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`; dengan DSN terisi test ini GAGAL lokal (butuh fixture tambahan) — jangan diaktifkan sebelum diperbaiki |
| `TestPaymentIntentAndRefundIdempotencyAgainstStagingSchema` | `repository/postgres_payment_intent_repository_integration_test.go` | tetap skip sementara | butuh fixture customer/order staging |

### integration-gateway

| Test | Berkas | Keputusan | Alasan |
|---|---|---|---|
| `TestPOSRepositoryDeliveryLifecycleIntegration` | `repository/postgres_pos_repository_integration_test.go` | tetap skip sementara | butuh `TEMBUS_POS_INTEGRATION_DATABASE_URL` + fixture merchant/order/branch |

## Temuan saat mengerjakan ini

1. **Penghitung skip saja menyesatkan.** Mengukur hanya `Action:"skip"` membuat 16 test yang
   GAGAL tampak seperti "skip berkurang". Ketiga status (pass/fail/skip) harus dibaca
   bersamaan sebelum menyimpulkan sebuah test "diaktifkan".
2. **Trigger `guard_merchant_onboarding_state` menurunkan `verification_status` dari
   `onboarding_status`**, dan `market_code` di-upper-kan (`id` → `ID`). Seed yang menulis
   `verification_status='approved'` langsung akan diabaikan. Aktivasi merchant harus lewat
   `transition_merchant_onboarding`.
3. **`enforce_order_leg_lifecycle` membandingkan status huruf kecil.** `'DELIVERED'` tidak
   dikenali sebagai status final, sehingga seed gagal dengan "has no execution leg".
4. **`merchant_statement_entries` append-only**: `ON CONFLICT DO UPDATE` ditolak trigger dan
   membatalkan seluruh transaksi seed. Hanya `DO NOTHING` yang sah.
5. **`ON CONFLICT DO UPDATE` hanya memperbarui kolom yang disebut.** `merchant_id` absen dari
   daftar SET, sehingga muat ulang seed tidak pernah mengisinya — test branch gagal dengan
   "sql: no rows in result set" padahal seed "berhasil".
