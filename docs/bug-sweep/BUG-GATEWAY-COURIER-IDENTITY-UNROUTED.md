# BUG-GATEWAY-COURIER-IDENTITY-UNROUTED — rute identitas kurir tidak terjangkau lewat gateway

Status: **OPEN, belum diperbaiki.** Ditemukan 2026-12-27 saat menutup cacat metode di
`BUG-AUTH-METHOD-NOT-ENFORCED.md`. Prioritas: **P0 (identitas / KYC kurir)**.

## Ringkasan

`auth-service` mendaftarkan rute identitas kurir, tetapi tidak ada aturan di api-gateway yang
mengarahkan `/api/v1/couriers/*` ke `auth-service`. Gateway mengarahkan **seluruh** prefix itu ke
`order-service`, dan `order-service` tidak mendaftarkan rute-rute tersebut.

## Rantai bukti

| # | Klaim | Label | Sumber |
|---|---|---|---|
| 1 | `auth-service` mendaftarkan `/api/v1/couriers/verify-liveness` dan `/api/v1/couriers/verify-ktp` | VERIFIED | `backend/auth-service/cmd/api/main.go:472-473` |
| 2 | Gateway memetakan prefix `/api/v1/couriers` → `order-service` | VERIFIED | `backend/api-gateway/src/index.ts:213-216` |
| 3 | Gateway juga mem-proxy middleware `/api/v1/couriers` → `ORDER_SERVICE_URL` | VERIFIED | `backend/api-gateway/src/index.ts:1185-1196` |
| 4 | `order-service` **tidak** mendaftarkan `verify-liveness`, `verify-ktp`, `register`, `documents`, `me`, `local-security-log` | VERIFIED | grep + kontrol positif: pola yang sama menemukan rute di `auth-service`; `order-service` hanya punya `tips`, `orders/accept`, `sos/*`, `me/performance`, `me/earnings` (`phase_routes.go:270-306,481-483`) |
| 5 | `order-service` tidak punya catch-all yang bisa menangkap rute itu | VERIFIED | `backend/order-service/cmd/api/phase_routes.go:53,56` — hanya `/metrics` dan `/swagger/` |
| 6 | nginx tidak menyelamatkan rute ini | VERIFIED | `admin-dashboard/nginx.conf:22-23` — `location /api/` → `tembus-gateway:8080/api/`, tanpa pengecualian kurir |
| 7 | Aplikasi kurir memakai satu `BASE_URL` tunggal, yaitu gateway | VERIFIED | `android-app/app/src/main/java/com/tembus/courier/di/NetworkModule.kt:121`, `android-app/app/build.gradle.kts:257,264` |
| 8 | Pengujian rute liveness yang ada memakai port **18081** (langsung ke `auth-service`), bukan gateway | VERIFIED | `docs/task-evidence/OPS-2026-004.md:157` |
| 9 | Akibatnya, panggilan KYC kurir dari aplikasi berakhir di `order-service` dan tidak dilayani → 404 | **INFERRED** | gabungan 1–7; belum dieksekusi lewat gateway |

Label untuk klaim 9 sengaja INFERRED, bukan VERIFIED: saya tidak menjalankan permintaan HTTP lewat
gateway di ronde ini. Kalimat yang **tidak** boleh dipakai: "sudah terbukti 404".

## Mengapa ini lebih berbahaya daripada cacat metode

Pada `BUG-AUTH-METHOD-NOT-ENFORCED.md` masalahnya adalah rute menerima metode keliru. Di sini
rutE-nya tidak terjangkau sama sekali. Dampaknya pada jalur P0 identitas:

- Onboarding kurir (registrasi, unggah dokumen, verifikasi KTP, liveness) gagal di perangkat nyata
  walaupun semua unit test hijau — persis pola "mock membuktikan perilaku lokal, bukan perilaku
  produksi" (AGENTS.md §9).
- Karena rute tidak pernah sampai, semua pembahasan authz/validasi/idempotency di rute itu belum
  punya arti sampai routing diperbaiki.

## Perbaikan yang diusulkan (minimal, reversibel)

Tambahkan aturan gateway yang lebih spesifik **sebelum** blok `/api/v1/couriers`, memakai pola yang
sudah dipakai repo ini untuk `/api/v1/users/me` (`index.ts:947-967`):

1. `/api/v1/couriers/verify-liveness`, `verify-ktp`, `register`, `documents`, `me`,
   `local-security-log` → `AUTH_SERVICE_URL`.
2. Sisanya (`tips`, `orders/*`, `sos/*`, `me/performance`, `me/earnings`) tetap ke `order-service`.
3. Perlu keputusan pemilik: apakah lebih bersih memindahkan handler ke `order-service`, atau
   mempersempit aturan gateway. Default aman dan reversibel: **atur di gateway**, karena tidak
   memindahkan kode domain antar service dan bisa dibalik satu commit.

## Verifikasi yang harus dijalankan setelah perbaikan

```
curl -s -o /dev/null -w '%{http_code}\n' -X POST \
  http://localhost:8080/api/v1/couriers/verify-liveness   # harus 401/400, BUKAN 404
```

Dan test regresi gateway yang mengunci pemetaan tersebut, supaya tidak diam-diam kembali.

## Temuan sampingan (dicatat, belum dikerjakan)

`merchant-web/nginx.conf` tidak memuat `location /api/` sama sekali (hanya `location /` dan
`/assets/`, lihat `merchant-web/nginx.conf:10,15`). Kalau merchant web memanggil API dari origin
yang sama, panggilannya akan jatuh ke fallback SPA. Status: **UNKNOWN** — belum diperiksa apakah
merchant web mem-proxy `/api` dengan cara lain.
