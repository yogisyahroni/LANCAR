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

## Catatan lingkungan

- `AGENTS.md` diubah pemilik dan **belum di-commit** saat ronde ini dimulai. Saya tidak menyentuhnya
  dan tidak men-stage-nya; commit saya hanya berkas milik pekerjaan ini.
- Commit `96c0f2bb` (POD geofence, pekerjaan agent lain) tertinggal di lokal saat ronde dimulai;
  push ronde ini membawanya ikut, yang memang diinginkan agar `staging` tidak menyimpang jauh.
