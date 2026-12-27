# PRODUCTION READINESS MATRIX — LANCAR

Status: **FASE 0, pengukuran pertama.** Kolom yang belum diperiksa ditulis `NOT_CHECKED`,
bukan dikosongkan dan bukan diberi tanda aman. Matriks ini adalah alat kerja, bukan sertifikat.

**Tanggal pengukuran:** 2026-12-26
**Branch:** `staging` (HEAD `96c0f2bb`)
**Sumber angka:** `scripts/authz-route-inventory.sh` (heuristik, lihat peringatan di bawah),
hitungan panggilan klien, dan pembacaan spec yang ada di repo.

---

## Peringatan tentang angka rute

`scripts/authz-route-inventory.sh` menyatakan dirinya heuristik dan mencatat bahwa deteksi
ad-hoc sebelumnya **tiga kali** salah: guard dicocokkan pada baris yang sama padahal pembungkusnya
multi-baris, kosakata guard tidak lengkap, dan guard yang terpasang beberapa baris di bawah
dilaporkan "tanpa gate". Artinya kolom **GATED = 0 tidak otomatis berarti tanpa autentikasi** —
ia berarti skrip tidak menemukan pola guard yang dikenalnya. Setiap baris GATED 0 yang mengenai
uang, identitas, atau keselamatan wajib diverifikasi tangan sebelum dilaporkan sebagai celah.

---

## Rute dan gerbang (heuristik, perlu verifikasi)

| Service | Rute | Terdeteksi ber-gate | Catatan |
|---|---|---|---|
| order-service | 184 | 166 | 18 sisanya perlu diperiksa tangan; banyak yang memang rute publik (tracking, katalog) |
| merchant-service | 85 | **0** | **Prioritas verifikasi**: 85 rute dengan nol pola guard dikenali. Kemungkinan besar pola guard-nya berbeda, tetapi ini juga bentuk persis dari temuan palsu yang dulu terjadi |
| auth-service | 50 | 16 | sisanya endpoint publik (OTP, login) yang wajar |
| payment-service | 31 | 11 | rute internal memakai `RequireInternalAPIKey` di dalam handler |
| integration-gateway | 20 | 16 | |
| ads-service | 19 | 0 | perlu verifikasi |
| search-service | 11 | 0 | kandidat publik, perlu verifikasi |
| notification-service | 5 | 0 | perlu verifikasi |
| developer-platform-service | 4 | 0 | memakai kuota per klien, bukan pola guard yang dikenali skrip |
| support-ai-service | 3 | 0 | perlu verifikasi |
| routing-service | 2 | 0 | perlu verifikasi |

**Tindakan Fase 2:** verifikasi tangan pada `merchant-service`, `ads-service`, `notification-service`,
`support-ai-service`, `routing-service` sebelum menyimpulkan ada atau tidaknya authz.

### Hasil verifikasi tangan `merchant-service` — BUKAN celah (koreksi)

Ronde ini saya menelusuri dugaan "85 rute merchant tanpa auth" sampai ujung, dan **dugaan itu
salah**. Yang ditemukan saat membacanya berurutan:

1. Seluruh 85 rute dibungkus `withAudit` → `BaseChainWithAudit`
   (`backend/merchant-service/internal/middleware/base_middleware.go:268-270`), yang hanya memasang
   `CorrelationID`, `RequestLogger`, `MutationAudit`, dan `Recovery`. Benar: **tidak ada auth di
   rantai itu.**
2. `parseUserID` (`backend/merchant-service/internal/handler/merchant_handler.go:40-61`) hanya
   memeriksa `X-User-ID` ada dan berformat UUID — tidak memverifikasi token apa pun.
3. Tetapi `api-gateway` **menghapus** header identitas dari klien (`stripInternalIdentityHeaders`,
   `backend/api-gateway/src/index.ts:539`) sebelum autentikasi, lalu mengisinya kembali hanya
   setelah JWT terverifikasi dengan algorithm pinning. Ini sudah tercatat dan diverifikasi di
   `docs/bug-sweep/AUTHZ-SWEEP.md` §"Temuan 2".

Jadi modelnya adalah **kepercayaan header internal**: service downstream percaya `X-User-ID`
karena header itu tidak bisa datang dari luar. Itu sah selama service tidak terjangkau langsung.

**Sisa risiko yang tetap terbuka, dan tidak saya klaim aman:** `AUTHZ-SWEEP.md:123-126` sendiri
mencatat bahwa topologi jaringan tempat klaim itu berlaku **belum diverifikasi dari konfigurasi
deploy** (statusnya `UNVERIFIED`), dan grep di ronde ini mengonfirmasi `merchant-service` **tidak**
memverifikasi tanda tangan internal — berbeda dari `ads-service` (`internal/auth/gateway.go:79`)
dan `search-service` (`internal/auth/gateway.go:53`) yang memakai `X-Internal-Auth-TS` + HMAC.
Selisih antar-service inilah pekerjaan Fase 2, bukan "85 rute tanpa auth".

---

## Kontrak API (OpenAPI)

| Service | Spec | Keadaan |
|---|---|---|
| auth-service | `backend/auth-service/internal/handler/docs/swagger.yaml` | ADA (dibangkitkan dari anotasi) |
| order-service | `backend/order-service/internal/handler/docs/swagger.yaml` | ADA (dibangkitkan) |
| developer-platform-service | `docs/developer/openapi.yaml` | ADA (ditulis tangan) |
| ride (order-service) | `docs/ride-hailing/openapi.yaml` | ADA (ditulis tangan) |
| payment-service | `docs/api/payment-service.openapi.json` | **ADA** (dibangkitkan dari registrasi rute; gerbang `internal/contract/openapi_contract_test.go`) |
| merchant-service | — | **BELUM** |
| integration-gateway | — | **BELUM** |
| routing, notification, search, ads, support-ai, datalake | — | **BELUM** |
| admin-service (TypeScript) | `docs/api/admin-service.openapi.json` | **ADA** (dibangkitkan dari router; gerbang `src/apiContract.test.ts`) — *koreksi: sebelumnya tabel ini menulis BELUM, itu salah* |
| api-gateway (TypeScript) | — | **BELUM** |

Gerbang yang membandingkan handler dengan spec: **ADA untuk dua service** —
`admin-service` (`apiContract.test.ts`, dua arah terhadap router yang benar-benar dipasang) dan
`payment-service` (`openapi_contract_test.go`, dua arah terhadap registrasi rute; terbukti menangkap
drift lewat uji mutasi). Tiga service lain (`auth`, `order`, `developer`, ride) punya spec tetapi
**belum** punya gerbang yang setara — spec-nya bisa menyimpang tanpa ada yang tahu.

Batas cakupan gerbang `payment-service` yang harus dibaca sebelum menganggapnya selesai: ia mengunci
**himpunan path** (31 path). Metode ditandai per operasi lewat `x-method-source` — 8 operasi
`handler-guard`, 23 `unverified`. Memperluas gerbang ke metode adalah pekerjaan terpisah.

---

## Permukaan klien (jumlah deklarasi panggilan, bukan jumlah rute unik)

| Klien | Panggilan/endpoint | Catatan |
|---|---|---|
| `frontend/` (customer web) | 12 pemanggilan | jauh lebih sedikit dari permukaan backend — kemungkinan besar banyak fitur hanya ada di Android |
| `admin-dashboard/` | 44 pemanggilan | |
| `merchant-web/` | 40 pemanggilan (39 berkas) | **dikoreksi**: pengukuran pertama saya melaporkan 2 karena pola `fetch(|axios.get(` tidak menangkap instance axios terpusat di `src/lib/api.ts:13`. Pola yang benar (`api.(get|post|put|patch|delete)`) memberi 40 |
| `landing-page/` | 6 pemanggilan | statis, wajar |
| `android-app/` (kurir) | 88 deklarasi Retrofit | |
| `android-app-customer/` | 135 deklarasi Retrofit | klien terbesar |
| `android-app-merchant/` | 77 deklarasi Retrofit | |

Perbedaan skala ini (Android customer 135 vs customer web 12) berarti **paritas web dan Android
bukan hal yang diasumsikan tercapai** — perlu dibandingkan per fitur sebelum menyimpulkan.

**Catatan metodologi yang harus dibaca sebelum memakai angka mana pun di atas:** dua dari empat
"temuan mencurigakan" pada pengukuran pertama ternyata **kesalahan pola ukur saya sendiri**, bukan
keadaan repo — merchant-service "tanpa auth" (lihat koreksi di bawah) dan merchant-web "hanya 2
panggilan". Angka di tabel ini bergantung pada pola pencarian; memperlakukannya sebagai kebenaran
final tanpa membaca polanya adalah cara paling cepat menghasilkan temuan palsu.

---

## Matriks fitur (status per permukaan)

Kolom: B=backend, O=OpenAPI, CW=customer web, AD=admin dashboard, MW=merchant web,
AK=Android kurir, AC=Android customer, AM=Android merchant.
`NC` = NOT_CHECKED pada pengukuran ini.

| Fitur | B | O | CW | AD | MW | AK | AC | AM | Prioritas |
|---|---|---|---|---|---|---|---|---|---|
| Auth & OTP | ADA (`auth-service`) | ADA | ADA (pengiriman OTP customer diperbaiki 2026-12-26, penyimpanan OTP kini hash HMAC — `BUG-OTP-DELIVERY.md`, `BUG-OTP-STORAGE.md`) | NC | NC | NC | NC | ADA (penguncian per-identifier & per-IP terbukti lewat test 2026-12-27) | **P0** |
| Onboarding & KYC kurir | ADA (`auth-service`: `POST /api/v1/couriers/verify-ktp` → `VerifyCourierKTP`, Verihubs + face match, tolak NIK ganda, 7 test identitas; **antrean review** `GET/POST /admin/courier-identity/reviews*` di `admin-service`, 9 test — `BUG-COURIER-IDENTITY-QUEUE.md`) | ADA (tiga rute antrean masuk kontrak `admin-service`: 582 path / 693 operasi) | NC | ADA (`admin-dashboard/src/pages/CourierIdentityReview.tsx` — daftar, detail dokumen, setujui/tolak dengan konfirmasi, 409 ditangani; `tsc` + ESLint bersih, 2026-12-27) | — | NC (`identity_review_required` dibaca `Models.kt:1573`; layar belum diperiksa) | — | — | **P0** |
| Dispatch | ADA (`order-service`) | ADA | NC | NC | — | NC | NC | — | **P0** |
| Tracking | ADA (`order-service`) | ADA | NC | NC | — | NC | NC | NC | **P0** |
| Pembayaran & dompet | ADA (`payment-service`) | ADA (**2026-12-27 VERIFIED, dua gerbang**: `docs/api/payment-service.openapi.json` **31 path / 34 operasi**; rute hidup di `cmd/api/main.go` **30**, nol yatim dua arah. Gerbang path `openapi_contract_test.go` + gerbang metode `openapi_method_guard_test.go` yang membaca `x-method-source: handler-guard` lalu memverifikasi guard di sumber handler — **29 operasi** ter-guard, **29 PASS / 0 FAIL**, `go test ./internal/contract/` exit 0. *Koreksi: angka lama "8/31 terverifikasi" usang — pengukuran ulang, dan gerbang path memang tidak mengklaim metode; batas itu dinyatakan sendiri di `openapi_contract_test.go:25-29`*) | NC | NC | NC | NC | NC | NC | **P0** |
| Refund & settlement | ADA (`payment-service`, `order-service`) | ADA (sama; `order-service` punya `swagger.yaml` sendiri) | — | NC | NC | — | — | — | **P0** |
| Notifikasi | ADA (`notification-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | P1 |
| SOS & keselamatan | ADA (`order-service`, 5 rute `phase_routes.go:302-306`) | **BELUM** | NC | NC | — | NC | NC | ADA (**2026-12-27 VERIFIED**: kelima rute BER-gate `RequireRoles("courier")` di dalam `RequireIdempotencyKey`; keanggotaan penolong + korban diperiksa. Test PASS: `TestSosGuardRejectsNonCourierRoles` menolak customer/merchant/admin/super_admin/tanpa-role, `TestSosRoutesAreRoleGuarded`, `TestSosCourierRoleListMatchesRoutes`. *Koreksi: catatan lama "RequireRoles belum dipasang" sudah usang*) | **P0** |
| Dukungan | ADA (`support-ai-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | P1 |
| Admin keuangan | ADA (`admin-service`, ratusan rute `/admin/finance/*` di `admin.routes.ts`) | **BELUM** (582 path kontrak; rute finance belum tercakup terverifikasi) | — | ADA (`admin-dashboard` halaman finance; keadaan layar belum diperiksa) | — | — | — | ADA (**2026-12-27 VERIFIED**: **tiga belas** rute mutasi uang dulu hanya bergantung pada gate prefix tujuh peran sehingga `cs_agent`/`zone_manager` bisa menyetujui pencairan, memverifikasi rekening merchant, membuat voucher diskon, atau mengubah insentif kurir — kini ber-`requireRole`. Tiga sapuan: 4 + 4 (tiap rute mutasi permukaan finance) + 5 (kosakata insentif/denda/voucher). Meja sengketa sengaja tetap terbuka, `resolve` tetap ber-gate kas + TOTP. 25 test PASS `financeRouteAuthz.test.ts` termasuk penjaga agar rute uang baru tidak lolos. *Uji perilaku 403 terhadap DB: NOT_RUN; sisa di luar kedua kosakata: UNKNOWN* — `BUG-FINANCE-AUTHZ-SCOPE-001.md`) | **P0** |
| Iklan | ADA (`ads-service`) | **BELUM** | NC | NC | NC | — | NC | NC | P2 |
| Pencarian | ADA (`search-service`) | **BELUM** | NC | NC | NC | — | NC | NC | P2 |
| Developer platform | ADA | ADA | — | — | — | — | — | — | P2 |

### Idempotensi jalur uang — keadaan terukur (2026-12-26)

Kolom idempotensi tidak ada di tabel di atas, jadi buktinya ditaruh di sini supaya tidak
hilang. Semua baris merujuk `backend/payment-service/internal/service/wallet_service.go`.

| Fungsi | Referensi wajib | Kunci ledger diturunkan | Dalam transaksi | Catatan |
|---|---|---|---|---|
| `Deposit` (:282) | ya (:284-286) | `LEDGER-DEP-` (:341) | ya (:308) | sudah benar sejak awal |
| `Withdraw` (:407) | ya | ya | ya | sudah benar sejak awal |
| `DeductFakeSosPenalty` (:785) | ya | ya | ya | **dikoreksi 2026-12-27** — dulu "sudah benar sejak awal" ternyata salah: pemeriksaan idempotensi buta dompet sehingga penalti terlewat bila referensi insiden sama sudah ada di dompet penolong |
| `CreditSosHelperReward` (:874) | ya | ya | ya | **celah ditutup 2026-12-27** — bentuk cacat yang sama; hadiah penolong tidak pernah dibayar bila penalti korban untuk insiden itu sudah tercatat lebih dulu |
| `ProcessTip` (:946) | ya | ya | ya | sudah benar sejak awal |
| `Refund` (:709) | **ya — baru** | `LEDGER-REFUND-` (:751) | ya (:720) | **celah ditutup 2026-12-26**; penjaga jumlah `amount > 0` juga baru |
| `DeductFromHold` (:1071) | **ya — baru** | ya | ya (:1084) | **celah ditutup 2026-12-26** |

Bukti: `docs/bug-sweep/BUG-MONEY-IDEMPOTENCY.md`. Test:
`internal/service/wallet_money_reference_test.go` (3 test, gagal sebelum perbaikan karena
`Refund` tanpa referensi masuk `WithTx` dan panic, hijau sesudahnya). Seluruh suite
`payment-service` 8 paket `ok`.

**Metode HTTP pada endpoint dompet ditegakkan (2026-12-27).** Rute `payment-service` didaftarkan lewat
`mux.HandleFunc` (`cmd/api/main.go:189-222`) yang menerima metode apa pun, dan `BaseChain`
(`base_middleware.go:200-202`) tidak memeriksanya — `MutationAuditMiddleware` hanya memakai `r.Method`
untuk memutuskan penulisan audit. Akibatnya `GET /api/v1/wallet/topup` masuk sampai ke logika uang
(status 400/401, bukan 405), dibuktikan test merah lebih dulu. Sekarang `middleware.RequireMethod`
dipasang pada lima rute dompet **dan** `requireMethod` dijaga di dalam `TopUp`, `Deposit`, `Refund`,
`Withdraw`, karena handler juga dipanggil langsung dari test dan jalur internal. Bukti:
`docs/bug-sweep/BUG-PAYMENT-METHOD-NOT-ENFORCED.md` — 4 subtest merah → hijau, kontrol `POST` tidak
ikut ditolak, `go test ./...` payment-service 8 paket ok, `go vet` exit 0.

**Idempotency jalur uang `admin-service` (2026-12-27).** Tujuh belas rute sudah memakai
`requireIdempotencyKey`, tetapi **23 operasi yang memindahkan uang** belum. Penjaga status terminal di
handler menutup sebagian kasus (409 untuk payout yang sudah `paid`), tetapi tidak semuanya: instruksi
kirim ke provider eksternal bukan konflik status di database.

Yang ditutup, dan akibat bila terkirim dua kali:

| Rute | Akibat replay |
|---|---|
| `POST /admin/finance/payout-requests/:id/review-action` | pencairan disetujui dua kali |
| `POST /admin/finance/payouts/batch-release` | dana gelombang sama keluar dua kali |
| `POST /admin/finance/payouts/dispatch-approved` | instruksi kirim ke provider terkirim ulang |
| `POST /admin/finance/payouts/reconcile` | rekonsiliasi ganda |
| `POST /admin/finance/emergency-fund/top-up` | dana darurat ditambah dua kali |
| `POST /admin/finance/customer-fee-credits` | kredit biaya pelanggan ganda |
| `PATCH /admin/disputes/:id/resolve` | hasil uang sengketa diputuskan dua kali |
| `POST /admin/promos/:id/approve` | anggaran promo disetujui dua kali |
| `POST /admin/aggregator-finance/invoices/:id/reconcile` | saldo mitra dikreditkan dua kali |

Satu scope unik per rute. Yang **sengaja tidak** diberi key: config CRUD yang diganti utuh per
identitas sumber daya (chart-of-accounts, tax-rules, disbursement-channels, policies) dan endpoint
simulasi baca-saja — memaksakan key di sana akan mengajari orang mematikan gerbang ini. Pengecualiannya
ditulis bernama di test, dan ada penjaga yang menggagalkan rute uang baru yang belum diputuskan.

Bukti: `src/financeMoneyIdempotency.test.ts` (5 test, merah lebih dulu dengan nama rute terutip),
52 test `financeMoneyIdempotency` + `financeRouteAuthz` PASS, `tsc --noEmit` exit 0, suite
`admin-service` 904 PASS / 3 skipped (168 dari 169 suite). Regresi kontrak muncul dan ditutup di ronde
yang sama dengan `npm run openapi:generate` (582 path, 693 operasi). Rincian dan risiko yang harus
diputuskan pemilik: `docs/agent/review-queue/2026-12-27-finance-idempotency.md`.

*Batas: middleware itu fail-open tanpa header (`REQUIRE_IDEMPOTENCY_KEYS`), sehingga replay baru
benar-benar dicegah setelah klien mengirim `X-Idempotency-Key`; `admin-dashboard` halaman payout
belum terbukti mengirimnya. Uji replay terhadap Postgres: `NOT_RUN`.*

**Authz `payment-service` — keadaan terukur (2026-12-27).** Dari **30 rute hidup** di
`cmd/api/main.go`: **3** internal ditegakkan `RequireInternalAPIKey` dengan `INTERNAL_PAYMENT_API_KEY`
(`bnpl/…/disbursements`, `…/payments`, `…/overdue`; `main.go:208-210`, guard di `bnpl_handler.go:340`),
**1** sengaja publik (`/health`, `main.go:231`), dan **26** sisanya tidak memverifikasi identitas sendiri —
mereka membaca `X-User-ID` yang dipasang gateway (`wallet_handler.go:41-49`).

Batas kepercayaan itu diuji, bukan diasumsikan:

- `docker-compose.prod.yml` **tidak** mempublikasikan port `payment-service` (tidak ada `ports:` di blok
  layanan; kontrol positif: 10 `ports:` ada pada layanan lain di berkas yang sama, jadi ekstraksi terbukti
  mampu menemukannya) — layanan hanya terjangkau jaringan privat.
- gateway menandatangani identitas dengan HMAC (`api-gateway/src/internalAuth.ts:4-15,26-33`) dan memasang
  middleware auth **sebelum** limiter supaya `x-user-id` berasal dari token terverifikasi, bukan header
  kiriman klien (`api-gateway/src/index.ts:604-609`).
- `main.go:105` mewajibkan `INTERNAL_PAYMENT_API_KEY` minimal 32 karakter (gagal tertutup saat boot).

*Batas yang dinyatakan sendiri: `payment-service` **tidak** memverifikasi tanda tangan HMAC itu sendiri —
  ia mempercayai jaringan. Jadi bila port `8084` suatu saat dipublikasikan atau dijangkau dari host,
  header `X-User-ID` bisa dipalsukan. Pertahanannya konfigurasi jaringan, bukan kode layanan. Uji
  end-to-end dengan gateway nyata: `NOT_RUN`.*

**Idempotency `payment-service` — cakupan terukur (2026-12-27).** Sepuluh fungsi uang di
`internal/service/wallet_service.go` diperiksa satu per satu (idempotency + transaksi + penulisan ledger
dibaca dari badan fungsinya, bukan dari namanya):

| Fungsi | Baris | Idempotent | Transaksi | Ledger |
|---|---|---|---|---|
| `CreateTopUp` | :126 | ya | — | — | hanya membuat sesi bayar; uang belum berpindah |
| `Deposit` | :293 | ya | ya | ya |
| `Withdraw` | :418 | ya | ya | ya |
| `Refund` | :720 | ya | ya | ya |
| `DeductFakeSosPenalty` | :796 | ya | ya | ya |
| `CreditSosHelperReward` | :892 | ya | ya | ya |
| `ProcessTip` | :984 | ya | ya | ya |
| `DeductFromHold` | :1118 | ya | ya | ya |
| `AutoRefillHold` | :1206 | ya | ya | ya |
| `RefundTip` | :1478 | ya | ya | ya |

`SetHoldMinimum` (:1260) **tidak** ber-idempotency dan tidak menulis ledger — memang bukan operasi uang,
ia mengubah batas. Itu dinyatakan di sini supaya ketiadaannya tidak terbaca sebagai celah.

**10 dari 10 operasi pemindah-uang idempotent, transaksional, dan menulis ledger.** Test penjaga:
`internal/service/wallet_money_reference_test.go`, `deposit_idempotency_test.go`,
`sos_idempotency_test.go`, `withdraw_security_test.go`.

*Batas: sifat ini dibuktikan dari kode dan unit test; uji konkurensi multi-baris terhadap Postgres nyata
(§15.4: replay idempoten tidak mengubah apa pun) sebagian sudah ada di paket `repository` dan sisanya
`NOT_RUN`.*

**Idempotency refund `order-service` — keadaan terukur (2026-12-27).** Jalur refund jauh lebih matang
dari dugaan awal, tetapi buktinya berlapis dan hanya lapis pertama yang berjalan di sini.

Lapis 1 (**VERIFIED**): `go test ./internal/service/ ./internal/domain/ -run Refund` → **20 PASS, 0 FAIL**,
termasuk `TestProcessPendingRefundsConcurrentProcessorsCreditExactlyOnce`,
`TestProcessPendingRefundsIsIdempotentAcrossRuns` (dua run berturut tidak menambah kredit), dan
`TestTipService_RefundTipByOrder_Idempotent`. Ada juga mesin status refund
(`domain/finance_invariants.go:55 ValidateRefundTransition`) dan klaim baris
(`repository/refund_repo.go:115 ClaimPendingRefunds`).

Lapis 2 (**NOT_RUN**) — dan inilah yang menentukan, karena berkas test-nya sendiri menyatakan bahwa
test unit dengan mock **tidak akan menangkap** hilangnya `FOR UPDATE SKIP LOCKED`
(`repository/refund_claim_integration_test.go:18-20`). Kedua test integrasi itu
(`TestClaimPendingRefundsTakesEachRowOnce`, `TestRequeueRefundReturnsProcessingToPendingOnly`)
**SKIP** karena `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL` kosong.

Percobaan menjalankannya di sini gagal karena lingkungannya, bukan karena kode: container database
`tembus-db` tidak merespons — `pg_isready` lewat socket melaporkan
`/var/run/postgresql:5432 - no response`, dan setiap jalur TCP (host `127.0.0.1` maupun `psql -h`) serta
bahkan `psql --version` di dalam container menggantung. `docker ps`, `docker version`, dan
`docker exec … sh -c 'echo ok'` pada container yang sama justru berhasil, jadi yang rusak adalah proses
Postgres-nya, bukan Docker atau container.

Perintah untuk pemilik (DB uji terpisah, **jangan** pakai DB dev bersama — fixture menyisipkan baris
`refunds` berstatus `pending` dan worker `tembus-order` bisa memprosesnya):

```
docker run --rm -d --name tembus-refund-test -p 55432:5432 \
  -e POSTGRES_PASSWORD=1234 -e POSTGRES_DB=tembus postgis/postgis:15-3.4-alpine
# terapkan skema order-service ke DB itu, lalu:
TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL="postgres://postgres:1234@127.0.0.1:55432/tembus?sslmode=disable" \
  go test ./internal/repository/ -run 'TestClaimPendingRefunds|TestRequeueRefund' -v -count=1
```

**Gerbang kontrak kini juga mengunci metode (2026-12-27).** Sebelumnya
`internal/contract/openapi_contract_test.go` hanya membandingkan himpunan **path**, sehingga penanda
`x-method-source` di kontrak bisa menyimpang dari handler tanpa memerahkan CI — metode hanya dipercaya.
Itu bukan hipotetis: `bnpl/loans/{id}` sempat tercatat POST padahal `GetLoan` pembacaan, dan `balance`
juga tercatat POST sebelum guard-nya dipindah ke handler. Gerbang baru
`internal/contract/openapi_method_guard_test.go` membaca setiap operasi berpenanda `handler-guard`,
mengambil nama handler dari `description`, lalu memastikan guard untuk metode tercatat benar-benar ada di
body handler (`r.Method !=`, `r.Method ==`, atau `requireMethod(...)`). Bukti:
`docs/bug-sweep/BUG-OPENAPI-METHOD-GATE-PATH-ONLY.md` — hijau dengan **28 operasi terverifikasi, 3 tidak
diklaim**, dan mutan yang membalik satu metode kontrak gagal dengan
`spec records method "post" for /api/v1/bnpl/loans/{id} but GetLoan guards [helper:Get]`.

**Yang belum ditutup dan tidak diklaim:** gerbang metode memverifikasi keberadaan guard, bukan perilaku
405 di runtime (itu dibuktikan test handler terpisah); `wallet_handler.go` 656 baris (di atas 650, tetapi
gerbang line budget hanya mencakup `backend/order-service`). Metode terverifikasi **28 dari 31** — tiga
sisa (`/health`, `/swagger/`, `/webhooks/{provider}`) adalah rute infrastruktur, dan tidak ada klaim
ketiganya terverifikasi.

**Endpoint dompet internal ikut ditutup (2026-12-27).** Tujuh endpoint pemindah uang (`hold-autorefill`,
`hold-deduct`, `hold-minimum`, `sos-penalty`, `sos-reward`, `tip`, `tip/refund`) menerima `GET` dengan
status 401 — artinya salah metode lolos sampai batas autentikasi internal baru ditolak. Semuanya kini
dijaga POST, dan `GetBalance` dijaga GET (kontrak sebelumnya mencatatnya POST karena generator hanya
membaca body handler). Batasan uji dicatat jujur: asersi "GET lolos pada `GetBalance`" dibuang karena
panic dengan service `nil`, jadi yang diuji hanya penolakan metode salah.

**BNPL ikut ditutup, dan akar masalahnya ada di generator (2026-12-27).** Test merah menunjukkan `GET`
diterima 400 pada keenam endpoint mutasi BNPL dan `POST` diterima pada `GetLoan`. Ketujuh handler kini
dijaga; `GetLoan` memakai GET karena murni pembacaan — arahnya diverifikasi dari isi handler, test yang
sudah ada (`bnpl_handler_test.go:66,81`), dan `PARITY-2026-005.md:221`. Penyebab kontrak mencatat POST
adalah `scripts/api/generate_payment_openapi.py:106-119` yang menyimpulkan metode dari guard di body
handler dan jatuh ke `post`/`unverified` bila tidak ada. Sumbernya diperbaiki (guard di handler + pola
`requireMethod(w, r, http.MethodX)` dikenali generator), lalu kontrak diregenerasi: **metode terverifikasi
8 → 20 dari 31**, seluruh rute BNPL `handler-guard`, `GET /api/v1/bnpl/loans/{id}` benar.

**Idempotensi SOS dikoreksi 2026-12-27** (`docs/bug-sweep/BUG-SOS-CROSS-WALLET-REFERENCE.md`).
Penalti korban dan hadiah penolong memakai `reference_id` insiden yang **sama** pada dompet
berbeda, sedangkan `GetTransactionByReferenceID` mencari hanya dengan `reference_id` tanpa
scope wallet. Akibatnya hadiah penolong menemukan baris milik korban, menyimpulkan "sudah
dibayar", lalu berhenti **tanpa galat dan tanpa log** — penolong tidak pernah menerima
uangnya. Dua test merah lebih dulu
(`hadiah dilewati karena baris milik wallet lain: saldo digerakkan 0 kali, want 1`, dan
cerminnya untuk penalti); kini pemeriksaan dilakukan di dalam transaksi dan membandingkan
`WalletID`, delapan test `TestSos*` hijau, suite `payment-service` 8 paket hijau.

**Yang belum ditutup dan tidak diklaim:** fungsi ber-scope `GetTransactionByReferenceIDScoped`
sudah ada dan teruji, dan **sembilan jalur uang sudah memakainya** — empat titik SOS (pre-check dan
replay setelah `23505` pada penalti maupun hadiah) plus `CreateTopUp` plus `depositReplay` plus
`ProcessTip`, `RefundTip`, dan `DeductFromHold` — `docs/bug-sweep/BUG-WALLET-TX-LOOKUP-SCOPE.md`.
**Dua pemanggil `wallet_service.go` belum dipindah** (`HandleTopUpCallback`,
`HandleDisbursementCallback`); keduanya webhook provider yang hanya menerima `referenceID` dan belum
tahu dompetnya, jadi butuh desain berbeda, bukan sekadar pemindahan. Belum ada skenario level 2/3
terhadap PostgreSQL (`NOT_RUN`).

**Balapan baca-tulis pada referensi yang sama — ditutup di tingkat skema (2026-12-27).**
Sebelumnya kedua tabel transaksi wallet hanya punya index biasa pada `reference_id`
(`002_separate_wallet_tables.sql:72-73`), sehingga dua permintaan bersamaan yang
sama-sama lolos `SELECT` menulis dua baris untuk satu peristiwa ekonomi — dan baris
itulah yang dijumlahkan `ReconcileWalletLedger`. Sekarang ada partial unique index
`(wallet_id, type, reference_id) WHERE reference_id IS NOT NULL AND reference_id <> ''`
pada kedua tabel (`migrations/20261226175317_wallet_tx_unique_reference.sql`), dan
`CreateTransaction` memakai `ON CONFLICT … DO NOTHING` lalu mengembalikan baris yang
sudah tersimpan. Tiga kolom, bukan `reference_id` saja, karena satu referensi sah dipakai
beberapa tipe transaksi; parsial karena baris tanpa referensi harus tetap boleh banyak.
Bukti: `docs/bug-sweep/BUG-WALLET-TX-IDEMPOTENCY.md` (2 test merah lebih dulu, kini hijau).

⚠️ **Urutan deploy:** kode `ON CONFLICT` gagal bila index belum ada, jadi migrasi harus
dijalankan **sebelum** kode naik, didahului audit duplikat di environment berisi data.

**Migrasi SUDAH dijalankan dan terbukti (2026-12-27).** Di container PostgreSQL 16.16 sekali
pakai (bukan instance pemilik, bukan stack `tembus-*`; container dihapus setelahnya) berkas
migrasi dieksekusi apa adanya: kedua index terbentuk, mengulang migrasi aman
(`already exists, skipping`), duplikat ditolak
`duplicate key value violates unique constraint "uq_customer_wallet_tx_reference"`, tipe
berbeda pada referensi sama serta baris `NULL`/string kosong tetap lolos, dan klausa
`ON CONFLICT` milik `CreateTransaction` diterima. Urutan deploy kini **VERIFIED**, bukan
dugaan: tanpa index, klausa itu ditolak dengan
`there is no unique or exclusion constraint matching the ON CONFLICT specification`.

**Uji konkurensi dua koneksi nyata SUDAH dijalankan (2026-12-27)** terhadap PostgreSQL 16.16
di container sekali pakai, tiga tahap:

| Uji | Hasil terukur |
|---|---|
| Sesi A menahan transaksi 5 dtk, sesi B menyisipkan referensi yang sama dengan `ON CONFLICT` 1,5 dtk kemudian | B **memblokir 3,54 dtk** (sisa `pg_sleep` A), lalu `INSERT 0 0`; hitungan akhir referensi itu **1** |
| 8 sesi paralel pada satu referensi baru | tepat **1** menyisipkan baris, **7** menerima `INSERT 0 0` |
| Jalur tanpa `ON CONFLICT` pada referensi yang sudah ada | `ERROR: duplicate key value violates unique constraint "uq_customer_wallet_tx_reference"` |

Run pertama sempat memberi `elapsed 0,04 dtk` dan tidak dipakai sebagai bukti: baris
referensi itu sudah tertinggal dari percobaan sebelumnya, sehingga `ON CONFLICT` selesai
tanpa pernah menunggu. Penyebab kegagalan percobaan itu juga tercatat — `Start-Process`
memecah argumen pada path ber-spasi sehingga `psql` tidak pernah jalan.

**Yang belum ditutup dan tidak diklaim:** `GetTransactionByReferenceIDScoped` (membaca dengan
`wallet_id` + `reference_id` pada kedua tabel sekaligus) **sudah ada dan terbukti** lewat tiga test
plus uji mutasi, dan **sembilan jalur uang sudah memakainya** — empat titik SOS (pre-check maupun replay
setelah `23505` pada penalti dan hadiah), `CreateTopUp`, `depositReplay`, `ProcessTip`, `RefundTip`, dan
`DeductFromHold` (`docs/bug-sweep/BUG-WALLET-TX-LOOKUP-SCOPE.md`). Dua pemanggil webhook provider
(`HandleTopUpCallback`, `HandleDisbursementCallback`) tidak bisa memakai lookup ber-scope karena dompetnya
belum diketahui; keduanya ditutup lewat jalur berbeda — lihat bagian "Referensi ambigu di webhook" di
bawah. Skenario multi-pihak SOS level 2/3 masih `NOT_RUN`.

### Referensi ambigu di webhook provider — keadaan terukur (2026-12-27)

Callback webhook hanya menerima `reference_id` dari provider, lalu memakai baris hasil bacaan untuk
**memindahkan saldo** (`UpdateBalance(tx.WalletID, …)`). Lookup lamanya mencari dengan `reference_id`
saja dan `LIMIT 1`, jadi bila satu referensi tercatat di dua dompet ia memilih salah satunya tanpa
memberi tahu pemanggil. Dampaknya bukan "operasi dilewati": dompet yang tidak berhak bertambah.

Referensi top-up dibentuk dari kunci idempotensi kiriman klien (`TOPUP-<key>`), sementara index uniknya
hanya `(wallet_id, type, reference_id)` — dua pengguna berbeda bisa menghasilkan referensi identik.
Penarikan menyertakan milidetik sehingga lebih kecil kemungkinan tabrakan, tetapi disaring dengan
penjagaan yang sama.

Perbaikan: `GetTransactionsByReferenceID` mengembalikan **semua** baris, dan
`resolveWebhookTransaction` menolak memproses bila hasilnya nol atau lebih dari satu dompet
(`ambiguous reference <ref>: tercatat di N dompet, perlu tinjauan manual`). Bukti: sebelum perbaikan
test merah mencatat `saldo dompet A=0 B=75000`; sesudahnya tiga test hijau (dua ambigu + satu kontrol
positif referensi tunggal), dan mutan `candidates[0]` membuat kedua test ambigu merah lagi
(`docs/bug-sweep/BUG-WEBHOOK-AMBIGUOUS-REFERENCE.md`).

**Yang tetap terbuka dan tidak diklaim:** tidak ada endpoint admin untuk memilih dompet yang benar saat
referensi ambigu ditemukan di produksi — penyelesaiannya masih manual. Pencegahan di hulu (menurunkan
kunci idempotensi per dompet) mengubah perilaku replay klien dan belum diputuskan pemilik. Query
`UNION ALL` baru belum diukur dengan `EXPLAIN` terhadap PostgreSQL sungguhan (`INFERRED`), dan provider
Xendit sungguhan tidak diuji (`NOT_RUN`, butuh kunci pemilik).

### Invarian ledger seimbang — keadaan terukur (2026-12-26)

Sebelumnya invarian debit = kredit hanya ditegakkan di jalur BNPL
(`domain/bnpl.go:320`, dipanggil `bnpl_service.go:187,308,378,569`). Kesebelas jurnal wallet
di `wallet_service.go` (`:347,522,695,771,845,928,1040,1149,1299,1375,1485`) menulis lewat
`CreateJournalWithEntries` tanpa pemeriksaan apa pun.

Sekarang penjagaan berada di satu titik tulis bersama
(`postgres_ledger_repository.go`, `validateJournalBalance`), berlaku untuk wallet dan BNPL,
dan menolak jurnal tidak seimbang, entri negatif, serta jurnal tanpa entri.

Bukti: `docs/bug-sweep/BUG-LEDGER-BALANCE.md`. Test: `internal/repository/postgres_ledger_balance_test.go`
(2 test gagal lebih dulu karena jurnal tidak seimbang masih menulis SQL), seluruh test
`CreateJournalWithEntries` 7/7 hijau, suite 8 paket hijau.

### Penguncian akun (auth abuse) — keadaan terukur (2026-12-27)

Dulu saya mencatat "penguncian akun" sebagai celah P0 identitas tanpa memeriksanya. Setelah
dibaca dan dijalankan, mekanismenya ternyata **ada dan berfungsi** — jadi sel ini berisi bukti,
bukan `NC`.

Dua mekanisme terpisah, keduanya nyata:

1. **Lockout per-identifier dan per-IP** di Redis
   (`backend/auth-service/internal/middleware/auth_abuse_protection.go`): kunci
   `auth:lockout:<scope>:<dimension>:<hash>` (`:113`), pemeriksaan `Exists` untuk identifier
   (`:175-184`, membalas `http.StatusLocked`) dan untuk IP (`:191-198`), pencatatan kegagalan
   yang menyalakan lockout dengan `calculateLockout` berbatas `MaxLockout` (`:257-283`,
   `:312-316`). Mekanisme ini benar-benar dipasang di jalur login dan reset
   (`handler/auth_handler.go:122-134`, `:160`, `:190`, `:226`, `:299`, `:336`, `:860`) —
   `rejectIfAuthAbuseBlocked` (`:64`) adalah gerbangnya, dan email dinormalisasi lebih dulu
   (`:122-123`) supaya lockout tidak bisa dilewati dengan variasi penulisan.
2. **Lockout OTP** lewat `locked_until` pada challenge
   (`domain/google_auth.go:121,130-132`), diset oleh query yang sama yang menaikkan
   `attempts` (`repository/google_auth_repository.go:272-275`). Riwayatnya penting: sebelumnya
   `locked_until` tidak pernah diset sehingga lockout 5 menit tidak pernah menyala — itu
   didokumentasikan di kepala `service/otp_lockout_persistence_test.go:18-24`.

Bukti terjalankan (enam test, semua hijau):

```
go test ./internal/middleware -run 'Abuse|Lock'
  --- PASS: TestAuthAbuseProtector_LocksIdentifierAfterFailures
  --- PASS: TestAuthAbuseProtector_RecordSuccessClearsIdentifierLockout
  --- PASS: TestAuthAbuseProtector_RateLimitsByIP
go test ./internal/service -run 'TestWrongOTPWithFailedIncrementIsVisible|TestWrongOTPWithSuccessfulIncrementDoesNotLogFailure|TestVerifiedOTPWithFailedTransactionConsumeIsRejected'
  --- PASS: TestWrongOTPWithFailedIncrementIsVisible
  --- PASS: TestWrongOTPWithSuccessfulIncrementDoesNotLogFailure
  --- PASS: TestVerifiedOTPWithFailedTransactionConsumeIsRejected
```

**Yang belum ditutup dan tidak diklaim:** belum ada test yang membuktikan lockout benar-benar
menolak permintaan lewat jalur HTTP penuh (yang terbukti adalah perilaku prototipe dan
persistensi `locked_until`, bukan respons 423 di endpoint nyata); belum diuji terhadap Redis
sungguhan (`NOT_RUN`, test memakai klien tiruan); kebijakan ambang dan durasi lockout belum
diperiksa terhadap `system_configs` (§6.1) — apakah sudah configurable atau masih literal,
belum saya buktikan.


**Yang belum ditutup dan tidak diklaim:** belum ada test end-to-end terhadap PostgreSQL yang
membuktikan kesebelas jurnal wallet seimbang saat dijalankan dengan data sungguhan (kesimpulan
saat ini berasal dari pembacaan kode) — `NOT_RUN`.

### OTP customer — keadaan terukur (2026-12-26)

`AuthService.RequestOTP` (`auth_service.go:135`) dulu membangkitkan kode, menyimpannya, lalu
berhenti: `AuthService` tidak punya field provider, dan `ZenzivaOTPProvider` hanya disuntikkan
ke `googleAuthSvc`/`appleAuthSvc` (`cmd/api/main.go:348-349`). Middleware rutenya hanya rate
limit (`OTPSendChain`). Rute `/api/v1/auth/otp/send` bukan rute mati: dipakai login/daftar
customer web (`frontend/src/app/(auth)/login/page.tsx:131`, `daftar/page.tsx:250`),
login/daftar merchant web (`merchant-web/src/pages/Login.tsx:155`, `Register.tsx:262`), dan
Android customer (`android-app-customer/.../TEMBUSApiService.kt:93`).

Sekarang `AuthService` punya `SetOTPProvider` dan `RequestOTP` mengirim kode yang **sama**
dengan baris tersimpan, dengan `IdempotencyKey` turunan nomor+kode; provider yang belum
disuntik menjadi galat konfigurasi, bukan sukses palsu. Wiring:
`svc.SetOTPProvider(...)` di kedua cabang `cmd/api/main.go`.

Bukti: `docs/bug-sweep/BUG-OTP-DELIVERY.md`. Test: `internal/service/auth_service_otp_delivery_test.go`
(2 test merah lebih dulu — "SendOTP was called 0 times" — lalu hijau), `go build ./...` exit 0,
seluruh paket `auth-service` hijau.

**Penyimpanan (ditutup 2026-12-26).** Kode OTP tidak lagi tersimpan polos:
`otp_logs.code` kini berisi `HashOTPCode(code)` (HMAC-SHA256 + `OTP_HASH_PEPPER`,
`otp_utils.go:54`), dan keempat jalur — `RequestOTP`, `RequestCustomerPasswordReset`,
`AuthService.VerifyOTP`, `ConfirmCustomerPasswordReset` — diubah bersamaan karena
menyimpan hash tanpa mengubah verifikasi akan mematikan login. Kolom dilebarkan lewat
`database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql`
(`VARCHAR(10)` → `VARCHAR(64)`; digest 64 karakter ditolak `22001` tanpa itu).
Bukti: `docs/bug-sweep/BUG-OTP-STORAGE.md`, test merah lebih dulu
(`otp_logs.code holds the plaintext code "731007"`), `go build ./...` exit 0, seluruh
paket `auth-service` hijau.

**Yang belum ditutup dan tidak diklaim:** migrasi belum diterapkan ke database sungguhan
di sesi ini (`NOT_RUN`); pengiriman nyata lewat Zenziva belum diuji (`NOT_RUN`, butuh
kunci provider pemilik); belum ada test e2e HTTP yang membuktikan kode terkirim lalu
lolos verifikasi terhadap Postgres.

### SOS & keselamatan — keadaan terukur (2026-12-26)

Rute SOS ada dan terlindungi autentikasi: `/api/v1/couriers/sos/{trigger,accept,arrive,report,tamper}`
(`order-service/cmd/api/phase_routes.go:295-299`, `AuthMiddleware` + `RequireIdempotencyKey`).
Yang tidak ada adalah pencocokan identitas pemanggil dengan insiden yang disebut.

**Peran kini diperiksa (2026-12-27).** Rantai di atas dulu berhenti di autentikasi: siapa pun
yang memegang token sah — customer atau merchant — dapat memicu insiden SOS atau mengaku sebagai
penolong. Kelima rute sekarang memasang `RequireRoles("courier")` **di dalam**
`RequireIdempotencyKey`, sehingga permintaan yang ditolak peran tidak lebih dulu menulis baris
idempotency. Admin sengaja tidak ikut ke rute kurir: permukaan insiden admin sudah ada dan
ber-RBAC di `/api/v1/admin/incidents`. Bukti: `internal/handler/sos_authz_test.go` — merah lebih
dulu (`:118` "rute /api/v1/couriers/sos/trigger tidak memakai RequireRoles"; `:133` "rute SOS tidak
menyebut peran courier"), lalu hijau; `go build ./...` dan `go vet` bersih, 16 paket
`internal/...` order-service `ok`.

Tiga jalur bertindak tanpa pemeriksaan itu, dan ketiganya terbukti lewat test merah lebih dulu:
`ArriveAtSOS` menyelesaikan insiden orang lain (`sos_service.go:494`), `SubmitHelperReport`
menerima laporan dari bukan penolong lalu memicu konsensus (`:199`), `MarkAsTampered` menandai
insiden orang lain sebagai sabotase GPS (`:550`). Sekarang ketiganya memeriksa kepemilikan
memakai data yang sudah ada (`GetHelpersByIncident`, `incident.VictimCourierID`) — tanpa kolom,
tabel, atau migrasi baru.

Bukti: `docs/bug-sweep/BUG-SOS-AUTHORIZATION.md`. Test: `internal/service/sos_authorization_test.go`
(4 test, termasuk satu test anti-overblocking agar penolong sah tetap bisa), `go test ./...`
`order-service` 15 paket `ok`.

**Kontrak galat juga sudah diperbaiki (2026-12-27).** Sebelumnya kelima handler berakhir di
`WriteInternalError` sehingga penolakan otorisasi, insiden selesai, dan kuota penuh semuanya
keluar sebagai 500 dengan pesan internal. Sekarang sentinel `domain` dipetakan satu helper
`writeSosError`: `ErrSosNotAssignedCourier` → 403, `ErrSosIncidentResolved` dan
`ErrSosHelperQuotaFull` → 409, sisanya tetap 500 tanpa membocorkan teks internal. Bukti:
`docs/bug-sweep/BUG-SOS-ERROR-CONTRACT.md` (3 test merah lebih dulu, kini 4/4 hijau).

**Kuota penolong keluar dari literal (2026-12-27).** `AcceptSOS` dulu menolak penolong ke-6 dengan
`if count >= 5`, sehingga ambang keselamatan hanya bisa diubah lewat deploy — bertentangan dengan
AGENTS.md §6.1. Sekarang kuota dibaca dari `system_configs` berkunci
`sos_helper_quota_per_incident` lewat `domain.ConfigRepository.GetIntConfig` (mekanisme yang sudah
dipakai puluhan jalur lain). Fallback `5` tetap ada dan ditandai **UNVERIFIED** — angka itu warisan
literal lama, bukan hasil kalibrasi kebijakan; nilai config selalu menang, dan nilai ≤ 0 kembali ke
fallback supaya SOS tidak bisa dimatikan oleh config yang salah. Bukti:
`docs/bug-sweep/BUG-SOS-HELPER-QUOTA-LITERAL.md` — test merah lebih dulu (`too many arguments in call
to NewSosService`), lalu hijau, dan mutan yang mengembalikan literal `5` membuat dua subtest merah
bersamaan.

**Yang belum ditutup dan tidak diklaim:** baris `system_configs` untuk kunci itu belum di-seed, jadi
perilaku produksi hari ini masih memakai fallback 5; belum ada permukaan admin untuk mengubahnya
(§6.1 butir 4 baru terpenuhi di sisi baca). `RequireRoles` tersedia
(`role_middleware.go:13`) tetapi belum dipasang di rute SOS; kode galat baru belum masuk
kontrak OpenAPI karena `order-service` memang belum punya spesifikasi kontrak (FASE 1);
belum ada skenario multi-pihak level 2/3 terhadap PostgreSQL (§15) — `NOT_RUN`.
| ML | ADA (`ml-service`) | **BELUM** | — | — | — | — | — | — | P2 |
| Ride | ADA (`order-service`) | ADA (`docs/ride-hailing`) | NC | NC | — | NC | NC | — | **P0** |
| Paket on-demand | ADA | ADA | NC | NC | — | NC | NC | — | **P0** |
| Makanan | ADA (`merchant-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | P1 |
| Tambal ban | NC | **BELUM** | NC | NC | NC | NC | NC | — | P1 |
| Towing | NC | **BELUM** | NC | NC | NC | NC | NC | — | P1 |
| Agregator 3PL | ADA (`integration-gateway`) | **BELUM** | NC | NC | — | NC | NC | — | P1 |
| Market launch readiness | ADA (sebagian) | **BELUM** | NC | NC | NC | NC | NC | NC | FASE 4 |

Angka `NC` di atas adalah keadaan sebenarnya pengukuran ini: matriks baru mengukur **backend,
kontrak, dan skala klien**. Sel klien belum diperiksa satu per satu, dan itu berarti pekerjaan
Fase 1 dan 2 masih di depan — bukan sudah selesai.

---

## Party matrix (AGENTS.md §15.2)

| Alur | Para pihak |
|---|---|
| Ride | customer, driver, admin/ops, webhook pembayaran |
| Paket P2P | pengirim, kurir, penerima, admin |
| Makanan | customer, merchant, kurir, admin |
| Tambal ban & towing | customer, provider driver, admin |
| Agregator 3PL | customer, Tembus, webhook 3PL, admin |

Cakupan test skenario (`*_scenario_test.go`, `make test-scenarios`): **NOT_CHECKED** —
perlu diinventaris apakah berkas skenario sudah ada.

---

## Checklist yang dipakai ulang (bukan dibuat baru)

- `docs/LANCAR — Production Checklist.md`
- `docs/PRODUCTION_SECURITY_VERIFICATION_CHECKLIST.md`
- `docs/MOBILE_SMOKE_TEST_CHECKLIST.md`
- `docs/on-demand-fcm-staging-checklist.md`
- `docs/ROADMAP_EXTERNAL_ACCESS_CHECKLIST.md`
- `docs/accessibility/wcag-2.1-aa-web-checklist.md`

---

## Langkah berikut (Fase 1)

1. Verifikasi tangan authz pada lima service ber-GATED nol.
2. Ekstrak panggilan API dari klien dan cocokkan dengan daftar rute → `docs/bug-sweep/FE-BE-API-DRIFT.md`.
3. Bangkitkan spec untuk `payment-service` dan `merchant-service` lebih dulu (dua permukaan uang),
   lalu tambahkan gerbang CI yang gagal bila handler dan spec menyimpang.
