# RESI-BULK — unduh resi massal (ZIP) tanpa backend (keputusan pemilik)

**Tanggal:** 2026-12-28
**Status:** ASSUMED — dinonaktifkan di belakang flag sampai pemilik memutuskan
**Terkait:** WP-03, WP-02 (`docs/bug-sweep/ROUTE-REACHABILITY.md`)

## Pertanyaan

Halaman resi customer web memanggil dua rute yang tidak punya padanan di service mana pun:

- `POST /api/v1/auth/web/orders/resi/bulk/generate` — `frontend/src/app/(portal)/resi/page.tsx:156`
- `GET /api/v1/auth/web/orders/resi/bulk/download` — `frontend/src/app/(portal)/resi/page.tsx:204`
- (plus `GET .../resi/bulk/status` untuk polling job)

Pemanggilnya tombol **Download N Resi (ZIP)**. Menurut `docs/bug-sweep/ROUTE-REACHABILITY.md`
ketiganya berstatus TIDAK_TERJANGKAU dengan `elsewhere: []` — tidak ada service yang
mendaftarkannya.

## Fakta yang membatasi pilihan (diperiksa 2026-12-28)

| Fakta | Bukti |
|---|---|
| Gateway meneruskan `/api/v1/auth/web*` ke admin-service | `backend/api-gateway/src/app/directProxyPolicies.ts` (policy admin-service) |
| admin-service tidak punya rute `orders/resi/bulk/*` | pemindaian `backend/admin-service/src/routes` oleh `scripts/route_reachability.mjs` |
| tidak ada service lain yang mendaftarkannya | `elsewhere: []` di laporan ROUTE-REACHABILITY.md |
| frontend sudah punya hook feature flag | `frontend/src/hooks/useFeatureFlag.ts`, sumber flag `GET /auth/web/feature-flags` (admin-service) |

## Opsi

### Opsi A — bangun backend resi massal
Menambah 3 endpoint di service yang ada (generate ZIP async + status job + download),
penyimpanan job (tabel atau objek sementara), otorisasi per order, dan batas laju.
Butuh estimasi, migrasi bila job disimpan, dan review `[REVIEW:authz]`.

### Opsi B — nonaktifkan fitur di UI di belakang flag (default saat ini)
Sembunyikan tombol bulk dan jaga handler dengan flag `resi_bulk_zip` (default `false`).
Tidak ada tombol aktif yang memanggil rute 404. Fitur bisa dihidupkan kembali tanpa
deploy ulang setelah Opsi A selesai (set flag `resi_bulk_zip` = enabled di admin).

## Keputusan default

**ASSUMED: Opsi B** sampai pemilik memutuskan, karena tombol yang memanggil rute tanpa
backend adalah kegagalan pengguna yang terlihat.

Implementasi (2026-12-28, WP-03):
- `frontend/src/app/(portal)/resi/page.tsx`: `useFeatureFlag('resi_bulk_zip', false)`; tombol
  hanya dirender saat flag enabled; kedua handler berhenti lebih awal bila flag mati.
- Daftar resi per-order dan cetak tetap berjalan; hanya aksi bulk yang disembunyikan.

## Yang diminta dari pemilik

Pilih Opsi A atau biarkan Opsi B. Bila Opsi A: siapa area pemilik dan tenggatnya.

## Claims table

| Klaim | Label | Sumber |
|---|---|---|
| dua rute resi/bulk tidak punya handler di service mana pun | VERIFIED | `node scripts/route_reachability.mjs --json` (2026-12-28) |
| default flag `false` menyembunyikan tombol | VERIFIED | `frontend/src/app/(portal)/resi/page.tsx` baris 81, 264 |
| handler menolak jalan saat flag mati | VERIFIED | baris 148 dan 207 |
