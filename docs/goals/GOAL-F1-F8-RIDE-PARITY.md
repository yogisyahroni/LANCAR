# GOAL F1–F8 — Paritas Fitur Ride-Hailing yang Belum Ada

**Dibuat:** 2026-12-14
**Branch:** `staging` (push langsung, tanpa feature branch, tanpa PR)
**Status dokumen:** rencana kerja aktif

---

## Mandat

Audit kode 2026-12-14 (`git rev-parse HEAD` = `a93ff632`) menemukan enam fitur ride-hailing
standar industri yang **nol berkas** di repo, satu flag-OFF, dan satu fitur yang belum ada
sama sekali di lapisan backend. Dokumen ini menetapkannya sebagai delapan pekerjaan F1–F8
dengan kontrak, bukti, dan urutan yang tidak bisa ditebak.

Acuan industri:

| Sumber | Dipakai untuk |
|---|---|
| GAO-24-107093 (U.S. GAO, Ridesharing and Taxi Safety) | Fitur pra-trip & saat-trip: plat nomor, nama/foto, rating dua arah, tombol darurat, share trip, pelaporan |
| National Land Transport Regulations 2025 (Afrika Selatan) Pasal 16 | Spesifikasi minimum platform e-hailing: heat map, biaya tunggu, laporan pendapatan driver, pesan untuk penumpang lain, panic button dua sisi |
| Uber Safety Toolkit (dokumen RFP publik) | RideCheck (deteksi anomali), anonymization nomor, driving-hours tool, PIN verifikasi |

**Catatan penting:** heat map, biaya tunggu, dan laporan pendapatan driver adalah
**persyaratan tertulis** pada regulasi e-hailing modern, bukan preferensi produk.

---

## Status implementasi (diperbarui 2026-12-15)

Bagian ini hanya memuat yang **sudah terbukti dijalankan**. Angka test diambil dari
eksekusi ulang pada `e0486e70`, bukan dari catatan lama.

| ID | Fitur | Status | Bukti terukur |
|---|---|---|---|
| F1 | Rating dua arah | **COMPLETE** | tabel `ride_passenger_rating` + endpoint `POST /api/v1/courier/orders/{id}/passenger-rating` + kartu rating Android; 19 test domain, 7 service, 6 handler (8 subtest), 4 subtest integrasi Postgres, 7 test Android, migrasi UP/DOWN, runtime 201/400/401/403/404/409 (`docs/task-evidence/F1.md`) |
| F2 | Share trip | **COMPLETE** | 2 tabel token (`trip_share_tokens`, `safety_share_tokens`) + 7 route ter-mount + 30 test controller `rideShare.test.ts` + probe runtime 82 cek PASS + migrasi UP/DOWN/UP + `npx tsc --noEmit` + route auth matrix; deviasi rencana, defek cakupan revoke, dan celah gateway dicatat sebagai utang/follow-up (`docs/task-evidence/F2.md`) |
| F3 | Heat map | **COMPLETE** | rollup + endpoint `GET /api/v1/courier/on-demand/hotspots` + dipakai app driver; 5 test controller (3 hotspot), 1 test kontrak F3, 2 test Android, 809 test admin-service, migrasi UP/DOWN/UP, uji SQL banding, runtime 401/200 lewat gateway (`docs/task-evidence/F3.md`) |
| F4 | Deteksi anomali perjalanan | **PARTIAL** | 2 rule + 7 test; belum persisten, belum ada endpoint |
| F5 | Biaya tunggu | **PARTIAL** | rule + integrasi + migrasi + leg settlement, 28 test; settlement belum di-wire |
| F6 | Pesan untuk orang lain | **BELUM** | benar-benar nol: tak ada kolom `passenger_name`/`booked_for` |
| F7 | Badge verifikasi penumpang | **COMPLETE** | rule `passenger_badge.go` (10 test) + kolom `users.phone_verified_at` + stamp OTP di auth-service + endpoint `GET /api/v1/courier/orders/{id}/passenger-verification` + gateway; 7 test service (5 subtest), 4 handler (7 subtest), 4 integrasi Postgres (3 subtest), 3 test stamp, migrasi UP/DOWN, runtime 200 `UNVERIFIED`/`PHONE_VERIFIED`/reset, 400/401/403/404 lewat gateway (`docs/task-evidence/F7.md`) |
| F8 | Perekaman audio | **COMPLETE** | flag tetap OFF lewat default migrasi; consent dua pihak + timestamp + `policy_version`, indikator on-screen di kedua app, AES-256-GCM at-rest, playback hanya setelah insiden tertaut + audit append-only, purge retensi 1-30 hari (default 5), larangan iklan/training di fungsi domain; 11 test domain (8 subtest), 15 service, 12 handler (7 subtest), 7 subtest integrasi Postgres, 12 test Android customer + 6 courier, 2 kontrak gateway, migrasi UP/DOWN/UP di DB bersih, probe 401/400/404/403 lewat gateway; aktivasi produksi BLOCKED-on-legal (`docs/task-evidence/F8.md`) |
| F9 | Pickup fee penumpang | **COMPLETE** | display-only sesuai keputusan pemilik: rule + config admin + migrasi + snapshot + struk + tampilan customer. Runtime order `a50bda8f`: jarak 1947 m, pickup 2000, snapshot `finalized`; struk `PickupFeeIDR=2000`, `PickupFeeCharged=false`. Test Go 14 domain + 6 handler + 6 repo + 3 service, Gradle 8 + 9, Jest 2. Bukti: `docs/task-evidence/F9.md` |

### Koreksi audit 2026-12-14 — F2 dan F3 SUDAH ADA

Audit awal menyebut F2 dan F3 "0 berkas". Itu **salah**, dan kesalahannya berasal dari
mencari hanya di `backend/order-service` dengan pola sempit. Keduanya dibangun di
`admin-service` dan sudah dipakai klien. Bukti:

**F2 share trip — bahkan ada dua sistem paralel:**

```text
tabel: trip_share_tokens   (order_id, courier_id, token_hash text, expires_at, revoked_at, metadata jsonb)
tabel: safety_share_tokens (order_id, issuer_id,  token_hash,      expires_at, revoked_at)

route ter-mount:
  POST   /api/v1/courier/trip-share                        (courier.routes.ts:54)
  POST   /api/v1/customer/orders/:orderId/safety-share     (order.routes.ts:60)
  DELETE /api/v1/customer/safety-share/:tokenId            (order.routes.ts:61)
  GET    /api/v1/safety/share/:token                       (order.routes.ts:62, publik)
  GET    /track/:token                                     (public.routes.ts:107, publik)
```

Token disimpan sebagai `token_hash`, bukan token mentah — itu pilihan yang benar dan
harus dipertahankan.

**F3 heat map — jalan penuh dari database sampai app driver:**

```text
tabel courier_hotspot_rollups + fungsi refresh_courier_hotspot_rollups()
  demand_score = LEAST(100, active_orders*18 + recent_orders*8)
endpoint: GET /api/v1/courier/on-demand/hotspots (courier.routes.ts:24)
  band: >=70 high, >=30 medium, sisanya low; freshness fresh/stale (15 menit)
app driver: OrderViewModel.kt:494 memanggil getOnDemandHotspots dan mengisi state
model Kotlin CourierHotspot — seluruh alias SQL-nya cocok, tidak ada field nol karena salah nama
```

**Yang tetap perlu diperhatikan (bukan pekerjaan baru, tapi utang):**

1. **Dua sistem token share paralel** (`trip_share_tokens` dan `safety_share_tokens`)
   adalah duplikasi sumber kebenaran. Suatu saat harus diputuskan mana yang kanonik;
   membiarkan keduanya berarti dua jalur kedaluwarsa/pencabutan yang bisa berbeda.
2. **Heat map memakai skor heuristik tanpa kalibrasi** (bobot 18 dan 8) dan menyebutnya
   `demand_estimate` — itu jujur, tetapi angkanya belum pernah dibandingkan dengan
   permintaan nyata.

### F5 — biaya tunggu: rule & integrasi terbukti, pemanggil belum

Evidence: [`docs/task-evidence/F5.md`](../task-evidence/F5.md)

Commit:

| SHA | Isi |
|---|---|
| `38e2c3af` | rule biaya tunggu + 11 test (batas grace 299/300/301/360/419/420 dtk) |
| `7b04e4ad` | pelipatan ke dalam fare + 10 test integrasi/config terhadap builder struk & jurnal sungguhan |
| `e92cdbac` | koreksi seam: rencana lama dibatalkan sebelum ada kode di atasnya |
| `93a05cdc` | migrasi `orders.on_trip_at` (terbukti reversible pada database bersih) |

Yang **sudah** terbukti:

- Default menagih nol (`§2.9` belum menetapkan nominal), menit parsial dibulatkan ke bawah,
  ceiling menandai `CeilingApplied`, arrival hilang & departure-sebelum-arrival ditolak.
- Identitas struk `TransportFee + ApplicationFee = TotalCharged` tetap utuh saat biaya
  tunggu dilipat ke dalam fare — diuji lewat `BuildRideReceipt` sungguhan.
- Jurnal tetap seimbang dan biaya tunggu **tidak** bocor ke `platform_fee_revenue` — diuji
  lewat `BuildRideSettlementLegs` sungguhan.
- Share komisi tetap ≤ 8% karena ceiling dihitung terhadap total termasuk biaya tunggu.
- Tiga key config + clamp yang semuanya terdegradasi ke arah **tidak menagih**: rate negatif
  → 0, rate absurd → ceiling, rate tanpa ceiling tetap ditolak `Validate`.
- `orders.on_trip_at` reversible: UP → kolom ada, DOWN → kolom hilang, exit 0 keduanya.

Yang **belum** (alasan F5 tetap `PARTIAL`):

1. Pengisian `on_trip_at` pada transisi `on_trip`. Polanya sudah jelas
   (`CASE WHEN $4 = 'on_trip' THEN COALESCE(on_trip_at, $2)`), tapi saat akan dikerjakan
   `postgres_order_transition_repository.go` sedang dipindahkan agent lain (ekstraksi
   boarding-PIN ke berkas yang belum di-track), sehingga suntingan akan ikut membuang
   pekerjaan itu. **Area ini kini sudah bebas** — agent tersebut sudah push `5901f149`.
2. Keputusan tempat biaya tunggu hidup: kolom append-only baru pada snapshot yang diisi saat
   finalisasi accept, **atau** leg jurnal tersendiri. Menyentuh kontrak uang → harus dicatat
   sebagai keputusan, bukan dipilih diam-diam di kode.
3. Baris "biaya tunggu" terpisah pada respons struk.
4. Pembacaan tiga key lewat `configRepo.GetIntConfig` di service + seed migrasinya.

### F4 — anomali perjalanan: dua rule yang memang kosong

Evidence: [`docs/task-evidence/F4.md`](../task-evidence/F4.md)

Commit: `727f6bda`

Pemetaan yang diperiksa sebelum menulis (agar tidak duplikasi):

| Rule | Lokasi | Status |
|---|---|---|
| route_deviation, stopped_too_long, no_movement | `ride_safety_monitor.go` | sudah ada |
| velocity_anomaly, location_jump | `tracking_anomaly.go` | sudah ada |
| **early_end** | `ride_trip_anomaly.go` | **ditambahkan** |
| **impact_suspected** | `ride_trip_anomaly.go` | **ditambahkan** |

Alasan dua rule itu tidak tercakup yang sudah ada: monitor lama mengawasi perjalanan
*selama* berlangsung, tidak memeriksa **saat berakhir** (momen driver bisa mengakhiri trip
lebih awal dan menagih penuh); dan rule kecepatan menangkap yang *terlalu tinggi*, sedangkan
tabrakan tampak sebagai **runtuhnya** kecepatan.

Tiga penolakan, bukan default yang berbohong: final fix hilang ditolak (bukan dibaca `(0,0)`),
sample tidak berurutan diabaikan, kecepatan negatif (placeholder) tidak dibaca nol.

Catatan kegagalan yang dipertahankan: fixture batas pertama memakai `111320` m/derajat
sedangkan `haversineMeters` menurunkan dari radius 6.371.000 (111.194,93 m/derajat), sehingga
offset 1001 m terukur 999,87 m. Setelah diselaraskan, "tepat 1000 m" gagal di arah sebaliknya
karena round-trip geodesik mengembalikan 1000,0000000001 m. Batas kini dipatok ±1 mm
(999,999 m tidak menyala; 1.000,001 m menyala) dengan alasan tertulis di test — **diperketat,
bukan dilonggarkan**.

Yang belum: tabel `ride_trip_anomalies`, endpoint `GET /ride/orders/{id}/anomalies` dan
`POST .../anomalies/{id}/ack`, sinyal dua pihak "semua baik?", eskalasi SOS berbasis timeout,
serta kalibrasi ambang (1000 m / 40 km/jam / 20 dtk masih default beralasan, `UNVERIFIED`).

### Verifikasi yang menyertai kedua status di atas

```text
# dijalankan ulang pada e0486e70
go test ./internal/domain -run 'Waiting'            -> F5 PASS = 21   ok 1.273s
go test ./internal/domain -run 'EarlyEnd|Impact'    -> F4 PASS = 7    ok 1.227s
go test ./internal/domain -count=1                  -> ok 1.3s (tidak ada regresi)
go vet ./internal/domain                            -> exit 0
gofmt -l <berkas F4/F5>                             -> bersih
python scripts/tasks/validate_task_evidence.py      -> TASK EVIDENCE GATE PASSED
```

CI pada `727f6bda`: 4/4 workflow `completed success`. **Tiga job berstatus `skipped`** —
`E2E Browser Validation`, `Authenticated Core Part A Contract`, `API Regression (k6)` — dan itu
bukan lulus.

---

## Batas kerja dan koordinasi dengan agent lain

Repo ini dipakai bersama. Pada saat dokumen ini dibuat, agent lain sedang memegang:

- `docs/task-evidence/RH-015.md`
- `docs/paket-task-ride-hailing/00-INDEX-ATURAN-DAN-KEPUTUSAN.md`

**Aturan yang mengikat pekerjaan F1–F8:**

1. **Jangan menyentuh dua berkas di atas.** Jika RH-015 atau indeks perlu diperbarui,
   laporkan ke pemilik alih-alih mengedit.
2. **Commit hanya path milik sendiri.** Tidak pernah `git add -A` / `git add .`.
3. **Sebelum staging, cek `git status`.** Bila ada berkas asing yang berubah, itu milik
   agent lain dan harus dibiarkan.
4. **Tarik dulu sebelum push.** Jika `origin/staging` sudah maju, rebase/merge di atasnya;
   jangan force push.
5. Setiap fitur = satu commit yang bisa dikenali dari prefix `feat(ride): F<N> ...`.

---

## Baseline teknis yang harus dipakai ulang

### Pola domain yang sudah ada

| Berkas | Pola yang diambil |
|---|---|
| `internal/domain/ride_cancellation.go` | Rule + decision + alasan; **semua nominal default nol** sampai diputuskan |
| `internal/domain/ride_dispatch.go` | Snapshot immutable + `Validate()` yang menolak nilai negatif |
| `internal/domain/ride_driver_disclosure.go` | Evaluasi berbasis waktu dengan clock diinjeksi + reason code |
| `internal/domain/ride_shadow.go` | Fitur di belakang flag |
| `internal/domain/ride_client_gate.go` | Gating klien per versi |
| `internal/domain/ride_commission_ceiling.go` | Batas 8% biaya layanan aplikasi |

### Pola transport

| Berkas | Pola yang diambil |
|---|---|
| `internal/handler/ride_abuse_appeal_handler.go` | Gerbang peran di handler (bukan hanya route), `middleware.WriteError` dengan kode stabil |
| `internal/repository/ride_abuse_appeal_repository.go` | SQL eksplisit, `COALESCE` untuk nullable, limit dijepit di repository |
| `internal/handler/ride_abuse_appeal_queue_handler_test.go` | Pola test handler lengkap (200/401/403/405/503) |

### Route yang sudah ada — JANGAN dibuat ulang

```
POST /api/v1/orders
POST /api/v1/pricing/estimate
GET  /api/v1/ride/service-classes
GET  /api/v1/ride/orders/{id}/receipt
POST /api/v1/ride/orders/{id}/cancel
POST /api/v1/ride/orders/{id}/no-show
POST /api/v1/ride/orders/{id}/lost-item
POST /api/v1/ride/abuse/escalations
POST /api/v1/ride/abuse/escalations/{id}/appeal
POST /api/v1/ride/abuse/appeals/{id}/review
GET  /api/v1/ride/abuse/appeals/pending
GET|PUT /api/v1/admin/ride/pricing
PUT  /api/v1/admin/ride/tariff-bands
PUT  /api/v1/admin/ride/promo-budget
GET|POST /api/v1/admin/ride/vehicle-catalog
GET  /api/v1/admin/ride/ledger-separation
GET  /api/v1/courier/offers              (di admin-service, diproksi api-gateway)
POST /api/v1/courier/offers/{id}/accept
POST /api/v1/courier/offers/{id}/reject
POST /api/v1/couriers/orders/accept
POST /api/v1/customer/orders/{id}/rating  (arah penumpang→kurir SAJA)
```

---

## Lingkungan terukur (jangan ditebak)

| Fakta | Nilai |
|---|---|
| DSN database termigrasi | `postgres://postgres:1234@127.0.0.1:15432/tembus?sslmode=disable` |
| Port 5432 | skema basi (`boarding_pin_hash` tidak ada) — **jangan dipakai** |
| Port 6432 | pgbouncer, prepared statement unnamed gagal — **jangan dipakai** |
| Variabel gerbang test | `TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL` |
| Role user sah | customer, courier, merchant, merchant_staff, ops_security, ops_admin, finance_admin, cs_agent, zone_manager, super_admin |
| Role admin (`IsAdminRole`) | hanya `admin` dan `super_admin` |
| Migrasi terakhir | `20261213000003`, jadi migrasi baru mulai `20261214...` |
| Coverage Gate | sudah menyediakan PostGIS + goose up (tidak lagi SKIP) |

**Aturan migrasi:** wajib `-- +goose Up`, `-- +goose Down`, dan `-- +goose StatementBegin/End`
untuk fungsi plpgsql. **Jangan pernah** pipe seluruh file ke psql — blok Down ikut jalan dan
diam-diam membatalkan perubahan. Ekstrak blok Up saja, jalankan `-v ON_ERROR_STOP=1`.

**Aturan test:** `t.Skip` saat DSN kosong **dilarang** untuk test wajib baru. Jika DSN tidak
ada, test harus FAIL, bukan hilang.

**Line ending:** reader berkas test Node wajib menormalkan CRLF (`replace(/\r\n/g,'\n')`)
sebelum mencocokkan source, karena `core.autocrlf=true` di Windows membuat needle `\n`
tidak pernah cocok. Assertion tidak boleh dilonggarkan.

---

## F1 — Rating dua arah (driver menilai penumpang)

**Status: COMPLETE** (`docs/task-evidence/F1.md`). Catatan implementasi: rencana di bawah
menyebut berkas baru `internal/domain/ride_passenger_rating.go`. Implementasi nyata memakai
ulang `internal/domain/ride_rating.go` yang sudah ada (rule dua arah, `ValidateRideRating`,
`ApplyRideRating`) supaya tidak ada dua sumber aturan rating. Rencana ini dipertahankan apa
adanya sebagai riwayat; repo menentukan arsitektur.

**Masalah:** hanya ada penumpang→kurir (`SubmitCourierRating`). Driver tidak bisa menilai
penumpang, sehingga penumpang bermasalah tidak punya jejak reputasi.

1. Domain `internal/domain/ride_passenger_rating.go`:
   - `PassengerRating{OrderID, DriverID, CustomerID, Score 1..5, Comment, Tags, CreatedAt}`
   - Tags tertutup: `late_at_pickup`, `rude`, `safety_concern`, `unclean`, `no_show_risk`
   - Komentar 10–500 rune (pola `MinRideAbuseReviewNoteRunes`)
   - `IsLowPassengerRating(score)` → true untuk ≤2, dipakai untuk flag tinjauan
   - Validasi: order harus final (completed) dan driver benar-benar ditugaskan
2. Migrasi `ride_passenger_rating`: UNIQUE(order_id, driver_id), FK ke orders/users,
   CHECK score 1..5
3. `POST /api/v1/courier/orders/{id}/passenger-rating`, idempotent
4. Privasi: komentar tidak tampil ke penumpang lain; driver melihat agregat sendiri

## F2 — Share trip ke kontak tepercaya

1. Domain `internal/domain/ride_trip_share.go`:
   - Token acak kriptografis ≥32 byte base64url, **tidak** memuat order id terbaca
   - `ExpiresAt` maksimum 24 jam; kedaluwarsa otomatis saat order final
2. Migrasi `ride_trip_share`: simpan **hash** token, bukan token mentah; token dikembalikan
   sekali saat pembuatan
3. API:
   - `POST /api/v1/ride/orders/{id}/share` (pemilik order) → {token, url, expires_at}
   - `DELETE /api/v1/ride/orders/{id}/share` → cabut
   - `GET /api/v1/tracking/share/{token}` → posisi driver, status, ETA, plat nomor.
     **Tanpa** harga, telepon, identitas penumpang
4. Token asing/kedaluwarsa → 404 (bukan 403, agar tidak mengonfirmasi keberadaan)

## F3 — Heat map untuk driver

1. Domain `internal/domain/ride_heatmap.go`:
   - Grid geohash tetap; **jangan** kirim koordinat driver mentah
   - Skor = f(permintaan belum terpenuhi, driver tersedia)
   - k-anonymity: sel dengan < 3 driver tidak boleh muncul detailnya
2. Sumber: agregat dari tabel yang ada (`courier_locations`, `driver_offer_snapshots`,
   orders) — jangan bikin pipeline baru
3. `GET /api/v1/courier/heatmap` (courier), cache ≤60 detik, rate-limit
4. Config: `ride_heatmap_enabled`, `ride_heatmap_min_supply` (default 3),
   `ride_heatmap_cache_seconds` (default 60)

## F4 — Deteksi anomali perjalanan (RideCheck)

1. Domain `internal/domain/ride_trip_anomaly.go` — rule murni, clock diinjeksi:
   - `UNEXPECTED_STOP`: berhenti > 180 detik di luar pickup/dropoff
   - `ROUTE_DEVIATION`: > 500 m dari polyline selama > 120 detik
   - `EARLY_END`: selesai > 1 km dari dropoff
   - `IMPACT_SUSPECTED`: lompatan GPS / akselerasi tidak wajar
   - Output penilaian saja — **tidak** membatalkan order, **tidak** memotong uang
2. Trigger: evaluasi dari `courier_gps_logs` yang ada; jangan tambah tabel log baru
3. Aksi: sinyal "semua baik?" ke dua pihak + baris di `ride_trip_anomalies`.
   Eskalasi SOS hanya bila tidak ada respons dalam N detik
4. API: `GET /api/v1/ride/orders/{id}/anomalies`,
   `POST /api/v1/ride/orders/{id}/anomalies/{anomalyId}/ack`

## F5 — Biaya tunggu (waiting time)

1. Domain `internal/domain/ride_waiting_fee.go`:
   - Mulai dari `driver_arrived_at` + grace, sampai `on_trip`
   - Tarif per menit configurable, **default 0** (pola `ride_cancellation.go`):
     jangan mengarang nominal rupiah
   - Pembulatan ke bawah per menit penuh; tidak ada biaya untuk detik
   - Ceiling configurable untuk mencegah penyalahgunaan
2. Integrasi — **koreksi 2026-12-14, rencana awal salah**: biaya tunggu TIDAK BISA
   dilipat ke `driver_offer_snapshots.fare_amount_idr`. Trigger
   `prevent_driver_offer_snapshot_mutation` melempar
   `'driver_offer_snapshots pricing columns are immutable'`, dan fare dibekukan saat
   penawaran (`ride_dispatch.go:277` "written once at offer time") sedangkan biaya
   tunggu baru timbul **setelah** `driver_arrived`. Urutan yang benar:
   (a) migrasi menambah `orders.on_trip_at` dan mengisinya pada transisi `on_trip`
   (saat ini `orders` hanya punya `driver_arrived_at`, tanpa timestamp keberangkatan,
   sehingga `EvaluateRideWaitingFee` tidak punya `DepartedAt`);
   (b) putuskan tempat biaya tunggu hidup — kolom append-only baru pada snapshot yang
   diisi saat finalisasi accept, ATAU leg jurnal tersendiri di settlement. Ini
   menyentuh kontrak uang, jadi harus dicatat sebagai keputusan, bukan dipilih
   diam-diam di kode;
   (c) baru setelah itu baris struk dan pembacaan config.
   Biaya tunggu tetap bagian **biaya jasa layanan transportasi**, bukan biaya layanan
   aplikasi, sehingga tidak boleh menambah komisi melebihi batas 8%
   (`ride_commission_ceiling.go`).
3. Struk wajib menampilkan baris "biaya tunggu" terpisah
4. Config: `ride_waiting_fee_per_minute_idr` (default 0), `ride_waiting_grace_seconds`
   (default 300), `ride_waiting_fee_ceiling_idr` (default 0 = tanpa ceiling).
   Tandai **UNVERIFIED** sampai pemilik menetapkan nominal

## F6 — Pesan untuk orang lain

1. Domain `internal/domain/ride_booking_for_other.go`:
   - `RideRider{Name, PhoneMasked, Note}`; penumpang boleh berbeda dari pemesan
   - Nomor penumpang **tidak** dikirim mentah ke driver; pakai masked/proxy
   - Nama 2–60 rune; catatan ≤200 rune
2. Kontrak `POST /api/v1/orders` (ride) ditambah field opsional `rider` —
   **backward compatible**, tidak wajib
3. Driver melihat nama penumpang + masked phone; struk & riwayat tetap atas nama pemesan.
   Semua otorisasi tetap pada pemesan
4. Penanda "dipesan untuk: <nama>" di sisi driver

## F7 — Badge verifikasi penumpang

**Status: COMPLETE** (`docs/task-evidence/F7.md`). Catatan implementasi: rencana di bawah
menyebut berkas baru `internal/domain/ride_passenger_verification.go` dan level
`UNVERIFIED`/`PHONE_VERIFIED`/`ID_VERIFIED` langsung di domain. Implementasi nyata memakai
ulang `internal/domain/passenger_badge.go` (level `""`/`phone`/`identity`) supaya tidak ada
dua sumber aturan badge, lalu memetakannya ke tiga status API yang diminta AC. Level
`identity` tidak diklaim untuk customer karena belum ada sumber dokumen customer; hanya
`phone` yang punya bukti (`users.phone_verified_at`). Rencana dipertahankan apa adanya
sebagai riwayat.

Celah gateway: endpoint F1 dan F7 berada di dalam prefix `/api/v1/courier/orders` yang
sebelumnya diproksikan ke admin-service, sehingga 404 lewat `api-gateway` walau order-service
benar. Ditutup 2026-12-15 dengan filter path presisi di `backend/api-gateway/src/index.ts`
(dua suffix `passenger-rating` dan `passenger-verification` diklaim order-service sebelum
proxy admin-service), dikunci oleh `scripts/courierRideRouting.test.js`.

1. Domain `internal/domain/ride_passenger_verification.go`:
   - Status tertutup: `UNVERIFIED`, `PHONE_VERIFIED`, `ID_VERIFIED`
   - L12 wajib: NIK mentah **dilarang** disimpan; gunakan HMAC-SHA256 ber-key
   - Badge = fakta turunan (computed), **bukan** kolom boolean yang bisa di-flip manual
2. Pakai jalur KYC/verifikasi yang sudah ada; jangan buat vendor baru
3. `GET /api/v1/courier/orders/{id}/passenger-verification` (driver, order-scoped):
   {status, badge}. Tanpa nama lengkap, NIK, atau tanggal lahir

## F8 — Perekaman audio (L13), tetap flag OFF

1. Audit dulu implementasi yang ada; perbaiki, jangan tulis ulang
2. Lengkapi dan tetap di belakang flag OFF:
   - Consent **dua pihak** per trip dengan timestamp + versi kebijakan
   - Indikator on-screen di kedua app saat rekaman aktif
   - Enkripsi saat disimpan; akses hanya setelah laporan insiden; semua akses ke audit log
   - Auto-delete 5 hari bila tidak ada laporan; retensi configurable
   - **Dilarang** dipakai untuk iklan atau training model — tegakkan di kode
3. Config: `ride_audio_recording_enabled` (default OFF), `ride_audio_retention_days`
   (default 5, floor 1, ceiling 30), `ride_audio_dual_consent_required` (default true)
4. Aktivasi produksi **tidak boleh diklaim**; tandai BLOCKED-on-legal

---

## Urutan eksekusi

**Fase 1 — fondasi uang & keselamatan (tanpa keputusan owner):**
F5 (biaya tunggu, default 0) → F4 (anomali) → F3 (heat map)

**Fase 2 — identitas & privasi:**
F1 (rating dua arah) → F7 (badge penumpang) → F6 (pesan untuk orang lain)

**Fase 3 — keselamatan berbagi & legal:**
F2 (share trip) → F8 (audio, tetap flag OFF)

**Dependency:** F5 menyentuh settlement → kerjakan dulu agar F4/F1 tidak menumpuk konflik.
F7 memakai jalur masking yang sama dengan F6 → kerjakan F7 sebelum F6.

---

## Definition of Done per fitur

COMPLETE hanya jika semua terpenuhi:

1. Domain + repository + service + handler + route + migrasi (+ klien Android bila
   menyentuh UI) selesai dan tersambung
2. Unit test PASS; integrasi Postgres PASS; tidak ada test wajib yang SKIP
3. Migrasi diuji UP dan DOWN pada database bersih (goose), exit 0 keduanya
4. Test negatif: 400/401/403/404/409, cross-account, duplikat, nilai nol/negatif
5. Konkurensi/idempotency untuk endpoint tulis
6. `go build ./...`, `go vet ./...`, `gofmt -l` bersih; `npx tsc --noEmit` untuk admin-service
7. Evidence `docs/task-evidence/<ID>.md`: SHA lengkap, branch, waktu, perintah, exit code,
   jumlah PASS/FAIL/SKIP, DB/dependensi, run ID CI, batasan pengujian, status
8. `python scripts/tasks/validate_task_evidence.py` → `TASK EVIDENCE GATE PASSED`
9. CI pada SHA lengkap 40 karakter: Task Evidence Gate, Coverage Gate, Security Scan,
   CI/CD Staging semua `completed success`. Job SKIPPED dilaporkan SKIPPED, bukan PASS
10. `graphify update --no-description --no-label` setelah perubahan kode

Yang belum bisa diselesaikan → PARTIAL/BLOCKED dengan penyebab konkret, pekerjaan selesai,
sisa pekerjaan, pihak penanggung jawab, dan syarat lanjut.

---

## Dilarang

- Mengarang nominal rupiah untuk biaya/asuransi/pajak
- Menyalakan flag audio atau fitur berkonsekuensi legal di produksi
- Menyimpan NIK mentah, nomor telepon penumpang mentah, atau token share mentah di log
- Menambah layanan/tabel baru bila jalur yang ada bisa diperluas
- Menyentuh vertical food/package tanpa alasan berdokumentasi
- Melaporkan "selesai" untuk fitur yang hanya punya dokumen tanpa kode + test
- `git add -A` / `git add .` — selalu stage path eksplisit

---

## Format laporan akhir

Tabel per fitur: ID, nama, status, lapisan yang tersentuh, jumlah test, bukti (berkas +
perintah), gap tersisa, butuh keputusan owner atau tidak.

Nyatakan **terpisah**, jangan dicampur:

kode selesai / unit test lulus / integrasi lulus / E2E emulator / E2E perangkat fisik /
deployment staging terverifikasi / kesiapan produksi / kepatuhan legal terverifikasi
