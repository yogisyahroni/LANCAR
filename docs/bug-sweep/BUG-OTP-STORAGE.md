# BUG-OTP-STORAGE — kode OTP tersimpan polos dan bisa dipakai ulang dari database

**Tingkat:** P0 (identitas — kredensial bisa dipakai ulang oleh pembaca database)
**Status:** DIPERBAIKI, menunggu pengulas
**Tanggal temuan:** 2026-12-26
**Berkas terdampak:** `backend/auth-service/internal/service/auth_service.go`,
`database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql`

---

## Yang salah

`otp_logs.code` menyimpan **kode OTP apa adanya**, dan verifikasi mencocokkannya
langsung di SQL:

```go
// postgres_repository.go:334 — sebelum perbaikan
INSERT INTO otp_logs (phone_number, code, expires_at, is_used, created_at)
VALUES ($1, $2, $3, $4, $5)   // $2 = kode enam digit

// postgres_repository.go:340
SELECT ... FROM otp_logs WHERE phone_number = $1 AND code = $2
```

Kode OTP adalah kredensial: siapa pun yang memasukkannya dapat masuk sebagai nomor
itu (atau mereset password akun itu). Menyimpannya polos berarti **kueri dukungan,
salinan cadangan, atau replika yang tertinggal** cukup untuk mengambil kode yang
masih di dalam jendela lima menitnya dan memakainya.

Repo ini sudah punya jawabannya — `HashOTPCode`/`VerifyOTPCode`
(`internal/service/otp_utils.go:54-70`, HMAC-SHA256 dengan `OTP_HASH_PEPPER`) — tetapi
hanya dipakai jalur Google (`google_auth_service.go:623,839`), bukan jalur customer
maupun reset password.

## Bukti bahwa ini nyata, bukan bacaan kode

Test baru gagal lebih dulu, dengan pesan yang menyebut nilai aslinya:

```
--- FAIL: TestRequestOTPStoresAHashNotTheCode
    otp_logs.code holds the plaintext code "731007"; a database reader can reuse
    a live OTP
```

## Perbaikan

Dua jalur penyimpanan dan dua jalur verifikasi diubah bersamaan. Kalau hanya salah
satunya diubah, semua OTP berhenti berlaku — kegagalan yang lebih buruk daripada
kebocorannya.

| Jalur | Berkas | Perubahan |
|---|---|---|
| Simpan OTP login | `auth_service.go` (`RequestOTP`) | menyimpan `HashOTPCode(code)` |
| Simpan OTP reset | `auth_service.go` (`RequestCustomerPasswordReset`) | menyimpan hash; email tetap membawa kode |
| Verifikasi login | `auth_service.go` (`VerifyOTP`) | mencari dengan hash |
| Verifikasi reset | `auth_service.go` (`ConfirmCustomerPasswordReset`) | mencari dengan hash |

Hash-nya **deterministik** (HMAC dengan pepper), jadi kueri `(phone_number, code)`
yang sudah ada tetap bekerja: sekarang ia membandingkan hash. Tanda tangan
`domain.AuthRepository` tidak berubah, sehingga fake di test dan pemanggil lain tidak
perlu disentuh.

## Migrasi

`database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql`

`otp_logs.code` semula `VARCHAR(10)` (`database/migrations/00004_add_auth_tables.sql:2-9`).
Digest hex 64 karakter akan ditolak Postgres dengan `22001`, sehingga tanpa migrasi
ini **setiap insert OTP gagal** di database yang dibangun dari migrasi — login dan
reset password mati total. Kolom dilebarkan ke `VARCHAR(64)`.

Baris lama sengaja tidak disentuh: enam digit tidak dapat diubah menjadi hash (kodenya
tidak tersimpan di mana pun), dan setiap OTP kedaluwarsa dalam lima menit sehingga
baris lama berhenti cocok dengan sendirinya. Blok `Down` **tidak** memangkas kolom
karena itu akan memotong hash yang masih hidup; presedennya ada di repo
(`20260708000004_platform_cost_configs.sql` juga tidak punya pernyataan `Down`).

## Bukti yang dijalankan

```
go build ./...                      -> exit 0
go test ./internal/service/ -run TestRequestOTP -v
  --- PASS: TestRequestOTPDeliversTheCodeItStored
  --- PASS: TestRequestOTPFailsWhenDeliveryFails
  --- PASS: TestRequestOTPStoresAHashNotTheCode
go test ./...   (auth-service)      -> seluruh paket ok
```

Satu asersi test pengiriman disesuaikan: ia membandingkan kode terkirim dengan nilai
tersimpan, yang kini berupa hash, jadi ia membandingkan hash. Sifat yang diuji tidak
berubah — yang diterima pengguna harus nilai yang akan diterima verifikasi — dan tidak
ada asersi yang dilonggarkan.

## Yang belum diuji (`NOT_RUN`)

- Migrasi belum diterapkan ke database sungguhan di sesi ini; yang ada hanya berkasnya.
- Belum ada test HTTP end-to-end yang membuktikan kode terkirim lolos verifikasi
  terhadap Postgres.
- Perilaku provider sungguhan (Zenziva) tetap `NOT_RUN` — butuh kunci milik pemilik.
