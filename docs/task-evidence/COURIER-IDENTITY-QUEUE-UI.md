# Antrean tinjauan identitas kurir — permukaan admin-dashboard

**Status:** SELESAI untuk permukaan web. Bukti yang dijalankan dicatat di bawah.
**Tanggal:** 2026-12-27 (UTC).
**Pendamping:** `docs/bug-sweep/BUG-COURIER-IDENTITY-QUEUE.md` (backend + endpoint) dan
`docs/agent/review-queue/2026-12-27-courier-identity-queue.md`.

## Masalahnya

Endpoint antrean tinjauan identitas sudah ada di `admin-service`
(`GET/POST /admin/courier-identity/reviews*`, commit `59054d6c`), tetapi tidak ada layar yang
memakainya. Ops hanya bisa memutuskan lewat klien HTTP, sehingga kolom admin dashboard di matriks
ditandai **BELUM**.

## Yang dibuat

`admin-dashboard/src/pages/CourierIdentityReview.tsx`, terdaftar di `App.tsx` (rute
`/courier-identity-reviews`, dibungkus `ProtectedRoute` dengan peran
`super_admin`/`ops_admin`/`ops_security`) dan di menu `DashboardLayout.tsx`.

Mengikuti pola `pages/RiskReview.tsx` yang sudah ada — bukan pola baru:

- Daftar antrean dari `GET /admin/courier-identity/reviews`, dengan `refetchInterval` 60 detik.
- Panel detail dari `GET /admin/courier-identity/reviews/:id`: profil kurir dan dokumen identitas.
  Proyeksi dokumen **tidak** menampilkan `storage_key` maupun `file_url`, sama seperti controller.
- Keputusan lewat `POST /admin/courier-identity/reviews/:id/resolve` dengan `X-Idempotency-Key`
  dari `createClientId`, sesuai `requireIdempotencyKey` di rute backend.

Keadaan yang ditangani:

| Keadaan | Perilaku |
|---|---|
| memuat | kerangka `animate-pulse` untuk daftar dan detail |
| kosong | "Tidak ada kurir yang menunggu tinjauan identitas." |
| galat daftar / detail | kotak galat terpisah, bukan layar kosong tanpa penjelasan |
| alasan kosong | tombol setujui/tolak nonaktif sampai alasan diisi |
| tombol saat proses | nonaktif, teks berubah "Menyimpan…" |
| aksi merusak | konfirmasi `role="alertdialog"` sebelum keputusan dikirim |
| **409** | pesan khusus: tinjauan sudah diputuskan admin lain, antrean dimuat ulang |

## Bukti yang dijalankan

```
cd admin-dashboard
npx tsc --noEmit                      -> exit 0
npx eslint src/pages/CourierIdentityReview.tsx -> exit 0 (tanpa warning)
npx eslint src/pages/CourierIdentityReview.tsx src/App.tsx src/components/DashboardLayout.tsx
  -> 0 error, 9 warning; delapan di antaranya sudah ada sebelumnya di DashboardLayout.tsx
     (react-hooks/set-state-in-effect, exhaustive-deps, no-explicit-any) dan bukan dari perubahan ini
```

## Yang tidak diklaim

- **Belum ada test otomatis halaman.** `admin-dashboard` tidak punya harness render komponen untuk
  halaman; buktinya berhenti di typecheck dan lint. Jalur 409 baru diuji di sisi backend
  (`courierIdentityReview.controller.test.ts`) dan di kode, bukan lewat render.
- **Belum diuji di browser sungguhan** (`NOT_RUN`): tidak ada server admin-service + admin-dashboard
  yang dijalankan ronde ini.
- **Aksesibilitas** baru sebatas label, `aria-current`, dan `aria-label` pada dialog konfirmasi;
  belum diuji dengan pembaca layar.
- **Paginasi** antrean mengikuti batas backend (maks 250); belum ada kontrol halaman di UI.
- Layar Android kurir untuk status tinjauan **belum** disentuh (`identity_review_required` sudah ada
  di `Models.kt:1573`, tetapi layarnya belum diperiksa).

## Tabel klaim

| Klaim | Label | Sumber |
|---|---|---|
| Halaman memakai tiga rute antrean yang sudah ada | VERIFIED | `CourierIdentityReview.tsx` — tiga panggilan `api.*` ke `/admin/courier-identity/reviews*` |
| Rute dilindungi peran yang sama dengan backend | VERIFIED | `App.tsx` `ProtectedRoute allowedRoles`; padanan `requireRole` di `admin.routes.ts` |
| Tombol keputusan nonaktif tanpa alasan dan saat proses | VERIFIED | `const canSubmit = reason.trim().length > 0 && !busy` |
| Aksi destruktif meminta konfirmasi | VERIFIED | `confirming` + `role="alertdialog"` |
| 409 punya pesan khusus dan memicu muat ulang | VERIFIED | blok `onError`, `status === 409` |
| Typecheck dan lint bersih | VERIFIED | perintah di atas, exit 0 |
| Halaman berperilaku benar di browser | NOT_RUN | butuh server admin-service + dashboard |
