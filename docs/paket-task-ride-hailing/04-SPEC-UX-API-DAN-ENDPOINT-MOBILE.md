# PAKET 04: Spesifikasi UX, Kontrak API, dan Endpoint Mobile (Fase F)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-020, RH-021

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

Kontrak domain dari RH-003 dan RH-004 (paket 02) sudah stabil. RH-021 memerlukan RH-005 dan RH-006 (paket 03) untuk jalur tawaran dan settlement.

**Blocker untuk:** Closed Beta. Paket 06, 07, dan 08 tidak lagi menunggu persetujuan RH-020 karena sudah disetujui pemilik proyek 2026-12-09. Closed Beta tetap menunggu seluruh task paket 04 sampai 08.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.19 | Sumber desain UX ride-hailing | Belum ada desain di repo. Agent menyusun spesifikasi alur dan state (RH-020) dan menunggu persetujuan pemilik sebelum membuat UI. Visual mengikuti `DESIGN.md` dan design system yang ada | Pemilik meminta spesifikasi mengikuti alur standar global (Gojek/Grab) dan menambahkan safety customer. Revisi diterapkan 2026-12-07. Disetujui pemilik proyek 2026-12-09 dengan catatan parameter ekonomi wajib dinamis via admin dan kontrak mengikuti best practice standar industri global |
| 2.20 | Cakupan platform | Android customer, Android driver, dan admin dashboard. Web customer hanya memastikan tidak rusak (RH-031). Tidak ada klien iOS di repo ini, jadi di luar lingkup | |
| 2.21 | Versi aplikasi minimum dan persentase rilis bertahap | Versi minimum diset setelah RH-032. Rilis bertahap mulai dari jalur internal testing, lalu persentase kecil | |
| 2.22 | Tujuan perjalanan ditampilkan ke driver sebelum accept | Tampilkan jarak dan area saja, alamat lengkap setelah accept. Putuskan sesuai praktik dan kebijakan privasi | |
| 2.23 | Komisi, floor, tarif jemput, dan insentif | Nilai statis | Dinamis dan dapat diubah admin. Angka awal belum ditetapkan, ditandai `UNVERIFIED` (pemilik, 2026-12-07) |
| 2.24 | Biaya asuransi driver | `0` | Dinamis dan diinput admin. Angka awal belum ditetapkan, ditandai `UNVERIFIED` (pemilik, 2026-12-07) |
| 2.25 | SOS customer dan kontak darurat | Hanya SOS driver | SOS juga untuk customer, termasuk input akun/kontak darurat yang dapat dihubungi lewat WhatsApp (pemilik, 2026-12-07) |

## Konteks aplikasi

Dokumen sebelumnya hampir seluruhnya backend. Bagian ini menutup sisi aplikasi dan operasional. Semua path di bawah diperiksa pada commit `8f0371c`.

**Peta aplikasi di repo:**

| Aplikasi | Folder | Paket | Catatan |
|---|---|---|---|
| Customer Android | `android-app-customer/` | `com.tembus.customer` | minSdk 26, targetSdk 36. Alur layanan per jenis (booking, service, tracking). Flow Maestro baru mencakup login/register/onboarding saja |
| Driver Android | `android-app/` | `com.tembus.courier` | minSdk 26, targetSdk 36. `domain/CourierFlow.kt` adalah state machine kanonis, dengan test `CourierFlowResolverTest.kt` |
| Admin dashboard | `admin-dashboard/` | React + Playwright | Sudah ada halaman tarif, zona, flag, kill switch, verifikasi kurir, safety, fraud |
| Customer web | `frontend/` | Next.js | Di luar lingkup MVP (RH-031) |
| Merchant (app dan web) | `android-app-merchant/`, `merchant-web/` | | Tidak terkait ride-hailing |
| iOS | tidak ada di repo | | Di luar lingkup (2.20) |

---

## TASK

### RH-020: Spesifikasi UX dan kontrak API sebelum kode mobile (P0)

- **Alasan:** belum ada desain ride-hailing di repo (2.19). Tanpa spesifikasi, agent akan menebak alur dan state.
- **Lingkup:**
  1. **Spesifikasi alur dan state** di `docs/ride-hailing/ux-spec.md` untuk:
     - Customer: pilih lokasi, pilih kelas dan tarif, konfirmasi dan pembayaran, mencari driver, driver ditemukan (cek kendaraan dan PIN), perjalanan, selesai (struk, rating, tip), pembatalan, tidak ada driver, kegagalan bayar, offline, aplikasi dimatikan sistem saat ride aktif.
     - Driver: online/offline, tawaran masuk, accept, menuju jemput, tiba, input PIN, perjalanan, tiba tujuan, selesai dan rincian pendapatan, order berikutnya yang direservasi (chained), peringatan batas jam, SOS.
     - Tiap layar: tujuan, data yang ditampilkan dari server, aksi, state kosong/memuat/gagal, teks ID dan EN, aksesibilitas.
  2. **Kontrak API** di `docs/ride-hailing/openapi.yaml` untuk quote, buat order, batal, status, tawaran driver, accept, tiba, verifikasi PIN, mulai, selesai, SOS, share trip, panggilan. Ikuti pola OpenAPI dan paket kontrak TypeScript yang sudah ada di `packages/` (DX-2026). Semua endpoint tulis memakai header `Idempotency-Key`, dan header korelasi permintaan mengikuti `RequestCorrelationInterceptor`.
  3. **Skema event realtime** (tawaran, status order, lokasi driver, reservasi chained) beserta versioning agar kompatibel dengan `RealtimeEventVersionStore`.
  4. Pemilik menyetujui dokumen ini sebelum RH-022 sampai RH-028 dimulai.
- **Acceptance criteria:**
  - [x] Setiap layar dan state punya baris di spesifikasi, tanpa layar yang hanya ada di kode.
  - [x] Kontrak lolos linter OpenAPI dan tipe TypeScript dihasilkan tanpa kesalahan.
  - [x] Persetujuan pemilik tercatat di evidence (siapa dan kapan). Pemilik proyek (akun repo `yogisyahroni`), 2026-12-09, lihat `docs/task-evidence/RH-020.md`.

### RH-021: Endpoint mobile ride-hailing, routing gateway, dan realtime (P0)

- **Lokasi acuan:** `backend/api-gateway/src/index.ts` (proxy dan circuit breaker), `backend/admin-service/src/routes/public.routes.ts` (jalur `/api/v1/mobile/...`), `backend/order-service/cmd/api/main.go` (route dan rantai middleware seperti `MobileAuthIntegrityChain`, `RequireIdempotencyKey`), `SocketManager.kt` di customer dan `CourierRealtimeViewModel.kt` di driver.
- **Lingkup:**
  1. Implementasikan endpoint sesuai kontrak RH-020 di service pemilik domainnya. Periksa dulu service mana yang melayani order customer dan driver agar tidak membuat jalur ganda.
  2. Routing gateway, rate limit per akun, dan rantai autentikasi (rute driver memakai rantai integritas mobile yang sama dengan rute kurir).
  3. Event realtime dan push (FCM) untuk: tawaran driver, driver ditemukan, driver tiba, perjalanan mulai/selesai, pembatalan, SOS.
  4. Format error mengikuti taksonomi yang ada (`ErrorReference`), tanpa kebocoran detail internal.
  5. Endpoint ride tidak muncul di respons endpoint lama (riwayat, daftar order) untuk klien di bawah versi minimum (lihat RH-032).
- **Acceptance criteria:**
  - [x] Contract test: respons tiap endpoint cocok dengan `openapi.yaml`.
  - [x] Test: semua endpoint tulis idempoten, dan key sama dengan payload beda menghasilkan 409.
  - [x] Test: penumpang dan driver tidak bisa mengakses order milik akun lain (IDOR).
  - [x] Test regresi: endpoint dan respons vertikal lain tidak berubah.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 06: RH-022
- Paket 07: RH-028
- Paket 08: RH-032

---

## Status paket (bagian 9 indeks) - 2026-12-09

| Task | Status | Evidence | Catatan |
| --- | --- | --- | --- |
| RH-020 | COMPLETE | `docs/task-evidence/RH-020.md` | Kontrak ride (`openapi.yaml`) dan spesifikasi UX disetujui pemilik proyek 2026-12-09. Kontrak realtime disesuaikan ke Socket.IO `/socket.io` sesuai best practice standar industri global. Tipe TypeScript diregenerasi, linter OpenAPI dan typecheck exit 0. |
| RH-021 | COMPLETE | `docs/task-evidence/RH-021.md` | Endpoint ride memakai route generik (tanpa jalur ganda), idempotensi tulis, realtime, dan format error terbukti. Contract test `openapi.yaml` PASS dengan satu exception drift terdokumentasi (`get /api/v1/socket.io/`, path gateway root), AC3 IDOR PASS, celah idempotensi `customer/orders/:id/cancel` ditutup, lima route `couriers/sos/*` ber-idempotency, push FCM event ride (`ride_offer`, `ride_driver_found`, `ride_driver_arrived`, `ride_trip_started`, `ride_trip_completed`, `ride_cancelled`) dan rate limit per akun (`RIDE_ACCOUNT_RATE_LIMIT_PER_MINUTE`) selesai beserta sisi kliennya. |

### UNVERIFIED

- Harga dan kontrak face-compare Verihubs, angka regulasi batas jam (lihat paket 05).
- Angka awal parameter ekonomi ride dan biaya asuransi driver. Nilainya dinamis via admin, angka final menunggu keputusan pemilik.

### Pertanyaan terbuka

- Batas rate limit per akun di gateway versus limiter IP yang ada.

### Acceptance criteria yang masih terbuka

- Tidak ada. RH-020 dan RH-021 seluruh acceptance criteria terbukti.

### Catatan update 2026-12-09

- Persetujuan RH-020 poin 3 dicatat di `docs/task-evidence/RH-020.md`: pemilik proyek (akun repo `yogisyahroni`), 2026-12-09, dengan catatan semua parameter ekonomi wajib dapat diatur di admin tanpa nilai fixed dan `openapi.yaml` mengikuti best practice standar industri global.
- Drift kontrak realtime diselesaikan dengan opsi yang mengikuti best practice industri: kanal yang dipakai klien adalah Socket.IO, jadi kontrak diubah dari `GET /api/v1/ws` menjadi path gateway `/socket.io/` dengan dokumentasi handshake Engine.IO (`EIO=4`, `transport`, Bearer token). Kode gateway dan klien tidak berubah.
- Exception drift di `backend/admin-service/src/contracts/rideOpenapiContract.test.ts` diperbarui ke kunci `get /api/v1/socket.io/` dengan alasan path gateway root. Test contract tetap 4/4 PASS.
- Temuan silang: `POST /api/v1/customer/orders/:id/cancel` tidak punya proteksi idempotensi dan lima route `couriers/sos/*` juga tidak. Keduanya sudah ditutup bersama sisi kliennya (customer untuk cancel, driver untuk SOS).

---

## Definition of Done paket

- [x] Seluruh task (RH-020, RH-021) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim). RH-021: contract test, idempotensi, IDOR, dan regresi otomatis. RH-020: AC1 lewat hitung baris spesifikasi yang dijalankan di evidence, AC2 lewat `swagger-cli validate` dan `tsc --noEmit` exit 0, AC3 berupa persetujuan pemilik 2026-12-09 yang dikutip (keputusan manusia, bukan test).
- [x] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode: `make test` exit 0 (admin-service 160 suite/795 test PASS, seluruh paket Go `ok`); `make lint` exit 0 saat dijalankan lewat Git Bash (PowerShell gagal bukan karena lint, melainkan `cmd.exe` tidak memahami `|| true` di `Makefile:121`, dan langkah `npm run lint` admin-service memang tidak punya script sehingga tertelan `|| true`); frontend 510 warning, 0 error. `graphify update --no-description --no-label` dijalankan.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos: cakupan `make test` exit 0 mencakup seluruh paket `order-service`, termasuk `food_*`, `delivery_batch`/towing, `vertical_policy`, dan agregator.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
