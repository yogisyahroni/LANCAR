# GOAL — Ride Finish: refund, swallowed errors, task inti

Branch dasar: `staging`. Berkas ini diperbarui setelah tiap item.

## Status ringkas

| Item | Status | Bukti |
|---|---|---|
| 1. Refund P0 (klaim, idempotensi, error) | DONE | `a0cea7b4`, `docs/bug-sweep/BUG-REFUND-001.md` |
| 2. Error ditelan (P0/P1) | **PARTIAL** — 93 diperbaiki, 0 terdaftar | `BUG-SWALLOW-001` (11) + `-002` (14) + `-003` (93) + daftar prioritas |
| 3. CI `-race` + kanari | **DONE untuk jalur uang** | run `49787813006` @ `9079fc78`: `Order Service Test (race)` dan `Payment Service Test (race)` **success** |
| 4. Task inti RH/AUD/L8–L17 | IN_PROGRESS | lihat tabel di bawah |
| 5. Sapu authz seluruh service | **DONE (item 1a–1f)** | `AUTHZ-SWEEP.md` — 11 service + api-gateway; 3 celah ditutup; test otorisasi di **9 service**, routing beralasan |

### 5. Sapu authz — ronde 70

Seluruh service sudah punya baris di `AUTHZ-SWEEP.md`; tidak ada lagi "belum diperiksa".

**Temuan tertinggi: integration-gateway gagal-TERBUKA.** Middleware kunci internal berbunyi
`if expectedKey != "" { ...periksa... }`, sehingga kunci yang tidak dikonfigurasi berarti **tidak
ada pemeriksaan sama sekali** — dan `INTERNAL_API_KEY` tidak divalidasi saat start. Enam belas dari
dua puluh rute terbungkus middleware itu, termasuk `/api/internal/payment/disburse` (memindahkan
uang), `/payment/invoice`, `/otp/send-wa` (membakar biaya OTP), dan `/logistics/create-order`.

Ditutup dengan mengekstrak middleware ke `internal/authz` (sebelumnya closure di `main`, tidak
dapat diuji) lalu menjadikannya gagal-tertutup: kunci kosong → 503, perbandingan
`subtle.ConstantTimeCompare`. Tiga test: kunci kosong (gagal sebelum perbaikan), kunci salah,
kunci benar.

**api-gateway diperiksa, tidak ada celah ditemukan:** `stripInternalIdentityHeaders` terpasang
sebelum autentikasi dan membuang `x-user-id`/`x-user-role` kiriman klien; JWT memakai algorithm
pinning `HS256` + validasi `iss`; `/api/v1/internal/*` dijaga `createInternalApiKeyGate` dengan
`timingSafeEqual`.

**Catatan metode yang harus dibaca:** deteksi otomatis saya salah **tiga kali** sebelum laporan ini
(guard multi-baris, kosakata kurang seperti `PermissionChain`/`adminOnly`, dan gate yang berada di
dalam handler). Setiap service yang dilaporkan 0 gate diverifikasi tangan sebelum ditulis.

**Sisa:** test regresi authz baru ada di 2 dari 11 service; topologi jaringan (klaim "downstream
tidak terjangkau langsung") belum diverifikasi.

## 4. Task inti — status per task (ronde 60–61)

| Task | Status | Bukti |
|---|---|---|
| RH-016 | PARTIAL → sinyal RH-011 selesai | `6102a023`, 4 test sinyal + 1 test integrasi Postgres |
| RH-017 | PARTIAL → rating terbukti selesai, no-show bertindak | `7f1d5d12`, 13 test handler no-show |
| RH-033 | PARTIAL (butuh perangkat) | `4855183a`, 2 flow Maestro dua pihak + 6 langkah backlog |
| AUD-008 | **COMPLETE** | `3cc055f0`, 5 fungsi wallet + 5 test regresi, suite 100 PASS |
| AUD-009 | PARTIAL (dikoreksi + jitter) | `3c2aa4ab`, `35b6737e`, `a32dbf19` |
| RH-018 | PARTIAL (memo + legal) | `089075f6`, memo 4 butir + 4 UNVERIFIED |
| RH-031 | **COMPLETE** | `061b768f`, 4 test render (dibuktikan tidak vacuous), keputusan 2.20 |
| RH-008 | PARTIAL → biaya tulis shadow **terukur** | `BUG-RH008.md`, ≈2,8 ms/tulis |
| RH-009 | PARTIAL → authz order-service tuntas | `75893b96`, 20 rute admin digerbangi |
| L8–L17 | **naskah selesai, sebagian UNVERIFIED** | `f87a5fb5`, bagian 7.2 `LEGAL-RIDE-2026.md` |

### L5 dan L8–L17 — apa yang benar-benar berubah

**L5 (Pasal 4(2) a–n).** Kode sebelumnya sengaja berhenti di 10 butir dan punya test yang
**gagal** bila daftar diklaim 14 — penjaga yang benar, karena huruf k–n memang belum terbaca dari
teks Perpres. Pemilik kemudian memberikan keempat belas butirnya (2026-12-15). Penjaganya **tidak
dihapus**, tetapi diganti dengan penjaga yang lebih ketat: 14 butir wajib ada, k–n wajib terdaftar,
dan asal-usulnya wajib menyatakan **UNVERIFIED** terhadap teks resmi.

- `PartnershipProvisionProvenance()` menyatakan a–j terbaca dari Perpres, k–n dari instruksi
  pemilik; test gagal bila kata UNVERIFIED hilang dari provenance.
- Naskah perjanjian kini memuat **Pasal 1–14** untuk a–n, plus pemberitahuan bahwa k–n belum
  diverifikasi. Test templat memeriksa setiap huruf a–n dan memastikan pemberitahuan itu tercetak.

**L8–L17.** Bagian 7.2 di `docs/decisions/LEGAL-RIDE-2026.md`, dengan status per butir:
terbukti (L9, L10, L15), sebagian (L11, L12, L13, L16, L17), dan **UNVERIFIED** (L14).

**L8 selesai di sisi jalur pendaftaran (ronde 74, `caee04bd`).** Tiga cacat ditemukan berurutan, dan
yang ketiga tidak terbaca dari kode — hanya muncul saat baris sungguhan dicoba ditulis:

1. **Handler-nya stub.** `EnrollBPJSTK` memvalidasi header lalu mengembalikan 503
   `FEATURE_COMING_SOON` tanpa pernah memanggil service, padahal service dan repository-nya sudah
   lengkap. Terbaca seperti "menunggu integrasi provider", bukan "belum ada". Tabel
   `courier_insurance` berisi **0 baris** sejak dibuat — bukti pendaftaran tidak pernah terjadi.
2. **Tidak ada pemetaan `X-User-ID` → `courier_profiles.id`.** Dipakai
   `OrderRepository.GetCourierIDByUserID` yang sudah ada (AUDIT-FIX m5) lewat `a.pgRepo` — bukan
   mekanisme baru.
3. **Kolom `status` varchar(20), nilai yang ditulis 27 karakter** (`pending_provider_activation`),
   sehingga INSERT selalu gagal `value too long`. Cacat ini mustahil terlihat tanpa mencoba menulis.

Ditambah cacat yang saya buat sendiri: tanpa constraint unik, tiap pendaftaran menambah baris yang
masing-masing membawa premi bulanan; setelah `UNIQUE(courier_id, type)` dipasang, pendaftaran ulang
malah **gagal** duplicate key. Repository kini `INSERT ... ON CONFLICT DO UPDATE`, jadi pendaftaran
ulang memperbarui baris yang sama dan mengembalikan id identik.

Bukti: 4 test handler; test integrasi **gagal sebelum upsert** (`duplicate key`) dan lulus sesudahnya
dengan jumlah baris tetap 1; `go vet` gagal sebelum handler ada (`undefined:
NewInsuranceHandlerWithCourierLookup`); suite order-service 14 paket ok; CI `caee04bd` hijau penuh
termasuk `Migration Test: success`. SQL migrasi juga diterapkan terisolasi ke database bersih
(`status_len=40`, constraint terpasang, blok `DO` idempoten saat dijalankan ulang).

**Batas L8 yang tidak diklaim:** integrasi provider BPJSTK belum ada — polis tersimpan sebagai
`pending_provider_activation`, yang jujur; pembagian premi perusahaan/kurir tersimpan sebagai nilai
polis tetapi **tidak ada** alur pembayaran/potongan; angka iuran adalah default repo dan
**UNVERIFIED** terhadap PP 50/2025. Karena jaminan belum aktif, aturan "pengemudi terluka tidak
ditanggung" **tetap belum boleh** ditampilkan ke pengemudi.

**UNVERIFIED yang tidak saya tutup:** teks PP 50/2025 (angka iuran JKK/JKM), bentuk pemenuhan
kewajiban penyandang disabilitas, dan seluruh naskah perjanjian sampai ditinjau konselor hukum.
Menuliskan angka atau kutipan yang tidak terbaca akan menjadi karangan.

**Urutan yang diperiksa, bukan diasumsikan:** aturan "pengemudi terluka tidak ditanggung" tidak
boleh tampil ke driver sebelum L8 selesai. Terverifikasi: nol kecocokan `incident_liability` /
`IncidentLiability` di `android-app`, jadi aturan itu masih backend-only dan urutannya utuh.

### Yang benar-benar belum, dan alasannya

- **RH-008** (shadow mode): butir biaya tulis tabel shadow **sudah diukur**, bukan lagi menunggu.
  Benchmark terhadap Postgres nyata memberi ≈2,8 ms per tulis (2.795.985 ns/op) dan ≈357
  tulis/detik per koneksi, dengan kaveat bahwa pengukuran lewat proksi socat sehingga cenderung
  lebih tinggi daripada INSERT langsung. Tabel `ride_shadow_records` punya trigger yang menolak
  DELETE/UPDATE, jadi 41 baris benchmark tertinggal permanen — ditandai `correlation_id`
  berawalan `rh008-benchmark-` dan dicatat, bukan disembunyikan. Yang tetap terbuka: angka
  produksi tanpa proksi dan bukti gerbang zona beta di staging.
- **RH-009** (verifikasi menyeluruh): evidence-nya sudah ada lengkap (1007 baris, 11 butir
  berstatus) dan diperkuat ronde ini dengan tiga bukti yang **dijalankan**, bukan diwarisi:
  7 test konkurensi terhadap Postgres nyata (accept ganda satu pemenang, insentif konkuren satu
  liabilitas, cancellation fee menyerialkan settlement), pembulatan uang pada `EvaluateRidePickupFee`
  (`math.Ceil` ke km utuh → `int64`, float64 tidak pernah membawa nominal), dan NIK yang ternyata
  ada di **dua** tabel (bukan satu) dengan nol nilai mentah di keduanya serta `maskNIK` membuktikan
  itu disengaja.

  **Authz per peran (ronde 65): temuan serius, order-service tuntas.** Butir 1 dulu dinilai PASS
  hanya dari aturan kepemilikan order. Enumerasi seluruh `/admin/` menemukan sisi lain yang hilang:
  **20 dari 33 rute admin tidak memeriksa peran sama sekali**, hanya `AuthMiddleware` — token
  customer atau kurir yang sah cukup untuk memanggilnya. Lima di antaranya menggerakkan uang:
  payout batch, pembuatan refund, finalisasi settlement roadside, dan dua keputusan klaim towing
  (kompensasi). Semua kini bergerbangi (`adminMoneyRoles` untuk rute uang, `adminOperatorRoles`
  untuk 15 rute operasional, keduanya diambil dari kosakata `admin-service` agar operator yang
  berwenang tidak ikut terkunci). `GET /admin/pricing/config` tetap terbuka; hanya `PUT` digerbangi.
  Pemindaian ulang: **0 dari 33 tanpa guard**; suite order-service 14 paket ok, 0 FAIL; test lapis
  kedua membaca berkas rute dan **gagal sebelum perbaikan**, jadi ia benar-benar menjaga. Butir 1
  kini **PARTIAL**, bukan PASS, karena tiga layanan lain belum dipetakan.

  Sisa RH-009 masih lokal: enumerasi authz untuk payment/merchant/auth/admin-service, triase 19
  temuan gitleaks ter-track, dan 3 dari 12 `http.Client` tanpa timeout di order-service.
- **L8–L17** (`docs/decisions/LEGAL-RIDE-2026.md`): naskah legal, dan L8 (jaminan sosial driver)
  harus selesai sebelum aturan "driver terluka tidak ditanggung" tampil ke driver.

### Koreksi proses yang perlu tercatat

1. **RH-017 evidence usang**: dokumen menyebut rating dua arah "untouched" padahal sudah lengkap di
   empat lapisan. Sudah dikoreksi dan diverifikasi, bukan diasumsikan.
2. **Test AUD-008 pertama saya vacuous**: kelima kasus lulus pada kode cacat karena database mati
   membuat query kedua juga gagal. Ditulis ulang dengan sqlmock; dicatat di `BUG-AUD008.md`.
3. **Mutasi RH-031 pertama terlalu lemah**: mengganti satu dari empat kondisi ride tidak membuat
   test gagal. Mutasi penuh (empat kondisi) barulah menangkapnya. Dicatat di `RH-031.md`.

## 4. Task inti — kemajuan

### RH-016 — scope item 4 DONE (task tetap PARTIAL, alasan berubah)

Sebelumnya RH-016 tercatat PARTIAL karena sinyal RH-011 (failed-PIN dan route-deviation) belum ada
di kosakata aturan fraud. Sekarang keduanya ada **dan tersambung penuh**:

- kosakata: `boarding_pin_lockout_repeat`, `route_deviation_repeat`
- sumber data: `orders.boarding_pin_locked_until` (PIN) dan baris `ride_safety_alerts` berjenis
  `route_deviation` (deviasi rute)
- `ListRecentTripsByCourier` kini membaca keduanya; dispatch memetakannya ke observasi
- kedua sinyal menuntut PENGULANGAN **dan** trip berinsentif. Lockout atau detour pada trip tanpa
  subsidi tidak melindungi uang apa pun, jadi menahannya hanya akan menjadi false positive.

Test: 4 test sinyal (dua di antaranya **gagal** sebelum aturan ditulis), plus test integrasi
Postgres `TestListRecentTripsByCourierReportsPINLockoutAndRouteDeviation` yang juga menegakkan
kasus kontrol (trip bersih tidak melaporkan lockout/deviasi).

Sisa RH-016 bukan pekerjaan agent: kalibrasi ambang butuh distribusi ride produksi (pemilik), dan
tampilan operator untuk hold adalah follow-up rilis, bukan kriteria penerimaan.

## 2. Error ditelan (DONE)

Empat lokasi dari goal diperbaiki, lalu sapuan mandiri (`make money-path-swallow-audit`) menemukan
**tujuh lokasi tambahan**, dua di antaranya lebih berbahaya daripada daftar awal:

- `payout_service.go:176` jurnal akrual payout — utang courier tanpa catatan di buku besar
- `payout_service.go:321` jurnal pencairan SETELAH dana terkirim — buku besar melaporkan saldo
  lebih tinggi dari kenyataan
- `order_read.go:142` finalisasi leg — courier berhenti menerima offer baru tanpa error apa pun
- plus alasan DISPUTED/CHARGEBACK (2), expiry payment link, dan `delivery_confirmed_at`

Audit sekarang bersih: tidak ada `_ = <repo>.<Write>` di jalur uang order-service.

**Lanjutan ronde 63 — seluruh backend.** Item 2 goal menuntut backend, bukan hanya order-service.
Sapuan yang sama dengan pola `_, _ =` (bentuk yang tidak tertangkap sebelumnya) menemukan **14
lokasi lain** di empat layanan, dan sapuan ulang kini **nol**:

- `payment_service.go` (order-service) — 7× audit webhook; kegagalannya kini dicatat berkonteks,
  sengaja tidak menggagalkan webhook karena uang sudah berpindah dan retry provider lebih berbahaya
- `postgres_order_transition_boarding_pin.go` — event PIN berhasil; dicatat, transisi tidak ditolak
  karena PIN-nya sudah benar
- `chargeback_handler.go` + `refund_event_handler.go` — exception regresi state kini tercatat
- `postgres_repository.go` (payment) — log rekonsiliasi kini **mengembalikan error**, karena baris
  itu adalah bukti rekonsiliasi pernah dijalankan
- `postgres_merchant_staff_repository.go` — **cacat perilaku**: revoke undangan kedaluwarsa berjalan
  di dalam transaksi yang selalu di-rollback, jadi tidak pernah tersimpan; kini dipindah ke luar
  transaksi dan benar-benar tersimpan
- `ads-service` — dua tulisan juga ter-rollback; **tidak** saya ubah karena mengubah alur penagihan
  iklan adalah keputusan pemilik, dan itu dicatat apa adanya di evidence

**Penjaganya sendiri rusak, dan itu membuka empat temuan lagi.** Saat memperluas target lint ke
seluruh backend, ditemukan dua cacat pada penjaga lama:

1. Cakupannya hanya order-service, padahal 13 dari 14 temuan justru di layanan lain.
2. **Selalu hijau di mesin ini**: resep memakai `grep` yang tidak ada di PATH Windows, gagal, lalu
   `|| echo "✅ ..."` mencetak bersih tanpa memindai satu berkas pun. Audit yang tidak bisa gagal
   bukan audit.

Penjaga dipindah ke `scripts/check-money-path-swallow.sh` (gagal keras bila alat tidak ada, cakupan
seluruh backend, menangkap pola `_, _ =`). Bukti bisa gagal: cacat ditanam → exit 1; dihapus →
exit 0. Penjaga baru langsung menemukan **4 lokasi tambahan** yang sapuan manual lewatkan:
`SuspendCourier` (kurir tersuspend tapi **akun masih aktif** — paling berbahaya), `CleanupRateWindows`,
`last_used_at` di goroutine, dan dua *compensating delete* item menu. Semua sudah diperbaiki.

Verifikasi akhir: `make money-path-swallow-audit` **exit 0**; build + test hijau di enam layanan
tersentuh (auth, developer-platform, merchant, payment, order, ads). Satu run order-service sempat
melaporkan 2 FAIL tanpa nama test, lalu tiga run bersih — flake database bersama yang sudah tercatat
di RH-009, **bukan** regresi dari perubahan ini.
Test regresi (gagal sebelum perbaikan, lulus sesudah): `TestMarkFailedRequeuesOncePerFailure`,
`TestMarkFailedSurfacesUpdateFailure`, `TestMarkFailedSurfacesRequeueFailure`,
`TestMarkFailedPermanentFailureSurfacesUpdateError`.

Aturan lint baru: `make lint-money-path` (errcheck gagal keras, tanpa `|| echo OK` seperti
`check-lint` yang lama) dan `make money-path-swallow-audit`.

## Catatan lingkungan yang memblokir sebagian kriteria

### Item 3 — kanari DONE, `-race` BLOCKED

Suite penuh order-service: **1180 PASS, 0 FAIL, 7 SKIP**. Ketujuh SKIP diperiksa satu per satu dan
semuanya beralasan sah, bukan test yang disembunyikan:

- `TestETADispatchModelAgainstLiveGateway` — `ML_INTEGRATION_URL` tidak diset
- enam test integrasi merchant/tracking — butuh database merchant terpisah yang tidak ada di mesin
  ini

`-race` **tidak bisa dijalankan**: tidak ada satu pun compiler C di mesin ini (`gcc`, `clang`,
`zig`, `tcc`, `cl`, `cc` semuanya tidak ada; jalur MinGW/LLVM umum kosong) dan `CGO_ENABLED=0`.
Perintah untuk mesin yang memilikinya:
`CGO_ENABLED=1 go test ./internal/service -run ProcessPendingRefunds -race`.

### Kegagalan test antrean banding — akar masalahnya isolasi test, sudah diperbaiki

`TestListPendingRideAbuseAppealsFiltersAndOrders` gagal karena memakai halaman DEFAULT (50 baris),
sedangkan database bersama ini sudah menyimpan **66 appeal pending lain** yang `submitted_at`-nya
lebih tua dari fixture test. Fixture (paling muda) tergusur oleh `LIMIT`, sehingga test melihat 1
dari 2. Test itu menguji filter status dan urutan, jadi kini meminta halaman maksimum; asersi
filter, urutan, clamp, dan fallback limit tetap utuh. Setelah perbaikan: 1180 PASS / 0 FAIL.

- `go test -race` TIDAK BISA dijalankan di mesin ini: `CGO_ENABLED=0` dan `gcc` tidak ada di PATH
  (`-race requires cgo`). Uji konkurensi dijalankan tanpa `-race`. Perintah untuk mesin ber-gcc:
  `CGO_ENABLED=1 go test ./internal/service -run ProcessPendingRefunds -race`.
- `go test ./internal/repository` gagal pada `TestListPendingRideAbuseAppealsFiltersAndOrders`,
  tetapi test itu **juga gagal di HEAD tanpa perubahan saya** — bukan regresi pekerjaan ini.
- Insiden: `git stash pop` yang salah pernah menerapkan stash milik orang lain ke pohon kerja (14
  berkas ter-staged, 4 konflik). Sudah dikembalikan seluruhnya ke HEAD; stash aslinya tetap utuh.

## 1. Refund (P0)

Akar masalah yang ditemukan saat membaca kode (`refund_service.go`, `refund_repo.go`):

1. `GetPendingRefunds` membaca dari `readDb` (replika) tanpa klaim baris. Dua worker bisa
   mengambil baris yang sama dan sama-sama mengkredit penumpang.
2. `ProcessPendingRefunds` memakai **order ID** sebagai `reference_id` ke provider. Dua refund
   berbeda pada satu order menjadi idempotensi yang sama, sehingga refund kedua dianggap replay
   dan tidak pernah dikreditkan.
3. `_ = s.refundRepo.UpdateRefundStatus(...)` menelan kegagalan tepat setelah uang berpindah.
   Refund yang berhasil di provider bisa tetap berstatus `pending` lalu diproses ulang, atau
   uang berpindah tanpa catatan.
4. `_ = s.ProcessPendingRefunds(ctx)` pada jalur pembuatan refund menelan kegagalan seluruh
   proses.

### 1b. Pencairan merchant — reference berubah di setiap percobaan (ronde 67)

Ditemukan saat menyiapkan retry untuk klien HTTP jalur uang, dan **menunda** pekerjaan itu dengan
sengaja.

`merchant_settlement_disburse_service.go` membangun reference pencairan dengan
`fmt.Sprintf("SETTLE-%s-%d", id[:8], time.Now().UnixMilli())` — komponen keduanya adalah **waktu
percobaan**, bukan identitas kewajiban. Satu settlement mengirim `ReferenceID` berbeda di setiap
pemanggilan.

Akibatnya: (a) percobaan ulang setelah timeout dibaca provider sebagai pencairan **baru**, sehingga
merchant bisa dibayar dua kali; (b) `settlement.disbursement_ref` hanya menyimpan referensi
percobaan terakhir, sehingga rekonsiliasi tidak dapat mencocokkan pencairan dengan settlement-nya
justru pada kasus yang paling perlu diaudit.

**Urutannya penting dan itu sebabnya item retry ditunda:** menambahkan retry sebelum memperbaiki
identitas akan mengubah setiap gangguan jaringan menjadi pembayaran ganda.

Perbaikan: `disbRef := "SETTLE-" + settlement.ID.String()`. Bukti: dua test yang menjalankan jalur
nyata `disburseToMerchant` terhadap gateway palsu — **gagal sebelum perbaikan** dengan pesan
`reference_id berubah antar percobaan: "SETTLE-6c70184b-…908" lalu "…915"`, lulus sesudahnya.
Kasus kedua menutup arah kesalahan sebaliknya (semua settlement memakai referensi sama → merchant
tidak dibayar).

**Koreksi setelah ditelusuri lebih lanjut, dan ini mengubah tingkat keparahannya:** retry pada
pencairan **sudah ada** di tingkat bisnis. `markFailed` memanggil `RequeueForRetry` yang mengembalikan
status ke `HOLDING`, dan cron `ProcessPendingSettlements` mengambil
`status = 'HOLDING' AND holding_release_at <= now`. Jadi settlement yang gagal memang dicoba lagi
otomatis. Sebelum perbaikan ini, satu timeout sudah cukup untuk mengirim referensi berbeda pada
percobaan berikutnya — **jalur bayar ganda yang aktif**, bukan teoretis. Klaim saya sebelumnya bahwa
"retry belum ada" salah dan sudah dikoreksi di evidence.

Temuan sampingan yang **sudah** diperbaiki ronde ini: `notificationSvc` nil pada jalur sukses tidak
lagi memicu panik (guard nil + `recover` pada goroutine + kegagalan kirim dicatat). Yang **belum**:
retry tingkat HTTP (hanya cron yang ada), dan idempotensi provider terhadap `ReferenceID` tetap
UNVERIFIED.

### Ronde 82 — gate anggaran baris gagal karena commit saya sendiri (DIPERBAIKI)

Ronde sebelumnya menambah metrik tahanan insentif ke `ride_dispatch_service.go`. Commit itu
membuat berkas tersebut 638 → 671 baris, melewati batas 650 yang dijaga
`scripts/check-order-service-line-budget.sh`. Akibatnya `make lint` gagal — dan **saya tidak
memeriksanya saat itu**, karena ronde tersebut hanya menjalankan build dan test paket, bukan gate
lint. Itu kelalaian yang bisa dibuktikan angkanya, bukan dugaan.

Perbaikan: blok RH-016 (ambang, `rideFraudAssessment`, `rideDistanceMetres`,
`rideFraudSignalNames`) dipindah ke `internal/service/ride_dispatch_fraud.go`. Berkas asal kembali
ke **580 baris**. Tidak ada simbol yang berubah; `go build` dan `go vet` hijau, dan test service,
handler, serta telemetry lulus.

Gate yang sama juga menunjuk `cmd/api/phase_routes.go` (653 baris) yang **sudah** melampaui batas
sebelum commit saya. Itu bukan regresi, tetapi membuat gate tetap merah, jadi diperbaiki dengan
cara yang sama: 85 baris rute admin dipindah apa adanya ke `cmd/api/phase_routes_admin.go`,
`phase_routes.go` menjadi 570 baris. Dibuktikan jumlah pendaftaran rute **tidak berubah**: 209
sebelum, 209 sesudah, tanpa satu pun rute dobel.

Temuan sampingan dari pemindahan itu: `TestAdminMoneyRoutesAreRoleGuarded` membaca satu berkas
secara hardcoded, sehingga langsung gagal hanya karena rute dipindah — dan, yang lebih berbahaya,
rute uang yang ditambahkan di berkas rute lain akan lolos tanpa diperiksa. Test kini membaca
**semua** `phase_routes*.go`. Dibuktikan masih menggigit: dengan `RequireRoles` dihapus sementara
dari rute payout di berkas baru, test gagal tepat pada rute itu; setelah dipulihkan, hijau.

Status ronde ini: `scripts/check-order-service-line-budget.sh` → **OK**, ketiga paket test hijau.
RH-016 tetap `PARTIAL` (antrean tinjauan tahanan belum ada); RH-017, RH-008, RH-018, dan sisa
L11–L17 belum disentuh.

**CI pada `efac1ae5`:** `CI/CD Staging` pertama kali berstatus *failure*, tetapi job yang gagal
hanya `Notification` — sebuah langkah `curl` ke api.telegram.org yang berakhir dengan exit 35
(SSL connect error). Bukan test, bukan build, bukan `-race`. Setelah job itu dijalankan ulang,
run yang sama selesai **success** pada attempt 2: 33 job sukses, 3 skipped, 0 gagal, termasuk
`Order Service Test (race)` dan `Payment Service Test (race)`. Job yang sama hijau pada empat
commit sebelumnya, dan isi commit ini tidak menyentuh notifikasi sama sekali, jadi penyebabnya
gangguan jaringan keluar. Dicatat di sini karena run merah yang tidak dijelaskan akan terbaca
sebagai regresi pada pemeriksaan berikutnya.

### Ronde 95 — gerbang akhirnya tersambung ke CI

Ronde sebelumnya memperbaiki `make test` (4 → 14 layanan) dan menambah
`scripts/check-test-target-coverage.sh`, lalu mencatat sendiri bahwa CI tidak memanggil
`make lint` maupun `make check-lint` sama sekali. Akibatnya gate itu hanya melindungi
orang yang menjalankannya dari terminal.

Pemeriksaan ronde ini menemukan hal yang lebih luas: **nol** skrip `scripts/check-*`
dipanggil CI. `check-money-path-swallow.sh` sudah ada lebih lama dan juga tidak pernah
jalan di pipeline, padahal ia menjaga jalur uang.

Ditambahkan job `repo-gates` (`Repository Gates`) di `staging.yml`: tanpa postgres,
redis, atau build, hanya menjalankan ketiga skrip. Kegagalannya menyebut penyebab dalam
hitungan detik, bukan setelah sebelas layanan selesai. Dibuktikan pada commit `20d90df0`:
job muncul dan hijau, 34 job sukses, 0 gagal.
### Ronde 96–97 — cacat kelas yang sama pada `make lint`

`make test` sudah diperbaiki (4 → 14 layanan) dan gerbangnya tersambung CI pada ronde
sebelumnya. Pemeriksaan berikutnya menemukan cacat **kelas yang sama** satu target lebih
jauh: `make lint` berlabel "Jalankan semua linter" tetapi hanya mem-vet **3 dari 12**
layanan Go. Sembilan layanan tidak pernah di-`go vet` — termasuk payment-service dan
merchant-service.

Cara menemukannya sama seperti sebelumnya: menghitung, bukan membaca label.

Diperbaiki: `lint` kini mem-vet 12 layanan, dijaga `scripts/check-lint-target-coverage.sh`
yang dibuktikan dua arah (gagal menyebut `backend/payment-service` saat barisnya dihapus
sementara). Dua cacat lain di jalur yang sama ikut ditutup, keduanya bukan dari kode:
`npm run lint` di admin-service selalu gagal karena paket itu tidak punya skrip `lint`
(kini `tsc --noEmit`), dan `|| true` penutupnya tidak berfungsi di cmd.exe Windows.

Satu kesalahan saya terulang di ronde ini: menaruh komentar `@#` di dalam resep Makefile,
yang membuat make di Windows mencoba mengeksekusinya. Pola yang sama sudah menggagalkan saya
sehari sebelumnya; komentar kini berada di atas definisi target.

`make lint` → exit 0 dengan 12 layanan. CI `35840fe7`: job `Repository Gates` menjalankan
kelima langkahnya, semuanya success (34 job sukses, 0 gagal).

## Coverage floor — ratchet, dua layanan hilang, kanari skip (ronde 107)

Floor di `ci/coverage-thresholds.json` diukur 2026-12-07, sebelum ratusan commit dan banyak
test baru. Aturan berkas itu sendiri: floor hanya naik setelah run hijau membuktikan angka
lebih tinggi. Ronde ini menjalankan aturan itu.

**Sumber angka: runner, bukan mesin lokal.** Dua run hijau dipakai: `50591271008` (SHA
`1407b363`) untuk coverage, `50598009288` (SHA `6ef9fb94`) untuk jumlah skip. Angka lokal
sengaja tidak dipakai — lokal tanpa Postgres/Redis membuat test ber-DB di-skip dan mengukur
program yang lebih kecil daripada yang dikirim.

**11 floor naik**: ads 15.00→16.75, auth 16.20→22.56, developer-platform 13.00→15.07,
integration-gateway 27.80→28.78, merchant 12.70→12.88, order 20.90→38.13, payment
14.70→33.76, routing 30.70→30.95, search 13.10→18.53, pkg/resilience 75.40→76.28,
admin-service 44.50→46.90.

**4 floor sengaja TIDAK dinaikkan** karena `terukur − 0.3` akan jatuh di bawah floor lama:
datalake-worker, pkg/logger, pkg/sentry, frontend. Baseline tetap diperbarui ke angka terukur,
minimum tidak diturunkan.

**Dua layanan yang tidak pernah diukur**: `notification-service` dan `support-ai-service` punya
`go.mod` dan test tetapi tidak ada di manifest, sehingga gate melaporkan "semua di atas floor"
sambil tidak pernah melihat keduanya. Sekarang terdaftar dengan angka CI (53.78% dan 43.68%),
dan `scripts/ci/coverage-gate.test.mjs` gagal bila ada `backend/*/go.mod` yang tidak terdaftar
tanpa pengecualian tertulis. Test itu dibuktikan merah dulu — ia menyebut kedua nama itu.

**Kanari skip**: test yang di-skip meninggalkan profil yang sah, jadi pemeriksaan "profil
hilang" tidak bisa melihatnya. `scripts/ci/go-skip-count.py` menghitung event `skip` yang punya
field `Test`, dan gate gagal bila melebihi `maxSkips` per layanan. Batas dari run `50598009288`:
merchant 10, order 8, search 5, payment 2, integration-gateway 1, sisanya 0. Batas hanya boleh
turun. Konektivitas DB kini diperiksa eksplisit oleh `scripts/ci/dsnprobe` (program Go), bukan
`psql` — versi pertama memakai `psql` dengan stderr dibuang, sehingga "psql tidak terpasang"
tidak bisa dibedakan dari "database mati" dan gate merah karena alasan yang salah.

**Tiga bug saya sendiri, tercatat karena gate yang hijau karena alasan salah adalah persis
yang dicegah tugas ini**: (1) penghitung skip merakit JSON dengan menambal berkas setengah
terbuka dan memeriksa `endswith('}')` yang selalu benar, sehingga penutup luar tak pernah
ditulis → `JSONDecodeError` di CI; (2) unit test lolos sementara CLI gagal, karena tidak pernah
menjalankan CLI; (3) satu test CLI "lolos" karena `python3` tidak ada di Windows, bukan karena
CLI menolak argumen.

**Gate lokal bisa merah saat CI hijau, dan itu benar.** Mesin tanpa Postgres/Redis mengukur
order-service 21.05% melawan floor 38.13%. Itu bukan alasan menurunkan floor; itu sinyal yang
sama yang ditangkap kanari skip.

Bukti lengkap: `docs/task-evidence/DX-2026-003.md`, bagian "Ratchet 2026-12-20".

### Gate kedua yang flaky, ditemukan saat memverifikasi yang pertama

Saat memastikan `go.mod` baru (`scripts/ci/dsnprobe`) tidak mengganggu gate lain,
`scripts/check-test-target-coverage.sh` gagal — lalu lulus pada run berikutnya tanpa ada
berkas yang berubah. Tujuh run berturut-turut menghasilkan satu merah (`search-service`) dan
enam hijau; sepasang run berikutnya menuduh `support-ai-service`, lalu `auth-service` plus
`datalake-worker`. Makefile memuat ketiganya sepanjang waktu.

Sebabnya: pemeriksaan ditulis sebagai `if ! printf ... | grep -q ...` di bawah
`set -o pipefail`. `grep -q` keluar pada kecocokan pertama, penulis pipa menerima SIGPIPE
(141), dan pipefail menggagalkan seluruh pipeline — sehingga baris yang ADA bisa dilaporkan
TIDAK ADA, tergantung waktu. Kembarannya di lint punya cacat sama di dua tempat, yang berarti
laporan "OK: the 'lint' target vets every Go service" saya sebelumnya hijau karena kebetulan,
bukan karena bukti.

Keduanya kini tanpa pipeline (here-string, dan `grep -rq` untuk mencari `.go`). Dibuktikan dua
arah, 20 run masing-masing: Makefile benar → 20/20 hijau; satu layanan dihapus → 20/20 merah
dan semuanya menyebut layanan itu. Gate yang jawabannya berubah tiap run lebih buruk daripada
tidak ada gate, karena melatih orang mengulang sampai hijau.

## Protokol

- Awal sesi: `git status`, `git log -20`, baca berkas ini.
- Jangan menyentuh berkas agent lain yang belum ter-commit.
- Dilarang fitur F-series baru; F1/F5/F6/F9 hanya perbaikan bug.
- Jangan menurunkan ambang coverage atau melemahkan test.
- Tiap item: test gagal dulu → perbaikan akar → regresi → evidence → commit kecil.

### Keputusan pemilik 2026-12-17 — irama commit/push (menyimpang dari protokol awal)

Protokol awal berbunyi "setelah tiap item: commit kecil, push". Itu **diubah atas persetujuan pemilik**
setelah diukur bahwa sekitar dua per tiga commit sesi ini hanya menyentuh `docs/`, dan setiap push
memicu run CI penuh (10–20 menit) — sebagian besar waktu habis menunggu, bukan bekerja.

Tiga perubahan yang disetujui:

1. **Commit tetap per item**, tetapi **push dikumpulkan per ronde** (bukan per item). GitHub Actions
   berjalan per push pada SHA head, jadi lima commit lokal + satu push = satu run CI.
2. **Verifikasi CI hanya untuk** commit yang menyentuh kode, atau commit yang mengubah status task
   menjadi `COMPLETE`/`BLOCKED`. Commit dokumentasi-saja tidak ditunggu CI-nya, karena gate yang relevan
   (`validate_task_evidence.py`) sudah dijalankan lokal sebelum commit.
3. Penyimpangan ini **dicatat di sini** agar tidak terbaca sebagai kelalaian protokol.

**Yang TIDAK berubah:** test gagal dulu, perbaikan akar, test regresi, evidence, dan validator lokal.
Push tetap ke `staging` langsung, tanpa branch fitur dan tanpa PR (AGENTS.md §5). Penurunan kualitas
gate apa pun tetap dilarang.

## Ronde 4 — 2026-12-20: floor per berkas jalur uang ditegakkan

Delapan kelompok berkas jalur uang dinaikkan, semuanya lewat run CI hijau dan uji mutasi
lebih dulu. Tidak ada floor atau `maxSkips` yang diturunkan (diverifikasi ulang: 0 penurunan).

| Grup | Sebelum | Sesudah | Mutasi terbunuh | Run |
|---|---:|---:|---:|---|
| payment / ledger | 0.00 | 94.44 | 4 | 50614958157 |
| payment / refund | 9.35 | 14.02 | 4 | 50619647222 |
| payment / disbursement | 13.79 | 93.10 | 5 | 50621542285 |
| payment / wallet | 25.03 | 25.73 | 4 | 50623309381 |
| merchant / enforcement | 0.00 | 38.46 | 5 | 50625193664 |
| order / settlement | 44.90 | 45.98 | 5 | 50627960156 |
| order / wallet-ledger | 24.46 | 58.80 | 5 | 50630036504 |
| merchant / finance-report | 13.29 | 16.52 | 5 | 50632817445 |

Floor tingkat layanan ikut bergerak: payment 33.76 → 35.26, merchant 12.88 → 14.37,
order 38.13 → 38.47. `maxSkips` merchant tetap 9 (diturunkan 10 → 9 lebih awal).

**Cacat pada alat uji mutasi saya sendiri, tiga kali, semuanya menghasilkan "HIDUP" palsu:**
pola test per-mutasi (`TestProcessTip|TestRefundTip` tanpa `TestProcessRefund`), konstanta
`ALL_*` yang ditambahkan tetapi tidak dipakai, dan mutasi dengan `old == new` yang tidak
mengubah kode. Aturannya sekarang: setiap mutasi diuji oleh **seluruh himpunan test paket**,
dan mutasi yang tidak benar-benar mengubah kode dilaporkan SKIP.

**Dua kali nyaris menimpa test yang sudah ada.** Berkas refund benar-benar tertimpa dan gate
menangkapnya (refund turun ke 8.41%); kedua test asli dipulihkan verbatim. Berkas
`ride_ledger_separation_test.go` diperiksa lebih dulu dan penulisan dibatalkan. Sejak itu
setiap berkas test baru didahului pemetaan test yang sudah ada.

**`make lint` lulus** (0 error, 510 warning lama). **`make test` dengan DSN** gagal pada dua
test yang tidak disentuh ronde ini (`ride_incentive_hold_queue`, `safety_incident_paging`);
keduanya hijau di CI, jadi kegagalannya berasal dari residu database lokal.

**Sisa pekerjaan untuk ronde berikutnya:** enam test merchant masih berbagi satu DSN dengan
`TestMerchantFinanceStatementIntegration` yang gagal (9 entri vs 8 diharapkan); sampai itu
dipahami, hanya test ADS yang boleh diaktifkan. `merchant/enforcement` dan
`payment/refund` masih grup terendah.

## Ronde 5 — 2026-12-20/21: empat sisa ditutup, skip merchant jadi nol

### 1. Statement finance: hipotesis terbukti, bukan bug

Dump entri membuktikan entri kesembilan adalah `tax` / `debit` / 3500 /
**`affects_balance=false`** / `order_tax_snapshot` / "Order tax snapshot (informational)".
Trigger settlement menambahkannya saat `orders.ppn_idr > 0` (fixture: 3500, ada di seed CI),
dan net balance 17500 memang sudah mengecualikannya. **Bukan bug uang.** Test diubah:
jumlah per tipe (peta ketat) + asersi bahwa entri pajak tidak mengubah saldo. Mutasi pada
fungsi DB `materialize_merchant_settlement_statement` membuktikannya (3 terbunuh).

Temuan sampingan: `TestMerchantQualityScoreIntegration` juga tidak memeriksa apa pun —
asersinya `score == customer_review` adalah tautologi yang selalu gagal di fixture tanpa
bukti. Diganti invarian `score == Σ(komponen × bobot)` dengan bobot dibaca dari DB, dan
mutasi pada `merchant_quality_calculate` (3 terbunuh). Test itu juga kini membuat menu
item sendiri karena merchant fixture tidak punya item katalog.

### 2. Rantai aktivasi merchant + BUG produksi

Seed ditambah `merchant_legal_profiles`, `merchant_market_verification_requirements`
(market `ID`, bukan `ID-JK` yang tidak cocok dengan `merchants.market_code`), dan
`merchant_documents`, lalu transisi lewat `transition_merchant_onboarding`
(`SUBMITTED → VERIFYING → ACTIVE`). Branch fixture dikodekan `MAIN` karena test lifecycle
mensyaratkannya. Seed idempoten: `merchant_documents` tidak punya kunci unik, jadi
`ON CONFLICT` tidak mendedup — diganti `NOT EXISTS` (terbukti: run kedua `INSERT 0 0`).

Mengaktifkan test itu memunculkan **bug produksi**: setiap transisi order merchant gagal
dengan `42P08 inconsistent types deduced for parameter $1`, karena `$1` dipakai sebagai
nilai kolom sekaligus pembanding teks. Artinya merchant tidak bisa menerima pesanan sama
sekali — dan itu tidak terlihat karena satu-satunya test yang menyentuhnya di-skip.
Diperbaiki dengan cast eksplisit, dicatat di `BUG-MERCHANT-TRANSITION-001.md`, dengan
empat test regresi (accept, cancel + alasan tersimpan, replay idempoten, target tidak sah).
Mutasi yang sah (mencabut cast) mengembalikan `42P08`; dua kandidat lain dinyatakan
**tidak sah** dan tidak dihitung karena tidak menciptakan ambiguitas.

### 3. Coverage jalur uang

| Grup | Sebelum | Sesudah | Mutasi |
|---|---:|---:|---:|
| payment / refund | 14.02 | **64.49** | 4 |
| merchant / enforcement | 38.46 | **79.49** | — |

Tahap payment/refund menguji bagian `Ingest` yang belum pernah berjalan sama sekali
(replay `duplicate: true` tanpa entri ledger kedua, regresi status dicatat sebagai
exception dan berbalas 409, refund tanpa referensi 400, commit gagal 503) dengan
`sqlmock` — bukan DSN payment, karena mengisi DSN itu memerahkan dua suite lain.

Tahap enforcement mengubah urutan fixture: order dibuat dengan status terminal dulu,
`order_legs` leg 1, baru status hidup. Simulasi "order selesai" juga harus pindah status
ke `completed` sebelum leg dihapus, karena trigger menolak menghapus leg saat order aktif.
Satu asersi global (`COUNT` order cocok = 1) diganti pemeriksaan order uji itu sendiri:
hitungan global membaca 5 karena sisa order dari run sebelumnya, dan itu tidak ada
hubungannya dengan aturan yang diuji.

### Hasil akhir skip

Merchant-service **10 → 0**. `maxSkips` 10 → 9 → 2 → 1 → 0 (setiap penurunan dari run CI
hijau). Total skip repo 26 → 16.

### Catatan cacat alat (lagi)

1. Skrip mutasi kembali memutasi **asersi test**, bukan kode yang menghasilkan keadaan,
   dan melaporkan HIDUP palsu — sudah diralat dan mutasinya dijadikan komentar penjelas.
2. `set -euo pipefail` membuat langkah CI berhenti **sebelum** blok pelaporannya berjalan,
   sehingga gate merah tanpa satu pun nama test. Sudah diperbaiki: status ditangkap dan
   compile error/panic ikut disurface.
3. Asersi test yang mematok teks galat membuat test lulus lokal dan gagal di DB bersih.
   Diganti pemeriksaan properti. Reproduksinya dilakukan dengan DB probe dari
   migrasi+seed, bukan menebak dari log CI.
4. Heredoc `python - <<EOF` gagal di PowerShell (beberapa kali). Solusi yang dipakai:
   tulis skrip ke berkas.

## Ronde 6 — 2026-12-21: sapuan placeholder, market_code, skip bertentangan, -race

Bukan ronde menaikkan angka, melainkan menutup cacat yang membuat test tidak bisa dipercaya.
Hasil sampingannya: **empat bug produksi tambahan** di luar `BUG-MERCHANT-TRANSITION-001`.

### 1. Sapuan placeholder ganda — lima query yang tidak pernah bisa dieksekusi

1.710 literal SQL disisir, 41 kandidat diuji `PREPARE` ke Postgres sungguhan. Empat selain yang
sudah dikenal ditolak server **sebelum eksekusi**:

| Berkas | Akibat bagi pengguna |
|---|---|
| `auth-service` `UpdateStatus` | `SuspendCourier` selalu gagal — kurir tidak bisa ditangguhkan |
| `developer-platform-service` `MarkDeliveryFailure` | Jadwal retry webhook tidak pernah ditulis |
| `order-service` `UpdateStatusOptimistic` | Transisi optimistik (jalur utama klien) selalu gagal |
| `order-service` `SetVerificationStatus` | Verifikasi kendaraan kurir selalu gagal (42P08 lalu 42804) |

Nuansa: varian non-optimistik `UpdateStatus` lolos hanya karena `AND (status = $1 ...)` menambatkan
tipe. Keberuntungan, bukan keamanan — keduanya kini bercast eksplisit.

Guard otomatis di CI (`SQL placeholder type guard (42P08)`) + 9 test. Guard versi pertama
menghasilkan 13 positif palsu karena membaca `AND status = $2` di WHERE sebagai penetapan;
sekarang dibatasi ke klausa `SET`.

### 2. market_code — satu perbandingan memang tidak menormalkan

Diukur: kebijakan `'id'` vs merchant `'ID'` = **0 cocok** tanpa normalisasi, **1 cocok** dengan
`lower()`. Merchant diam-diam jatuh ke kebijakan `'*'`. Diperbaiki di `QualityScore` (termasuk
prioritas `ORDER BY`). Tanpa perubahan data/skema.

Test-nya salah tiga kali sebelum benar — ketiganya jenis yang sama: menjalankan salinan SQL,
memilih merchant yang kebetulan huruf kecil, lalu cleanup salah urutan yang menelan galat FK.
Setelah diperbaiki, tiga mutasi terbunuh.

### 3. Skip yang bertentangan — dua fakta tentang dua layanan

`TestMerchantBranchCheckoutBoundaryIntegration` hidup di **order-service**, tapi membaca env
fixture merchant yang dulu hanya diekspor untuk iterasi merchant-service. Jadi test itu skip
setiap run, sementara `maxSkips` merchant 0 memang benar. Kini env-nya diekspor untuk
order-service juga; test berjalan dan PASS.

### 4. -race

Job race merchant-service **tidak ada sama sekali** sebelumnya. Job race payment-service menyuntik
`TEMBUS_PAYMENT_TEST_DATABASE_URL` yang tidak dibaca siapa pun — dua suite payment diam-diam skip.
Ditambah: job race merchant-service, DSN payment dengan nama benar, env enforcement untuk job race
order-service, `-v` agar PASS/SKIP per test terlihat di log.

Kegagalan pertama run `e977a780` (dua job merah) penyebabnya nyata dan bukan tebakan: job race
order-service tidak me-seed fixture (`merchant_branches_merchant_id_fkey`), dan job auth-service
tidak punya DSN sehingga test regresi courier fail-closed. Keduanya diperbaiki di `eb6c9cde`;
run `50669630399` hijau dengan keempat job race sukses.

`-race` tidak bisa dijalankan lokal (`gcc` tidak ada), jadi seluruh buktinya dari runner Ubuntu.

### Cacat alat yang tercatat ronde ini

- Skrip verifikasi pertama mengimpor modul bantu yang tidak ada, dan test guard memakai `require`
  di berkas `.mjs`. Keduanya kesalahan saya sendiri, diperbaiki sebelum dipakai.
- `uuid.MustParse` atas env yang bisa kosong akan panic, bukan skip — diganti fallback query.
- Cleanup test yang menelan galat FK meninggalkan data lintas run dan membuat run berikutnya
  gagal karena alasan yang salah.

## Ronde 7 — 2026-12-21: PREPARE seluruh literal SQL, smoke ride, dua sisa

Gate sapuan naik kelas: dari satu pola placeholder menjadi **PREPARE setiap literal SQL statis**
di seluruh backend (1.890 literal diekstrak, 1.646 diuji, 244 dikecualikan dengan alasan tertulis).
Gate ini dipasang di CI dengan ratchet baseline 27 entri, dan gagal bila ekstraktor menemukan nol
literal.

Dua bug nyata ditemukan dan diperbaiki:
- `food_substitution_repository.go` — 42P08 `integer versus bigint`; substitusi yang disetujui
  tidak pernah menerapkan harga pengganti. Mutasi "cabut cast" terbunuh.
- `users.store_name` + `default_pickup_address` dipakai 5 query tetapi **tidak pernah dibuat
  migrasi**; login/registrasi/payment link selalu gagal pada DB hasil migrasi. Diperbaiki lewat
  migrasi baru.

Sisa 31 kegagalan dicatat di baseline, tidak disembunyikan: empat tabel hilang, enam kolom hilang,
dan galat mekanis (RETURNING sebelum ON CONFLICT, jumlah kolom ≠ ekspresi, kolom ambigu, GROUP BY).

Smoke repository ride: enam jalur (abuse, pricing, vehicle, audio, booked passenger, lost item)
dijalankan ke Postgres sungguhan, semuanya PASS. Sembilan kegagalan yang muncul semuanya
kekurangan fixture saya sendiri, bukan bug repository — dicatat satu per satu. Evidence ride
COMPLETE ditinjau: tidak ada yang diturunkan, karena ketiganya mengklaim pekerjaan klien Android,
bukan bukti repository Go.

`MarkDeliveryFailure` kini punya fixture berantai bergerbang `TEMBUS_TEST_DB_DISPOSABLE=true`,
terbukti dua arah (SKIP tanpa gerbang, PASS dengan gerbang) dan nol baris tersisa setelah cleanup.

Koreksi penting: `market_code` di `CurrentMerchantCommissionTerms` **bukan** bug reproducible —
trigger meng-upper kontrak dan merchant NOT NULL berdefault, jadi `LOWER()` di sana adalah
pengerasan defensif. Audit diperbaiki agar tidak mengklaim lebih dari bukti.

Cacat alat yang terulang: gate membaca stdout saja (psql menulis ERROR ke stderr, exit 0) sehingga
melaporkan "semua lolos" tanpa melihat apa pun; penanda di aliran berbeda dari galat; dan deteksi
konkatenasi dengan menebak isi. Semuanya diperbaiki dan dikunci test.

## Ronde PREPARE-semua 2 (2026-12-21, lanjutan setelah sesi terputus)

Lima query yang gagal PREPARE nyata ditutup di akar masalah: promo order merchant
(`orders.merchant_promo_discount_idr` → subquery `merchant_settlements`), `INSERT` klaim biaya
logistik 18 kolom vs 17 ekspresi, `orders.awb` → `awb_number`, `read_at` ambigu, dan
`service_duration_minutes` ambigu. Dua positif palsu gate ikut diperbaiki (`looksLikeSql` pada
prefiks sqlmock, titik koma yang tertelan komentar `--`). Baseline turun 20 → 7 kegagalan
(16 → 7 identitas unik); rincian: `docs/bug-sweep/PREPARE-ALL.md` dan
`docs/bug-sweep/BUG-SQL-PREPARE-002.md`. Sisa 7 tetap tercatat di baseline, tidak disembunyikan.

Catatan alat: DB dev lokal tidak bisa dipakai gate penuh — riwayat `goose_db_version` bolong 29
migrasi sehingga `goose up` menolak, dan goose v3.30.2 lokal gagal pada migrasi partisi
`tembus_ensure_partitions`. Verifikasi gate penuh karenanya lewat CI pada DB bermigrasi penuh.

## Ronde 8 — 2026-12-21: sapuan PREPARE tuntas, baseline 31 -> 0

Gerbang PREPARE kini hijau tanpa daftar "galat yang sudah diketahui": 1.940 literal
diekstrak, 1.711 di-PREPARE, 229 dikecualikan dengan alasan tertulis, 0 gagal.
Baseline dikosongkan, jadi setiap kegagalan baru langsung memerahkan CI.

Bug terakhir yang ditutup: dua tabel yang dipakai kode tetapi tidak pernah dibuat
migrasi (`courier_local_security_logs`, `user_notification_preferences`). Migrasi
`20261221000003` menambahkannya, dan dua test integrasi membuktikannya dua arah:
PASS dengan migrasi, FAIL 42P01 saat tabel dihapus, lalu PASS lagi setelah
dipulihkan.

Tiga kelas positif palsu gate ditutup dengan deteksi berbasis konteks pemanggilan
(matcher sqlmock, argumen `regexp.MustCompile`, fragmen `strings.Builder`), bukan
dengan menebak isi literal. Satu cacat yang membuat CI merah keliru juga
diperbaiki: titik koma penutup ditulis di baris baru agar komentar `--` tidak
menelannya.

Batas gate dicatat jujur: `ON CONFLICT` tanpa unique index lolos PREPARE dan baru
gagal saat eksekusi. Karena itu setiap perbaikan ikut dibuktikan lewat eksekusi,
bukan hanya parse.

Butir 2, 3, dan 4 sudah tertutup lebih dulu dengan bukti eksekusi dan CI hijau.

### Status akhir goal — 2026-12-21

CI hijau penuh untuk SHA `78916232`: Task Evidence Gate, Security Scan Pipeline,
Coverage Gate, CI/CD Staging semuanya `completed / success`. Remote `staging`
sama dengan lokal.

Keempat butir selesai dengan bukti, bukan klaim:

1. **PREPARE semua literal SQL** — baseline 31 -> **0** tanpa menurunkan ambang
   apa pun. 1.940 literal diekstrak, 1.711 di-PREPARE, 229 dikecualikan dengan
   alasan tertulis, `ci/prepare-all-baseline.json` kosong sehingga setiap
   kegagalan baru langsung memerahkan CI. Gate juga tetap gagal bila ekstraktor
   menemukan nol literal.
2. **Smoke repository ride** — enam test PASS ke Postgres sungguhan, seluruh
   metode publik tujuh berkas `ride_*` tercakup, cleanup 0 baris. Evidence ride
   COMPLETE ditinjau ulang dan **tidak** ada yang perlu diturunkan, karena
   ketiganya mengklaim pekerjaan klien Android, bukan repository.
3. **MARKET_CODE** — `LOWER()` di kedua sisi, test regresi, dan audit yang
   mencatat jujur bahwa premisnya terbantah data: trigger sudah meng-upper
   kontrak, jadi ini pengerasan defensif, bukan bug yang bisa direproduksi.
4. **MarkDeliveryFailure** — helper fixture rantai FK dengan ID unik dan cleanup
   berurutan, bergerbang `TEMBUS_TEST_DB_DISPOSABLE=true`; dibuktikan dua arah
   (SKIP tanpa gerbang, PASS dengan gerbang) dan sudah dipasang di workflow CI.

Sepanjang jalan, gerbang PREPARE menemukan dan menutup 15+ bug yang tidak
terlihat dari kompilasi maupun test berbasis mock — termasuk dua tabel yang
dipakai kode tetapi tidak pernah dibuat migrasi mana pun, sehingga jejak audit
aksi keamanan kurir dan preferensi notifikasi pengguna tidak pernah tersimpan.
