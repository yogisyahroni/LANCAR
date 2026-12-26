# BUG-OTP-DELIVERY — kode OTP disimpan, pengguna tidak pernah menerimanya

**Tingkat:** P0 (identitas — login dan pendaftaran tidak bisa diselesaikan)
**Status:** DIPERBAIKI untuk pengiriman; penyimpanan polos BELUM ditutup (lihat akhir)
**Tanggal temuan:** 2026-12-26
**Berkas terdampak:** `backend/auth-service/internal/service/auth_service.go`, `backend/auth-service/cmd/api/main.go`

---

## Yang salah

`AuthService.RequestOTP` membangkitkan kode, menyimpannya, lalu **berhenti**.

```go
// auth_service.go:150-175, sebelum perbaikan
code, err := generateOTP(6)
otp := &domain.OTPLog{PhoneNumber: phoneNumber, Code: code, ExpiresAt: ...}
if err := s.authRepo.SaveOTP(ctx, otp); err != nil { ... }
fmt.Printf(`{"event":"customer_otp_issued",...}`)   // lalu selesai
return nil
```

Tidak ada satu pun panggilan provider OTP di seluruh `auth-service` untuk jalur ini.
`ZenzivaOTPProvider` memang ada dan berfungsi, tetapi disuntikkan hanya ke
`googleAuthSvc` dan `appleAuthSvc` (`cmd/api/main.go:348-349`), bukan ke `AuthService`
— yang bahkan tidak punya field provider (`auth_service.go:30-43` sebelum perbaikan).

Middleware di rute itu juga tidak mengirim apa pun: `OTPSendChain` hanya memasang
rate limit (`baseChainWithRateLimit(h, LimitOTPSend(...))`).

## Mengapa ini bukan rute mati

Rute `/api/v1/auth/otp/send` (`cmd/api/main.go:375-376`) dipanggil oleh:

| Klien | Bukti |
|---|---|
| Login customer web | `frontend/src/app/(auth)/login/page.tsx:131` |
| Pendaftaran customer web | `frontend/src/app/(auth)/daftar/page.tsx:250` |
| Login merchant web | `merchant-web/src/pages/Login.tsx:155` |
| Pendaftaran merchant web | `merchant-web/src/pages/Register.tsx:262` |
| Android customer | `android-app-customer/.../TEMBUSApiService.kt:93` |

Alur yang benar sudah ada, tetapi hanya untuk jalur lain:
`/api/v1/auth/customer/otp/send` → `GoogleAuthService.SendCustomerOTP`
(`main.go:422-423`) yang memakai provider dan menghash kode
(`google_auth_service.go:623`). Jadi repo ini punya dua jalur OTP, dan jalur yang
dipakai layar login tidak pernah mengirim.

## Perbaikan

1. `auth_service.go` — field `otpProvider domain.OTPProvider` dan
   `SetOTPProvider`, meniru pola `GoogleAuthService.SetOTPProvider`.
2. `RequestOTP` mengirim kode **setelah** `SaveOTP`:
   - kode yang dikirim adalah kode yang tersimpan, bukan hasil generate kedua;
   - `IdempotencyKey` diturunkan dari nomor + kode, sehingga retry tidak
     mengirim SMS kedua untuk kode yang sama;
   - provider yang belum disuntik dianggap galat konfigurasi, bukan diam-diam
     "terkirim";
   - kegagalan provider dikembalikan sebagai galat, bukan `nil`.
3. `cmd/api/main.go` — `svc.SetOTPProvider(zenvProvider)` pada cabang Zenziva, dan
   `svc.SetOTPProvider(service.NewDryRunOTPProvider())` eksplisit pada cabang lain.

`DryRunOTPProvider` **tidak** dijadikan default di dalam `AuthService` dengan
sengaja: `SendOTP`-nya mencetak kode ke stdout (`otp_utils.go:121-126`), jadi
default tersembunyi akan mengubah bug pengiriman menjadi kebocoran kredensial di
lingkungan mana pun yang lupa memanggil setter.

## Bukti

**Test gagal lebih dulu** (`auth_service_otp_delivery_test.go`, sebelum perbaikan):

```
--- FAIL: TestRequestOTPDeliversTheCodeItStored
    SendOTP was called 0 times, want 1 — the code is generated but never delivered
--- FAIL: TestRequestOTPFailsWhenDeliveryFails
    RequestOTP returned nil although the OTP provider failed; the user was told a code was sent
```

**Setelah perbaikan:**

```
go test ./internal/service/ -run 'TestRequestOTP(DeliversTheCodeItStored|FailsWhenDeliveryFails)' -v  -> 2/2 PASS
go build ./...        -> exit 0
go test ./...         -> domain, handler, middleware, observability, repository, service semua ok
```

## Yang BELUM ditutup, dan tidak diklaim selesai

1. **Kode OTP masih tersimpan polos.** `SaveOTP` menulis `otp.Code` apa adanya
   (`postgres_repository.go:334`) dan verifikasi mencocokkan `code = $2` di SQL
   (`:340`), dengan kolom `code VARCHAR(10)` (`database/migrations/00004_add_auth_tables.sql:2-9`).
   `HashOTPCode`/`VerifyOTPCode` (`otp_utils.go:54-70`) sudah ada tetapi hanya
   dipakai jalur Google. Siapa pun yang bisa membaca tabel `otp_logs` dapat
   memakai OTP yang masih berlaku. Ini pekerjaan terpisah karena menuntut migrasi
   kolom dan penanganan baris lama.
2. **Belum diuji terhadap provider sungguhan.** Test memakai provider palsu.
   Perilaku Zenziva (dan integration-gateway di baliknya) terhadap nomor asli
   adalah `NOT_RUN` — butuh kunci provider milik pemilik.
3. **Belum ada test end-to-end** yang membuktikan kode yang dikirim benar-benar
   diterima dan diterima verifikasi lewat HTTP.
