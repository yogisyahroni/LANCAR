# INVENTARIS CELAH ARSITEKTUR — LANCAR

**Tanggal pengukuran:** 2026-12-23
**Branch:** `staging` (HEAD `ffd203e2` saat audit dimulai, `0c0fabf1` saat recon)
**Sifat dokumen:** audit read-only. Tidak ada kode, skema, tabel, atau kolom yang diubah
untuk menghasilkan dokumen ini. Bagian A goal secara eksplisit melarang perubahan skema.

## Cara membaca status

| Status | Arti |
|---|---|
| **ADA** | Mekanisme ada dan terbukti dipakai di jalur yang dimaksud |
| **SEBAGIAN** | Ada, tetapi tidak menutup semua permukaan yang disyaratkan |
| **BELUM** | Tidak ditemukan pada pencarian yang disebutkan |

Kolom "Bukti" hanya memuat hal yang dibaca langsung dari kode pada sesi ini. Klaim yang
berasal dari penelusuran pembantu ditandai `(penelusuran, belum diverifikasi ulang)`.
Bila sebuah butir tidak dapat dipastikan, ditulis `BELUM` beserta pola grep-nya — bukan
disimpulkan dari nama berkas.

---

## Ringkasan

| # | Butir | Status | Ukuran | Prioritas |
|---|---|---|---|---|
| 1 | Circuit breaker pada panggilan keluar | SEBAGIAN | M | **P2** |
| 2 | Rate limit lima permukaan | SEBAGIAN | S | **P1** |
| 3 | Jarak POD + tolak mock location | BELUM | M | **P3** |
| 4 | Fraud di luar ride | BELUM | M | — |
| 5 | Soft delete + konflik PDP | ADA | M | — |
| 6 | `market_code` | SEBAGIAN | L | — |
| 7 | Validasi unggahan + pindai virus | SEBAGIAN | M | **P2** |
| 8 | Versioning API | SEBAGIAN | M | — |

---

## A1 — Circuit breaker pada panggilan keluar

**Status: SEBAGIAN**

### Yang ada

| Elemen | Bukti |
|---|---|
| Implementasi bersama | `backend/pkg/resilience/circuitbreaker.go` — API `BreakerOptions`, punya `Execute`/`Name()`/`State()` |
| Duplikat di order-service | `backend/order-service/internal/pkg/resilience/circuitbreaker.go` |
| Varian lama di gateway | `backend/integration-gateway/internal/provider/circuit_breaker.go:62` — signature `NewCircuitBreaker(name, fail, succ, timeout)`, tanpa `Execute`/`Name()` |
| Pembaca env breaker | `backend/integration-gateway/internal/provider/cb_helper.go:9` `getCircuitBreakerConfig(prefix)` |

Dua berkas `pkg/resilience` dibandingkan: SHA256 berkas berbeda dan ukurannya berbeda
(5427 vs 5454 byte), tetapi **setelah komentar dibuang kode keduanya identik, 155/155
baris** (hash kode `4F316A2D…`, `(penelusuran, belum diverifikasi ulang)`). Jadi temuan yang
benar adalah **duplikasi kode**, bukan salinan byte-per-byte.

### Panggilan keluar dan perlindungannya

| Panggilan keluar | Bukti | Breaker | Mekanisme |
|---|---|---|---|
| JNE | `provider/jne_adapter.go:37`, `:68`, `:186`, `:260` | **ADA** | breaker + timeout |
| J&T | `provider/jnt_adapter.go:41`, `:86`, `:212`, `:295` | **ADA** | breaker + timeout |
| Zenziva WA/SMS | `provider/zenziva.go:56-57`, `:63`, `:90` | **ADA** | breaker per kanal |
| Midtrans (order-service) | `order-service/internal/infrastructure/payment_gateway/midtrans_gateway.go:21` | **ADA** | breaker + retry |
| Midtrans (gateway) | `provider/midtrans.go:82` `(penelusuran…)` | **BELUM** | timeout |
| Xendit | `provider/xendit.go:50,105,152` `(penelusuran…)` | **BELUM** | timeout |
| S3 | `backend/*/…/s3_storage.go:29,75` | **BELUM** | client SDK, timeout |
| R2 uploader | `…/r2_uploader.go:64` | **BELUM** | client SDK |
| TomTom / maps | `…/maps_factory.go:16-17` | **BELUM** | timeout |
| FCM push | `order-service/…/sos_service.go:581-619` `(penelusuran…)` | **BELUM** | timeout saja |
| Email | tidak ditemukan berkas klien email Go pada grep `smtp|sendgrid|resend` | **BELUM DIPERIKSA** | — |

### Celah nyata

1. Tiga implementasi breaker dengan dua kontrak berbeda — varian gateway tidak punya
   `Execute()`, sehingga perlindungan ditulis manual per adapter dan mudah terlewat.
2. Storage (S3/R2), maps (TomTom), dan push (FCM) tidak berbreaker. Kegagalan penyedia
   tersebut akan menghabiskan goroutine/kuota tanpa jeda.
3. Panggilan payment di `integration-gateway` (`midtrans.go`, `xendit.go`) tidak berbreaker
   padahal payment di `order-service` berbreaker — dua jalur uang dengan ketahanan berbeda.

### Risiko
Penyedia lambat membuat latensi menumpuk dan worker menahan koneksi; tanpa breaker, tidak ada
sinyal cepat bahwa penyedia sedang mati.

### Ukuran kerja: **M**
Satukan ke `backend/pkg/resilience` (hapus dua duplikat), lalu bungkus storage/maps/push.

---

## A2 — Rate limit

**Status: SEBAGIAN**

Mekanisme: Redis `INCR` + `EXPIRE` (sliding window per key) —
`backend/order-service/internal/middleware/rate_limiter.go:81-89`,
`backend/auth-service/internal/middleware/rate_limiter.go:87,96`.

| Permukaan | Bukti | Limit | Key | Diatur tanpa restart? | Status |
|---|---|---|---|---|---|
| Order creation | `order-service/…/rate_limiter.go:43-47` | 50 req / 300 s (env `RATE_LIMIT_ORDER_CREATE_MAX`) | `keyPrefix` + identitas pemanggil | **Tidak** — env dibaca saat start | SEBAGIAN |
| Order creation (IP) | `order-service/…/rate_limiter.go:37-39` | 100 req / 60 s (env `RATE_LIMIT_GLOBAL_IP_PER_MINUTE`) | IP | **Tidak** | SEBAGIAN |
| OTP kirim | `auth-service/…/rate_limiter.go:46-49` | 3 req / 300 s — **literal** | `rl:otp:send` + nomor telepon | **Tidak** — hardcode | SEBAGIAN |
| OTP verifikasi | `auth-service/…/rate_limiter.go:52-55` | 5 req / 600 s — **literal** | `rl:otp:verify` + sesi | **Tidak** | SEBAGIAN |
| Auth umum | `auth-service/…/rate_limiter.go:41,59` | 100/60 s dan 20/60 s — literal | IP | **Tidak** | SEBAGIAN |
| Upload POD | tidak ada limiter khusus (grep `LimitBy|RateLimit` di handler POD = 0) | — | — | — | BELUM |
| Tracking publik | `handler/tracking_handler.go` tidak memasang limiter | — | — | — | BELUM |
| Rute pembayaran | tidak ada limiter khusus di handler payment | — | — | — | BELUM |
| Developer API (publik) | `developer-platform-service/internal/handler.go:77-88` — `AllowRate`, balas `429` + `Retry-After: 60` | kuota per klien (tersimpan di store, bukan literal) | `client.ClientID` | **Ya** — dibaca per-request dari store | ADA |

`developer-platform` adalah **satu-satunya** permukaan yang bisa diubah tanpa restart, dan itu
preseden yang benar untuk tiga literal di `auth-service`.

### Celah nyata
1. **Melanggar AGENTS.md §6.1**: limit OTP dan auth adalah literal di dalam source, bukan
   konfigurasi. Nilai 3 req/5 menit untuk OTP tidak bisa diubah tanpa deploy.
2. Tidak ada satu pun permukaan yang bisa diubah admin **tanpa restart** — `envInt`
   dievaluasi saat paket diinisialisasi.
3. Tracking publik adalah endpoint tanpa autentikasi dan tanpa limiter khusus; ia hanya
   mungkin terlindungi bila `policyGlobalIP` dipasang global, yang tidak terbukti pada
   pembacaan ini.

### Risiko
OTP adalah target enumerasi biaya (SMS berbayar). Tracking publik tanpa limiter adalah
permukaan scraping posisi kurir.

### Ukuran kerja: **S**
Pindahkan tiga literal ke `system_configs`/`ConfigRepository`, pasang limiter pada tracking.

---

## A3 — Jarak POD dan penolakan mock location

**Status: BELUM**

| Pertanyaan | Bukti | Jawaban |
|---|---|---|
| Scan jemput menerima koordinat? | `handler/order_handler.go:344-348` (`ScanRequest.Latitude`, `.Longitude`) | **Ya**, dikirim mentah |
| Scan memeriksa jarak? | `service/order_consolidation.go` — grep `haversine|distance|radius|geofence` = **0 hasil** | **Tidak** |
| Upload POD memeriksa jarak? | tidak ada pemanggilan `haversineKM` di jalur POD | **Tidak** |
| Mesin anti-fake-GPS ada? | `domain/tracking_anomaly.go:137` (`IsMock`, `MockSettingEnabled`, `FakeGpsApps`), `domain/tracking.go:340-341` (`AntiFakeGPSRepository`) | **Ada**, tetapi di jalur ingest lokasi |
| Rantai itu memblokir POD/scan? | tidak ada pemanggilan `AntiFakeGPS*` di `handler/order_handler.go` | **Tidak** |
| Test yang membuktikan jarak diperiksa? | grep `distance|jarak` di test POD = 0 | **Tidak ada** |

### Celah nyata
`ScanPackage` (`order_consolidation.go:31-155`) memvalidasi transisi status dan handoff token
saja. Kurir dapat menandai "picked up"/"delivered" dari lokasi mana pun, dan aplikasi yang
memberi lokasi palsu tetap lolos selama ingest lokasi tidak dianggap anomali. Enforcement
anti-fake-GPS berhenti di `tracking_anomaly.go:137` — ia memberi skor risiko, bukan menolak
aksi POD.

### Risiko
POD adalah bukti serah-terima. Tanpa cek jarak, bukti itu tidak bernilai hukum dan sengketa
"paket tidak sampai" tidak bisa diputus objektif.

### Ukuran kerja: **M**
Gunakan `haversineKM` yang sudah ada (`order_service_geo.go:36`), ambang dari config, tolak
scan bila di luar radius, dan bawa `RiskLevel` anti-fake ke keputusan scan.

---

## A4 — Fraud di luar ride

**Status: BELUM**

| Aturan | Bukti | Keadaan |
|---|---|---|
| Deteksi perangkat ganda | `auth-service/internal/middleware/auth_abuse_protection.go:322` `CheckMultiAccountDevice` | **Didefinisikan, tidak dipanggil** — grep di seluruh `backend/` hanya menemukan berkas definisinya |
| Penyalahgunaan promo | `auth_abuse_protection.go:341` `CheckPromoAbuse` | **Didefinisikan, tidak dipanggil** |
| Integritas perangkat (Play Integrity) | `auth-service/…/integrity_middleware.go:29,61` | ADA, tetapi di level auth, bukan per vertikal |
| Velocity order | grep `velocity` di order-service: hanya `ride_trip_anomaly.go`, `tracking_anomaly.go`, `risk.go:203` (`velocity_band`) | Ride saja |

Komenter di `domain/ride_incentive_fraud.go:10` menyatakan *"The delivery vertical already
guards promo abuse"*. **Klaim itu terbantahkan**: tidak ada pemanggil `CheckPromoAbuse` di
jalur mana pun, sehingga vertikal paket, makanan, tambal ban, dan towing tidak punya aturan
promo sama sekali.

### Celah nyata
Tiga aturan yang diminta — velocity order, perangkat ganda, penyalahgunaan promo — hanya
tersedia untuk ride (velocity) atau tidak aktif sama sekali (perangkat ganda, promo).

### Risiko
Satuan promo dapat diklaim berulang dari satu perangkat; satu akun dapat membanjiri order
untuk memancing insentif kurir.

### Ukuran kerja: **M**
Panggil proteksi yang sudah ada dari jalur order (bukan menulis mesin baru), dan tambahkan
`velocity_band` yang sudah ada di `risk.go` ke vertikal non-ride.

---

## A5 — Soft delete dan konflik PDP

**Status: ADA** (mekanisme konsisten; konflik PDP nyata)

| Tabel | Cara | Bukti |
|---|---|---|
| `users` | CREATE | `database/migrations/00001_init_schema.sql:7,21` |
| `courier_documents` | ALTER | `20260908000002_courier_document_controls.sql:20`; dipakai trigger `:183,210` |
| `customer_addresses` | CREATE | `20260519000005_customer_address_book.sql` |
| `payment_links` | CREATE | `20260618000001_create_payment_links.sql` |
| `search_documents` | CREATE | `20260912000003_universal_search_communication_platform.sql` |
| `maps_provider_credentials` | CREATE | `20260604000001_maps_runtime_credentials.sql` |
| `job_postings` | CREATE | `backend/admin-service/migrations/005_hr_careers.sql` |
| `staff`, `customers`, `couriers` (legacy) | CREATE | `backend/admin-service/migrations/003_separate_user_tables.sql` |

Delapan belas berkas migrasi menyebut `deleted_at`; daftar di atas adalah yang terbaca
langsung, sisanya (`20260606000001_recipient_phone_hash`, `20260908000009…`,
`20260908000010…`, `20261207000001_courier_identity_hardening`, `20261215000003…`) belum
diperiksa satu per satu → **BELUM**.

Indeks parsial `WHERE deleted_at IS NULL` ada pada `courier_documents`
(`20260908000002:47,51,112,137,169`).

### Konflik PDP
`users.deleted_at` menyimpan nama, telepon, email, dan alamat pengguna. Soft delete berarti
baris tetap ada. Mekanisme anonimisasi tersedia (`20261123000002_user_anonymized_at.sql`),
tetapi tidak ada bukti bahwa ia dipicu oleh penghapusan akun — grep `anonymize|purge` tidak
menunjukkan pemanggil dari jalur delete.

### Risiko
Permintaan penghapusan data pribadi tidak terpenuhi hanya dengan menandai `deleted_at`.

### Ukuran kerja: **M**

---

## A6 — `market_code`

**Status: SEBAGIAN**

| Pertanyaan | Bukti | Jawaban |
|---|---|---|
| `orders` punya `market_code`? | grep `market_code` di `00001_init_schema.sql` = 0; grep `ALTER TABLE (orders|users) … market` = 0 | **Tidak** |
| `users` punya `market_code`? | idem | **Tidak** |
| Siapa yang punya? | `20260907000011_geo_privacy_retention.sql:5` `courier_locations.market_code` (DEFAULT `'ID-JK'`), `:26` tabel retensi; `20260907000009_zone_versioning_lifecycle.sql` (10 baris) | Geospasial & zona |
| Bagaimana orders memperoleh market? | lewat relasi merchant/kurir — jalur terverifikasi untuk settlement: `payout_records.courier_id → courier_profiles.user_id → market_code → courier_market_configs.timezone` (tercatat di `GOAL-POST-TASK-HARDENING-PROGRESS.md`) | Turunan relasi |
| Konsistensi huruf | JOIN memakai `LOWER()` di kedua sisi (tercatat di berkas progres yang sama) | Tidak seragam |

Filter market ditegakkan di: settlement batch date, laporan merchant, zona kurir.
Tidak ditegakkan (belum diperiksa tuntas) di: endpoint list/export order dan laporan admin →
**BELUM**, pola grep `market_code` pada query Go perlu disapu per handler.

### Risiko
Tanpa kolom market pada `orders`, setiap laporan lintas market harus JOIN tiga tabel, dan satu
perubahan skema pada relasi itu memecahkan semua laporan sekaligus.

### Ukuran kerja: **L**

---

## A7 — Validasi unggahan dan pemindaian virus

**Status: SEBAGIAN**

| Jalur | Bukti | Validasi konten | Pindai virus |
|---|---|---|---|
| Foto menu | `merchant-service/internal/service/menu_upload_service.go:33,42,60,82,92,97`; wired `main.go:102,104`; test `menu_upload_service_test.go:46,79` | ADA | **ADA** (adapter ClamAV, gagal-tertutup bila scanner mati `:82`) |
| KTP / dokumen (3 handler) | `auth-service/internal/handler/auth_handler.go:554,686,923` → `ValidateSecureUpload` (`upload_security.go:59`) | ADA | **TIDAK** |
| Foto profil kurir (admin) | `auth_handler.go:1047` `HandleAdminSetCourierProfilePhoto` — hanya membaca header `Content-Type`, tidak memanggil `ValidateSecureUpload` | SEBAGIAN | **TIDAK** |
| Upload admin-service (TS) | `backend/admin-service/src/security/uploadSecurity.ts:193` `secureUploadSingle` `(penelusuran…)` | ADA (magic bytes + re-encode WebP) | **TIDAK** |
| POD | tidak ditemukan pemindai | — | **TIDAK** |
| Bukti dispute | tidak ditemukan pemindai | — | **TIDAK** |
| Lampiran dukungan | tidak ditemukan pemindai | — | **TIDAK** |
| Katalog produk | `order-service/internal/handler/product_catalog_handler.go:290` — `_ = r.ParseMultipartForm(10 << 20)`, error dibuang | Lemah | **TIDAK** |

Grep `clamav|malware|antivirus|virusScan|ScanFile` di seluruh `backend/` hanya menghasilkan
`menu_upload_service.go` beserta test-nya.

### Celah nyata
Pemindai malware ada, bekerja, dan gagal-tertutup — tetapi hanya dipasang pada satu dari tujuh
jalur. `ValidateSecureUpload` sudah ada dan dipakai tiga kali di berkas yang sama, lalu
dilewati pada handler foto profil di berkas itu juga.

### Risiko
KTP adalah data pribadi paling sensitif di repo ini. Berkas tanpa pindai dari sumber tak
tepercaya dapat menjadi vektor malware ke operator yang membukanya.

### Ukuran kerja: **M**
Pindahkan `MenuPhotoScanner` ke paket bersama, panggil di semua jalur; samakan handler foto
profil dengan tiga handler lain di berkasnya.

---

## A8 — Versioning API

**Status: SEBAGIAN**

| Kelompok rute | Prefiks | Bukti | Status |
|---|---|---|---|
| Semua rute lewat gateway | `/api/v1` | `backend/api-gateway/src/index.ts:199-229` | ADA |
| Service Go | `/api/v1/...` ditulis hardcode di `mux.HandleFunc` | `order-service/internal/handler/order_handler.go:363` dll. | ADA |
| Developer platform | versi ganda `/api/v1/developer/v1/` | `backend/developer-platform-service/internal/handler.go:66` (guard prefiks), `:89` (trim prefiks di `dispatchPublic`) | SEBAGIAN |
| Webhook Midtrans/Xendit | kontrak provider, bukan versi internal | belum ditelusuri | **BELUM** |
| DTO / base URL Android | — | belum ditelusuri | **BELUM** |
| Header `Deprecation`/`Sunset` | grep di backend = 0 | — | **BELUM** |
| Guard breaking-change di CI | `.github/workflows`: hanya gate kontrak SQL dan kontrak mobile; tidak ada diff OpenAPI | `android-apps.yml:54,57,533`, `pr-quality.yml:17,18,241` | **BELUM** |

### Celah nyata
Tidak ada diferensiasi versi untuk kontrak yang dipakai klien Android terpasang: semua rute
memakai `/api/v1` yang sama. Satu perubahan bentuk respons akan memecahkan aplikasi lama
tanpa peringatan, dan CI tidak punya gate yang bisa mendeteksinya.

Satu-satunya jendela kompatibilitas yang ditemukan adalah flag
`DEPRECATED_RELAY_SCORE_ALIAS` (`.env.example`, blok LEG-2026-001 decision 5) — itu preseden
yang bisa dipakai ulang.

### Risiko
Android terpasang tidak bisa dipaksa memperbarui. Breaking change pada `/api/v1` adalah
pemutusan layanan bagi pengguna versi lama.

### Ukuran kerja: **M**

---

## Usulan 3 butir prioritas (perubahan minimal, memakai struktur yang ada)

### P1 — Rate limit OTP dan auth jadi konfigurasi (A2)
**Kenapa lebih dulu:** nilainya melanggar aturan repo sendiri (AGENTS.md §6.1), satu-satunya
permukaan yang bisa disalahgunakan untuk biaya langsung (SMS berbayar), dan perubahannya
paling kecil — tiga literal di `auth-service/internal/middleware/rate_limiter.go:46,52,59`
dibaca dari `system_configs` yang sudah ada, dengan default dipertahankan sebagai fallback.
**Ukuran:** S. **Resiko rendah** karena bentuk API limiter tidak berubah.

### P2 — Satu pemindai untuk semua jalur unggah (A7)
**Kenapa:** pemindai sudah ada, sudah gagal-tertutup, sudah ber-test; yang kurang hanya
pemasangannya. Memindahkan `MenuPhotoScanner` ke paket bersama dan memanggilnya di
`upload_security.go` menutup enam jalur sekaligus tanpa menulis mesin baru.
**Ukuran:** M. **Resiko sedang** karena perubahan menyentuh jalur KTP.

### P3 — Radius POD memakai `haversineKM` yang sudah ada (A3)
**Kenapa:** fungsi jarak sudah ada di `order_service_geo.go:36`, titiknya sudah menerima
koordinat, dan mesin anti-fake-GPS sudah memberi `RiskLevel`. Ini menutup celah bukti
serah-terima tanpa skema baru — ambang disimpan sebagai config, bukan kolom.
**Ukuran:** M. **Resiko sedang**: ambang terlalu ketat menolak kurir sah, jadi harus
dimulai longgar dan diukur.

Ketiganya **tidak** memerlukan tabel atau kolom baru, sesuai batasan bagian A.

---

## Yang tidak diperiksa (jujur)

- Daftar lengkap 18 migrasi ber-`deleted_at` per tabel (A5).
- Peta penuh filter `market_code` pada setiap handler order/admin (A6).
- Base URL dan DTO Android terhadap kontrak `/api/v1` (A8).
- Kontrak webhook Midtrans/Xendit (A8).
- Klien email di backend (A1) — berkasnya tidak ditemukan pada grep yang dipakai.

Butir-butir di atas ditandai `BELUM`, bukan diasumsikan aman.
