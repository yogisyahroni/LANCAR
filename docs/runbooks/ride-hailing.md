# Ride Hailing - Operasional Harian (RH-034)

Prosedur untuk sinyal operasional ride-hailing: alert yang berbunyi, metrik
sumbernya, dan tindakan pertama yang harus diambil. Rollout bertahap dan kill
switch tidak ada di sini; prosedurnya ada di
[`ride-staged-release-and-rollback.md`](ride-staged-release-and-rollback.md).

Grup alert `tembus-ride-operations` di `observability/slo.yaml` hanya berisi
metrik yang benar-benar diekspos kode. Setiap alert di grup itu menunjuk nomor
bagian di dokumen ini, jadi menomori ulang bagian tanpa memperbarui deskripsi
alert akan membuat operator mendarat di prosedur yang salah.

## 1. Peta alert dan sumber metrik

| Alert | Metrik | Diekspos oleh | Bagian |
|---|---|---|---|
| `TembusRideSOSRaised` | `tembus_safety_sos_triggered_total` | admin-service `src/metrics.ts` | 3 |
| `TembusSafetyIncidentWriteFailures` | `tembus_safety_incident_write_failures_total` | admin-service `safety.controller.ts` | 3.1 |
| `TembusRideNoCourierFoundBurst` | `tembus_order_ride_no_courier_found_total` | order-service `order_monitor_worker.go` | 4 |
| `TembusRideBoardingPINLockBurst` | `tembus_order_ride_boarding_pin_locked_total` | order-service `postgres_order_transition_repository.go` | 4.2 |
| `TembusRideCallSessionsDegraded` | `tembus_call_sessions_degraded_total{reason}` | admin-service `orderCommunication.ts` | 5 |
| `TembusRidePromoBudgetExhausted` | `tembus_order_ride_promo_budget_{idr,used_idr,utilization_ratio}` | order-service `ride_pricing_repository.go` | 6 |
| `TembusCourierKYCProviderErrors` | `tembus_auth_courier_kyc_verifications_total{result,reason}` | auth-service `internal/observability` | 7 |

Semua metrik di atas diekspos pada endpoint `/metrics` masing-masing service.
Job scrape `order-service`, `admin-service`, dan `auth-service` ada di
`observability/prometheus.yml`. Job `admin-service` memakai
`metric_relabel_configs` dengan pola keep `tembus_(finops|safety|call)_.*`,
sehingga metrik baru di luar pola itu tidak akan terlihat oleh Prometheus.
Job `order-service` dan `auth-service` tidak memakai filter relabel.

Catatan tampilan: handler metrik admin-service mencetak semua counter di bawah
satu header `http_requests_total`, bukan di bawah nama aslinya. Nilai per
series tetap benar dan query Prometheus tidak terpengaruh; jangan mengira
metrik hilang hanya karena namanya tidak menjadi header di halaman `/metrics`.

## 2. Membaca alert sebelum bertindak

- `critical` berarti ada orang yang mungkin sedang dalam bahaya atau ada
  uang/insiden yang tidak tercatat. Perlakukan sebagai halaman, bukan tiket.
- `warning` berarti kapasitas, kualitas, atau anggaran bergerak ke arah salah.
  Boleh menunggu satu siklus evaluasi, tetapi harus ada pemilik.
- Alert ride memakai guard `and on()` untuk rasio dan anggaran. Bila guard
  gagal, series tetap ada dengan nilai 0 dan alert tidak berbunyi; itu
  disengaja supaya fitur yang memang tidak dialokasikan tidak memicu alarm.
- Silence hanya dengan nomor insiden dan masa berlaku. Jangan silence grup
  `tembus-ride-operations` secara keseluruhan.
- Waktu di database dan Prometheus adalah UTC. Jam dinding operasional WIB
  (UTC+7). Saat mencatat waktu respons, sebutkan zona waktunya.

## 3. SOS penumpang atau pengemudi

Alert: `TembusRideSOSRaised`, `severity: critical`, satu kejadian sudah cukup.

Sumber: `POST` SOS dari aplikasi penumpang atau pengemudi membuat baris
`safety_incidents` dengan `category = 'EMERGENCY_SOS'`, `severity = 'CRITICAL'`,
dan `escalation_state` bernilai `PENDING_PROVIDER` bila `EMERGENCY_PROVIDER_URL`
diset, atau `FALLBACK_INSTRUCTIONS` bila tidak. Counter
`tembus_safety_sos_triggered_total` membawa label `escalation_state` yang sama,
jadi dari alert saja sudah terlihat apakah panggilan ke penyedia darurat
berhasil dikonfigurasi.

SLA yang berlaku berasal dari `src/services/safetyIncidentPolicy.ts`:

| Severity | `sla_minutes` |
|---|---|
| `CRITICAL` | 1 |
| `HIGH` | 5 |
| `MEDIUM` | 30 |
| `LOW` | 240 |

`GET /admin/safety/incidents` mengembalikan antrean `state NOT IN
('RESOLVED','DISMISSED')`, urut severity lalu `sla_due_at`, dengan field
`sla_minutes` dan `sla_due_at` per baris. Role `cs_agent` boleh membaca daftar
dan detail; semua aksi di bawah butuh `super_admin`, `ops_security`, atau
`ops_admin`.

Langkah:

1. Buka `GET /admin/safety/incidents`. Cari baris `category = 'EMERGENCY_SOS'`
   paling baru dan catat jam UTC saat alert diterima.
2. Buka `GET /admin/safety/incidents/:id`. Periksa `latitude`, `longitude`,
   `location_accuracy_m`, `location_recorded_at`, `context`, dan
   `escalation_state`. Lokasi adalah lokasi saat SOS ditekan, bukan lokasi
   terakhir pengemudi.
3. Akui insiden sebelum menyelidiki:
   `PATCH /admin/safety/incidents/:id` dengan body
   `{"state":"ACKNOWLEDGED","note":"<apa yang sedang dilakukan>"}`.
   State yang diterima: `ACKNOWLEDGED`, `ESCALATED`, `RESOLVED`, `REOPENED`,
   `DISMISSED`. `ESCALATED` juga menulis `escalation_state = 'OPS_ESCALATED'`.
   Endpoint ini membutuhkan sesi dengan TOTP terverifikasi dan idempotency key.
4. Hubungi korban sesuai nomor pada `context` bila ada. Bila tidak ada nomor,
   gunakan kanal darurat yang berlaku di kota tersebut.
5. Bila korban masih di perjalanan dan perlu dihentikan, pakai
   `POST /admin/safety/incidents/:id/order-action` dengan
   `{"action":"PAUSE|HOLD|REASSIGN|RELEASE","reason":"<minimal 10 karakter>"}`.
   `PAUSE` menghentikan progres tanpa membatalkan order, `HOLD` menahan
   penyelesaian, `REASSIGN` hanya untuk leg yang belum diambil, `RELEASE`
   melepas kontrol. Aksi ini tidak mengubah status order; status order tetap
   bergerak lewat transisi normal.
6. Bila korban perlu dihubungi pihak lain, penumpang dapat membagikan tautan
   pelacakan: `POST /api/v1/customer/orders/:orderId/safety-share` (TTL 6 jam),
   dibuka di `GET /api/v1/safety/share/:token`, dicabut dengan
   `DELETE /api/v1/customer/safety-share/:tokenId`. Jangan pernah menyalin
   token share ke tiket, chat, atau dokumen; bagikan tautannya saja.
7. Unggah bukti bila ada: `POST /admin/safety/incidents/:id/evidence`
   (multipart, field `file`). Hanya `super_admin` dan `ops_security`.
   Pengunduhan bukti juga butuh TOTP.
8. Tutup dengan `PATCH` ke `RESOLVED` dan tulis ringkasan yang bisa dibaca
   orang berikutnya: apa yang terjadi, siapa yang dihubungi, jam berapa.
   `DISMISSED` hanya untuk laporan yang terbukti bukan insiden, dan tetap
   wajib beralasan.

Yang tidak boleh: menutup insiden tanpa kontak, mengubah `safety_incidents`
langsung di database, atau menyalin data korban ke luar sistem tiket.

## 3.1 Insiden keselamatan gagal disimpan

Alert: `TembusSafetyIncidentWriteFailures`, `severity: critical`.

Counter ini naik di `safety.controller.ts` pada tiga jalur: laporan penumpang
(`source="customer_incident"`), laporan pengemudi (`source="courier_incident"`),
dan SOS penumpang (`source="customer_sos"`). Artinya laporan sudah diterima
aplikasi tetapi tidak masuk `safety_incidents`, sehingga tidak ada yang bisa
ditindaklanjuti dari antrean.

Langkah:

1. Periksa kesehatan database admin-service lebih dulu: `GET /admin/health`
   dan log admin-service.
2. Cari log dengan penanda `SAFETY_INCIDENT_WRITE_FAILED` dan cocokkan
   `source` dengan label metrik.
3. Bila database tidak dapat ditulis, perlakukan setiap laporan yang masuk
   selama gangguan sebagai insiden manual: catat `order_id`, waktu, dan isi
   laporan dari log, lalu buat tiket insiden di luar sistem sampai penulisan
   pulih.
4. Bila hanya satu jalur yang gagal, periksa perubahan terakhir pada jalur itu.
   Jangan me-restart semua service sebelum tahu jalur mana yang rusak.
5. Setelah pulih, ulangi laporan yang tertangkap di log bila masih dalam
   jendela SLA. Jangan mengarang baris `safety_incidents` secara manual tanpa
   mencatat siapa yang memasukkannya.

## 4. Ride tanpa pengemudi (`no_courier_found`)

Alert: `TembusRideNoCourierFoundBurst`, `severity: warning`. Ambang 0.1 per
detik kira-kira 6 order per menit selama 15 menit.

Sumber: `order_monitor_worker.go` menaikkan
`tembus_order_ride_no_courier_found_total` setiap kali order ride berakhir
`no_courier_found`. Ini proksi permintaan yang tidak terlayani, bukan
kesalahan sistem. Lonjakan bisa berarti kota kehabisan armada, filter dispatch
terlalu sempit, atau promo berhenti menarik pengemudi.

Yang diperiksa, berurutan:

1. **Presence dan kesegaran lokasi.** Presence tidak otomatis segar. Ambang
   basi adalah `courier_presence_stale_after_seconds()` = 600 detik. Pengemudi
   yang aplikasinya di background bisa terlihat online tetapi tidak pernah
   masuk kandidat.
2. **Approval dan kelengkapan berkas.** Pengemudi dengan KTP, SIM, STNK, atau
   kendaraan yang belum `approved` tidak akan pernah masuk kandidat. Lihat
   bagian 7 bila alert KYC juga berbunyi.
3. **Batas jam kerja.** `driver_hour_limit_state` memblokir pengemudi yang
   sudah mencapai batas. Ini benar secara kepatuhan, jadi jangan diakali
   dengan mematikan pembatas.
4. **Zona dan jam sibuk.** Pecah metrik per kota/zona bila label tersedia;
   jangan menyimpulkan "seluruh Indonesia" dari satu kota.
5. **Anggaran promo.** Bila bagian 6 juga berbunyi, subsidi yang dijanjikan
   dispatch mungkin tidak tersedia.

Tindakan:

- Coba ulang pencocokan untuk order yang masih bisa diselamatkan:
  `POST /api/v1/orders/retry-matching?id=<orderId>`. Layanan hanya menerima
  order berstatus `no_courier_found` atau `searching`; status lain ditolak.
- Bila satu zona konsisten kehabisan armada, catat sebagai kekurangan pasokan
  dan eskalasikan ke operasi kota. Jangan menaikkan radius dispatch atau
  mematikan filter keselamatan tanpa persetujuan pemilik.
- Bila lonjakan terjadi tepat setelah rilis, bandingkan dengan
  `ride-staged-release-and-rollback.md` sebelum mengubah apa pun.

## 4.2 PIN naik kendaraan terkunci

Alert: `TembusRideBoardingPINLockBurst`, `severity: warning`, lebih dari 5
order terkunci dalam 15 menit.

Sumber: `postgres_order_transition_repository.go` menaikkan
`tembus_order_ride_boarding_pin_invalid_total` untuk setiap PIN salah dan
`tembus_order_ride_boarding_pin_locked_total` saat order masuk keadaan
terkunci. Transisi `driver_arrived -> on_trip` wajib PIN.

Kebijakan nyata ada di `internal/domain/boarding_pin.go`: batas percobaan
default 5 (dapat diubah lewat `RIDE_BOARDING_PIN_MAX_ATTEMPTS`), dan kunci
sementara default 15 menit. PIN hanya 4 angka, jadi salah dengar satu angka
adalah kejadian normal; lonjakan besar berarti PIN yang ditampilkan ke
penumpang tidak sama dengan yang dibacakan pengemudi, atau ada percobaan
menebak.

Langkah:

1. Ambil satu order yang terkunci dan bandingkan PIN yang terlihat oleh
   penumpang dengan yang dibacakan pengemudi. Jangan menampilkan PIN di tiket.
2. Periksa `ride_boarding_pin_events` untuk order tersebut: jumlah percobaan
   dan waktu tiap percobaan menunjukkan salah ketik berulang atau tebakan.
3. Bila penyebabnya tampilan PIN yang tidak sinkron, hentikan penambahan
   percobaan dan eskalasikan ke tim rilis; jangan meminta penumpang mencoba
   terus.
4. Tidak ada endpoint admin untuk membuka kunci. Tunggu `boarding_pin_locked_until`
   lewat, atau selesaikan lewat jalur pembatalan order yang ada. Jangan
   mengubah `boarding_pin_attempts`, `boarding_pin_locked_until`, atau
   `boarding_pin_hash` langsung di database, karena itu memutus jejak audit
   dan melewati kebijakan anti-tebakan.
5. Bila ada indikasi tebakan, catat `order_id` dan waktu, lalu eskalasikan ke
   antrean fraud di bagian 8.

## 5. Panggilan ride berjalan tanpa relay TURN

Alert: `TembusRideCallSessionsDegraded`, `severity: warning`, laju
`reason="no_relay"` di atas 0.02 per detik selama 15 menit.

Sumber: `orderCommunication.ts` menaikkan
`tembus_call_sessions_degraded_total{reason="no_relay"}` ketika sesi panggilan
dibuat tanpa relay TURN. Tanpa relay, panggilan masih tersambung bila kedua
pihak berada di jaringan yang sama, tetapi gagal di jaringan seluler.

Konfigurasi yang dibaca: `TURN_URLS` atau `COTURN_URLS`, lalu
`TURN_STATIC_USERNAME`/`TURN_STATIC_PASSWORD` atau
`COTURN_STATIC_AUTH_SECRET`, dengan masa berlaku kredensial
`TURN_TTL_SECONDS` (default 10 menit). Bila tidak ada satu pun yang diset,
server mengirim daftar ICE tanpa relay dan mencatat `no_relay`.

Langkah:

1. Periksa env service yang menangani panggilan. Jangan menempel nilai secret
   ke tiket atau chat.
2. Periksa apakah coturn hidup dan dapat dijangkau dari host yang menjalankan
   service. coturn diekspos pada port 9641 untuk metrik, tetapi job scrape
   Prometheus untuk coturn belum ada; untuk sementara verifikasi dilakukan
   manual.
3. Bila kredensial baru diputar, pastikan `TURN_TTL_SECONDS` lebih pendek dari
   masa berlaku kredensial agar sesi yang dibuat menjelang rotasi tidak
   memakai kredensial kedaluwarsa.
4. Bila coturn mati dan tidak bisa dihidupkan cepat, beri tahu CS bahwa
   panggilan lewat aplikasi mungkin gagal di jaringan seluler dan arahkan ke
   telepon biasa. Jangan menghapus alert atau menurunkan ambang untuk
   menyembunyikan gejala.

## 6. Anggaran promo ride hampir habis

Alert: `TembusRidePromoBudgetExhausted`, `severity: warning`, rasio pemakaian
minimal 0.9 selama 15 menit, dengan guard `budget_idr > 0`.

Sumber: `ride_pricing_repository.go` membaca `ride_promo_budgets` dan
mengekspos `tembus_order_ride_promo_budget_idr`,
`tembus_order_ride_promo_budget_used_idr`, dan
`tembus_order_ride_promo_budget_utilization_ratio`. Saat tidak ada anggaran,
rasio dilaporkan 1.0; karena itu alert dijaga `budget_idr > 0` supaya fitur
yang memang tidak dialokasikan tidak memicu alarm.

Anggaran diubah lewat `PUT /api/v1/admin/ride/promo-budget` dengan body
`{"period_month":"YYYY-MM","budget_idr":<integer>,"reason":"<alasan>"}`.
Nominal dalam rupiah penuh (integer), bukan desimal. Endpoint memakai
idempotency key `ride.promo_budget.set`.

Langkah:

1. Baca nilai `budget_idr`, `used_idr`, dan rasio saat ini. Bandingkan dengan
   laju pemakaian beberapa jam terakhir untuk memperkirakan kapan habis.
2. Putuskan bersama pemilik anggaran: menambah anggaran atau mengurangi promo.
   Jangan menurunkan `budget_idr` di bawah `used_idr`; database menolak lewat
   CHECK, dan menimpa angka pemakaian bukan tindakan operasional.
3. Catat keputusan dan alasannya di tiket. Perubahan anggaran adalah keputusan
   bisnis, bukan perbaikan teknis.
4. Bila anggaran habis di tengah jam sibuk dan tidak ada tambahan, beri tahu
   operasi kota bahwa subsidi berhenti; permintaan ride bisa turun atau
   `no_courier_found` naik (lihat bagian 4).

## 7. Verifikasi KTP pengemudi gagal di sisi vendor

Alert: `TembusCourierKYCProviderErrors`, `severity: warning`, lebih dari 3
`provider_error` dalam 30 menit.

Sumber: auth-service mengekspos
`tembus_auth_courier_kyc_verifications_total{result,reason}`. Nilai `result`:
`verified`, `request_error`, `review_required`, `rejected`, `provider_error`.
Reason kosong dilaporkan `unknown`. Alert hanya menghitung `provider_error`,
yaitu kegagalan vendor atau kredensial, bukan penolakan pengemudi.

Konfigurasi vendor yang dibaca: `VERIHUBS_APP_ID`, `VERIHUBS_API_KEY`,
`VERIHUBS_KTP_EXTRACT_URL`, `VERIHUBS_KTP_VERIFY_URL`,
`VERIHUBS_FACE_MATCH_URL`.

Langkah:

1. Baca label `reason` pada metrik untuk memisahkan kegagalan kredensial,
   timeout, dan respons vendor yang tidak valid.
2. Periksa status vendor dan masa berlaku kredensial. Jangan menempel kunci ke
   tiket.
3. Verifikasi bersifat fail-closed: pengemudi tanpa verifikasi tidak akan
   pernah masuk kandidat dispatch. Karena itu kegagalan vendor adalah
   kekurangan pasokan, bukan hanya masalah onboarding.
4. Batas percobaan pengemudi adalah 3 kali, setelah itu masuk review manual.
   Jangan meminta pengemudi mengulang tanpa batas; bila vendor bermasalah,
   tahan antrean dan catat pengemudi yang terkena untuk ditinjau setelah
   pulih.
5. Bila kegagalan berkepanjangan, eskalasikan ke pemilik untuk keputusan
   jalur manual. Jangan menandai pengemudi sebagai terverifikasi tanpa bukti.

## 8. Antrean fraud dan integritas

Dua antrean berbeda, keduanya baca-saja untuk peninjauan awal:

- `GET /admin/gps/fraud-reviews` membaca `courier_gps_violations` yang ditulis
  tracking service dari telemetri integritas sisi server. Filter `action`
  (`TEMP_SUSPEND_1H`, `TEMP_SUSPEND_24H`, `MANUAL_REVIEW`) dan `risk_level`
  (`SUSPICIOUS`, `FAKE_GPS_DETECTED`) hanya menyaring, tidak memutuskan.
  Dashboard tidak pernah menulis status penegakan.
- `GET /admin/risk/reviews` dan `GET /admin/risk/reviews/:id` untuk antrean
  risiko umum. Resolusi lewat `POST /admin/risk/reviews/:id/resolve` dengan
  TOTP dan idempotency key.

Keduanya butuh `super_admin`, `ops_security`, atau `ops_admin`.

Aturan bisnis yang mengikat: kecurigaan tidak pernah membatalkan perjalanan.
Order tetap berjalan dan penumpang tetap dilayani; yang ditahan hanya
subsidi/insentif, dan penangguhan akun hanya boleh diputuskan manusia setelah
meninjau. Ringkasan perilaku ini ada di
`backend/order-service/internal/domain/ride_incentive_fraud.go`.

Berapa yang ditahan bisa dibaca tanpa masuk ke mesin, dari `/metrics`
order-service:

- `tembus_order_ride_incentive_holds_total` — jumlah keputusan tahanan sejak
  proses hidup.
- `tembus_order_ride_incentive_held_idr_total` — jumlah rupiah yang ditahan.
- `tembus_order_ride_incentive_hold_signals_total{signal="..."}` — pecahan per
  pemicu. Nilainya sama dengan konstanta di `ride_incentive_fraud.go`:
  `short_trip_repeat`, `same_pair_repeat`, `gps_integrity_on_incentive`,
  `pickup_incentive_harvest`, `boarding_pin_lockout_repeat`,
  `route_deviation_repeat`. Angka agregat saja tidak memberi tahu apakah tahanan
  berasal dari GPS atau dari pengulangan trip pendek.

Ini **bukan** alert dan tidak seharusnya dipasangi paging: tahanan adalah
keputusan bisnis yang menunggu tinjauan manusia, bukan kegagalan sistem.
Gunakan untuk menjawab "berapa yang kita tahan minggu ini dan karena apa"
sebelum meninjau antrean di atas. Tahanan bernominal nol tetap terhitung sebagai
tahanan, tetapi tidak menambah angka rupiah — angka itu dibaca sebagai eksposur.

## 8.1 Antrean banding abuse (RH-017)

Banding pengemudi atas eskalasi abuse punya tenggat berlapis, dan ketiganya
berasal dari domain yang sama (`internal/domain/ride_driver_disclosure.go`),
bukan dari angka di alert:

- **72 jam** — target internal (Perpres 27/2026 Pasal 19). Melewatinya bukan
  pelanggaran, tetapi harus terlihat.
- **134,4 jam** — 80% dari tenggat keras. Di sinilah `sla.Alert` bernilai true
  dan alert `TembusRideAppealNearHardLimit` menyala. Satu-satunya alert di
  antrean ini yang **critical**.
- **168 jam** — tenggat keras 7 hari. Melewatinya adalah kegagalan kepatuhan.

Angka antrean dibaca dari `/metrics` order-service:

- `tembus_order_ride_appeal_queue_open` — jumlah banding yang menunggu
  keputusan **sekarang**. Ini gauge, bukan counter: nilainya naik-turun dan
  kembali nol ketika antrean kosong.
- `tembus_order_ride_appeal_queue_oldest_hours` — umur banding tertua, dalam
  jam. Nol saat antrean kosong.
- `tembus_order_ride_appeal_queue_near_sla` — jumlah banding yang sudah masuk
  jendela peringatan. Definisi "mendekati" sengaja memakai `sla.Alert` milik
  domain, supaya angka alarm dan angka yang dilihat operator tidak berasal dari
  dua definisi berbeda.

Nilainya dipublikasikan saat antrean dibaca (`GET /ride/abuse/appeals/pending`),
karena itulah satu-satunya saat panjang antrean benar-benar diketahui tanpa
kueri tambahan. Konsekuensinya yang perlu diketahui saat membaca dashboard:
**gauge tidak bergerak bila tidak ada yang membuka antrean**. Pada sistem yang
antreannya jarang dibuka, angka ini bisa tertinggal; alternatifnya adalah
pekerja yang menghitung ulang secara berkala, yang belum ada.

Dua alert lain menandakan hal berbeda dan jangan dicampur:

- `TembusRideAppealQueueAging` (≥24 jam, warning) — satu banding menua. Tindakan:
  putuskan atau tugaskan yang tertua.
- `TembusRideAppealQueueBacklog` (≥20 terbuka selama 1 jam, warning) — kapasitas
  peninjauan kurang. Tindakan: tambah peninjau, jangan meninjau satu per satu.

Layarnya di admin web: `/ride-appeals`. Menampilkan antrean terlama lebih dulu,
sisa waktu SLA dari server, dan formulir keputusan yang menolak kirim tanpa
catatan. Gerbang perannya `domain.IsAdminRole` di handler `Pending`, bukan di
rute — jadi peran yang ditolak melihat penolakan, bukan antrean kosong.

## 9. Rollback dan kill switch

Jangan menduplikasi prosedur di sini. Untuk menghentikan order ride baru:

1. Baca `ride-staged-release-and-rollback.md` bagian 1 dan 3.
2. Kill switch ada di `feature_flags` dengan kategori `experience_kill_switch`
   dan discope ke `ride_hailing`, bukan `can_ride`. `CreateOrder`
   menormalkan lewat `domain.FeatureFlagKeyForModel`; switch yang discope ke
   `can_ride` tidak akan pernah cocok.
3. Switch menghentikan order baru, tidak menghentikan perjalanan yang sedang
   berjalan. Perjalanan aktif tetap harus diselesaikan atau dibatalkan lewat
   jalur normal.
4. Jalankan rehearsal `TestRideKillSwitchDrill` sebelum dan sesudah perubahan
   yang menyentuh gate order.

## 10. Batas yang diketahui

- Job scrape coturn belum ada, jadi kesehatan relay TURN diverifikasi manual.
- Metrik PIN dihitung di dalam transaksi. Bila transisi gagal dan rollback,
  counter tetap bertambah; angka tersebut adalah sinyal percobaan, bukan bukti
  order benar-benar terkunci.
- Belum ada endpoint admin untuk membuka kunci PIN. Satu-satunya jalan adalah
  menunggu kunci kedaluwarsa atau membatalkan order lewat jalur normal.
- Dashboard ride yang ada (`ride-shadow-mode.json`, `slo-dashboard.json`,
  `tembus-overview.json`) tidak memuat seluruh panel di dokumen ini. Alert dan
  query di atas adalah sumber kebenaran sampai panel khusus ride operations
  dibuat.
