# BUG-AUTH-METHOD-NOT-ENFORCED — rute auth menerima metode HTTP apa pun

Status: **PARTIAL** — 20 rute ditutup dan diuji (batch 1, 2, 3); rute lain masih terbuka/UNKNOWN.
Tanggal temuan: 2026-12-27. Service: `backend/auth-service`.

## Ringkasan

`auth-service` mendaftarkan 48 rute di `cmd/api/main.go`. Enam di antaranya memakai pola
`mux.HandleFunc("PATCH /path", …)` (sintaks `ServeMux` Go 1.22+), dan `go.mod` menyatakan
`go 1.26.10`, jadi keenam itu ditegakkan oleh mux. Empat puluh dua sisanya didaftarkan **tanpa**
metode.

Tidak ada lapisan lain yang menutupinya:

- Tidak ada penegak metode terpusat (bandingkan `payment-service`, yang punya
  `backend/payment-service/cmd/api/main.go:192-194`).
- Kelima pembungkus rantai di `internal/middleware/` nol pemeriksaan `r.Method`: `OTPSendChain`
  (`base_middleware.go:527`), `OTPVerifyChain` (`:536`), `AuthRateLimitedChain` (`:541`),
  `BaseChain` (`:485`), `DeviceIntegrityMiddleware` (`integrity_middleware.go:15`).

Jadi guard di handler adalah satu-satunya pertahanan, dan 34 rute tidak memilikinya.

## Yang diperbaiki di ronde ini — 8 rute identitas P0

Metode diambil dari pemanggil nyata, bukan tebakan. Pemindaian 1.196 berkas sumber
(`frontend/src`, `merchant-web/src`, `admin-dashboard/src`, tiga aplikasi Android) memberi
**POST** untuk kedelapannya:

| Handler | Metode | Pemanggil terverifikasi |
|---|---|---|
| `RequestOTP` | POST | `android-app-customer/.../TEMBUSApiService.kt:93`, `frontend/src/app/(auth)/login/page.tsx:131`, `merchant-web/src/pages/Login.tsx:155` |
| `VerifyOTP` | POST | `TEMBUSApiService.kt:96,53`, `login/page.tsx:194`, `Login.tsx:133` |
| `StartCustomerPasswordLogin` | POST | `TEMBUSApiService.kt:99`, `login/page.tsx:156` |
| `StartMerchantPasswordLogin` | POST | `android-app-merchant/.../TEMBUSApiService.kt:41`, `Login.tsx:101` |
| `StartCustomerPasswordRegistration` | POST | `TEMBUSApiService.kt:104,47`, `daftar/page.tsx:229` |
| `RequestCustomerPasswordReset` | POST | `TEMBUSApiService.kt:109, android-app/.../TEMBUSApiService.kt:174` |
| `ConfirmCustomerPasswordReset` | POST | `TEMBUSApiService.kt:114, android-app/.../TEMBUSApiService.kt:179` |
| `SetPIN` | POST | `frontend/src/lib/customerPinRecovery.ts:84` |

Test ditulis lebih dulu (`internal/handler/auth_method_guard_test.go`) dan **merah** dengan tiga
bentuk kegagalan berbeda — bukan satu pola seragam, dan itu penting:

```
RequestOTP dengan GET dijawab 400, padahal harus 405 Method Not Allowed
VerifyOTP dengan GET dijawab 400 …
SetPIN dengan GET dijawab 401 …
StartCustomerPasswordLogin dengan GET membuat handler panic sebelum menolak metode
StartMerchantPasswordLogin dengan GET membuat handler panic sebelum menolak metode
```

Dua handler login **panic** karena menyentuh `h.abuse` yang nil sebelum memeriksa apa pun. Test
karena itu menangkap panic dan memperlakukannya sebagai kegagalan yang sama — panic sebelum
menolak metode tetap berarti metode salah masuk ke badan handler.

Setelah guard: kedelapan PASS. `go vet ./...` exit 0, keenam paket `ok`.

Uji mutasi: menghapus tepat empat baris guard `RequestOTP` →

```
--- FAIL: TestAuthP0RoutesRejectWrongMethod/RequestOTP_menolak_GET
    auth_method_guard_test.go:71: RequestOTP dengan GET dijawab 400, padahal harus 405
```

→ dipulihkan hijau.

## Dua kegagalan penyuntingan saya sendiri, dicatat

Ronde ini gagal tiga kali sebelum berhasil, dan penyebabnya bukan kode:

1. Patch ber-hunk ditolak dua kali karena konteks yang saya tulis tidak cocok persis.
2. Penggantian teks lewat PowerShell merusak berkas (`syntax error: unexpected name http in
   argument list`) karena escape string-nya salah. Berkas dipulihkan dari backup; `go build`
   exit 0 setelahnya.
3. Uji mutasi gagal dua kali karena saya menebak akhir baris (CRLF vs LF) lalu menghapus lima
   baris alih-alih empat sehingga muncul galat build, bukan galat test. Mutasi yang salah
   bentuk tidak membuktikan apa pun.

Pelajaran yang berlaku untuk ronde berikutnya: baca blok handler dengan `read`/`grep` sebelum
menyunting, dan mutasi dengan jumlah baris yang dihitung, bukan dicocokkan sebagai string.

## Batch 2 — dua rute lagi (2026-12-27)

Metode dari pemanggil nyata, bukan tebakan:

| Handler | Metode | Pemanggil terverifikasi |
|---|---|---|
| `GeneratePresignedURL` | GET | `android-app-customer/.../TEMBUSApiService.kt:519` (`@GET("api/v1/auth/presign")`) |
| `LogLocalSecurity` | POST | `android-app/.../TEMBUSApiService.kt:169` (`@POST("api/v1/couriers/local-security-log")`) |

Merah lebih dulu, dengan bentuk kegagalan yang berbeda per handler — dan perbedaan itu
penting karena menunjukkan dua jenis salah-lapor:

```
GeneratePresignedURL dengan POST dijawab 400  (metode salah dilaporkan sebagai input salah)
LogLocalSecurity     dengan GET  dijawab 401  (metode salah dilaporkan sebagai token salah)
```

Sesudah guard: keduanya 405. Uji mutasi menghapus tepat blok guard `LogLocalSecurity` (baris
1162–1168) mengembalikan 401 → dipulihkan hijau. `go vet ./...` exit 0, keenam paket `ok`,
batch 1 tetap hijau.

Catatan metode kerja: percobaan mutasi pertama saya gagal karena menghapus tujuh baris
alih-alih enam (komentar ikut terhitung) sehingga muncul galat build, bukan galat test —
mutasi yang salah bentuk tidak membuktikan apa pun, dan sudah diulang dengan jumlah yang
dihitung.

## Masih terbuka — 24 rute, TIDAK diklaim selesai

Rute admin dan kurir yang belum menegakkan metode (semua berprefiks `/api/v1`):
`admin/users`, `admin/users/role`, `admin/audit-logs`, `admin/couriers`, `admin/couriers/verify`,
`admin/couriers/suspend`, `admin/couriers/zones`, `couriers/register`, `couriers/documents`,
`couriers/me`, `couriers/verify-liveness`, `couriers/verify-ktp`,
`users/me`, `users/me/photo`, `auth/refresh`, `auth/logout`, `auth/2fa/complete`, `auth/register`,
`auth/2fa/setup`, `auth/2fa/verify`, plus `/health`, `/ready`, `/uploads/`, dan
satu rute `agreements` yang diresolusi sebagai `Request`.

Metode tiga rute 2FA **belum terverifikasi** — pemanggilnya tidak ditemukan di permukaan klien
mana pun, jadi sengaja tidak ditegakkan. Statusnya UNKNOWN, bukan "selesai".

`couriers/verify-liveness` dan `couriers/verify-ktp` sengaja tetap di daftar ini walau routing
gateway-nya sudah diperbaiki (`BUG-GATEWAY-COURIER-IDENTITY-UNROUTED.md`): rute itu kini
terjangkau, tetapi handler-nya masih menerima metode apa pun. Routing dan penegakan metode adalah
dua cacat berbeda yang harus ditutup sendiri-sendiri.

## Batch 3 — 10 rute admin, kurir, dan token (2026-12-28)

Metode diambil dari pemanggil/kontrak nyata (dibaca 2026-12-28), dirangkum di
`internal/handler/auth_method_guard_batch3_test.go`:

| Handler | Metode | Sumber |
|---|---|---|
| `RefreshToken` (auth/refresh) | POST | android-app-merchant `TEMBUSApiService.kt:59`; swagger.json |
| `Logout` (auth/logout) | POST | swagger.json `/auth/logout [post]` |
| `Complete2FALogin` (auth/2fa/complete) | POST | `backend/api-gateway/src/routeAuthMatrix.ts:66` |
| `Register` (auth/register) | POST | swagger.json `/auth/register [post]` |
| `RegisterCourier` (couriers/register) | POST | swagger.json |
| `UploadCourierDocument` (couriers/documents) | POST | swagger.json |
| `VerifyLiveness` (couriers/verify-liveness) | POST | auth_handler_verification_image_test.go:37; android-app `TEMBUSApiService.kt:332` |
| `VerifyKTP` (couriers/verify-ktp) | POST | swagger.json |
| `GetAuditLogs` (admin/audit-logs) | GET | admin-dashboard `AuditLogs.tsx:33` + docs/api/admin-service.openapi.json |
| `ListCouriers` (admin/couriers) | GET | admin-dashboard `Couriers.tsx:267` + docs/api/admin-service.openapi.json |

Ditambah `/uploads/`: GET dan HEAD saja (`RequireUploadMethod`, sama dengan `routeAuthMatrix` gateway).

Penegak dipasang di lapisan rute (`cmd/api/main.go` lewat `handler.RequireMethod`) karena
`auth_handler.go` sudah di atas 300 baris. `RequireMethod` menjawab 405 dengan header `Allow`.
Bukti: `cd backend/auth-service && go test ./internal/handler/ -run TestAuthRouteMethodGuardsBatch3 -count=1`
dan `go test ./... -count=1` hijau (2026-12-28).

### Masih terbuka (UNKNOWN, tidak ditebak)

Tidak ada pemanggil terverifikasi ditemukan untuk: `users/me`, `users/me/photo`, `couriers/me`,
`admin/users`, `admin/users/role`, `admin/couriers/{verify,suspend,zones}`, `auth/2fa/{setup,verify}`.
Rute ini sengaja belum diberi guard metode. Angka "24 rute terbuka" di dokumen sebelumnya belum
berkurang otomatis oleh batch 3; sepuluh rute di atas sebelumnya termasuk di dalamnya (sisa 14).
