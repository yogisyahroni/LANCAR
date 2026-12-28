# BUG-GATEWAY-COURIER-IDENTITY-UNROUTED — rute identitas kurir tidak terjangkau lewat gateway

Status: **CLOSED 2026-12-28 (WP-01).** Ditemukan 2026-12-27 saat menutup cacat metode di
`BUG-AUTH-METHOD-NOT-ENFORCED.md`. Prioritas: **P0 (identitas / KYC kurir)**.

> **Koreksi atas versi pertama dokumen ini (2026-12-27).** Versi itu menulis "tidak ada aturan di
> api-gateway yang mengarahkan `/api/v1/couriers/*` ke `auth-service`" dan mengutip
> `index.ts:213-216` serta `index.ts:1185-1196`. Kedua kalimat itu **tidak benar lagi** ketika
> diperiksa ulang: LB-002 memecah `index.ts` menjadi `app/` dan `routes/`, dan gateway **sudah**
> memetakan tiga rute identitas ke auth-service (`local-security-log` menyusul di commit
> sebelumnya). Yang benar-benar tersisa adalah tiga rute lain yang belum dipetakan. Selisih itu
> diperbaiki di WP-01, bukan dibiarkan sebagai klaim lama.

## Ringkasan

`auth-service` mendaftarkan **enam** rute identitas kurir. api-gateway memetakan tiga di antaranya
ke `auth-service`; tiga sisanya jatuh ke blok `/api/v1/couriers` yang menunjuk `order-service`, dan
`order-service` tidak mendaftarkan ketiganya. Akibatnya ketiga rute itu 404 lewat gateway.

| Rute (auth-service `main.go:469-474`) | Sebelum WP-01 | Sesudah WP-01 |
|---|---|---|
| `/api/v1/couriers/register` | → order-service (404) | → auth-service |
| `/api/v1/couriers/documents` | → order-service (404) | → auth-service |
| `/api/v1/couriers/me` | → order-service (404) | → auth-service |
| `/api/v1/couriers/verify-liveness` | → auth-service | → auth-service |
| `/api/v1/couriers/verify-ktp` | → auth-service | → auth-service |
| `/api/v1/couriers/local-security-log` | → auth-service | → auth-service |

Pencocokan memakai **persis** (`===`), bukan prefiks: `/api/v1/couriers/me/performance` dan
`/api/v1/couriers/me/earnings` adalah rute `order-service` dan prefiks `/me` akan menyerobotnya.

## Rantai bukti

| # | Klaim | Label | Sumber |
|---|---|---|---|
| 1 | `auth-service` mendaftarkan `/api/v1/couriers/verify-liveness` dan `/api/v1/couriers/verify-ktp` | VERIFIED | `backend/auth-service/cmd/api/main.go:472-473` |
| 2 | Gateway memetakan prefix `/api/v1/couriers` → `order-service` | VERIFIED | `backend/api-gateway/src/app/directProxyPolicies.ts:69` (dulu `index.ts:213-216`) |
| 3 | Gateway juga mem-proxy middleware `/api/v1/couriers` → `ORDER_SERVICE_URL` | VERIFIED | `backend/api-gateway/src/routes/commerce.ts:133` (dulu `index.ts:1185-1196`) |
| 4 | `order-service` **tidak** mendaftarkan `verify-liveness`, `verify-ktp`, `register`, `documents`, `me`, `local-security-log` | VERIFIED | grep + kontrol positif: pola yang sama menemukan rute di `auth-service`; `order-service` hanya punya `tips`, `orders/accept`, `sos/*`, `me/performance`, `me/earnings` (`phase_routes.go:270-306,481-483`) |
| 5 | `order-service` tidak punya catch-all yang bisa menangkap rute itu | VERIFIED | `backend/order-service/cmd/api/phase_routes.go:53,56` — hanya `/metrics` dan `/swagger/` |
| 6 | nginx tidak menyelamatkan rute ini | VERIFIED | `admin-dashboard/nginx.conf:22-23` — `location /api/` → `tembus-gateway:8080/api/`, tanpa pengecualian kurir |
| 7 | Aplikasi kurir memakai satu `BASE_URL` tunggal, yaitu gateway | VERIFIED | `android-app/app/src/main/java/com/tembus/courier/di/NetworkModule.kt:121`, `android-app/app/build.gradle.kts:257,264` |
| 8 | Pengujian rute liveness yang ada memakai port **18081** (langsung ke `auth-service`), bukan gateway | VERIFIED | `docs/task-evidence/OPS-2026-004.md:157` |
| 9 | Ketiga rute yang belum dipetakan berakhir di `order-service` dan tidak dilayani → 404 | **VERIFIED** | test `scripts/courierIdentityRouting.test.js` merah pada ketiga rute sebelum perbaikan (assertion menyebut `register`, `documents`, `me`), lalu hijau sesudahnya |
| 10 | Tiga rute lain sudah dipetakan ke auth-service **sebelum** WP-01 | VERIFIED | `routes/commerce.ts:111` dan `app/directProxyPolicies.ts:64` pada `HEAD` sebelum perubahan |
| 11 | Aplikasi kurir hanya memanggil 7 rute `couriers/*`, dan **tidak** memanggil `register`, `documents`, `me` maupun `verify-ktp` | VERIFIED | `android-app/.../data/api/TEMBUSApiService.kt` — hasil grep dengan kontrol positif (484 kemunculan "couriers" di `android-app`) |

Klaim 9 naik dari INFERRED ke VERIFIED karena kini dijaga test sumber, **bukan** karena permintaan
HTTP nyata lewat gateway pernah dijalankan. Uji runtime lewat stack lokal tetap **NOT_RUN** dan
kalimat "sudah diuji 404 lewat gateway" masih tidak boleh dipakai.

Klaim 11 penting untuk jujur soal dampak: perbaikan ini **belum** mengubah pengalaman pengguna
sekarang, karena aplikasi kurir belum memanggil ketiga rute itu. Ia menutup celah yang akan
langsung menggigit begitu registrasi/dokumen/profil dipanggil lewat gateway, dan sekaligus
menjelaskan bahwa "onboarding kurir gagal di perangkat" tidak dapat disimpulkan dari cacat ini
sendiri tanpa memeriksa klien.

## Mengapa ini lebih berbahaya daripada cacat metode

Pada `BUG-AUTH-METHOD-NOT-ENFORCED.md` masalahnya adalah rute menerima metode keliru. Di sini
rutE-nya tidak terjangkau sama sekali. Dampaknya pada jalur P0 identitas:

- Onboarding kurir (registrasi, unggah dokumen, verifikasi KTP, liveness) gagal di perangkat nyata
  walaupun semua unit test hijau — persis pola "mock membuktikan perilaku lokal, bukan perilaku
  produksi" (AGENTS.md §9).
- Karena rute tidak pernah sampai, semua pembahasan authz/validasi/idempotency di rute itu belum
  punya arti sampai routing diperbaiki.

## Perbaikan yang diterapkan

Tambahkan aturan gateway yang lebih spesifik **sebelum** blok `/api/v1/couriers`, memakai pola yang
sudah dipakai repo ini untuk `/api/v1/users/me` (`index.ts:947-967`):

1. Keenam rute identitas (`register`, `documents`, `me`, `verify-liveness`, `verify-ktp`,
   `local-security-log`) → `AUTH_SERVICE_URL`, cocok **persis**.
2. Sisanya (`tips`, `orders/*`, `sos/*`, `me/performance`, `me/earnings`) tetap ke `order-service`.
3. Keputusan diambil di gateway, **bukan** dengan memindahkan handler: tidak memindahkan kode
   domain antar service dan dapat dibalik satu commit.

Dua tempat harus sama-sama menyebut rute itu, karena keduanya jalan sendiri-sendiri:
`src/app/directProxyPolicies.ts` (resiliensi, `policies.find` first-match-wins) dan
`src/routes/commerce.ts` (proxy Express, urutan registrasi `app.use`).

## Verifikasi yang dijalankan

```
cd backend/api-gateway
node scripts/courierIdentityRouting.test.js    # merah sebelum, hijau sesudah
npm run build                                  # exit 0, build bersih
npm test                                       # 21 kontrak hijau, termasuk test baru
```

Test penjaga `scripts/courierIdentityRouting.test.js` menjaga dua hal: setiap rute identitas
didaftarkan auth-service dipetakan ke auth-service, dan policy/proxy identitas berada **sebelum**
blok `/api/v1/couriers` yang lebar. Ia terdaftar sebagai `test:courier-identity-routing` dan ikut
rantai `npm test`, sehingga rute identitas baru yang lupa dipetakan memerahkan CI alih-alih menjadi
404 yang hanya ketahuan saat kurir mencoba onboarding.

**NOT_RUN:** uji runtime lewat stack lokal (curl ke gateway). Perbaikan ini dibuktikan pada tingkat
sumber dan kontrak, bukan pada stack yang dijalankan.

## Temuan sampingan (dicatat, belum dikerjakan)

`merchant-web/nginx.conf` tidak memuat `location /api/` sama sekali (hanya `location /` dan
`/assets/`, lihat `merchant-web/nginx.conf:10,15`). Kalau merchant web memanggil API dari origin
yang sama, panggilannya akan jatuh ke fallback SPA. Status: **UNKNOWN** — belum diperiksa apakah
merchant web mem-proxy `/api` dengan cara lain.
