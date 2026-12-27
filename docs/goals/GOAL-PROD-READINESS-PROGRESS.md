# GOAL PROD READINESS — PROGRES

**Branch:** `staging` · **Mulai:** 2026-12-26 · **Peran:** LEAD + BUILDER (bekerja sendiri)

Keputusan pemilik 2026-12-17 tentang cadence commit/push (AGENTS.md §5) berlaku: commit kecil
per butir, push per ronde. Berkas ini mencatat deviasi dari cadence yang lebih ketat bila ada.

---

## FASE 0 — INVENTARIS

| Butir | Keadaan | Bukti |
|---|---|---|
| `docs/PRODUCTION-READINESS-MATRIX.md` | **ADA** | Baris per fitur/vertikal, kolom per permukaan, party matrix §15.2 |
| Definisi siap-produksi per fitur | **ADA** (diacu dari checklist lama, bukan diduplikasi) | Enam checklist yang sudah ada dirujuk di matriks |
| Inventaris rute backend | **ADA (heuristik)** | `scripts/authz-route-inventory.sh`: order 184/166, merchant 85/0, auth 50/16, payment 31/11, gateway 20/16, ads 19/0, search 11/0, notification 5/0, developer 4/0, support-ai 3/0, routing 2/0 |
| Inventaris spec OpenAPI | **ADA** | auth + order (dibangkitkan), developer + ride (tangan); **tujuh service belum punya spec** |
| Inventaris klien | **ADA (hitungan)** | Android customer 135 endpoint, kurir 88, merchant 77, admin-dashboard 44, customer web 12, merchant web 2 |

### Yang TIDAK saya klaim selesai

- Matriks fitur terisi **NC (NOT_CHECKED)** untuk hampir semua sel klien. Backend, kontrak, dan
  skala klien sudah diukur; per-sel belum diperiksa satu per satu. Itu pekerjaan Fase 1–2.
- Cakupan test skenario multi-pihak (`make test-scenarios`) **belum diinventaris**.
- Legal/hukum Fase 4.6 **belum disentuh**.

---

## Temuan awal yang menentukan urutan kerja

1. **`merchant-service`: 85 rute, 0 gate terdeteksi skrip.** Ini bisa berarti pola guard-nya
   berbeda, atau memang ada rute tanpa authz. Skrip inventaris sendiri mencatat pernah salah tiga
   kali dengan cara yang persis begini, jadi **verifikasi tangan dulu** sebelum menyebutnya celah.

   **SELESAI DIPERIKSA (ronde ini) — dugaan itu SALAH.** Rantai middleware-nya memang tanpa auth
   (`base_middleware.go:268-270`) dan `parseUserID` hanya memeriksa UUID
   (`merchant_handler.go:40-61`), tetapi `api-gateway` menghapus header identitas dari klien
   (`index.ts:539`) lalu mengisinya hanya setelah JWT terverifikasi. Modelnya kepercayaan header
   internal, dan itu sudah diverifikasi di `docs/bug-sweep/AUTHZ-SWEEP.md` §"Temuan 2".

   Saya sempat berada satu langkah dari menulis `BUG-MERCHANT-AUTHZ` — yang akan menjadi **temuan
   palsu keempat** dengan pola yang persis diperingatkan skrip inventaris. Yang menyelamatkan
   adalah aturan di goal itu sendiri: jangan menandai celah tanpa bukti yang dijalankan.

   **Sisa risiko yang tetap terbuka:** `AUTHZ-SWEEP.md:123-126` mencatat topologi jaringan
   (`UNVERIFIED`), dan grep ronde ini menunjukkan `merchant-service` tidak memverifikasi HMAC
   internal sementara `ads-service` (`internal/auth/gateway.go:79`) dan `search-service`
   (`internal/auth/gateway.go:53`) memakainya. Selisih antar-service ini masuk Fase 2.
2. **`merchant-web`: 2 panggilan → ternyata 40.** **Dikoreksi ronde ini: angka saya yang salah, bukan
   aplikasinya.** `merchant-web` punya 39 berkas di `src/` dan 40 pemanggilan lewat instance axios
   terpusat (`src/lib/api.ts:13`; contoh `Layout.tsx:153`, `MenuEditor.tsx:95`,
   `Dining.tsx:113-161`, `Login.tsx:47`). Pola pertama saya — `fetch(|axios.get(` — hanya
   menangkap 2 karena aplikasi ini memakai `api.(get|post|put|patch|delete)`.

   Dua dari empat "temuan mencurigakan" di pengukuran pertama kini terbukti **kesalahan pola ukur
   saya sendiri**. Keduanya sudah dikoreksi di matriks, dan matriks kini membawa catatan metodologi
   yang memperingatkan agar angkanya tidak dibaca sebagai kebenaran final.
3. **Tidak ada satu service pun yang punya gerbang CI spec-vs-handler.** Dua spec yang
   dibangkitkan (auth, order) akan menyimpang tanpa ada yang tahu.
4. **Paritas klien tidak diasumsikan**: customer web 12 panggilan vs Android customer 135 endpoint.
   Bukan berarti fitur hilang dari web — tetapi tidak boleh diklaim setara tanpa dibandingkan.

---

## Status Fase

| Fase | Keadaan | Catatan |
|---|---|---|
| 0. Inventaris | **SELESAI** | matriks + progres ada, angka nyata, celah dinyatakan |
| 1. Konsistensi FE–BE–API | **SEBAGIAN** | Kategori (a): A1–A3 **DITUTUP** (lupa-PIN, ter-push), A6–A9 **PALSU** (rutenya terdaftar; cacat ekstraktor multi-baris), A4–A5 **NYATA & BLOCKED** pada keputusan pemilik. Kategori (b) `NOT_CHECKED`, (c) ditunda sengaja. Kategori (d): `admin-service` **sudah** punya kontrak (koreksi klaim lama), `payment-service` **kini punya** kontrak + gerbang yang terbukti lewat uji mutasi; sisa celah `merchant-service` dan enam service kecil |
| 2. Tutup celah per fitur | **SEBAGIAN** | P0 uang, dua butir selesai. (1) Idempotensi: `Refund` dan `DeductFromHold` tidak lagi melewati pemeriksaan replay saat referensi kosong, dan `Refund` menolak `amount <= 0` (`wallet_service.go:709,1071`; bukti `docs/bug-sweep/BUG-MONEY-IDEMPOTENCY.md`, 3 test regresi hijau). (2) Keseimbangan ledger: invarian debit = kredit kini ditegakkan di titik tulis bersama `CreateJournalWithEntries`, berlaku untuk wallet dan BNPL (`postgres_ledger_repository.go`; bukti `docs/bug-sweep/BUG-LEDGER-BALANCE.md`, 7/7 test `CreateJournalWithEntries` hijau). P0 identitas, satu butir: pengiriman OTP customer kini benar-benar terjadi (sebelumnya `AuthService.RequestOTP` menyimpan kode lalu berhenti tanpa provider sama sekali) — `auth_service.go`, `cmd/api/main.go`; bukti `docs/bug-sweep/BUG-OTP-DELIVERY.md`, 2 test regresi hijau, `go build ./...` exit 0, seluruh paket `auth-service` hijau. Suite `payment-service` 8 paket hijau. **Belum:** balapan baca-tulis (perlu `UNIQUE (wallet_id, type, reference_id)` setelah audit duplikat) + test konkurensi PostgreSQL (`NOT_RUN`), test e2e ledger terhadap PostgreSQL (`NOT_RUN`), pengiriman OTP lewat Zenziva belum diuji (`NOT_RUN`, butuh kunci pemilik), migrasi `otp_logs.code` belum diterapkan ke database sungguhan (`NOT_RUN`), dan verifikasi authz pada lima service. **Selesai juga:** OTP tidak lagi tersimpan polos — `otp_logs.code` kini berisi hash HMAC, keempat jalur (simpan login, simpan reset, verifikasi login, verifikasi reset) diubah bersamaan, kolom dilebarkan lewat `database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql`; bukti `docs/bug-sweep/BUG-OTP-STORAGE.md`, test merah lebih dulu lalu hijau, seluruh paket `auth-service` hijau. P0 keselamatan, satu butir: tiga jalur SOS (`ArriveAtSOS`, `SubmitHelperReport`, `MarkAsTampered`) kini memeriksa pemilik insiden — sebelumnya kurir asing bisa menyelesaikan SOS orang lain, menyumbang laporan penolong, atau menandainya sabotase GPS (`order-service/internal/service/sos_service.go`); bukti `docs/bug-sweep/BUG-SOS-AUTHORIZATION.md`, 4 test otorisasi (3 merah lebih dulu + 1 anti-overblocking), suite `order-service` 15 paket hijau. Kontrak galat SOS juga sudah benar: sebelumnya kelima handler berakhir di `WriteInternalError` sehingga penolakan otorisasi, insiden selesai, dan kuota penuh semuanya keluar 500 dengan pesan internal — kini tiga sentinel `domain` dipetakan satu helper `writeSosError` (403/409, sisanya tetap 500 tanpa bocor); bukti `docs/bug-sweep/BUG-SOS-ERROR-CONTRACT.md`, 3 test merah lebih dulu lalu 4/4 hijau. **Belum di SOS:** `RequireRoles` belum dipasang di rute SOS, kuota penolong `5` masih literal (§6.1), kode galat baru belum masuk kontrak OpenAPI (FASE 1), skenario multi-pihak level 2/3 `NOT_RUN`. P0 uang, butir ketiga: balapan baca-tulis pada referensi yang sama kini ditutup di tingkat skema — partial unique index `(wallet_id, type, reference_id) WHERE reference_id IS NOT NULL AND reference_id <> ''` pada `customer_wallet_transactions` dan `courier_wallet_transactions` (`migrations/20261226175317_wallet_tx_unique_reference.sql`), dan `CreateTransaction` memakai `ON CONFLICT … DO NOTHING` lalu mengembalikan baris tersimpan; bukti `docs/bug-sweep/BUG-WALLET-TX-IDEMPOTENCY.md`, 2 test merah lebih dulu lalu hijau, `go build ./...` exit 0, suite `payment-service` 8 paket hijau. ⚠️ Migrasi wajib jalan **sebelum** kode naik, kalau tidak setiap penulisan transaksi wallet gagal. **Belum di uang:** test konkurensi dua koneksi nyata `NOT_RUN`. Migrasi unique index kini **sudah terbukti dijalankan** (2026-12-27) di PostgreSQL 16.16 sekali pakai: kedua index terbentuk, migrasi idempoten saat diulang, duplikat ditolak `duplicate key value violates unique constraint "uq_customer_wallet_tx_reference"`, tipe berbeda serta baris `NULL`/kosong tetap lolos, dan klausa `ON CONFLICT` milik `CreateTransaction` diterima; urutan deploy migrasi-dulu berubah dari INFERRED menjadi VERIFIED (`there is no unique or exclusion constraint matching the ON CONFLICT specification` saat index dilepas). P0 uang, butir keempat: idempotensi SOS lintas-dompet — penalti korban dan hadiah penolong memakai `reference_id` insiden yang sama di dompet berbeda, sedangkan `GetTransactionByReferenceID` mencari hanya dengan `reference_id`, sehingga hadiah penolong menemukan baris milik korban lalu berhenti **tanpa membayar, tanpa galat, tanpa log** (`wallet_service.go:785,874`); kini pemeriksaan dilakukan di dalam transaksi dan membandingkan `WalletID`; bukti `docs/bug-sweep/BUG-SOS-CROSS-WALLET-REFERENCE.md`, 2 test merah lebih dulu (`saldo digerakkan 0 kali, want 1`) lalu 8/8 test `TestSos*` hijau, suite `payment-service` 8 paket hijau. **Masih terbuka:** `GetTransactionByReferenceID` (`postgres_repository.go:397-417`) tetap tanpa scope wallet/tipe dan dipakai di 11 titik — baru dua pemanggil SOS yang diperbaiki; jalur replay unique-violation SOS juga masih memakai lookup tanpa scope |
| 3. Lintas-fitur dan operasional | **BELUM** | |
| 4. Market launch readiness | **BELUM** (OWNER OVERRIDE, boleh fitur baru) | syarat: semua P0 Fase 2 selesai dulu |
| 5. Penutup | **BELUM** | |

---

## Ronde berjalan — pembacaan referensi wallet ber-scope (commit `4b478bda`)

**Terkirim ke `staging`**, `origin/staging == HEAD == 4b478bda`. Isi: tujuh berkas (+437/−48) —
`wallet_service.go`, tiga berkas test, dan tiga dokumen bukti/matriks/review-queue.

Sembilan jalur uang kini membaca referensi dengan scope dompet: empat titik SOS, `CreateTopUp`,
`depositReplay`, `ProcessTip`, `RefundTip`, `DeductFromHold`. Yang ronde ini tambahkan empat terakhir.

Bukti dijalankan, bukan diklaim:

| Bukti | Hasil |
|---|---|
| `go build ./...` | exit 0 |
| `go vet ./internal/...` | exit 0 |
| `go test ./... -count=1` | 8 paket `ok` |
| Mutasi deposit (lookup dikembalikan tanpa scope) | FAIL `deposit sah ditolak karena reference milik dompet lain: reference_id deposit sudah dipakai untuk permintaan yang berbeda`, lalu `ok` |
| Mutasi tip/hold/refund (ketiganya sekaligus, `scoped lookups left: 6`) | **tiga** test FAIL bersamaan dengan pesan saldo asli, lalu 8 paket `ok` |

**Catatan metode yang penting dan jangan hilang:** fake `depositRepo` yang lama mengembalikan
`ErrNoRows` pada lookup pertama tanpa peduli dompet, sehingga uji mutasi **tetap hijau** walau scope
dilepas (`mutant_exit=0`). Hijau itu tidak membuktikan apa pun. Yang membuat mutan merah adalah fake
khusus yang meniru salah-baca lintas dompet. Hal sama berlaku untuk tip/hold: sebelum ronde ini satu-
satunya test yang menyentuhnya hanya menolak referensi kosong, jadi tidak ada yang akan merah.

Mutasi pertama untuk tip/hold juga **gagal membuktikan apa pun** karena dua dari tiga string pengganti
tidak cocok indentasi — hanya satu titik yang benar-benar berubah (`scoped lookups left: 8`, mestinya
6). Saya ulang dengan target satu baris yang unik, dan itulah hasil yang dicatat.

**Sisa dan tidak diklaim:** dua pemanggil masih memakai lookup tanpa scope —
`HandleTopUpCallback` (`:1291`) dan `HandleDisbursementCallback` (`:1366`). Keduanya webhook provider
yang hanya menerima `referenceID` dan belum tahu dompetnya, jadi butuh desain berbeda (lookup yang
mengembalikan dompet lalu pemiliknya diperiksa), dan itu belum dikerjakan. Skenario level 2/3 terhadap
PostgreSQL dan `EXPLAIN` untuk query `UNION ALL` tetap `NOT_RUN`.

**CI untuk `4b478bda`:** **MERAH** pada `CI/CD Staging` → job `Repository Gates`:

```
FAIL 705 > 650: internal/service/sos_service.go
order-service line budget exceeded (limit 650). Split the file by responsibility.
```

Tiga gate lain hijau (Security Scan, Coverage Gate, Task Evidence Gate). Penyebabnya sah: berkas itu
memang 705 baris menurut hitungan mentah, dan pembengkakannya berasal dari rangkaian commit SOS authz
saya sendiri (`801423ea`, `b70dcf90`). Catatan metode: `Measure-Object -Line` melaporkan 626 untuk
berkas yang sama — angka itu yang membuat saya sempat mengira gerbangnya keliru. Alat ukurnya yang
salah, bukan gerbangnya. Selain itu `[System.IO.File]::ReadAllLines('relatif')` membaca relatif
terhadap direktori proses .NET, bukan `Set-Location` PowerShell, sehingga sempat menghasilkan nol.
Untuk berkas, pakai path absolut dan bandingkan dengan `wc -l`-style raw count.

**Perbaikan gate (commit terpisah):** blok push notification FCM (`sos_service.go:639-705`) dipindah ke
`internal/service/sos_push_notification.go`. Hasil terukur: `sos_service.go` 705 → 637 baris, tidak ada
berkas order-service lain di atas 650 (terbesar berikutnya `refund_service.go` 634), `go build ./...`
exit 0, dan seluruh paket order-service `ok`.

---

## Ronde berjalan — webhook provider menolak referensi ambigu

**Bug uang baru, ditemukan dari sisa pemanggil `4b478bda`.** Callback webhook hanya menerima
`reference_id` dari provider, lalu memakai baris hasil lookup untuk **memindahkan saldo**
(`UpdateBalance(tx.WalletID, …)`). Lookup lamanya mencari `reference_id` saja dengan `LIMIT 1`, jadi
bila satu referensi tercatat di dua dompet ia memilih salah satunya tanpa memberi tahu pemanggil.
Referensi top-up dibentuk dari kunci idempotensi kiriman klien, dan index uniknya hanya
`(wallet_id, type, reference_id)`.

Bukti merah sebelum perbaikan:

```
--- FAIL: TestTopUpCallbackRefusesAmbiguousReference
    webhook_callback_ambiguity_test.go:119: webhook memproses referensi ambigu tanpa galat;
    saldo dompet A=0 B=75000
```

Perbaikan: `GetTransactionsByReferenceID` mengembalikan **semua** baris, dan
`resolveWebhookTransaction` menolak memproses bila hasilnya nol atau lebih dari satu dompet. Kedua
callback memakainya. Uji mutasi — penolakan diganti menebak baris pertama — membuat **dua** test merah
(`A=50000` untuk top-up, `A=52500` untuk disbursement), lalu 8 paket `ok` setelah dipulihkan. Mutan
pertama tidak terbukti (`MUTATION_NOT_APPLIED`, here-string PowerShell tidak cocok line ending) dan
saya ulang dengan target satu baris.

**Yang tetap terbuka:** tidak ada endpoint admin untuk memilih dompet yang benar saat referensi ambigu
ditemukan di produksi; pencegahan di hulu (kunci idempotensi per dompet) mengubah perilaku replay
klien dan belum diputuskan pemilik; `EXPLAIN` untuk query `UNION ALL` baru belum dijalankan
(`INFERRED`); provider Xendit sungguhan `NOT_RUN` (butuh kunci pemilik).

---

## Ronde berjalan — antrean review identitas kurir (P0 identitas)

**Temuan yang mengoreksi matriks:** status KYC kurir tercatat `NC`, padahal verifikasinya ada dan
teruji di `auth-service` (`POST /api/v1/couriers/verify-ktp` → `VerifyCourierKTP`, Verihubs + face
match, tolak NIK ganda, tujuh test identitas). `NC` adalah artefak inventaris, bukan celah.

**Celah yang benar-benar ada:** antrean review-nya buntu. Dua jalur menyalakan
`courier_profiles.identity_review_required` (unggah KTP+selfie di
`courierIdentity.controller.ts:128-137`, dan jatah percobaan habis di `auth_service.go:1638-1654`),
tetapi tidak ada satu pun rute admin yang membacanya atau memutuskannya. Arah sebaliknya hanya
`MarkIdentityVerified`, yang dipanggil verifikasi otomatis yang berhasil — justru yang tidak terjadi.

**Ditutup** dengan tiga rute admin (`GET/POST /admin/courier-identity/reviews*`), RBAC + TOTP +
idempotency, tanpa tabel baru: keputusan menulis `courier_documents` dan `audit_logs` yang sudah ada.
Flag dibersihkan pada kedua keputusan (kalau tidak, satu-satunya jalan keluar adalah persetujuan) dan
jatah percobaan di-reset saat approve.

Bukti dijalankan: test merah lebih dulu (`Cannot find module './courierIdentityReview.controller'`),
lalu sembilan test hijau, `tsc --noEmit` exit 0, dan suite penuh `admin-service`
**165 suite lulus / 848 test lulus / 3 skipped**. `npm run openapi:generate` → 582 path, 693 operasi;
`apiContract.test.ts` 4/4 lulus.

Catatan metode: satu test gagal karena **asersi saya sendiri** menuntut SQL literal
`identity_verification_attempts = 0` sementara kode memakai `CASE WHEN $2 = 'approve' THEN 0` —
asersinya diperbaiki, bukan test-nya dilonggarkan. Dua kegagalan lain (`onDemandRealtimeScale`)
flaky: asersi waktu dinding; berkas itu lulus sendiri dan `git status` membuktikan tidak saya sentuh.

**Belum diklaim:** halaman antrean di `admin-dashboard` belum ada; test terhadap PostgreSQL sungguhan
belum dijalankan (trigger dan `FOR UPDATE` INFERRED); notifikasi keputusan ke kurir belum dikirim.

---

## Ronde berjalan — penyamaran kontak chat (`[REVIEW:pii]`)

Saat memetakan penyamaran kontak lintas pihak, ternyata util penyamaran **sudah ada** di empat
service dengan implementasi masing-masing. Yang diperiksa ronde ini hanya `order-service`, karena
`maskContactDetails` (`chat_service.go:121`) dipakai untuk isi chat dan deskripsi laporan barang hilang.

Dua cacat berlawanan arah pada satu pola regexp:

- Nomor lolos: `0812.3456.7890`, `(0812) 3456-7890`, `+62 812-3456-7890` tidak dikenali sama sekali.
- Teks biasa dirusak: `order 2026-12-27 sudah selesai` menjadi `order 2[kontak disamarkan]sudah selesai`.

Test lama (`chat_service_test.go:10-15`) tidak menangkap keduanya karena hanya memeriksa bahwa keluaran
**berubah**, bukan bentuknya. Test baru `chat_mask_test.go` menuntut tidak ada rangkaian angka ≥4 digit
tersisa, plus kontrol bahwa teks biasa tidak disentuh.

Merah dulu (lima subtest gagal, termasuk yang teks biasa), lalu hijau; `go build`, `go vet`, dan
seluruh paket `order-service` ok. Uji mutasi: pola lama dikembalikan → kelima test merah bersamaan,
lalu `ok` setelah dipulihkan. Percobaan mutasi pertama tidak membuktikan apa pun
(`MUTATION_TARGET_MISSING`) dan diulang dengan target benar.

**Belum diklaim:** tiga service lain (merchant-service, admin-service, auth-service) punya util
penyamaran sendiri yang belum diperiksa dan bisa punya cacat sama; tidak ada test end-to-end lewat API;
field terstruktur seperti `recipient_phone` tidak dicakup perubahan ini.

---

## Ronde berjalan — permukaan admin untuk antrean identitas

Endpoint antrean tinjauan identitas sudah terkirim (`59054d6c`), tetapi belum ada layar yang
memakainya, sehingga kolom admin dashboard di matriks masih `BELUM`. Ronde ini menutup permukaan itu
dengan `admin-dashboard/src/pages/CourierIdentityReview.tsx`, mengikuti pola `pages/RiskReview.tsx`
yang sudah ada (react-query, `api` axios, `toast`, `StatusBadge`, `createClientId` untuk idempotency).

Rute `/courier-identity-reviews` didaftarkan dengan `ProtectedRoute` untuk peran yang sama dengan
`requireRole` di backend, dan menunya masuk grup yang sama dengan Risk Review.

Keadaan yang ditangani: memuat, kosong, galat daftar, galat detail, alasan wajib sebelum tombol aktif,
tombol nonaktif saat proses, konfirmasi `alertdialog` untuk aksi merusak, dan **409** dengan pesan
khusus bahwa admin lain sudah memutuskan (plus muat ulang antrean). Proyeksi dokumen tidak memuat
`storage_key` maupun `file_url`, sama seperti controller-nya.

Bukti dijalankan: `npx tsc --noEmit` exit 0; `npx eslint` pada berkas baru exit 0 tanpa warning.
Lint pada tiga berkas menyebut 0 error / 9 warning, delapan di antaranya sudah ada sebelumnya di
`DashboardLayout.tsx` dan bukan dari perubahan ini.

**Belum diklaim:** belum ada test render halaman (`admin-dashboard` belum punya harness untuk itu);
uji browser `NOT_RUN` karena tidak ada server yang dijalankan ronde ini; aksesibilitas baru sebatas
label dan `aria-label`, belum diuji pembaca layar; paginasi UI belum ada (mengikuti batas backend 250);
layar Android kurir untuk status tinjauan belum disentuh. Rincian di
`docs/task-evidence/COURIER-IDENTITY-QUEUE-UI.md`.

---

## Ronde berjalan — kuota penolong SOS keluar dari literal

`AcceptSOS` menolak penolong ke-6 dengan `if count >= 5`, sehingga ambang keselamatan hanya bisa
diubah lewat deploy — bertentangan dengan AGENTS.md §6.1. `order-service` sudah punya mekanismenya
(`domain.ConfigRepository.GetIntConfig` di atas `system_configs`), dan jalur SOS saja yang melewatinya.

Perbaikan: `DefaultSosService` menerima `ConfigRepository` lewat konstruktor (pola `NewInsuranceService`),
kuota dibaca lewat `helperQuota(ctx)` dengan kunci `sos_helper_quota_per_incident`. Fallback `5` tetap
ada dan ditandai **UNVERIFIED** (warisan literal lama, bukan kalibrasi); nilai config selalu menang, dan
nilai ≤ 0 kembali ke fallback supaya SOS tidak bisa dimatikan oleh config yang salah. Delapan call-site
diperbarui (satu produksi, tujuh test).

Bukti: merah lebih dulu (`too many arguments in call to NewSosService`), lalu seluruh paket
`order-service` hijau; uji mutasi mengembalikan literal `5` dan membuat kedua subtest merah bersamaan,
lalu hijau lagi setelah dipulihkan. `go build`/`go vet` exit 0.

Catatan metode: dua panic yang muncul di tengah jalan berasal dari **fake test saya sendiri** yang
kurang mengimplementasikan `GetUserIDByCourierProfileID` dan `GetFCMTokensByUserIDs` — goroutine
notifikasi di `AcceptSOS` memanggilnya lewat interface yang di-embed nil. Ditutup dengan stub, bukan
dengan melonggarkan test atau menyalin kode produksi.

**Belum diklaim:** baris `system_configs` belum di-seed (perilaku produksi tetap fallback 5); belum ada
permukaan admin untuk mengubahnya (§6.1 butir 4 baru sisi baca); angka 5 tetap UNVERIFIED; skenario
multi-pihak SOS level 2/3 masih `NOT_RUN`.

---

## Ronde berjalan — klaim penyamaran kontak ditutup dengan bukti

`BUG-CHAT-MASK-BYPASS.md` sebelumnya menyatakan tiga util penyamaran lain (merchant-service,
admin-service, auth-service) "belum diperiksa". Ronde ini menutup klaim itu dari kode:

| Util | Sifat | Hasil |
|---|---|---|
| `merchant-service/internal/util/mask_phone.go:26` | menyamarkan seluruh nilai field | `"+62 812-3456-7890"` → `"0812-XXXX-XX90"` |
| `admin-service/src/controllers/order/_shared.ts:304` | menyamarkan seluruh nilai field | `"081234567890"` → `"********7890"` |
| `auth-service/internal/service/otp_utils.go:79` | menyamarkan seluruh nilai field | `"+6281234567890"` → `"+62****4567890"` |

Ketiganya menerima satu nilai utuh, bukan teks bebas, sehingga tidak terkena kelas cacat yang dialami
`order-service` (pemindai teks yang tidak mengenali titik/kurung dan merusak tanggal).

Perilaku admin-service kini dikunci test baru `admin-service/src/controllers/order/maskPhone.test.ts`:
4 test hijau (`PASS`, exit 0). Satu asersi pertama saya salah — saya mengira prefix `+62` dipertahankan,
padahal seluruh digit kecuali empat terakhir disamarkan — dan asersinya diperbaiki ke bentuk yang
benar-benar dipakai, bukan test-nya dilonggarkan.

**Belum diklaim:** dua util lain (merchant-service, auth-service) belum punya test pengunci; tidak ada
test end-to-end lewat API; field terstruktur seperti `recipient_phone` tidak dicakup.

---

## Ronde berjalan — memulihkan `staging` yang merah (aa3c6437)

`CI/CD Staging` pada `aa3c6437` merah di dua job. Keduanya sudah dibaca dan
diperbaiki, bukan ditebak:

**1. `Repository Gates` — kesalahan saya sendiri.**

```
FAIL 666 > 650: internal/service/sos_service.go
```

Penambahan pembacaan kuota SOS dari `system_configs` mendorong berkas yang baru
saya pangkas melewati batas lagi. Kunci, fallback, dan `helperQuota` dipindah ke
`internal/service/sos_helper_quota.go` (tanggung jawab: pembacaan konfigurasi).
Hasil: 666 → 641 baris, tidak ada berkas order-service lain di atas 650,
`go build`/`go vet`/`go test ./...` hijau. Commit `808cf07a`.

**2. `Merchant Service Test (race)` — bukan kode produksi.**

```
WARNING: DATA RACE
Write at ... bytes.(*Buffer).WriteString()
    recordingStaffHandler.Handle()  staff_revocation_visibility_test.go:35
    notifyCustomerOrderUpdated()    edit_order_service.go:171
    PartialRejectOrder.gowrap2()
```

`PartialRejectOrder` mencatat lewat goroutine, sementara fake handler di test
menulis ke `bytes.Buffer` polos dan test membacanya dengan `logs.String()`.
Tabrakannya di fake, bukan di layanan. Buffer diganti tipe ber-mutex; asersi
tidak dilonggarkan (pesan `rollback failed` dan `db down` tetap wajib muncul).
Commit `577db3cf`.

**Batasan yang harus disebut, bukan disembunyikan:** race detector tidak bisa
dijalankan di mesin ini — `go test -race` berhenti dengan
`-race requires cgo`, dan `CGO_ENABLED=1` gagal karena
`cgo: C compiler "gcc" not found`. Jadi bebas-race dari perbaikan ini baru bisa
dibuktikan oleh job CI, bukan oleh pengujian lokal. Yang terbukti lokal hanya
kompilasi dan perilaku test (`go build`/`go vet`/`go test -run TestAcceptInvite`
hijau).

**Pelajaran proses:** dua kali berturut-turut saya membuat gerbang line budget
merah karena menambah kode ke berkas yang sudah di ambang batas. Sebelum
menambah fungsi ke berkas order-service, periksa dulu jumlah barisnya dengan
hitungan mentah.

---

## Ronde berjalan — gerbang kontrak payment-service diverifikasi, bukan diasumsikan

Saya sempat mengira FASE 1 untuk jalur uang belum punya gerbang kontrak. **Itu keliru, dan saya
koreksi sendiri:** `backend/payment-service/internal/contract/openapi_contract_test.go` sudah
melakukannya — mengekstrak literal rute dari `cmd/api/main.go`, membandingkan dua arah dengan
`docs/api/payment-service.openapi.json`, dan menolak gerbang yang lulus hampa
(`len(registered)==0` → fatal).

Dijalankan hari ini:

```
go test ./internal/contract/ -count=1 -v
--- PASS: TestCommittedSpecMatchesRegisteredRoutes (0.00s)
ok  tembus/payment-service/internal/contract  0.516s
```

**Cakupan yang tidak boleh dibesar-besarkan:** gerbang itu menegakkan **path**, bukan metode. Test-nya
menyatakan sendiri bahwa metode diputuskan di dalam handler (`r.Method != http.MethodPost`) dan tidak
diturunkan statis. Matriks karena itu mencatat "metode 8/31 terverifikasi" — 23 path sisanya belum
pernah diperiksa metodenya. Itu celah FASE 1 yang terukur, bukan klaim kosong.

**Butir berikutnya yang saya ambil sendiri:** memverifikasi metode 23 path kontrak `payment-service`
terhadap handler-nya, lalu memperbarui angka itu di matriks dengan bukti.

---

## Ronde berjalan — metode HTTP tidak ditegakkan pada endpoint dompet

Rute `payment-service` didaftarkan lewat `mux.HandleFunc` (`cmd/api/main.go:189-222`), yang menerima
metode apa pun, dan `middleware.BaseChain` (`base_middleware.go:200-202`) tidak memeriksanya.
`MutationAuditMiddleware` memakai `r.Method` hanya untuk memutuskan apakah audit ditulis — bukan untuk
menolak permintaan. Jadi `GET /api/v1/wallet/topup` masuk sampai ke logika uang.

Test merah lebih dulu, dan hasilnya bukan 405:

```
--- FAIL: TestWalletMutationsRejectWrongMethod/topup    GET diterima dengan status 400, want 405
--- FAIL: TestWalletMutationsRejectWrongMethod/deposit  GET diterima dengan status 400, want 405
--- FAIL: TestWalletMutationsRejectWrongMethod/withdraw GET diterima dengan status 401, want 405
--- FAIL: TestWalletMutationsRejectWrongMethod/refund   GET diterima dengan status 401, want 405
```

Status 400/401 menunjukkan handler sudah membaca body dan memeriksa identitas sebelum menolak — dengan
kata lain permintaan salah metode sudah menyentuh jalur uang.

Perbaikan dua lapis: `middleware.RequireMethod` pada lima rute dompet, **dan** `requireMethod` di dalam
`TopUp`, `Deposit`, `Refund`, `Withdraw`. Lapisan kedua perlu karena handler juga dipanggil langsung dari
test dan jalur internal — persis kondisi yang membuat test tetap merah setelah perbaikan router saja.

Bukti: `go build` exit 0, `go vet ./...` exit 0, `go test ./...` payment-service **8 paket ok** (termasuk
gerbang kontrak), kontrol `POST` tidak ikut ditolak 405. Dokumen:
`docs/bug-sweep/BUG-PAYMENT-METHOD-NOT-ENFORCED.md`.

**Belum diklaim:** rute BNPL dan internal (`/api/internal/*`) masih menerima metode apa pun; gerbang
kontrak hanya menegakkan path; `wallet_handler.go` kini 656 baris (di atas 650, tetapi gerbang line
budget hanya mencakup `backend/order-service`).

**Catatan metode:** saya sempat nyaris menyimpulkan "23 rute tanpa penegakan metode" hanya dari absennya
hasil grep. Ternyata ada pemeriksaan metode di `MutationAuditMiddleware` — yang setelah dibaca ternyata
hanya untuk audit. Kesimpulannya tetap sama, tetapi jalurnya harus lewat membaca kode, bukan absennya grep.

---

## Ronde berjalan — celah metode BNPL dan akar masalah di generator kontrak

Rute BNPL punya cacat yang sama dengan dompet, dan test merah membuktikannya lebih dulu: `GET` diterima
400 pada keenam endpoint mutasi, dan **`POST` diterima pada `GetLoan`** — padahal handler itu murni
pembacaan.

Ketujuh handler kini dijaga: enam mutasi POST, `GetLoan` GET. Arah metode `GetLoan` saya verifikasi dari
tiga sumber independen sebelum mengubahnya: isi handler (`bnpl_handler.go:168-192`, mengambil view lalu
membalas 200 tanpa mutasi), test yang sudah ada (`bnpl_handler_test.go:66,81` memanggilnya dengan GET),
dan `docs/task-evidence/PARITY-2026-005.md:221` yang mencatat `GET /api/v1/bnpl/loans/{id}`.

**Akar masalahnya bukan handler, melainkan generator.** `scripts/api/generate_payment_openapi.py:106-119`
menyimpulkan metode dari guard di body handler; tanpa guard ia menulis `post` + `x-method-source:
unverified`. Itulah sebabnya kontrak mencatat POST untuk endpoint pembacaan. Menyunting JSON hasil
bangkitan akan hilang pada regenerasi berikutnya, jadi sumbernya yang diperbaiki: guard di handler, dan
pola `requireMethod(w, r, http.MethodX)` ditambahkan ke generator (sebelumnya hanya
`r.Method != http.MethodX` yang dikenali, sehingga penjagaan lewat helper bersama tetap akan tercatat
`unverified`).

Hasil regenerasi: metode terverifikasi **8 → 20 dari 31**, seluruh rute BNPL `handler-guard`,
`GET /api/v1/bnpl/loans/{id}` benar. Bukti: `go build` exit 0, `go vet ./...` exit 0, `go test ./...`
payment-service 8 paket ok termasuk gerbang kontrak.

**Belum diklaim:** sebelas operasi kontrak masih bersumber `unverified` (endpoint internal
`/api/internal/payment/*` dan `/api/internal/wallet/*`); gerbang kontrak tetap hanya menegakkan path,
bukan metode; `wallet_handler.go` masih 656 baris.

---

## Ronde berjalan — endpoint dompet internal dan `GetBalance`

Tujuh endpoint dompet internal memindahkan uang sungguhan dan tidak satu pun memeriksa `r.Method`. Test
merah lebih dulu, dan statusnya **401, bukan 405** — artinya permintaan salah metode lolos sampai batas
autentikasi internal baru ditolak:

```
--- FAIL: .../hold-autorefill  GET 401, want 405
--- FAIL: .../hold-deduct      GET 401, want 405
--- FAIL: .../hold-minimum     GET 401, want 405
--- FAIL: .../sos-penalty      GET 401, want 405
--- FAIL: .../sos-reward       GET 401, want 405
--- FAIL: .../tip              GET 401, want 405
--- FAIL: .../tip-refund       GET 401, want 405
```

Tujuh mutasi kini dijaga POST, `GetBalance` dijaga GET. Kontrak sebelumnya mencatat `balance` sebagai POST
karena generator hanya membaca body handler sementara penjagaannya dulu hanya ada di router.

**Satu asersi saya buang karena tidak sah, bukan karena gagal:** "GET lolos pada `GetBalance`" memicu
`panic: invalid memory address or nil pointer dereference`, sebab dengan `NewWalletHandler(nil)` jalur GET
yang sah memang menyentuh service. Menuntutnya tanpa service asli tidak bisa dibuktikan, jadi yang diuji
hanya penolakan metode salah. Membuktikan jalur GET butuh service palsu — belum dibuat, dan itu dicatat.

Hasil regenerasi: metode terverifikasi **20 → 28 dari 31**; sisa `unverified` hanya `/health`,
`/swagger/`, `/webhooks/{provider}` — rute infrastruktur, bukan operasi bisnis, dan tidak saya klaim
terverifikasi. Seluruh paket `payment-service` hijau (8 paket ok termasuk gerbang kontrak, `go vet` exit 0).

---

## Ronde berjalan — gerbang kontrak kini mengunci metode, bukan hanya path

`internal/contract/openapi_contract_test.go` hanya membandingkan himpunan **path**, sehingga penanda
`x-method-source` bisa menyimpang dari handler tanpa memerahkan CI. Itu bukan hipotetis: ronde sebelumnya
menemukan `bnpl/loans/{id}` tercatat POST padahal `GetLoan` pembacaan, dan `balance` juga tercatat POST
sebelum guard-nya dipindah ke handler. Keduanya lolos gerbang path.

Gerbang baru `internal/contract/openapi_method_guard_test.go` membaca setiap operasi berpenanda
`handler-guard`, mengambil nama handler dari `description`, lalu memastikan guard untuk metode tercatat
benar-benar ada di body handler (`r.Method !=`, `r.Method ==`, atau `requireMethod(...)`). Operasi
`unverified` tidak diklaim, hanya dihitung dan dicetak.

Bukti hijau: `handler-guard operations verified against source: 28; unverified (not claimed): 3`.
Uji mutasi: membalik `bnpl/loans/{id}` dari GET ke POST tanpa mengubah handler menghasilkan
`spec records method "post" for /api/v1/bnpl/loans/{id} but GetLoan guards [helper:Get]`, lalu hijau lagi
setelah dipulihkan. Dokumen: `docs/bug-sweep/BUG-OPENAPI-METHOD-GATE-PATH-ONLY.md`.

Dua kesalahan saya sendiri di proses ini, dicatat supaya tidak terulang: jalur berkas test salah satu
tingkat (gagal membaca kontrak), dan perbandingan metode salah huruf besar/kecil (`post` vs `Post`) yang
membuat 28 operasi tampak tidak cocok padahal cocok.

**Belum diklaim:** gerbang memverifikasi keberadaan guard, bukan perilaku 405 di runtime (itu dibuktikan
test handler terpisah); tiga operasi `unverified` tetap tidak terverifikasi; `wallet_handler.go` 656 baris.

---

## Ronde berjalan — kontrak `merchant-service` diukur, dan gerbang anti-basi dipasang

`merchant-service` punya anotasi Swagger tetapi `internal/handler/docs` hanya berisi `doc.go`. Saya coba
bangkitkan dengan `go run github.com/swaggo/swag/cmd/swag` — berhasil (exit 0), tetapi hasilnya **tidak
layak dikomit**: dokumen hanya mencakup **35 path dari 85 rute terdaftar**. Mengomitnya akan membuat
dokumen yang terbaca sebagai kontrak lengkap padahal mencakup kurang dari separuh. Dua berkas bangkitan
sudah dihapus; `docs` kembali hanya `doc.go`.

**Dua kekeliruan saya sendiri di ronde ini, dan koreksinya:**

1. Saya menulis di dokumen drift bahwa 40 rute "dideklarasikan ganda". Itu salah. Diuji dengan dua varian
   flag generator atas sumber yang sama: tanpa `--parseDependency --parseInternal` → **0 peringatan, 35
   path**; dengan kedua flag → **40 peringatan, 35 path**. Jumlah path identik, jadi peringatan itu
   artefak flag, bukan cacat anotasi. Tidak ada handler dengan lebih dari satu `@Router`.
2. Hitungan pertama saya menyebut "45 rute tanpa anotasi". Itu juga salah: saya menormalkan prefix
   `/api/v1` pada sisi anotasi tetapi tidak pada sisi rute terdaftar, sehingga kedua himpunan tampak tidak
   pernah beririsan. Setelah kedua sisi dinormalkan: **85 terdaftar, 35 beranotasi, 50 tanpa anotasi, 0 basi**.

**Yang bisa dibuktikan sekarang, dan sudah dibuktikan.** Menambah 50 anotasi berarti mengarang skema
request untuk endpoint yang belum saya baca satu per satu — dilarang. Kebalikannya bisa dibuktikan:
`internal/handler/swagger_route_gate_test.go` menolak anotasi yang menjanjikan rute tidak ada, menolak
lulus hampa, dan mencetak cakupan tanpa mengklaimnya lengkap.

```
swagger_route_gate_test.go:97: anotasi @Router: 35 unik, terdaftar: 85, tanpa anotasi: 50, basi: 0
--- PASS: TestSwaggerAnnotationsNotStale
```

Uji mutasi: satu anotasi diubah ke `/merchant/fake-drift-probe` → gerbang gagal dan menyebut rute palsu
itu; setelah dipulihkan hijau lagi. Seluruh paket `merchant-service` hijau (8 paket `ok`, `go vet` exit 0).

**Belum diklaim:** 50 rute masih tanpa anotasi, jadi dokumen bangkitan tetap bukan kontrak lengkap dan
tetap tidak dikomit. Gerbang ini menegakkan "tidak ada yang basi", bukan "semua terdokumentasi".

---

## Ronde berikut — masking nomor customer: satu celah ditutup, satu premis gugur

Jalur PII di `merchant-service` diperiksa, bukan diasumsikan. `MaskPhone` sudah punya test tabel yang
layak (idempoten, separator, terlalu pendek), jadi helper-nya memang terkunci. Yang tidak terkunci adalah
**kebijakannya**: `isOrderInactive` menentukan kapan nomor boleh tampil mentah, dan fungsi itu tidak punya
test sama sekali.

**Dua premis saya gugur sebelum sempat diperbaiki, karena dibaca konteksnya:**

1. "Order `completed` menampilkan nomor mentah." Gugur. `order-service/internal/domain/order.go:39-45`
   menyatakan `completed` khusus lifecycle ride-hailing, dan himpunan status yang benar-benar dipakai jalur
   order food tidak memuatnya.
2. "Order yang ditolak merchant bocor." Gugur. `RejectOrder` menulis `status = 'cancelled'`
   (`postgres_merchant_order_repository.go:164-173`), dan `cancelled` sudah ada di daftar terminal.

**Yang berdiri, dan sudah diperbaiki:** `cancelled_by_merchant` diterima filter order
(`merchant_order_service.go:344`) dan dihitung sebagai pembatalan (`:593`, `:604`), tetapi tidak dikenali
`isOrderInactive`. Test ditulis lebih dulu dan **merah**:

```
--- FAIL: TestIsOrderInactiveMaskingPolicy
    order_masking_policy_test.go:49: status "cancelled_by_merchant" dinilai aktif,
    padahal order sudah berakhir; nomor customer akan tampil mentah ...
```

Perbaikan satu baris → hijau. Uji mutasi membuang `delivered` dari daftar terminal → merah lagi dengan
asersi tepat → dipulihkan hijau. 8 paket `ok`, `go vet` exit 0.

**Yang tidak saya klaim:** tidak ada penulis `cancelled_by_merchant` ke `orders.status` yang saya temukan,
jadi perbaikan ini menutup **kemungkinan** celah, bukan kebocoran produksi yang terbukti. Tercatat
UNVERIFIED di `docs/bug-sweep/BUG-MERCHANT-MASKING-CANCELLED-BY-MERCHANT.md`.

---

## Ronde berikut — dua handler order menerima metode apa pun

Ditemukan saat memetakan rute yang belum beranotasi, bukan lewat audit menyeluruh: `CancelOrder` dan
`GetOrderCounts` di `internal/handler/merchant_order_handler.go` tidak memeriksa `r.Method`.

**Sudah dipastikan tidak ada lapisan yang menutupinya** (tiga berkas dibaca, bukan disimpulkan dari
absennya grep):

- `cmd/api/main.go:82-84` — `withAudit` hanya memanggil `middleware.BaseChainWithAudit`.
- `internal/middleware/base_middleware.go:163` — `r.Method` dipakai untuk memutuskan penulisan audit.
- `base_middleware.go:264` — `BaseChain` hanya merangkai middleware.

Karena itu guard di handler adalah satu-satunya pertahanan. Tujuh handler saudara di berkas yang sama sudah
punya; dua ini tidak.

Test ditulis lebih dulu dan **merah**:

```
--- FAIL: TestOrderHandlersRejectWrongMethod/CancelOrder_menolak_GET
    order_method_guard_test.go:42: metode GET dijawab 401, padahal harus 405 Method Not Allowed
```

Jawaban 401 — bukan 405 — berarti permintaan metode salah masuk ke badan handler. Setelah guard: keempat
kasus PASS. Uji mutasi menghapus guard `GetOrderCounts` → merah lagi → dipulihkan hijau. 8 paket `ok`,
`go vet` exit 0.

**Belum diklaim:** penyisiran seluruh 28 rute berkas itu dan handler lain di service ini belum selesai.
Tercatat di `docs/bug-sweep/BUG-MERCHANT-ORDER-METHOD-NOT-ENFORCED.md`.

### Lanjutan: tujuh rute sensitif lain

Audit lanjutan menemukan cacat yang sama pada rute mutasi/daftar lain. Angka saya salah **dua kali**
sebelum sahih, dan koreksinya dicatat: audit pertama ("79 handler") keliru karena memuat fungsi pembantu
dan hanya memindai 12 baris pertama; pemindaian badan fungsi penuh lalu memberi **40 rute**, tetapi
sebagian rute memang dipilah metode di mux (`switch r.Method` / `if r.Method ==` untuk 16 rute, mis.
`/merchant/ads` baris 336-345).

Tujuh rute diperbaiki dengan metode **terverifikasi dari pemanggil nyata**, bukan tebakan:
`AcceptOrder` POST (`Orders.tsx:74`), `MarkReady` POST (`:94`), `RejectOrder` POST (`:84`),
`ListOrders` GET (`:39`), `ApproveSecurityApproval` POST (`Settlements.tsx:53,76`),
`PublishCatalog` POST (`Menu.tsx:109`), `RollbackCatalog` POST (`Menu.tsx:122`).

Ketujuhnya merah lebih dulu, seragam 401 bukan 405. Setelah guard: PASS. Uji mutasi menghapus guard
`RejectOrder` → merah lagi → dipulihkan hijau. 8 paket `ok`, `go vet` exit 0.

**Masih terbuka:** sekitar 33 rute lain dari daftar 40 belum disisir satu per satu terhadap pemanggilnya,
dan service Go lain belum diaudit dengan metode yang sama.

### Lanjutan kedua: sepuluh rute dashboard dan menu

Pengukuran ulang setelah tujuh guard pertama memberi **33 dari 66 rute** langsung-wired tanpa penegakan
metode di mux maupun handler. Sepuluh di antaranya pemanggilnya sudah terverifikasi, jadi metodenya
ditegakkan tanpa menebak: `ToggleOpen`/`Pause`/`Resume`/`Busy` POST (`Dashboard.tsx:80,137,156`),
`SetAutoAcceptOrders` PATCH (`:117`), `GetPortalContext` GET (`portal-context.ts:41,48`), `Search` GET
(`Layout.tsx:115`), `GetCatalogReadiness`/`ListCatalogPublications` GET (`Menu.tsx:83,84`), `Audit.List`
GET (`Audit.tsx:13,24`).

Kesepuluhnya merah lebih dulu (401, bukan 405) → PASS setelah guard. Total **21 kasus** uji penjaga metode
hijau di tiga berkas. Uji mutasi menghapus guard `SetAutoAcceptOrders` → merah → dipulihkan hijau.
8 paket `ok`, `go vet` exit 0.

**Sengaja tidak ditegakkan** karena pemanggilnya belum ditemukan: `staff/accept`,
`operating-hours/closures{,/{id}}`, `operating-state/{id}/override`, `food-docs`, `merchant/upload`.
Statusnya UNKNOWN — menegakkan metode di sana berarti menebak.

### Lanjutan ketiga: delapan rute dining, promo, dan access

Tersisa 24 rute setelah batch kedua; delapan di antaranya pemanggilnya diverifikasi **path dan metode
sekaligus**, bukan per potongan path — dua path berbagi fragmen (`dining/reservations` GET di `Dining.tsx:89`
tetapi POST di `:161` untuk sub-rute `no-show`).

Batch: `ImportMenuCSV` POST, `UpdateTable` PATCH, `Availability` GET, `ListReservations` GET, `UpdateBranch`
PATCH, `CreateDeviceSession` POST, `CreateSecurityApproval` POST, `Promo.SetActive` POST.

Kedelapannya merah lebih dulu (401, bukan 405) → PASS setelah guard. Uji mutasi menghapus guard
`UpdateBranch` → merah → dipulihkan hijau. 8 paket `ok`, `go vet` exit 0.

**Kesalahan pengukuran saya sendiri:** `audit-logs` sempat muncul di daftar celah padahal sudah ber-guard;
pemetaan saya memakai **nama fungsi** (`List`) yang bertabrakan antar-handler. Pemetaan yang benar memakai
pasangan path→handler.

**Masih terbuka:** ~16 rute lain belum disisir; service Go lain belum diaudit.

### Lanjutan keempat: dua rute terakhir yang pemanggilnya terbaca

Pengukuran ulang memberi **14 rute** tersisa; pemanggilnya diverifikasi satu per satu dan hanya dua yang
metodenya terbaca dari klien nyata: `MarkNoShow` POST (`Dining.tsx:161`) dan `SetMenuItemAvailability` POST
(`Menu.tsx:138`). Keduanya merah lebih dulu (401) → PASS setelah guard → uji mutasi menghapus guard
`SetMenuItemAvailability` mengembalikan merah dengan asersi tepat. 8 paket `ok`, `go vet` exit 0.

**Dua belas rute dibiarkan UNKNOWN** karena pemanggilnya tidak ditemukan di merchant-web, admin-dashboard,
maupun ketiga aplikasi Android (`operating-state/{id}/override`, `food-docs`, `operating-hours/closures{,/{id}}`,
`menu/upload`, `merchant/upload`, `menu-categories/{id}`, `menu/{id}/inventory`, `menu/{id}/moderation`,
`ads/performance`, `device-sessions/{id}/{sessionId}`, `staff/accept`). Menegakkan metode di sana berarti
menebak dan bisa memutus klien yang tidak terdeteksi.

**Batas jujur:** 19 dari 33 rute langsung-wired tertutup; 12 tetap terbuka dengan alasan di atas; service Go
lain belum diaudit dengan metode yang sama.

## `auth-service` — rute identitas P0 (2026-12-27)

`auth-service` mendaftarkan 48 rute; 6 memakai pola metode di string (`ServeMux` Go 1.22+, `go.mod`
menyatakan `go 1.26.10`) sehingga ditegakkan mux, 42 sisanya tanpa metode. Tidak ada penegak terpusat
(bandingkan `payment-service/cmd/api/main.go:192-194`), dan kelima pembungkus rantai — `OTPSendChain`
(`base_middleware.go:527`), `OTPVerifyChain` (`:536`), `AuthRateLimitedChain` (`:541`), `BaseChain`
(`:485`), `DeviceIntegrityMiddleware` (`integrity_middleware.go:15`) — nol pemeriksaan `r.Method`.

**Delapan rute identitas P0 ditutup** dengan metode POST terverifikasi dari 1.196 berkas sumber klien:
`RequestOTP`, `VerifyOTP`, `StartCustomerPasswordLogin`, `StartMerchantPasswordLogin`,
`StartCustomerPasswordRegistration`, `RequestCustomerPasswordReset`, `ConfirmCustomerPasswordReset`,
`SetPIN`. Test merah lebih dulu dengan **tiga bentuk kegagalan berbeda**: lima kasus 400, `SetPIN` 401,
dan dua handler login **panic** karena menyentuh `h.abuse` nil sebelum memeriksa apa pun. Setelah guard:
kedelapan PASS, `go vet` exit 0, enam paket `ok`. Uji mutasi menghapus tepat empat baris guard
`RequestOTP` → kembali 400 → dipulihkan hijau.

**Dua kegagalan penyuntingan saya sendiri, dicatat terbuka:** patch ber-hunk ditolak dua kali karena
konteks tidak cocok; penggantian teks lewat PowerShell merusak berkas (`syntax error: unexpected name
http in argument list`) dan dipulihkan dari backup; uji mutasi gagal dua kali karena menebak CRLF/LF lalu
menghapus lima baris alih-alih empat (galat build, bukan galat test).

**Masih terbuka:** 26 rute (admin/*, couriers/*, users/me, auth/refresh, auth/logout, auth/register,
auth/presign, 2fa/*, health, ready, uploads, agreements). Tiga rute 2FA berstatus **UNKNOWN** — pemanggilnya
tidak ditemukan, jadi metodenya tidak ditebak. Rincian di `docs/bug-sweep/BUG-AUTH-METHOD-NOT-ENFORCED.md`.

## Gerbang drift handler vs kontrak OpenAPI (`66509d3d`, 2026-12-27)

FASE 1.3 menuntut tiap service punya kontrak dengan gerbang CI yang gagal bila handler dan
spesifikasi berbeda. Sebelum ini yang ada hanya kontrak, tanpa apa pun yang mendeteksi selisihnya.

Yang dibangun: `scripts/openapi_route_drift.mjs` + baseline ratchet
`scripts/openapi-route-drift-baseline.json`, dengan penjaga
`scripts/openapi_route_drift.test.mjs` (8 test) dan `scripts/openapi_route_drift_basepath.test.mjs`
(6 test).

Angka terukur pada commit ini (**VERIFIED**, dijalankan lokal pada `66509d3d`):

| service | rute | infra | tanpa kontrak | izin baseline | kontrak yatim |
|---|---|---|---|---|---|
| auth-service | 50 | 5 | 37 | 37 | 0 |
| order-service | 184 | 4 | 173 | 173 | 0 |
| payment-service | 31 | 2 | 0 | 0 | 0 |
| admin-service | 693 | 1 | 0 | 0 | 0 |

`admin-service` belum pernah terukur sebelumnya: ekstraktor Express membaca `src/routes.ts` plus tujuh
`src/routes/*.routes.ts`, dan semua path di sana ditulis absolut sehingga tidak ada prefix mount yang
ditebak. 582 path kontrak menutupi 693 rute terdaftar.

Kontrol positif yang membuat angka itu sah: service yang ekstraksinya NOL digagalkan sebagai
`EXTRACT_EMPTY`. Tanpa itu, ekstraktor rusak akan melaporkan 0 drift untuk semua service dan tampak
sempurna (AGENTS.md §16.4).

**Dua kesalahan aturan `basePath` tertangkap sebelum gerbang dipakai**, dan keduanya sekarang dikunci
test: (1) menebak "path absolut" dari nama segmen merusak 5 entri `auth-service` (`/auth/logout` justru
relatif terhadap `/api/v1`); (2) menempelkan prefix ke path yang sudah lengkap melahirkan 19 yatim
palsu di `payment-service`. Aturan yang benar: prefix dilewati bila path dimulai dengan segmen pertama
`basePath`.

Tujuh entri kontrak yatim ditutup pada commit yang sama — lihat tabel rute identitas/kontrak di atas
untuk pola yang sama. Akar masalahnya berbeda per service: anotasi swaggo usang (`auth-service`),
path param yang tidak ada (`order-service`, dengan parameter sebenarnya di query menurut
`parcel_handler.go:358`), dan rute yang di-mount di ROOT di luar `basePath` (`payment-service`,
ditandai ekstensi vendor `x-served-at-root`).

CI `66509d3d`: `Task Evidence Gate`, `Security Scan Pipeline`, dan `Coverage Gate` **success**;
`CI/CD Staging` masih `in_progress` saat pemantauan berakhir — **belum** disebut hijau penuh.

### Gerbang ini sekarang terpasang di CI

Disisipkan ke job `repo-gates` di `.github/workflows/staging.yml` — job yang memang bertugas menjalankan
gerbang repo tanpa layanan apa pun, bukan workflow baru (goal melarang tabel/workflow paralel, dan §14.7
menjadikan workflow berkas bersama).

Dua langkah ditambahkan: `Contract gate guard tests` (menjalankan 14 test penjaga) dan
`Fail when a handler route drifts from its OpenAPI contract` (gerbangnya sendiri).

Gerbang ini sebelumnya hidup hanya di mesin agent selama beberapa ronde: angkanya sudah terukur dan
baseline-nya sudah ditulis, tetapi tidak ada satu pun workflow yang memanggilnya — persis pola "gerbang
yang tidak dipanggil tidak menjaga apa pun" yang komentar `repo-gates` sendiri sebut.

Bukti sebelum commit: YAML sah (29 job, `repo-gates` 9 langkah), 14 test hijau,
gerbang `OK: tidak ada drift kontrak baru.`

Bukti **di CI** (**VERIFIED**, `205e01b4`, run 52100227669): job `Repository Gates` selesai
`success` — gerbangnya benar-benar dieksekusi oleh workflow, bukan hanya lolos di lokal. Pada run yang
sama `Task Evidence Gate` dan `Security Scan Pipeline` juga `success`; `Coverage Gate` dan
`CI/CD Staging` belum terminal saat pemantauan berakhir.

## Klien payout `admin-dashboard` mengirim idempotency key (`bee4e60d`, `7c23738f`, 2026-12-27)

Backend sudah ber-idempotency sejak `73ec8d95`, tetapi kliennya tidak pernah mengirim header. Middleware
bersifat **fail-open** tanpa header (`admin-service/src/middleware/idempotencyRequirement.ts:246-261`),
jadi tidak ada yang gagal dan replay hanya tidak dicegah — sampai `REQUIRE_IDEMPOTENCY_KEYS` dinyalakan,
dan saat itu alur pencairan mati dengan 428.

Sepuluh mutasi uang di `admin-dashboard/src/pages/useFinanceData.ts` kini mengirim `X-Idempotency-Key`
dari helper `requestKey` yang **diturunkan dari payload** (hash FNV-1a), bukan dibangkitkan acak per
percobaan. Retry aksi yang sama karena itu memutar ulang respons tersimpan, bukan menerapkan efeknya dua
kali.

Dua `reference` yang dibangun dari `Date.now()` ikut diganti menjadi berisi `id`. **Bukan** karena
`reference` memindahkan uang — ia hanya kolom audit (`financePayouts.controller.ts:481`) — tetapi karena
body yang berubah tiap percobaan membuat kunci stabil ditolak 409 `IDEMPOTENCY_KEY_CONFLICT`
(`idempotencyRequirement.ts:175`). Memasang kunci tanpa membuang jam akan menukar satu bug dengan bug
lain.

**Jebakan yang tertangkap sesudahnya** dan layak dicatat: penjaga yang saya tulis TIDAK akan pernah
dijalankan CI, karena skrip `test` hanya menyebut `broadcast-timezone.test.mjs` sementara job
`Admin Dashboard Accessibility` menjalankan `npm test`. Penjaga yang tidak dipanggil tidak menjaga apa
pun — disambungkan di `7c23738f`.

Bukti (**VERIFIED**): `npm test` 9 test hijau (5 broadcast-timezone + 4 finance idempotency);
`tsc -b` exit 0; `npm run build` exit 0 (`3999 modules transformed`, built in 1.40s) memakai empat env
tiruan — build produksi menolak jalan tanpa `VITE_API_URL`/`VITE_SOCKET_URL`/`VITE_WS_URL`/
`VITE_ALLOW_LOCALHOST_FALLBACK`. Di CI `7c23738f` (run 52126550317): `Admin Dashboard Accessibility`,
`Repository Gates`, `Coverage Gate`, `Security Scan Pipeline`, dan `Task Evidence Gate` **success**.

Batas: uji replay terhadap Postgres dan test konkurensi §15.4 untuk klien ini `NOT_RUN`.

## Idempotency jalur uang `admin-service` — 23 rute (`73ec8d95`, 2026-12-27)

Tujuh belas rute uang sudah memakai `requireIdempotencyKey`, tetapi **23 operasi yang memindahkan uang**
belum. Penjaga status terminal di handler menutup sebagian kasus (409 untuk payout yang sudah `paid`),
tetapi tidak semuanya — instruksi kirim ke provider eksternal bukan konflik status di database.

Yang ditutup, antara lain: `review-action` dan `batch-release` pencairan (approval/pengiriman dana dua
kali), `emergency-fund/top-up`, `customer-fee-credits`, `disputes/:id/resolve` (hasil uang sengketa
diputuskan dua kali), `promos/:id/approve` (anggaran promo disetujui dua kali), dan
`aggregator-finance/invoices/:id/reconcile` (saldo mitra dikreditkan dua kali).

Satu scope unik per rute. Yang **sengaja tidak** diberi key: config CRUD yang diganti utuh per identitas
sumber daya dan endpoint simulasi baca-saja — memaksakan key di sana akan mengajari orang mematikan
gerbang ini. Pengecualian ditulis bernama di test, ditambah penjaga yang menggagalkan rute uang baru yang
belum diputuskan.

**Regresi ditemukan dan ditutup di ronde yang sama** — ini bagian yang mudah terlewat: `apiContract.test.ts`
gagal setelah 23 operasi mendapat parameter header baru. Saya buktikan ia regresi saya sendiri (lulus 4/4
saat `admin.routes.ts` dikembalikan ke HEAD), lalu memperbaikinya dengan `npm run openapi:generate`
(582 path, 693 operasi) — **bukan** dengan melonggarkan test.

Bukti (**VERIFIED**): 5 test baru merah lebih dulu dengan nama rute terutip; 52 test
(`financeMoneyIdempotency` + `financeRouteAuthz`) PASS; `tsc --noEmit` exit 0; suite `admin-service`
904 PASS / 3 skipped (168 dari 169 suite); `apiContract` 4 PASS. Di CI `73ec8d95` (run 52122273691):
`Admin Service Test`, `Repository Gates`, `Payment Service Test (race)`, dan `Migration Test`
**success**.

Batas yang dinyatakan sendiri: middleware itu fail-open tanpa header (`REQUIRE_IDEMPOTENCY_KEYS`), jadi
replay baru benar-benar dicegah setelah klien mengirim `X-Idempotency-Key`; halaman payout
`admin-dashboard` belum terbukti mengirimnya. Uji replay terhadap Postgres dan test konkurensi §15.4:
`NOT_RUN`.

Rincian: `docs/agent/review-queue/2026-12-27-finance-idempotency.md`.

## Penjaga penegakan metode HTTP di rute uang (`1d39b847`, 2026-12-27)

`payment-service` menegakkan metode HTTP di **dua lapis**, dan itu disengaja: rute wallet memakai
`middleware.RequireMethod` di level rute, sedangkan rute BNPL, payment-intent, dan delapan rute internal
wallet memeriksa metode di dalam badan handler. Pengaturan ini benar, tetapi sebelumnya hanya dijaga
ingatan.

Bahayanya konkret: `http.ServeMux` menerima metode apa pun dan `BaseChain` tidak memeriksanya — rute baru
tanpa salah satu lapis membuat `GET` bisa mencapai logika uang. Rute wallet sendiri sudah pernah
mengalaminya; komentar di `main.go:189-191` mencatatnya.

Yang dibangun: `backend/payment-service/cmd/api/route_method_guard_test.go`. Setiap rute di `main.go`
harus memakai `RequireMethod` **atau** terdaftar di allowlist dengan alasan yang menunjuk pemeriksaan
nyata di handler-nya.

Dua penjaga tambahan yang membuat test ini tidak bisa menjadi hiasan:
- **kontrol positif** — gagal bila kurang dari 20 rute terbaca, karena ekstraktor yang membaca nol rute
  akan lulus tanpa memeriksa apa pun;
- **penjaga entri basi** — entri allowlist yang rutenya sudah tidak ada akan melemahkan gerbang diam-diam.

Delapan rute internal wallet diverifikasi satu per satu sebelum didaftarkan (`Refund`:200,
`SosPenalty`:246, `SosReward`:277, `Tip`:310, `TipRefund`:353, `HoldDeduct`:396, `HoldAutoRefill`:430,
`SetHoldMinimum`:455). Mendaftarkannya tanpa memeriksa akan mengulang bentuk kesalahan yang sama:
menuduh kode yang benar.

**Dugaan awal saya bahwa ini celah TIDAK terbukti** — kedelapan handler memang memeriksa metode sendiri.
Yang tidak ada hanyalah penjaga agar rute baru tidak lupa. Ini dicatat supaya tidak terbaca sebagai
perbaikan celah keamanan.

Bukti (**VERIFIED**): uji mutasi — menghapus `RequireMethod` dari `/api/v1/wallet/topup` membuat test
**MERAH** dan menyebut rute itu; `main.go` dipulihkan sehingga `git diff`-nya bersih. `go vet ./cmd/api/`
dan `go build ./cmd/api/` exit 0. Di CI `1d39b847` (run 52107102773): `Payment Service Test (race)` dan
`Repository Gates` **success**.

## Authz jalur uang `admin-service` — tiga sapuan, tiga belas rute (2026-12-27)

`admin.routes.ts:20` memasang satu gate selebar prefix `/admin` dengan tujuh peran, termasuk `cs_agent`
dan `zone_manager`. Gate itu menjawab "apakah ini staf admin", bukan "apakah orang ini boleh
memindahkan uang". Tiga sapuan berturut-turut masing-masing menemukan sisa, dan itu sendiri adalah
temuannya: **sapuan pertama terlihat tuntas padahal belum**.

| Sapuan | Cara | Diperiksa | Terbuka | Ditutup |
|---|---|---|---|---|
| 1 | nama path `finance\|payout\|settlement` | — | 4 | 4 |
| 2 | **setiap** rute mutasi di permukaan yang sama | 35 | 4 | 4 |
| 3 | kosakata diperluas (insentif, denda, voucher) | 62 | 9 | 5 (+4 diputuskan terbuka) |

**Tiga belas rute** kini ber-`requireRole`, termasuk yang memindahkan uang sungguhan: menyetujui dan
mengirim pencairan, merekonsiliasi, memverifikasi rekening merchant, membuat voucher diskon, dan
mengubah insentif kurir.

**Empat rute sengaja TIDAK dikunci** — status/assign/chats/upload pada `/admin/disputes`. Itu kerja meja
layanan pelanggan, dan mengunci ke peran kas akan mematahkan alur penanganan keluhan. Batas uangnya
tetap dijaga: `PATCH /admin/disputes/:id/resolve` ber-`requireRole(['super_admin','ops_admin'])` +
`requireTotp`. Kedua sisi itu dikunci test.

Bukti (**VERIFIED**): merah lebih dulu pada setiap rute, lalu 25 test `financeRouteAuthz.test.ts` PASS,
`tsc --noEmit` exit 0, 27 test kontrak rute tetangga PASS. Di CI `940b7280` (run 52105618194):
`Admin Service Test` dan `Repository Gates` **success**.

Batas yang dinyatakan sendiri: kedua sapuan memakai **nama path**, jadi rute uang di luar kedua kosakata
itu `UNKNOWN` — bukan nol. Sapuan berbasis perilaku (menandai handler yang menulis ke tabel uang) belum
dibuat. Uji 403 terhadap database nyata juga `NOT_RUN`.

Rincian: `docs/bug-sweep/BUG-FINANCE-AUTHZ-SCOPE-001.md`, antrean review
`docs/agent/review-queue/2026-12-27-finance-authz-scope.md`.

## Inventaris berkas wajib goal (2026-12-27)

Diperiksa dengan `Test-Path` di root **dan** `glob` rekursif. Pemeriksaan root saja menyesatkan: ia
melaporkan tiga checklist "TIDAK ADA" padahal ketiganya ada di `docs/`. Ini kesalahan yang sama dengan
yang gerbang drift cegah — hasil kosong dari satu metode bukan bukti ketiadaan (§16.4).

| Berkas | Lokasi sebenarnya |
|---|---|
| `docs/PRODUCTION-READINESS-MATRIX.md` | ada |
| `docs/bug-sweep/FE-BE-API-DRIFT.md` | ada |
| `docs/DEVICE_TEST_BACKLOG.md` | ada |
| `docs/LANCAR — Production Checklist.md` | ada (bukan di root) |
| `docs/PRODUCTION_SECURITY_VERIFICATION_CHECKLIST.md` | ada (bukan di root) |
| `docs/MOBILE_PRODUCTION_READINESS_TASKS.md` | ada (bukan di root) |
| `docs/GO-LIVE-CHECKLIST-PEMILIK.md` | **belum ada** |
| `docs/decisions/MARKET-LAUNCH-READINESS.md` | **belum ada** |
| `docs/STAGING-SETUP.md` | **belum ada** |

## Routing identitas kurir — 3 dari 6 rute kini terjangkau (2026-12-27)

Gateway mengarahkan seluruh `/api/v1/couriers` ke `order-service`, sementara enam handler identitas
kurir ada di `auth-service` (`main.go:469-474`). Status per rute:

| Rute | Pemanggil klien | Terjangkau gateway | Bukti |
|---|---|---|---|
| `verify-liveness` | `TEMBUSApiService.kt:332` (@POST) | **ya** (`4d71c697`) | test kontrak |
| `verify-ktp` | tidak ditemukan | **ya** (`4d71c697`) | test kontrak |
| `local-security-log` | `TEMBUSApiService.kt:169` (@POST) | **ya** (`476c8ec9`) | test kontrak |
| `register`, `documents`, `me` | **tidak ditemukan** | tidak | sengaja tidak dialihkan |

Tiga rute terakhir tidak dialihkan karena pindai klien tidak menemukan pemanggilnya; mengalihkannya
berarti mengarang cakupan. Perbaikan dilakukan di DUA titik pemilihan gateway (kebijakan resilience
`index.ts:219` dan filter proxy), karena keduanya first-match-wins.

Bukti yang dijalankan: merah lebih dulu pada tiap perluasan, lalu `courier identity routing contract
passed`, `npm run build` (tsc) exit 0, dan `npm test` gateway 17 skrip hijau.

CI `476c8ec9`: `Task Evidence Gate`, `Security Scan Pipeline`, dan `Coverage Gate` **success**;
`CI/CD Staging` masih berputar `in_progress`/`queued` saat pemantauan berakhir, jadi **belum**
disebut hijau penuh.

## Flaky `Coverage Gate` — fixtur JWKS Apple (2026-12-27)

Commit `73077a74` membuat `Coverage Gate` merah pada `TestAppleTokenVerifierAcceptsValidES256Token`,
padahal paket yang saya ubah (`internal/handler`) berbeda dan test itu hijau 20/20 di lokal. Penyebab
terukur: fixtur mengencode koordinat dengan `big.Int.Bytes()` tanpa padding, dan koordinat P-256 yang
lebih pendek dari 32 byte muncul pada **399/50.000 kunci (0,798%, 1 dari 125)** sehingga titik
uncompressed menjadi 64 byte dan ditolak (butuh tepat 65). Pesan galatnya menyesatkan —
`apple token: unknown key ID` — seolah masalah provider, bukan fixtur.

Perbaikan: helper `jwkCoordinate` (pad 32 byte) dipakai keempat fixtur, plus test baru yang **memaksa**
kasus koordinat pendek. Merah lebih dulu dengan `len x=31, y=32 sebelum padding`; sesudahnya
`-count=200` hijau, `go vet` exit 0, enam paket `ok`. Tidak ada kode produksi yang diubah.
Rincian: `docs/bug-sweep/BUG-APPLE-JWKS-TEST-FLAKY.md`.

## `auth-service` — batch 2: dua rute lagi (2026-12-27)

Metode dari pemanggil nyata: `GeneratePresignedURL` = **GET**
(`android-app-customer/.../TEMBUSApiService.kt:519`), `LogLocalSecurity` = **POST**
(`android-app/.../TEMBUSApiService.kt:169`). Merah lebih dulu dengan dua bentuk salah-lapor
berbeda: presign menjawab **400** (metode salah dilaporkan sebagai input salah) dan
local-security-log menjawab **401** (metode salah dilaporkan sebagai token salah). Sesudah guard:
keduanya 405. Mutasi menghapus tepat blok guard `LogLocalSecurity` mengembalikan 401 →
dipulihkan hijau. `go vet` exit 0, keenam paket `ok`, batch 1 tetap hijau.

Total tertutup: **10 rute**; sisa **24** tetap terbuka dan tidak diklaim.

## P0 BARU — rute identitas kurir tidak terjangkau lewat gateway (2026-12-27)

Saat memverifikasi pemanggil rute admin, ditemukan hal yang lebih berat daripada cacat metode:
`auth-service` mendaftarkan `/api/v1/couriers/verify-liveness` dan `verify-ktp`
(`auth-service/cmd/api/main.go:472-473`), tetapi gateway mengarahkan **seluruh** `/api/v1/couriers` ke
`order-service` (`api-gateway/src/index.ts:213-216` dan `:1185-1196`), dan `order-service` tidak
mendaftarkan rute-rute itu (hanya `tips`, `orders/accept`, `sos/*`, `me/performance`, `me/earnings`,
`phase_routes.go:270-306,481-483`; tanpa catch-all selain `/metrics` dan `/swagger/`, `:53,56`).
nginx tidak menyelamatkan (`admin-dashboard/nginx.conf:22-23` → gateway), dan aplikasi kurir memakai satu
`BASE_URL` = gateway (`NetworkModule.kt:121`).

**Akibat yang diklaim INFERRED, bukan VERIFIED:** panggilan KYC kurir berakhir 404 di produksi. Saya belum
menjalankan permintaan HTTP lewat gateway, jadi kalimat "sudah terbukti 404" tidak dipakai. Sebab kenapa
ini lolos uji sebelumnya: `docs/task-evidence/OPS-2026-004.md:157` menguji rute liveness di port **18081**
langsung ke `auth-service`, bukan lewat gateway.

Perbaikan yang diusulkan (belum dikerjakan): aturan gateway lebih spesifik sebelum blok `/api/v1/couriers`,
mengikuti pola `/api/v1/users/me` di `index.ts:947-967`. Rincian di
`docs/bug-sweep/BUG-GATEWAY-COURIER-IDENTITY-UNROUTED.md`. Temuan sampingan berstatus UNKNOWN:
`merchant-web/nginx.conf` tidak punya `location /api/`.

---

## Catatan lingkungan

- `AGENTS.md` diubah pemilik dan **belum di-commit** saat ronde ini dimulai. Saya tidak menyentuhnya
  dan tidak men-stage-nya; commit saya hanya berkas milik pekerjaan ini.
- Commit `96c0f2bb` (POD geofence, pekerjaan agent lain) tertinggal di lokal saat ronde dimulai;
  push ronde ini membawanya ikut, yang memang diinginkan agar `staging` tidak menyimpang jauh.
