# REVIEW — alur pulih-PIN customer web (A1–A3)

**Tag:** `[REVIEW:authz]`
**Tanggal:** 2026-12-26
**Pemicu:** perubahan menyentuh alur identitas (pemulihan kredensial PIN).

## Apa yang berubah

`frontend/src/app/(auth)/forgot-pin/page.tsx` sebelumnya memanggil tiga path yang **tidak
didaftarkan service mana pun**:

- `/auth/web/send-otp`
- `/auth/web/verify-otp`
- `/auth/web/reset-pin`

Bukti bahwa ketiganya mati: `api-gateway` me-rewrite `/api/v1/auth/web/*` → `/auth/web/*` ke
**admin-service** (`backend/api-gateway/src/index.ts:883-896`), dan `admin-service` hanya
mendaftarkan `/auth/web/login` (`backend/admin-service/src/routes/auth.routes.ts:15`). Seluruh
`/api/v1/auth` juga diteruskan ke auth-service (`index.ts:947`), jadi prefiks bukan penyebabnya.

## Perbaikan

Berkas baru `frontend/src/lib/customerPinRecovery.ts` memakai primitif yang **sudah terdaftar**:

| Kebutuhan | Endpoint | Registrasi |
|---|---|---|
| Kirim OTP | `/api/v1/auth/customer/otp/send` | `backend/auth-service/cmd/api/main.go:422` |
| Verifikasi OTP | `/api/v1/auth/customer/otp/verify` | `backend/auth-service/cmd/api/main.go:425` |
| Tukar sesi web | `/auth/web/session/exchange` | `frontend/src/lib/customerSession.ts:35` |
| Tulis PIN | `/api/v1/auth/pin/set` | `backend/auth-service/cmd/api/main.go:448` (`middleware.AuthChain`) |

**Tidak ada endpoint baru, tidak ada perubahan backend, tidak ada perubahan gateway.** Menambah
`/auth/web/reset-pin` akan menjadi fitur baru (dilarang di luar FASE 4) dan menduplikasi alur yang
sudah ada.

## Yang perlu diperiksa pengulas

1. **Urutan sesi.** `verifyPinRecoveryOtp` menukar `access_token` hasil verifikasi OTP menjadi sesi
   web **sebelum** `/auth/pin/set` dipanggil, karena endpoint itu dijaga `AuthChain`
   (`auth_handler.go:456-461` menolak tanpa `userID` di konteks). Periksa bahwa urutan ini memang
   yang diinginkan untuk pemulihan kredensial.
2. **Rate limit.** OTP memakai limiter yang sudah ada; modul ini tidak menambahkan limiter sendiri.
   Batas percobaan pemulihan PIN karena itu mengikuti kebijakan OTP yang berlaku.
3. **Pesan galat.** `describePinRecoveryError` memetakan 401/409/429 ke pesan tanpa membocorkan
   apakah nomor terdaftar. Periksa apakah redaksi itu sesuai kebijakan dukungan.

## Bukti yang dijalankan

```
npx vitest run src/lib/customerPinRecovery.test.ts src/lib/customerPinRecovery.guard.test.ts
  Test Files  2 passed (2)   Tests  8 passed (8)
npx vitest run                     (seluruh frontend)
  Test Files  32 passed (32)  Tests  113 passed (113)
npx tsc --noEmit                   exit 0
npx eslint <4 berkas tersentuh>    exit 0
```

Guard `customerPinRecovery.guard.test.ts` **gagal lebih dulu** sebelum perbaikan
(`Tests 3 failed`) — merah karena path mati masih dipanggil dan modul belum ada, bukan galat build.

## Belum diuji (NOT_RUN)

Perilaku terhadap provider OTP sungguhan (Zenziva) dan browser asli: butuh kredensial provider dan
server berjalan.
