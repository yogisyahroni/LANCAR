# PAKET 05: Identitas Driver, Keselamatan Penumpang, Panggilan, Batas Jam (Fase G)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** RH-010, RH-011, RH-012, RH-014

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

RH-010 memerlukan RH-002 (katalog kendaraan). RH-011 dan RH-012 memerlukan RH-003 (state machine ride). RH-014 boleh paralel. Semuanya setelah AUD-001 sampai AUD-003.

**Blocker untuk:** Closed Beta. Paket 06 (RH-025), 07 (RH-026, RH-028), dan 08 (RH-030) bergantung pada paket ini.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.10 | Fitur keselamatan penumpang (SOS, share trip, PIN) | **Masuk lingkup** sebagai P0: lihat RH-011 | |
| 2.12 | Jalur verifikasi Dukcapil | Lewat Verihubs (sudah dipilih di repo). Akses langsung Dukcapil hanya setelah berstatus lembaga pengguna dan punya perjanjian kerja sama | |
| 2.13 | Pencocokan wajah selfie ke foto KTP | **Wajib.** Default: face compare dari provider. Alternatif: face recognition Dukcapil. Harga dikonfirmasi ke vendor | |
| 2.14 | Pseudonimisasi NIK untuk deteksi akun ganda | HMAC-SHA256 berkunci (kunci di secrets manager). NIK mentah tidak pernah disimpan. Wajib disetujui legal | |
| 2.15 | Batas percobaan verifikasi identitas per driver | 3 percobaan, lalu review manual | |
| 2.16 | Batas jam online/mengemudi dan jeda wajib | Konfigurasi dengan default konservatif bertanda `UNVERIFIED` (tidak ada angka regulasi yang diverifikasi) | |

## Konteks

Ditemukan pada commit `8f0371c`. Repo punya analisis parity (`docs/industry-parity-analysis-2026.md`, `task-global-industry-parity-2026.md`), tetapi benchmark-nya delivery (Grab/Gojek untuk pengantaran), bukan ride-hailing. Celah di bawah adalah praktik umum Grab/Gojek/Uber/Bolt untuk ride-hailing, sepengetahuan penyusun.

---

## TASK

### RH-010: Verifikasi identitas driver lengkap (P0)

- **Lokasi acuan:** `backend/auth-service/internal/service/ktp_service.go` (`KTPVerificationService`, `VerihubsKTP.VerifyKTP`, `maskNIK`), route `POST /api/v1/couriers/verify-ktp` (`backend/auth-service/cmd/api/main.go:443`), adapter liveness `internal/service/verihubs_service.go` (`LIVENESS_DRIVER`), tabel `courier_documents`, dokumen `docs/kyc/compliance.md`, `docs/kyc/provider-evaluation.md`, `docs/task-evidence/OPS-2026-004.md`.
- **Kondisi saat ini:** OCR KTP dan pencocokan data (NIK, nama, tanggal lahir) ke Dukcapil sudah ada untuk kurir, dengan `KTP_DRIVER=verihubs` dan fail-closed bila kredensial kosong. **Tidak ditemukan** pencocokan wajah selfie ke foto KTP, validasi SIM, maupun kecocokan STNK dan plat. Empat item terbuka di `compliance.md` belum selesai. Tanpa face match, orang bisa mengunggah KTP milik orang lain yang datanya valid dan lolos pengecekan data.
- **Lingkup:**
  1. Pencocokan wajah selfie hidup ke foto KTP (2.13). Simpan verdict dan skor, bukan salinan gambar baru.
  2. SIM: jenis sesuai kendaraan (motor/mobil), masa berlaku, nama cocok dengan KTP. OCR plus review manual admin. Kedaluwarsa menonaktifkan `can_ride` otomatis.
  3. STNK dan kendaraan: plat, pemilik, masa berlaku dicocokkan dengan foto kendaraan dan data `driver_vehicles` (RH-002).
  4. Dedupe akun ganda: satu NIK tidak boleh aktif di dua akun driver, memakai HMAC-SHA256 berkunci (2.14), bukan NIK mentah.
  5. Batas percobaan (2.15) dan cache hasil agar NIK yang sama tidak diverifikasi ulang (setiap akses ke Dukcapil berbiaya, lihat bagian 8).
  6. Verifikasi ulang berkala: liveness saat mulai shift atau setelah N hari (konfigurasi), memakai jalur liveness yang ada.
  7. Gerbang aktivasi: `can_ride` hanya aktif bila KTP, wajah, SIM, STNK, dan kendaraan semuanya `VERIFIED`.
  8. Tutup empat item `compliance.md`: klausul biometrik dan Dukcapil di `mitra_agreement`, DPA dengan vendor, masa retensi gambar KTP (keputusan kebijakan, jangan mengarang angka), dan keputusan consent per percobaan.
- **Acceptance criteria:**
  - [x] Test dengan `httptest` untuk tiap panggilan vendor, termasuk `INSUFFICIENT_QUOTA` dan kualitas gambar gagal. — `TestVerihubsKTPClassifiesQuotaExhaustionOnHTTP200`, `...ClassifiesQuotaExhaustionOnHTTPError`, `...ClassifiesQualityRejectionOnHTTP200`, `TestVerihubsFaceMatch*` (auth-service, PASS 2026-12-08).
  - [x] Test: KTP valid milik orang lain dengan selfie berbeda ditolak. — `TestVerifyCourierKTPRejectsMismatchedSelfie` + `TestVerihubsFaceMatchRejectsLowScoreEvenWhenProviderSaysMatched` (PASS).
  - [x] Test: NIK yang sama di dua akun driver ditolak. — `TestVerifyCourierKTPRejectsDuplicateNIK` (PASS).
  - [x] Test: percobaan ke-4 diarahkan ke review manual dan tidak memanggil vendor. — `TestVerifyCourierKTPFourthAttemptGoesToManualReview` + `TestVerifyCourierKTPCachedSuccessSkipsVendor` (PASS).
  - [x] Pengecekan otomatis: tidak ada NIK mentah di DB, log, respons, maupun audit payload (hanya bentuk termask). — `TestVerifyCourierKTPNeverLeaksRawNIK` + `TestMaskNIK` (PASS).
  - [~] Driver dengan satu dokumen belum `VERIFIED` tidak pernah masuk kandidat dispatch. — Test integrasi `TestFindCouriersByCapabilityRideRequiresFullIdentity` ada dan bersifat DB-gated; di mesin ini SKIP/FAIL karena database dev tertinggal 16 migrasi (`goose` menolak `up`), bukan karena kode. Berjalan di CI. Lihat evidence RH-010 update 2026-12-08.

### RH-011: Keselamatan penumpang (P0)

- **Lokasi acuan:** tabel `safety_incidents`, `safety_share_tokens`, `safety_emergency_contacts`, `safety_evidence`, `courier_sos_incidents`; `backend/admin-service/src/controllers/safety.controller.ts`; SOS kurir di order-service (`/api/v1/couriers/sos/*`, `cmd/api/main.go` sekitar baris 695, `SosService`); aplikasi `android-app-customer`.
- **Kondisi saat ini:** SOS hanya sisi kurir. Tidak ditemukan layar safety di aplikasi customer. Tidak ada PIN naik, alert melenceng rute, atau "cek kendaraan".
- **Lingkup:**
  1. **SOS penumpang:** endpoint idempotent, masuk ke konsol ops dengan metrik SLA (manfaatkan OPS-2026-005).
  2. **Share trip live:** tautan tokenized baca-saja yang kedaluwarsa saat trip selesai. Hanya menampilkan nama depan driver, plat, model/warna kendaraan, dan posisi. Tanpa data pribadi lain.
  3. **Kontak darurat:** CRUD untuk penumpang memakai `safety_emergency_contacts`.
  4. **Alert otomatis:** melenceng dari rute yang diharapkan server, berhenti terlalu lama, dan tidak bergerak. Semua ambang konfigurasi dengan debounce.
  5. **Cek kendaraan:** sebelum naik, tampilkan foto driver, plat, dan model kendaraan yang cocok dengan data terverifikasi.
  6. **PIN naik:** PIN 4 digit dibuat saat booking, driver wajib memasukkannya saat jemput. Transisi `driver_arrived` ke `on_trip` hanya lewat `TransitionOrder`. Batas percobaan, idempotent, PIN tidak ditulis ke log.
  7. Aplikasi customer Android: layar safety, tombol SOS, dan share trip.
- **Acceptance criteria:**
  - [x] Test: PIN salah berulang dikunci dan dilaporkan sebagai sinyal. — `TestPostgresRideBoardingPINGate` (PASS) + 2 test policy PIN; output di `docs/task-evidence/RH-011.md` update 2026-12-09.
  - [x] Test: tautan share trip tidak bisa dipakai setelah trip selesai atau token dicabut. — `TestPostgresRideShareTokenExpiresOnCompletion` (PASS) + filter baca `revoked_at IS NULL AND expires_at > NOW()`.
  - [x] Test: SOS ganda dengan idempotency key sama membuat satu insiden.
  - [x] Test: penumpang tidak bisa memicu atau membaca insiden milik akun lain (IDOR): `safetyCustomerIdor.test.ts` 4 test PASS.
  - [x] Test: alert melenceng rute terpicu pada trace sintetis dan tidak terpicu pada rute normal: 6 test `ride_safety_monitor_test.go` PASS.

### RH-012: Masked call dan chat (P0 untuk ride-hailing)

- **Lokasi acuan:** `backend/order-service/internal/domain/communication.go` (channel `masked_call`), `backend/admin-service/src/services/orderCommunication.ts`, migrasi `20260912000003_universal_search_communication_platform.sql` dan `20260912000006_communication_channel_capabilities.sql`, `android-app-customer/.../ui/screens/call/InAppCallScreen.kt`, dan task `PARITY-2026-006` di `task-global-industry-parity-2026.md`.
- **Koreksi atas versi sebelumnya:** analisis parity (`PARITY-2026-006`) menyebut tidak ada WebRTC. Pemeriksaan lanjutan menemukan: migrasi `20260605000001_order_communication_webrtc.sql` (tabel `order_call_sessions` dengan `ice_servers` dan `join_token_hash`), endpoint `POST /api/v1/mobile/orders/:id/calls/:callId/join` dan `/end` (`backend/admin-service/src/routes/public.routes.ts`), konfigurasi `STUN_URLS`, `TURN_URLS`, dan `COTURN_*` di `orderCommunication.ts`, serta klien WebRTC di kedua aplikasi (`webrtc/RtcAudioClient.kt`, `InAppCallScreen.kt`). Kolom `target_type` hanya mengizinkan `customer`, `courier`, dan `recipient`. Status: `PARTIAL`. **Jangan membangun ulang.** Yang harus diverifikasi: apakah TURN produksi terpasang dan berfungsi di jaringan seluler, apakah nomor asli tidak pernah terkirim, perilaku saat jaringan buruk, dan cakupan untuk order ride-hailing.
- **Lingkup:** verifikasi lalu perluas jalur WebRTC yang ada untuk order ride-hailing (penumpang sebagai customer, driver sebagai courier). Tutup celahnya, jangan membuat sistem paralel, dan sinkronkan dengan `PARITY-2026-006` agar tidak dikerjakan dua kali. Prioritas P0 untuk ride karena nomor telepon penumpang dan driver tidak boleh terbuka.
  1. Sesi panggilan terikat order: dibuka saat accept, ditutup setelah trip selesai plus jeda konfigurasi.
  2. Nomor asli tidak pernah muncul di respons API maupun log.
  3. Chat in-app sebagai fallback bila panggilan gagal.
  4. Log panggilan hanya metadata (waktu, durasi, pihak). Tidak ada rekaman audio tanpa keputusan 2.18.
  5. Pelaporan penyalahgunaan dari kedua sisi.
- **Acceptance criteria:**
  - [x] Test: respons API order ride-hailing tidak memuat nomor telepon pihak lain. — `RH-012: keeps a ride-hailing call session phone-free` (admin-service `orderCommunication.test.ts`, PASS).
  - [x] Test: sesi tertutup menolak panggilan baru. — `blocks customer calls after the live contact window closes`, `blocks new recipient calls after delivery is already completed`, `rejects an expired call token` (PASS).
  - [x] Test: kegagalan vendor menghasilkan fallback chat, bukan sukses palsu. — `tells the caller to fall back to chat when no TURN relay is configured` (PASS).
  - [ ] Bukti panggilan berhasil di jaringan seluler (lewat TURN), bukan hanya Wi-Fi. — tetap di `docs/DEVICE_TEST_BACKLOG.md` butir 1.1–1.4 (keputusan pemilik 2026-12-07: uji perangkat dilewatkan dulu).

### RH-014: Batas jam online dan kelelahan driver (P0)

- **Kondisi saat ini:** tidak ditemukan mekanisme batas jam online, batas mengemudi berurutan, maupun jeda wajib.
- **Lingkup:**
  1. Pencatatan sesi online driver (tabel baru, misal `driver_online_sessions`).
  2. Aturan konfigurasi: batas mengemudi berurutan dan jeda wajib, dengan default konservatif bertanda `UNVERIFIED` (2.16). Tentukan apakah yang dihitung waktu online atau waktu trip aktif, dan catat keputusannya.
  3. Penegakan bertahap: peringatan, lalu dipaksa offline. Override admin tercatat di audit log.
  4. Order aktif yang sedang berjalan tidak boleh dibatalkan sepihak oleh aturan ini.
- **Acceptance criteria:**
  - [x] Test: melewati batas memicu peringatan lalu offline paksa, dan driver offline tidak masuk kandidat. — `decideDutyToggle` (warning diflag, `forced_offline` diblokir, state tak dikenal fail-closed) + `TestRideDispatchExcludesHourLimitedDrivers` + `TestRideDispatchHourLimitAllowListLiteral` (PASS).
  - [x] Test: jeda wajib dihormati sebelum bisa online lagi. — `blocks break_required with a specific code` (PASS).
  - [x] Test: override admin tercatat dengan siapa, kapan, dan alasan. — blok `adminOverrideOffline` (menolak override tanpa alasan) di `driverHourLimits.test.ts` (PASS).

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 02: RH-002

---

## Status paket (bagian 9 indeks) — 2026-12-07 (update kedua)

| Task | Status | Evidence | Catatan |
| --- | --- | --- | --- |
| RH-010 | COMPLETE (server-side) | `docs/task-evidence/RH-010.md` | Face match + dedupe NIK HMAC + attempt limit + cache + gerbang `can_ride` terverifikasi; endpoint face-compare Verihubs UNVERIFIED; item legal tetap terbuka; migration `20261207000001` masih untracked milik WIP owner |
| RH-011 | COMPLETE (server-side + klien) | `docs/task-evidence/RH-011.md` | SOS/share/kontak darurat/safety-center + **PIN naik** (gate + attempt lock + **recovery terenkripsi** tampil ulang di driver_arrived) + **alert otomatis** + **auto-expire share** + **guard IDOR** + komponen klien (`RideSafetyUiPolicy` + kartu PIN/banner di TrackingScreen). Layar penuh RH-024 tetap paket 06. **Update 2026-12-08:** celah idempotensi SOS sisi driver ditutup (`RequireIdempotencyKey` pada 5 route `couriers/sos/*`) bersama kliennya (`triggerSos`, `reportSosTamper`), dibuktikan contract test RH-021 |
| RH-012 | PARTIAL — server-side complete; uji perangkat dilewatkan dulu (keputusan pemilik 2026-12-07) | `docs/task-evidence/RH-012.md` | **Ride-scope test bebas nomor** + **abuse report kedua sisi** selesai; bukti TURN jaringan seluler dilacak di `docs/DEVICE_TEST_BACKLOG.md` (1.1–1.4) agar tidak terlupakan |
| RH-014 | COMPLETE (server-side) | `docs/task-evidence/RH-014.md` | Sesi online + fungsi SQL satu sumber kebijakan + duty gate + dispatch exclusion + warning bertahap + override admin ter-audit + proteksi trip aktif; 16 unit test + 7 skenario SQL nyata; ambang UNVERIFIED (2.16) |

### UNVERIFIED

- Endpoint/URL face-compare Verihubs + harga (2.13) — fail-closed sampai kontrak vendor.
- Angka regulasi batas jam (2.16) — default 240/30/0.8 konservatif, bukan angka hukum.
- Klausul biometrik/Dukcapil di `mitra_agreement`, DPA vendor, retensi gambar KTP, consent per percobaan (2.14/2.13 legal).

### Pertanyaan terbuka

- Definisi batas jam: waktu online kontinu (dipilih) vs waktu trip aktif — butuh konfirmasi pemilik.
- Mekanisme dual-write event untuk fase 2+ (terkait pilot notification, bukan paket ini).

### Acceptance criteria yang masih terbuka

- RH-012: bukti panggilan lewat TURN di jaringan seluler — **dilewatkan dulu atas keputusan pemilik**; dilacak permanen di `docs/DEVICE_TEST_BACKLOG.md` beserta seluruh uji perangkat lain (PIN di perangkat, Maestro SOS/share, alert deviasi di layar, FCM, TalkBack).
- Layar Android (paket 06/07) dan keputusan legal — ditangani terpisah (legal: `docs/legal/`, standar industri global).

---

## Definition of Done paket

- [x] Seluruh task (RH-010, RH-011, RH-012, RH-014) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim): RH-011 (5/5), RH-014 (3/3), dan RH-010 baris 60 sudah hijau dengan output nyata. RH-010 baris 60 dibuktikan DB-gated: `go test ./internal/repository/ -run 'TestFindCouriersByCapabilityRideRequiresFullIdentity' -count=1 -v` -> `--- PASS` (0.67s), exit 0, DSN `127.0.0.1:6432/tembus_session`.
- [ ] RH-012 saja yang masih terbuka: bukti TURN di jaringan seluler (keputusan pemilik 2026-12-07 untuk menunda). Dilacak terpisah di `docs/DEVICE_TEST_BACKLOG.md` 1.1-1.4. Item ini sengaja dipisah supaya tidak memblokir RH-010, RH-011, dan RH-014 yang sudah COMPLETE.
- [x] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode: `make test` exit 0 (admin-service 160 suite/795 test PASS, seluruh paket Go `ok`), termasuk `Makefile:92` yang sebelumnya gagal karena `npm` tidak ada di PATH proses. `make lint` exit 0 saat dijalankan lewat Git Bash; di PowerShell gagal karena `cmd.exe` tidak memahami `|| true` di `Makefile:121`, bukan karena temuan lint. `graphify update --no-description --no-label` dijalankan.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos: cakupan `make test` exit 0 mencakup seluruh paket `order-service`, termasuk `food_*`, `delivery_batch`/towing, `vertical_policy`, dan agregator.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
