# Checklist Go-Live untuk Pemilik (WP-46)

Dokumen ini hanya berisi tindakan yang membutuhkan pemilik, server, kunci provider,
keputusan hukum, perangkat fisik, atau akun toko aplikasi. Agent tidak mengeksekusi
butir di bawah dan tidak menyatakan produksi siap sebelum pemilik menandatangani.
Semua nilai rahasia tetap di secret manager/VPS dan tidak boleh ditulis di dokumen ini.

Status awal seluruh butir: **NOT_RUN / UNKNOWN**.

## 1. Server dan secret

1. Provision server produksi dan reverse proxy TLS (80/443) sesuai
   `docs/VPS_SECURITY_RUNBOOK.md` dan `docs/SECURITY_PRODUCTION_VPS_TASKS.md`.
2. Ganti seluruh secret default: `JWT_SECRET`, `JWT_REFRESH_SECRET`,
   `POSTGRES_PASSWORD`, `RABBITMQ_DEFAULT_PASS`, `REDIS_PASSWORD`,
   `INTERNAL_API_KEY`, `OTP_HASH_PEPPER`, `RIDE_BOARDING_PIN_PEPPER`,
   `RIDE_BOARDING_PIN_ENC_KEY`, `RIDE_AUDIO_ENC_KEY`, `EVENT_ACTOR_PSEUDONYM_KEY`,
   `MAPS_CREDENTIAL_ENCRYPTION_KEY`, `DEVELOPER_WEBHOOK_ENCRYPTION_KEY`. Daftar lengkap
   variabel ada di `.env.example` dan `docs/CONFIG-VARIABLES.md`.
3. Pastikan file secret production hanya ada di VPS dengan permission ketat (`600`/`640`),
   tidak masuk Git, image, log, atau evidence.
4. Aktifkan backup harian off-host dan uji restore drill mengikuti
   `docs/backup-restore-2026.md` (target 3-2-1-1-0, RTO dan RPO terukur).
5. Jalankan `python scripts/config_doctor.py --env-file /opt/tembus/secrets/.env.production`
   dan `scripts/ops/verify-vps-security.sh` di VPS.

- **Lokasi:** `/opt/tembus/secrets/.env.production`, `/opt/tembus/app`, GitHub environment
  `production`/`staging`, dan secret provider di akun masing-masing.
- **Verifikasi:** `config_doctor.py` exit 0 tanpa mencetak nilai secret;
  `verify-vps-security.sh` lulus; `curl -sf https://<domain>/health` 200; backup drill
  pada job `restore-drill` atau lokal mencetak `RESTORE_DRILL_OK`.

## 2. Kunci provider

1. **SMS/OTP (Zenziva):** isi `OTP_PROVIDER=zenziva`, `ZENZIVA_USER_KEY`,
   `ZENZIVA_API_KEY`, `ZENZIVA_SMS_SENDER_ID`/`ZENZIVA_WHATSAPP_SENDER`, dan
   `ZENZIVA_WEBHOOK_SECRET`; pastikan saldo/kuota cukup untuk lonjakan pendaftaran.
2. **FCM (push):** isi `FIREBASE_PROJECT_ID` dan `FIREBASE_SERVICE_ACCOUNT` atau
   `FIREBASE_SERVICE_ACCOUNT_B64` (satu baris JSON), plus varian customer/courier bila
   memakai project berbeda; siapkan `google-services.json` untuk build Android.
3. **Maps (TomTom):** isi `TOMTOM_SERVER_API_KEY` untuk backend, `TOMTOM_WEB_API_KEY`
   untuk web, dan `TOMTOM_ANDROID_COURIER_API_KEY`/`TOMTOM_ANDROID_CUSTOMER_API_KEY`
   untuk Android. Batasi tiap key di dashboard TomTom: web dengan HTTP referrer,
   Android dengan package name + SHA-1/SHA-256, server tanpa key publik. Isi juga
   `MAPS_CREDENTIAL_ENCRYPTION_KEY` untuk penyimpanan kredensial runtime admin.
4. **Payment:** untuk Midtrans, ubah `MIDTRANS_ENV=production`, isi
   `MIDTRANS_SERVER_KEY`/`MIDTRANS_CLIENT_KEY` production dan URL finish HTTPS. Bila
   memakai DOKU, isi `DOKU_ENV=production`, `DOKU_CLIENT_ID`, `DOKU_SECRET_KEY`,
   `DOKU_BASE_URL` production; aktifkan payout Kirim DOKU hanya setelah akun/partner
   dan saldo deposit terverifikasi.
5. **KYC (Verihubs):** isi `VERIHUBS_APP_ID`, `VERIHUBS_API_KEY`, set
   `LIVENESS_DRIVER=verihubs` dan `KTP_DRIVER=verihubs`; tanpa kredensial service tetap
   memakai driver mock dan tidak boleh dipakai untuk produksi.
6. **Storage dan observability:** isi kredensial S3/R2 (`AWS_*`, `S3_BUCKET_NAME`,
   `R2_*`) dan `SENTRY_DSN` bila dipakai; port database/Redis/RabbitMQ management tidak
   boleh terbuka ke publik.

- **Lokasi:** secret manager/VPS `.env.production`; dashboard Zenziva, Firebase,
  TomTom, Midtrans/DOKU, Verihubs, S3/R2; CI secrets untuk build Android.
- **Verifikasi:** kirim OTP nyata ke satu nomor uji, terima push FCM di perangkat,
  tampilkan peta dan rute dengan key terbatas, lakukan satu transaksi sandbox/production
  kecil lalu cek webhook dan status order, jalankan satu verifikasi KYC uji. Catat hasil
  di evidence masing-masing provider tanpa menyalin kredensial.

## 3. Tindakan hukum dan kepatuhan

1. Publikasikan Syarat dan Ketentuan serta Kebijakan Privasi yang dapat diakses publik
   sebelum pendaftaran toko aplikasi.
2. Finalkan naskah perjanjian kemitraan merchant/kurir dan tinjau batas 8% untuk paket
   dan makanan bersama penasihat hukum.
3. Konfirmasi kewajiban BPJS dan asuransi penumpang untuk layanan ride.
4. Konfirmasi izin dompet digital dan kewajiban penyelenggara pembayaran sebelum fitur
   saldo/refund otomatis diaktifkan.
5. Lengkapi DPIA dan kepatuhan PDP (lihat `docs/legal/DPIA-DRAFT.md`,
   `docs/legal/BIOMETRIC_DATA_POLICY.md`, `docs/legal/DATA_RETENTION_SCHEDULE.md`),
   termasuk persetujuan biometrik KYC dan retensi data.
6. Selesaikan KBLI dan pendaftaran PSE di OSS.

- **Lokasi:** halaman T&C/Privacy aplikasi web dan toko aplikasi; `docs/legal/`;
  konsultan hukum/pajak pemilik.
- **Verifikasi:** T&C dan Privacy dapat dibuka tanpa login; pemilik menandatangani
  daftar keputusan hukum dan menyimpan bukti persetujuan di luar repo. Agent tidak
  memberi nasihat hukum.

## 4. Uji perangkat fisik

1. Jalankan butir yang belum selesai di `docs/DEVICE_TEST_BACKLOG.md`, termasuk RH-012
   (panggilan TURN jaringan seluler), RH-024 (PIN naik dan notifikasi FCM), RH-026/027/028
   (identitas kurir, tawaran ride latar belakang, alur ride penuh kurir), dan RH-033
   (skenario dua perangkat).
2. Untuk setiap butir, catat tanggal, perangkat, versi aplikasi, hasil, dan bukti
   (log/tangkapan layar) lalu pindahkan ke evidence task terkait dan perbarui tabel
   backlog.

- **Lokasi:** `docs/DEVICE_TEST_BACKLOG.md` dan `docs/task-evidence/RH-*.md`; perangkat
  Android fisik dengan SIM seluler.
- **Verifikasi:** baris backlog ditandai hasil dan dicoret sesuai instruksi bagian
  "Setelah uji dijalankan"; tidak ada lagi butir perangkat P0 berstatus NOT_RUN.

## 5. Listing toko aplikasi

1. Siapkan akun Google Play Console (dan App Store Connect bila ada target iOS),
   listing tiga aplikasi Android (customer, courier, merchant), deskripsi, ikon, dan
   classification.
2. Isi formulir Data Safety dan privacy policy URL; cocokkan dengan data yang benar-benar
   dikumpulkan (lihat `docs/legal/DATA-INVENTORY.md`).
3. Build release dengan keystore produksi, `google-services.json` dari pemilik, versi
   minimum yang didukung, dan certificate pinning SHA-256 untuk domain produksi.
4. Unggah ke track closed testing/TestFlight terlebih dahulu, minta persetujuan pemilik,
   baru naikkan ke production bertahap.

- **Lokasi:** Google Play Console/App Store Connect; `android-app/`,
  `android-app-customer/`, `android-app-merchant/`; `docs/DEVICE_TEST_BACKLOG.md`;
  `docs/architecture/api-versioning-policy.md`.
- **Verifikasi:** build release terpasang dari toko aplikasi di perangkat uji, login dan
  alur kritikal berjalan, tidak ada mode debug, versi minimum terbaca dari
  `GET /api/v1/system/latest-version?type=customer|courier|merchant`.

## 6. Kalibrasi ambang

1. Kumpulkan data pilot untuk ambang yang masih berlabel UNVERIFIED di `.env.example`
   dan `system_configs`: batas jam driver (`DRIVER_MAX_ONLINE_MINUTES`,
   `DRIVER_REQUIRED_BREAK_MINUTES`, `DRIVER_WARNING_RATIO`), rate limit OTP/order/upload/
   tracking, `PAYMENT_INTENT_TTL_SECONDS`, tarif/komisi/biaya tunggu, dan ambang refund.
2. Ubah nilai lewat konfigurasi yang berlaku (admin UI/`system_configs`/env), bukan
   literal kode. Catat alasan dan data pilot di `docs/decisions/`.
3. Putuskan aktivasi refund otomatis dan fitur berisiko hanya setelah ambang dan batas
   eksposur disetujui.

- **Lokasi:** `system_configs` melalui layar admin, `.env.production` untuk fallback env,
  `docs/decisions/`, `docs/config/` bila ada.
- **Verifikasi:** perubahan ambang tercatat di audit admin, test 429 dan `Retry-After`
  lulus untuk limit baru, ambang driver memicu `forced_offline` pada sesi uji, dan
  tidak ada perubahan yang memerlukan deploy kode.

## 7. Urutan peluncuran per vertikal dengan flag

Flag disimpan di tabel `feature_flags` dan diubah lewat admin UI dengan audit
`feature_flag_logs`; evaluasi memakai `mode` (`off`/`on`/`percentage`), `market_codes`,
`min_app_version_code`, dan mengembalikan `evaluation_revision`. Flag tidak boleh
mengubah kebenaran uang/order/auth di backend.

1. Pastikan staging lokal lulus `make staging-local` (compose, migrasi, seed, smoke,
   k6, E2E), staging nyata lulus job deploy + k6 + E2E + kontrak Core Part A, backup
   restore drill lulus, dan checklist bagian 1 sampai 4 selesai.
2. Aktifkan `model_p2p=true` untuk kurir dan paket kota; biarkan `model_two_legs` dan
   `model_three_legs` tetap `false` sampai uji operasional relay selesai.
3. Untuk ride, mulai dengan `ride_shadow_mode=true` dan `ride_hailing`/`ride_hailing_enabled`
   pada persentase kecil per market, naikkan bertahap setelah error rate, cancel, OTP,
   dan keluhan terkendali. Matikan flag segera bila ambang insiden terlampaui.
4. Untuk food, aktifkan `food_delivery` hanya setelah merchant siap; atur
   `customer_food_entry` dan `merchant_menu_entry` selaras dan naikkan persentase per
   zona.
5. Umumkan peluncuran publik per wilayah setelah minimal satu siklus pilot lulus dan
   pemilik memberi persetujuan tertulis.

- **Lokasi:** admin dashboard menu feature flags, tabel `feature_flags` dan
  `feature_flag_logs`; `docs/contracts/feature-flags-2026.md`;
  `docs/architecture/api-versioning-policy.md`.
- **Verifikasi:** setiap perubahan flag tercatat di audit dengan alasan dan rencana
  rollback; `evaluation_revision` naik; endpoint publik mengembalikan evaluasi yang
  benar per actor/market; mematikan flag menghentikan entry point tanpa merusak order
  aktif; rollback cukup dengan mengubah flag tanpa deploy.

Catatan: daftar key flag di atas adalah key yang ada di database lokal saat checklist
disusun; pemilik wajib memverifikasi key final di admin UI sebelum mengaktifkannya.
