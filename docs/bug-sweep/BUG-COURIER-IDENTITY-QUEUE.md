# BUG-COURIER-IDENTITY-QUEUE — antrean review identitas kurir tidak bisa dikuras

**Status:** DITUTUP. Endpoint admin baca + putuskan sudah ada dan teruji.
**Ditemukan:** 2026-12-27, saat memverifikasi status KYC kurir di matriks (`NC`).
**Klasifikasi:** identitas (`[REVIEW:authz]`).

## Masalahnya

Dua jalur menyalakan `courier_profiles.identity_review_required`:

1. `courierIdentity.controller.ts` (admin-service) menyetelnya `TRUE` ketika KTP **dan** selfie
   sudah diunggah — komentar di berkasnya sendiri menyebut "ops has a complete packet to review".
2. `auth_service.go:1638-1654` (auth-service) menyetelnya ketika jatah percobaan verifikasi habis
   (`identity_verification_attempts >= maxIdentityVerificationAttempts`).

Arah sebaliknya hanya satu: `MarkIdentityVerified`
(`auth-service/internal/repository/postgres_repository.go:447`) yang dipanggil dari verifikasi
otomatis yang **berhasil**. Untuk kurir di antrean, verifikasi otomatis itu justru yang tidak terjadi.

Yang tidak ada: **tidak ada satu pun rute admin yang membaca antrean ini maupun memutuskannya.**
Daftar rute identitas di `admin-service` hanya berisi jalur unggah milik kurir
(`/api/v1/courier/identity/documents`, `courier.routes.ts:51`). Akibatnya kurir menunggu tanpa batas,
dan ops tidak punya layar untuk memutuskan.

Index `idx_courier_profiles_identity_review` sudah ada untuk query antrean ini, jadi skemanya memang
menyiapkan antrean — yang hilang hanya permukaan admin-nya.

## Perbaikannya

Tiga rute di `admin.routes.ts`, mengikuti pola `riskReview` yang sudah ada:

| Rute | Guna |
|---|---|
| `GET /admin/courier-identity/reviews` | daftar kurir dengan `identity_review_required = TRUE` |
| `GET /admin/courier-identity/reviews/:id` | profil + dokumen identitas yang menunggu |
| `POST /admin/courier-identity/reviews/:id/resolve` | keputusan `approve` / `reject` |

Semua memakai `requireRole(['super_admin','ops_security','ops_admin'])`; yang mengubah data juga
`requireTotp` + `requireIdempotencyKey`.

**Tanpa tabel baru.** Keputusan ditulis ke kolom yang sudah ada — `courier_documents.document_status`,
`verified_by`, `rejection_note`, `verification_source` — dan jejaknya ke `audit_logs
(actor_id, action, target_id, payload)`.

Dua keputusan desain yang disengaja:

- **Flag dibersihkan pada kedua keputusan, bukan hanya approve.** Kalau flag dibiarkan saat reject,
  satu-satunya jalan keluar antrean adalah persetujuan — itu bukan keputusan, itu jalan buntu.
  Menolak membebaskan kurir untuk mengunggah ulang, dan unggahan ulang membuka antrean lagi lewat
  jalur unggah yang sudah ada.
- **Jatah percobaan di-reset saat approve.** Tanpa itu, percobaan verifikasi berikutnya langsung
  memberi tanda review lagi dan kurir kembali ke antrean yang sama.
- **Proyeksi dokumen tidak memuat `storage_key` atau `file_url`.** Operator yang menilai keterbacaan
  KTP tidak perlu kunci unduh di respons API, dan kunci di respons cepat atau lambat jadi kunci di log.

## Bukti yang dijalankan

Merah lebih dulu — test ditulis sebelum controller ada:

```
FAIL src/controllers/courierIdentityReview.controller.test.ts
  ● Test suite failed to run
    Cannot find module './courierIdentityReview.controller'
```

Hijau sesudah implementasi:

```
PASS src/controllers/courierIdentityReview.controller.test.ts
  √ lists only couriers actually waiting for an identity decision
  √ rejects a malformed courier id before touching the database
  √ returns 404 for a courier that does not exist
  √ never echoes a storage key or file path in the document projection
  √ refuses a decision without a reason
  √ refuses an unknown decision
  √ returns 409 when the review was already resolved by someone else
  √ approves transactionally: documents verified, flag cleared, attempt budget reset, audit written
  √ rejects with a bounded note and still clears the flag so a retake can reopen it
Tests: 9 passed, 9 total
```

Satu test sempat gagal karena **asersi saya sendiri** menuntut teks SQL literal
`identity_verification_attempts = 0`, sementara implementasi memakai
`CASE WHEN $2 = 'approve' THEN 0`. Perilakunya benar; asersinya yang terlalu sempit dan sudah
diperbaiki — bukan test-nya yang dilonggarkan.

Seluruh paket:

```
npx tsc --noEmit          exit 0
npx jest --forceExit      Test Suites: 165 passed, 1 skipped
                          Tests: 848 passed, 3 skipped
```

Catatan metode: `apiContract.test.ts` gagal lebih dulu karena rute baru belum masuk kontrak. Itu
gerbang yang bekerja, bukan kerusakan; `npm run openapi:generate` menghasilkan
`582 paths, 693 operations` dan kontraknya ikut ter-commit. Dua kegagalan lain pada run pertama
(`onDemandRealtimeScale.test.ts`) bersifat flaky — asersi waktu dinding `Date.now() - startedAt < 5000`
— berkas itu lulus sendiri (3,4 s) dan `git status` membuktikan tidak pernah saya sentuh.

## Yang tidak diklaim

- **Belum ada permukaan `admin-dashboard`.** Endpoint-nya siap, tetapi halaman antrean (filter,
  paginasi, konfirmasi aksi) belum dibuat. Ops masih perlu klien HTTP untuk memutuskan.
- **Tidak ada test terhadap PostgreSQL sungguhan**; unit test memakai mock `pg`. Perilaku
  `FOR UPDATE`, trigger `normalize_courier_document_status`, dan pembekuan kurir oleh
  `suspend_courier_for_invalid_document` adalah INFERRED dari definisi trigger, belum dijalankan.
- **Keputusan approve tidak memverifikasi bahwa kedua dokumen benar-benar ada.** Ia memverifikasi
  baris `pending_review` yang ada; bila hanya satu dokumen terunggah, yang satu itu saja yang
  berubah status. Perilaku ini perlu keputusan produk.
- **Notifikasi ke kurir atas keputusan belum dikirim**; `notification-service` belum dipanggil.
- Status KYC di matriks sebelumnya `NC` (NOT_CHECKED) — itu artefak inventaris, bukan bukti celah;
  verifikasi KTP sendiri sudah ada dan teruji di auth-service.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Jalur unggah menyalakan `identity_review_required` saat KTP + selfie masuk | VERIFIED | `admin-service/src/controllers/courierIdentity.controller.ts:128-137` |
| auth-service menyalakan flag yang sama saat jatah percobaan habis | VERIFIED | `auth-service/internal/service/auth_service.go:1638-1654` |
| Tidak ada rute admin yang membaca/memutuskan antrean sebelum perubahan ini | VERIFIED | `admin.routes.ts` + `courier.routes.ts:51` (satu-satunya rute identitas adalah jalur unggah kurir) |
| Index untuk query antrean sudah ada | VERIFIED | `database/baseline/tembus_baseline_20261207000001.sql:25822` |
| Tiga rute admin baru terdaftar dengan RBAC + TOTP + idempotency | VERIFIED | `admin-service/src/routes/admin.routes.ts` (tiga baris `courier-identity/reviews`) |
| Keputusan menulis kolom yang sudah ada tanpa tabel baru | VERIFIED | `courierIdentityReview.controller.ts`; `courier_documents` definisi di baseline |
| Test merah sebelum implementasi, hijau sesudahnya | VERIFIED | kutipan `Cannot find module` lalu `Tests: 9 passed` di atas |
| Rute baru masuk kontrak OpenAPI | VERIFIED | `npm run openapi:generate` → `582 paths, 693 operations`; `apiContract.test.ts` 4/4 lulus |
| Seluruh paket admin-service tetap hijau | VERIFIED | `npx jest --forceExit` 165 suite lulus, `tsc --noEmit` exit 0 |
| Trigger menormalkan status dan membekukan kurir tidak layak | INFERRED | definisi trigger di baseline; tidak dijalankan terhadap PostgreSQL |
