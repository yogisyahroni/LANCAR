# [REVIEW:authz] Antrean review identitas kurir akhirnya bisa dikuras admin

- **Tanggal:** 2026-12-27 (UTC)
- **Area:** D (admin-service)
- **Klasifikasi review:** authz (dan PII: keputusan atas dokumen identitas)
- **Berkas yang berubah:**
  - `backend/admin-service/src/controllers/courierIdentityReview.controller.ts` (baru)
  - `backend/admin-service/src/controllers/courierIdentityReview.controller.test.ts` (baru)
  - `backend/admin-service/src/controllers/index.ts`
  - `backend/admin-service/src/routes/admin.routes.ts`
  - `docs/api/admin-service.openapi.json` (regenerasi)
  - `packages/api-contracts/src/generated.ts` (regenerasi)
  - `docs/bug-sweep/BUG-COURIER-IDENTITY-QUEUE.md` (baru)
  - `docs/PRODUCTION-READINESS-MATRIX.md`

## Masalahnya

Dua jalur menyalakan `courier_profiles.identity_review_required`:
`courierIdentity.controller.ts:128-137` saat KTP + selfie masuk, dan `auth_service.go:1638-1654` saat
jatah percobaan verifikasi habis. Arah sebaliknya hanya `MarkIdentityVerified`
(`postgres_repository.go:447`) yang dipanggil verifikasi otomatis yang **berhasil** — yaitu hal yang
tidak terjadi pada kurir di antrean.

Tidak ada rute admin yang membaca atau memutuskannya. Index
`idx_courier_profiles_identity_review` sudah disiapkan skema, tetapi permukaan admin-nya tidak ada,
sehingga kurir menunggu tanpa batas.

## Perbaikannya

Tiga rute di `admin.routes.ts` mengikuti pola `riskReview`:

| Rute | Guna |
|---|---|
| `GET /admin/courier-identity/reviews` | daftar kurir dengan flag `identity_review_required` |
| `GET /admin/courier-identity/reviews/:id` | profil + dokumen identitas yang menunggu |
| `POST /admin/courier-identity/reviews/:id/resolve` | keputusan `approve` / `reject` |

Semua memakai `requireRole(['super_admin','ops_security','ops_admin'])`; yang mengubah data juga
`requireTotp` + `requireIdempotencyKey('admin.courier_identity.resolve')`.

Tanpa tabel baru: keputusan ditulis ke `courier_documents` (`document_status`, `verified_by`,
`rejection_note`, `verification_source`) dan `audit_logs (actor_id, action, target_id, payload)`.

Dua keputusan yang disengaja: flag dibersihkan pada **kedua** keputusan (kalau tidak, satu-satunya
jalan keluar antrean adalah persetujuan), dan jatah percobaan di-reset saat approve (kalau tidak,
percobaan berikutnya langsung memberi tanda review lagi). Proyeksi dokumen tidak memuat `storage_key`
maupun `file_url`.

## Bukti yang dijalankan

Merah lebih dulu — test ditulis sebelum controller ada:

```
FAIL src/controllers/courierIdentityReview.controller.test.ts
  ● Test suite failed to run
    Cannot find module './courierIdentityReview.controller'
```

Hijau sesudahnya:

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

Satu test sempat gagal karena **asersi saya sendiri** menuntut SQL literal
`identity_verification_attempts = 0`, padahal implementasi memakai `CASE WHEN $2 = 'approve' THEN 0`.
Perilakunya benar; asersinya yang terlalu sempit dan sudah diperbaiki — bukan test-nya dilonggarkan.

Seluruh paket:

```
npx tsc --noEmit    exit 0
npx jest --forceExit   Test Suites: 165 passed, 1 skipped
                       Tests: 848 passed, 3 skipped
```

`apiContract.test.ts` gagal lebih dulu karena rute baru belum masuk kontrak — gerbang yang bekerja,
bukan kerusakan. `npm run openapi:generate` → `582 paths, 693 operations`, dan dua berkas kontrak
ikut diperbarui. Dua kegagalan lain pada run pertama (`onDemandRealtimeScale.test.ts`) flaky: asersi
waktu dinding `Date.now() - startedAt < 5000`; berkas itu lulus sendiri (3,4 s) dan `git status`
membuktikan tidak pernah saya sentuh.

## Yang tidak diklaim

- Halaman `admin-dashboard` untuk antrean ini **belum ada** — endpoint siap, alatnya belum.
- Tidak ada test terhadap PostgreSQL sungguhan; `FOR UPDATE` dan trigger
  `normalize_courier_document_status` / `suspend_courier_for_invalid_document` adalah INFERRED.
- Approve tidak memverifikasi bahwa kedua dokumen benar-benar ada; dokumen yang ada saja yang berubah.
- Notifikasi keputusan ke kurir belum dikirim.
