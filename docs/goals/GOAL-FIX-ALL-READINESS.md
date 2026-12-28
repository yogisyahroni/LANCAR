# GOAL FIX-ALL READINESS — LANCAR

Tujuan: menutup semua celah kesiapan produksi yang terukur di repo (di luar uji perangkat fisik dan tindakan pemilik), supaya
setelah goal ini cukup konfigurasi server dan aplikasi siap dipakai. Dokumen ini mengatur ulang Fase 1, 2, 3, dan 5 dari
`GOAL-PROD-READINESS` menjadi paket kerja (WP) yang bisa dibagi ke beberapa agent. Fase 4 (Market Launch Readiness) dan Fase 4B
(low-effort dan refund otomatis) tetap memakai blok goal yang sudah ada dan dirujuk di WP-50 dan WP-51.

Progres dicatat di `docs/goals/GOAL-FIX-ALL-PROGRESS-<agent>.md`; indeksnya `docs/goals/GOAL-FIX-ALL-PROGRESS.md`.

---

## 0. ATURAN KERJA (WAJIB)

1. Baca `AGENTS.md` bagian 0, 14, 15, 16, 17 sebelum mulai. Ikuti: satu agent satu area, `git pull --rebase` sebelum push,
   jangan `git add -A`, klaim TASK-ID di `docs/agent/claims/`, permintaan lintas area lewat `docs/agent/handoff/`, perubahan
   uang, authz, data pribadi, dan migrasi diberi tag `[REVIEW:...]` dan masuk `docs/agent/review-queue/`. Builder tidak pernah
   menandai COMPLETE (§17.4).
2. Tidak boleh menebak (§16). Setiap klaim berlabel VERIFIED / INFERRED / ASSUMED / UNKNOWN dengan sumber. Temuan lama di
   dokumen ini adalah petunjuk, bukan fakta: verifikasi ulang di kode sebelum bekerja. Klaim negatif butuh positive control
   dan dua metode. Hasil pencarian kosong dari pola yang tidak didukung bukan nol.
3. Gunakan struktur yang ada. Tidak ada tabel paralel, tidak menyentuh `ledger_entries`, tidak menurunkan floor, maxSkips, atau
   ratchet.
4. Tiap WP berakhir dengan: test gagal dulu, perbaikan akar masalah, test regresi, `make test`, `make lint`,
   `validate_task_evidence.py`, CI hijau pada SHA akhir, tabel Claims di evidence, dan Party matrix bila lebih dari satu aktor (§15).
5. Status WP: TODO, CLAIMED, IN_PROGRESS, PARTIAL (masih ada kerja lokal), VERIFIED (tanda tangan VERIFIER), BLOCKED (alasan dan
   pemilik).
6. Yang butuh server, kunci provider, perangkat, atau keputusan hukum ditandai BLOCKED dengan langkah untuk pemilik. Jangan
   menunggu: lanjut ke WP lain.

Peta area (§14.3): A order-service; B payment-service dan merchant-service; C auth, notification, support-ai,
developer-platform; D admin-service dan admin-dashboard; E frontend, merchant-web, landing-page; F tiga aplikasi Android. LEAD
memegang berkas bersama dan infra: `ci/*.json`, workflow, Makefile, indeks, graphify, vault. Layanan tanpa pemilik di peta
(ads, search, integration-gateway, routing, ml, datalake, api-gateway) dipegang LEAD atau ditugaskan sementara lewat handoff.

---

## 1. GELOMBANG DAN URUTAN

| Gelombang | Isi | Syarat mulai |
|---|---|---|
| W0 | WP-00 sampai WP-03 (fondasi dan P0 hotfix) | langsung |
| W1 | WP-10 sampai WP-16 (keamanan dan integritas backend), paralel per area | WP-01 dan WP-02 selesai atau sedang jalan |
| W2 | WP-20 sampai WP-26 (kontrak, front-end, Android), paralel per area | WP-02 selesai |
| W3 | WP-30 sampai WP-33 (pengujian dan performa) | WP-10 dan WP-20 berjalan |
| W4 | WP-40 sampai WP-46 (operasional dan rilis) | langsung untuk WP-40, WP-41, WP-42 |
| W5 | WP-50, WP-51 (fitur terencana, rujuk goal lama) | semua P0 W1 VERIFIED |
| W6 | WP-60 (penutup) | semua WP lain selesai atau BLOCKED beralasan |

Prioritas: P0 uang, keamanan, identitas, keselamatan, dan rute yang memblokir onboarding; P1 alur inti tiap vertikal;
P2 pelengkap.

---

## W0. FONDASI DAN P0 HOTFIX

### WP-00 Baseline dan proses (LEAD, P0)

- Regenerasi `docs/PRODUCTION-READINESS-MATRIX.md` dari sumber terukur (inventaris rute, evidence, daftar layar, antrean
  review). Buat skrip `scripts/readiness-matrix.py` agar matriks bisa dibangun ulang, bukan ditulis tangan. Tampilkan tanggal
  pengukuran dan HEAD.
- Pastikan `docs/agent/{claims,handoff,review-queue,verification}/README.md` ada dan memuat format berkas.
- Buat `docs/agent/REVIEW-DIGEST.md`: ringkasan butir antrean review (tag, area, apa yang berubah, bukti, tindak yang diminta
  dari pemilik, tautan commit dan test) supaya pemilik bisa meninjau dalam satu sesi. Dihasilkan skrip, diperbarui tiap ronde.
- Konsolidasikan berkas progres: satu indeks `docs/goals/GOAL-FIX-ALL-PROGRESS.md` yang menaut ke berkas per agent.
- DoD: matriks dibangun ulang oleh skrip dengan hasil yang sama saat dijalankan dua kali; digest memuat semua entri review.

### WP-01 [P0] Routing gateway untuk rute identitas kurir (area C, bekerja dengan LEAD)

- Latar (INFERRED, verifikasi dulu): auth-service mendaftarkan `/api/v1/couriers/verify-liveness` dan `verify-ktp`
  (`auth-service/cmd/api/main.go:472-473`), sedangkan gateway mengarahkan seluruh `/api/v1/couriers` ke order-service
  (`api-gateway/src/index.ts:213-216`, `:1185-1196`) yang tidak mendaftarkannya. Progres menyebut 3 dari 6 rute identitas
  kurir sudah terjangkau; tentukan keadaan sebenarnya per rute dengan permintaan nyata lewat gateway.
- Langkah: (1) daftar semua rute identitas kurir yang dipanggil aplikasi kurir (`TEMBUSApiService.kt`) dan admin; (2) uji tiap
  rute lewat gateway di stack lokal (bukan port service); (3) tambahkan aturan gateway yang lebih spesifik sebelum blok
  `/api/v1/couriers`, mengikuti pola `/api/v1/users/me` (`index.ts:947-967`); (4) test gateway untuk tiap rute (diteruskan ke
  service yang benar, tidak 404); (5) catat di `docs/bug-sweep/BUG-GATEWAY-COURIER-IDENTITY-UNROUTED.md`.
- DoD: setiap rute identitas kurir yang dipanggil klien menjawab non-404 lewat gateway di stack lokal; test gateway lulus;
  antrean review diisi (`[REVIEW:authz]`).

### WP-02 [P0] Uji keterjangkauan semua rute yang dipanggil klien (LEAD, area C, E)

- Tujuan: menutup kelas bug "rute ada di service tapi tidak terjangkau dari klien" untuk selamanya.
- Langkah: (1) bangun skrip statis yang membaca tabel routing gateway, konfigurasi nginx tiap aplikasi web
  (`admin-dashboard/nginx.conf`, `merchant-web/nginx.conf`, customer web), dan pendaftaran rute tiap service; (2) cocokkan
  dengan inventaris panggilan klien (514 panggilan web, 300 endpoint Android); (3) hasilkan
  `docs/bug-sweep/ROUTE-REACHABILITY.md` per panggilan: klien, path, metode, nginx, gateway, service, status (TERJANGKAU /
  TIDAK TERJANGKAU / UNKNOWN); (4) tambahkan uji runtime di stack lokal untuk rute P0 yang menegaskan non-404 lewat gateway;
  (5) pasang gerbang CI yang gagal bila ada panggilan klien tanpa jalur ke service pendaftar (dengan baseline yang hanya boleh
  turun); (6) periksa `merchant-web/nginx.conf` yang tidak punya `location /api/` (UNKNOWN): tentukan apakah merchant web
  dilayani lewat proksi lain.
- DoD: tidak ada baris TIDAK TERJANGKAU untuk P0 dan P1; UNKNOWN punya penyelesaian tertulis; gerbang CI terpasang dan terbukti
  gagal pada masukan rusak (§31.1).

### WP-03 Keputusan pemilik yang menghalangi (LEAD, P1)

- Dua panggilan customer-web tanpa padanan backend: `POST /auth/web/orders/resi/bulk/generate`
  (`frontend/src/app/(portal)/resi/page.tsx:156`) dan `GET /auth/web/orders/resi/bulk/download` (`:204`). Tulis
  `docs/decisions/RESI-BULK.md` berisi dua opsi (bangun backend dengan struktur yang ada, atau nonaktifkan fitur di UI di
  belakang flag dengan pesan jelas). Default ASSUMED: nonaktifkan di belakang flag sampai pemilik memutuskan, supaya tidak ada
  tombol yang mengarah ke 404.
- DoD: tidak ada tombol aktif yang memanggil rute tanpa padanan; keputusan pemilik tercatat.

---

## W1. KEAMANAN DAN INTEGRITAS BACKEND (paralel per area)

### WP-10 Penegakan metode HTTP di semua rute (area A, B, C, D, LEAD)

- Latar: banyak handler menerima metode apa pun (wallet, BNPL, dua handler order, rute dashboard). Di auth-service 10 dari 34
  rute sudah dijaga, 24 belum.
- Langkah per service: (1) daftar rute tanpa penjaga metode (inventaris heuristik wajib diverifikasi tangan, skripnya pernah
  salah tiga kali); (2) metode sebenarnya diambil dari pemanggil nyata (kode klien atau test), bukan ditebak; (3) tambahkan
  penjaga, test merah dulu yang menunjukkan respons salah (mis. 400 atau 401 untuk metode salah) lalu 405 sesudahnya;
  (4) mutasi: hapus penjaga, pastikan test gagal.
- Gerbang: test yang gagal bila ada pendaftaran rute baru tanpa penjaga metode (baseline hanya turun). Perluas penjaga yang
  sudah ada untuk rute uang ke semua rute.
- DoD: auth-service 24 rute tersisa tertutup; order, merchant, payment, notification, ads, search, integration-gateway,
  developer-platform, dan support-ai punya hitungan rute tanpa penjaga yang terbukti nol atau berstatus pengecualian beralasan.

### WP-11 Kelengkapan idempotency dan jalur uang (area B, A, D)

- Langkah: (1) matriks `docs/bug-sweep/IDEMPOTENCY-MATRIX.md` memetakan semua operasi uang di seluruh service (admin-service
  23 rute sudah ada) ke strategi idempotency; (2) tutup yang belum: payout, refund, settlement, top-up, webhook provider,
  kuota insentif; (3) test replay dan konkurensi per operasi; (4) klien yang memicu operasi uang mengirim kunci idempotency
  (admin payout sudah; periksa Android kurir dan customer).
- DoD: tiap operasi uang punya kunci idempotency teruji (N pemanggil menghasilkan satu efek) dan invarian ledger seimbang di
  akhir tiap skenario.

### WP-12 Kontrak galat dan kebocoran informasi (semua area)

- Latar: order-service sebelumnya membocorkan teks galat internal di 51 titik (sudah ditutup dan dijaga pemindai). Service
  lain belum disapu.
- Langkah: terapkan pemindai sumber yang sama ke semua service dan front-end; satu format galat standar; tidak ada stack
  trace, SQL, atau `err.Error()` di respons; tidak ada PII di log (uji dengan pemindai pola).
- DoD: pemindai terpasang di CI dengan baseline nol; format galat seragam di kontrak OpenAPI.

### WP-13 Peta circuit breaker dan timeout (LEAD, area C)

- Latar: `cb_helper.go` ada di integration-gateway; cakupan ke FCM, TomTom (routing-service), S3, payment-service langsung,
  dan email belum terverifikasi.
- Langkah: inventaris semua panggilan keluar (host, service, timeout, retry, breaker); bungkus yang belum; fallback eksplisit;
  metrik state breaker; test (gagal berulang membuat breaker terbuka, tidak ada panggilan, half-open memulihkan).
- DoD: `docs/bug-sweep/CIRCUIT-BREAKER-MAP.md` tanpa panggilan keluar tanpa timeout dan breaker atau pengecualian beralasan.

### WP-14 Rate limit per endpoint (area C, A, B)

- Langkah: peta endpoint publik dan mahal (OTP, login, pendaftaran, order creation, upload POD dan KTP, tracking publik,
  pembayaran, waitlist); nilai dari konfigurasi berversi yang bisa diatur admin tanpa restart (OTP sedang dikerjakan lewat
  `system_configs`); penanganan 429 dengan `Retry-After`; metrik; test.
- DoD: semua endpoint di peta punya limit dan test; layar admin mengedit limit (WP-23).

### WP-15 Kelengkapan gerbang SQL dan repositori (area A, B, C)

- Langkah: (1) tinjau pengecualian PREPARE, terjemahkan sqlx bernama, tambah pemeriksaan statis `ON CONFLICT` terhadap unique
  index; (2) test regresi per query untuk semua perbaikan schema drift (token FCM SOS, heartbeat kurir, OTP, food batch, tier
  evaluator, nama staf merchant); (3) smoke setiap metode publik repositori paket on-demand, tracking, SOS, OTP, dan merchant
  terhadap Postgres sungguhan (`docs/bug-sweep/REPO-SMOKE-ALL.md`); (4) pembersihan test yang menelan galat dengan ratchet
  menurun dan jalan dua kali berturut-turut.
- DoD: kegagalan PREPARE nol di baseline; smoke ada untuk semua repositori; run kedua suite integrasi hijau di CI.

### WP-16 Data pribadi dan kepatuhan teknis (area C, LEAD)

- Langkah: inventaris data pribadi per tabel dan log (`docs/legal/DATA-INVENTORY.md`); audit penyamaran kontak di semua jalur
  (chat, notifikasi, admin, ekspor); retensi yang bisa dikonfigurasi dan job pembersihan (audio, waitlist, OTP, log lokasi);
  runbook kebocoran 3x24 jam dengan peran dan templat; draf DPIA untuk fitur algoritma dan biometrik (UNVERIFIED, untuk legal).
- DoD: pemindai PII di log lulus; retensi terkonfigurasi dan teruji; runbook dan draf DPIA ada.

---

## W2. KONTRAK, FRONT-END, DAN ANDROID

### WP-20 OpenAPI untuk semua service dan gerbang drift (LEAD, semua area)

- Latar: spesifikasi ada untuk ride, developer, admin-service, payment-service (di `docs/api`), dan auth serta order
  dibangkitkan (lokasi perlu diverifikasi). Belum terlihat untuk merchant (kontrak diukur), ads, search, notification,
  integration-gateway, support-ai, routing, datalake, ml.
- Langkah: dibangkitkan dari kode atau inventaris lalu diverifikasi, bukan ditulis dari tebakan; tiap service dengan gerbang
  drift handler terhadap spesifikasi (baseline hanya turun); metode HTTP mengikuti WP-10; skema galat mengikuti WP-12;
  kontrak mencatat status keamanan (peran, idempotency).
- DoD: setiap service yang punya rute punya spesifikasi dan gerbang CI; tabel di matriks menunjukkan cakupan kontrak 100% atau
  pengecualian beralasan.

### WP-21 Drift front-end terhadap backend, kategori b, c, d (area D, E, F)

- Langkah: lanjutkan `docs/bug-sweep/FE-BE-API-DRIFT.md`: (b) bentuk body atau metode tidak cocok, (c) rute berisiko tanpa
  pemakai (hapus atau kunci), (d) rute dipakai tanpa kontrak; ekstraksi memperhitungkan instance axios terpusat dan pola
  multi-baris (empat jebakan yang tercatat); perbaiki drift P0 dan P1 dengan test.
- DoD: drift P0 dan P1 nol; baris UNKNOWN punya penyelesaian.

### WP-22 Kit penanganan keadaan untuk web (area E, D)

- Langkah: (1) satu kit bersama (hook dan komponen) untuk loading, kosong, galat, 401, 403, 409, 429, 5xx, dan offline, dengan
  teks siap lokalisasi dan tombol coba lagi; (2) daftar layar per aplikasi diprioritaskan (auth dan OTP, pembuatan order,
  pembayaran dan dompet, refund dan sengketa, keuangan admin, penanganan order merchant) di
  `docs/bug-sweep/FE-STATE-COVERAGE.md`; (3) terapkan ke P0 dulu lalu P1; (4) test komponen untuk tiap keadaan; (5) tombol aksi
  uang dinonaktifkan saat diproses, konfirmasi aksi merusak, tidak ada submit ganda.
- DoD: semua layar P0 punya enam keadaan teruji; tabel cakupan layar menunjukkan 100% P0 dan P1.

### WP-23 Admin dashboard: semua parameter bisa dioperasikan (area D)

- Rujukan: AGENTS global §3B.8 butir 4. Untuk setiap parameter bisnis di konfigurasi berversi, periksa lima permukaan: seed,
  baca backend, API admin, layar admin (form, validasi, umpan balik), audit log. Tutup yang kurang. Termasuk limit rate
  (WP-14), ambang fraud, kuota SOS, tarif, komisi (batas 8%).
- Tambahan: menu berbasis peran (sembunyikan yang tidak diizinkan), halaman 403, paginasi dan filter di daftar besar, layar
  antrean review identitas kurir (sudah ada), dan antrean banding dan insentif.
- DoD: daftar parameter dengan kolom permukaan semuanya terisi, atau pengecualian beralasan.

### WP-24 Merchant web dan landing page (area E)

- Langkah: penyelesaian routing `/api/` (WP-02); keadaan layar (WP-22); aksesibilitas dasar; halaman privasi dan syarat
  sebagai tempat teks dari pemilik (jangan mengarang isi hukum); tautan mati nol; tidak ada nomor telepon yang bocor.
- DoD: build lulus, pemeriksaan tautan nol, tidak ada rute API yang tidak terjangkau.

### WP-25 Android: tiga aplikasi (area F)

- Langkah: (1) pemetaan galat HTTP seragam (401 ke login, 403, 409, 429 dengan Retry-After, 5xx, offline) dengan UI yang
  konsisten dan uji unit; (2) paritas dengan kontrak OpenAPI (model dan enum tak dikenal ditangani aman); (3) tidak ada nomor
  telepon di layar; (4) deep link notifikasi; (5) kebijakan versi minimum (RH-032) tersambung di tiga aplikasi; (6) penanganan
  offline dan antrean ulang untuk aksi kritis dengan kunci idempotency; (7) konfigurasi crash reporting (kunci dari pemilik).
- DoD: matriks Android terisi dengan bukti per sel; test unit untuk pemetaan galat; build lulus.

### WP-26 Aksesibilitas dan lokalisasi (area E, F)

- Langkah: pemeriksaan otomatis aksesibilitas (axe untuk web, Lint dan uji untuk Android) dengan baseline menurun; ukuran font
  2.0 dan TalkBack untuk layar P0 (butir perangkat tetap di backlog); semua teks pengguna lewat berkas string; tidak ada pola
  gelap (tambahan berbayar terpilih otomatis).
- DoD: hitungan pelanggaran aksesibilitas P0 nol; tidak ada teks tertanam baru.

---

## W3. PENGUJIAN DAN PERFORMA

### WP-30 Skenario multi-pihak (semua area, LEAD memegang helper)

- Langkah: (1) bangun helper `actors` dan target `make test-scenarios` (AGENTS §15.6); (2) inventaris skenario yang ada dan
  yang kurang di `docs/bug-sweep/SCENARIO-INVENTORY.md`; (3) tulis skenario P0 untuk ride, paket on-demand, makanan, tambal
  ban, towing, dan agregator 3PL (level 1, 2, 3, invarian uang, isolasi antar-pihak, matriks pembatalan, balapan, webhook
  ganda dan tidak berurutan); (4) VERIFIER memeriksa satu mutasi per skenario; (5) tiap evidence multi-aktor memuat Party
  matrix.
- DoD: semua alur P0 punya skenario level 1 sampai 3 hijau; target ada di Makefile dan CI.

### WP-31 Coverage dan integritas gerbang (LEAD, area B, C)

- Langkah: naikkan floor ke angka CI hijau terbaru; pasang `criticalFiles` untuk berkas jalur uang (refund, settlement,
  wallet, ledger, dispatch, idempotency, authz) dengan target awal 50% lalu ratchet; naikkan terendah dulu: merchant-service
  20,5%, auth-service 22,6%, ads 16,8%, search 18,5%, developer-platform 15,1%, frontend 12,9%; turunkan maxSkips (order 8,
  search 5, payment 2, gateway 1) dengan alasan tertulis di SKIPS.md; kanari yang membuktikan tiap gerbang bisa gagal (§31.1);
  setiap test baru lolos mutasi.
- DoD: tidak ada floor di bawah 30% di service yang menyentuh uang atau identitas; maxSkips hanya turun; kanari ada.

### WP-32 Validator evidence dan generator matriks (LEAD)

- Langkah: perluas `scripts/validate_task_evidence.py` agar mewajibkan `party_matrix` dan `claims_table` untuk evidence yang
  diperbarui setelah 2026-12-27 (AGENTS §17.7); uji validator dengan berkas rusak; hubungkan ke CI.
- DoD: validator gagal pada evidence tanpa kedua bidang itu dan lulus pada yang benar.

### WP-33 Performa dan kapasitas (LEAD)

- Langkah: skenario k6 untuk alur inti dengan stub penyedia (mis. TomTom) agar tidak terkena 429; profil `pprof` untuk
  order-service dan integration-gateway; laporan `docs/perf/CAPACITY-REPORT.md` berisi fungsi terpanas, batas satu host, dan
  angka yang diukur (label hasil lokal sebagai lokal, bukan produksi). Rujuk goal terpisah untuk keputusan Rust: hanya bila
  profil menunjukkan fungsi CPU-bound dominan.
- DoD: laporan dengan metode dan lingkungan tercatat; tidak ada angka tanpa pengukuran.

---

## W4. OPERASIONAL DAN RILIS

### WP-40 Staging lokal satu perintah dan jalur staging nyata (LEAD)

- Langkah: `make staging-local` (compose, migrasi, seed, smoke, k6, E2E sebisa mungkin); `docs/STAGING-SETUP.md` (daftar
  secret `STAGING_SSH_*`, spesifikasi server, langkah untuk pemilik, opsi: lokal, Tailscale, VPS); job deploy yang gagal
  (bukan skipped) bila deploy ke staging tidak terjadi pada push branch `staging`; job k6, kontrak Authenticated Core, dan E2E
  diaktifkan begitu deploy tersedia.
- DoD: `make staging-local` jalan dari repo bersih; dokumen setup lengkap; satu laporan hasil smoke dan E2E yang dijalankan.

### WP-41 Config doctor (LEAD)

- Langkah: skrip yang memeriksa keberadaan dan format (bukan nilai) variabel produksi untuk SMS dan OTP, FCM, Google Maps,
  payment mode live, KYC, S3, dan secret JWT; gagal tertutup; keluaran tanpa rahasia; dijalankan di langkah deploy; test untuk
  kasus hilang, salah format, dan mode sandbox di produksi.
- DoD: skrip dan test; daftar variabel terdokumentasi.

### WP-42 Backup dan restore (LEAD)

- Langkah: skrip restore Linux yang memulihkan backup ke database sementara, menjalankan migrasi dan smoke query, melaporkan
  RTO dan RPO; job CI terjadwal; target 3-2-1-1-0 di `docs/backup-restore-2026.md`; migrasi pada database kosong di sesi
  non-UTC sebagai bagian dari uji.
- DoD: restore dijalankan terhadap backup contoh dengan hasil tercatat. Bukti hanya sah bila dijalankan.

### WP-43 Observabilitas dan operasi (LEAD, area A, B)

- Langkah: aturan alert (error rate, latensi p95, backlog outbox, kegagalan payout, refund, dan OTP, breaker terbuka, antrean
  banding mendekati SLA), dasbor, runbook yang menunjuk ke mereka, SLO awal, dan peran on-call; log terstruktur dengan request
  id konsisten.
- DoD: aturan alert dan runbook bertaut satu-satu; uji alert pada metrik buatan.

### WP-44 Keamanan produksi (LEAD)

- Langkah: jalankan `PRODUCTION_SECURITY_VERIFICATION_CHECKLIST.md` dan `SECURITY_PRODUCTION_VPS_TASKS.md` terhadap kode dan
  konfigurasi; CORS, header, CSP, cookie; inventaris rahasia dan rencana rotasi; `npm audit`, `govulncheck`, gitleaks; TLS
  hibrida pasca-kuantum hanya lewat upgrade toolchain (prioritas rendah).
- DoD: tiap butir checklist berstatus PASS dengan bukti, NOT_RUN dengan alasan, atau BLOCKED dengan pemilik.

### WP-45 Kebijakan rilis (LEAD, area F)

- Langkah: versi aplikasi minimum, kill switch per vertikal, default flag aman untuk fitur yang belum teruji, rencana
  peluncuran bertahap per zona, daftar masukan untuk formulir Play Console (data safety) sebagai input untuk pemilik.
- DoD: dokumen dan kill switch teruji.

### WP-46 Checklist go-live untuk pemilik (LEAD)

- Isi `docs/GO-LIVE-CHECKLIST-PEMILIK.md`: server dan secret, kunci provider (SMS, FCM, Maps, payment, KYC), tindakan hukum,
  uji perangkat (rujuk `DEVICE_TEST_BACKLOG.md`), listing toko aplikasi, kalibrasi ambang, dan urutan peluncuran per vertikal
  dengan flag.
- DoD: setiap butir punya langkah bernomor, lokasi konfigurasi, dan cara verifikasi.

---

## W5. FITUR TERENCANA

### WP-50 Market Launch Readiness (Fase 4 goal lama)

Mulai hanya setelah semua P0 W1 VERIFIED. Gunakan blok FASE 4 dari goal gabungan: control plane wilayah yang ada
(`market_configs`, `market_config_readiness`, `zones`), tanpa tabel paralel, ambang UNCALIBRATED.

### WP-51 Low-effort dan refund otomatis (Fase 4B goal lama)

Mulai setelah WP-50 atau paralel bila area-nya terpisah. Gunakan blok FASE 4B: mode bayangan sebagai default, aktivasi hanya
dengan persetujuan pemilik dan tanda tangan VERIFIER.

---

## W6. PENUTUP

### WP-60 Penutupan

- Regenerasi matriks akhir dengan READY, READY-DENGAN-CATATAN, atau BLOCKED (apa dan siapa) per fitur dan permukaan.
- VERIFIER menjalankan ulang sampel klaim dan satu mutasi per skenario baru.
- Perbarui `REVIEW-DIGEST.md`; pastikan antrean review tidak memuat butir tanpa bukti.
- DoD global: matriks tanpa sel NOT_CHECKED untuk fitur P0 dan P1, drift FE-BE-API P0 dan P1 nol, semua service punya kontrak
  dengan gerbang CI, keterjangkauan rute terbukti, tidak ada P0 yang bukan READY atau BLOCKED beralasan pemilik.

---

## TINDAKAN PEMILIK (bukan tugas agent)

1. Server staging dan secret `STAGING_SSH_*`, atau jalankan `make staging-local` dahulu.
2. Sesi uji perangkat (RH-012, RH-024, RH-026/027/028, RH-033).
3. Bersihkan antrean review lewat `REVIEW-DIGEST.md`, utamakan uang, authz, dan PII.
4. Putuskan resi massal (WP-03).
5. Tinjauan hukum: naskah perjanjian kemitraan (tenggat 31 Desember 2026), batas 8% untuk paket dan makanan, BPJS dan asuransi
   penumpang, izin dompet, DPIA dan PDP (16 Januari 2027), KBLI dan PSE di OSS.
6. Kunci provider dan formulir toko aplikasi.
7. Persetujuan aktivasi refund otomatis dan kalibrasi ambang dari data pilot.

---

## LAPORAN AKHIR (per agent, tiap ronde)

Tabel WP (status, SHA, bukti), jumlah celah ditemukan dan ditutup, daftar BLOCKED beralasan, entri review baru, dan hal yang
diminta dari pemilik.
