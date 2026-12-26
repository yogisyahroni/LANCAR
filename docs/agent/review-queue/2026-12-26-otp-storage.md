# REVIEW — kode OTP tidak lagi tersimpan polos

**Tag:** `[REVIEW:pii]`
**Tanggal:** 2026-12-26
**Pemicu:** perubahan pada penyimpanan kredensial identitas + migrasi kolom (§14.10).

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `internal/service/auth_service.go` | dua jalur simpan menyimpan `HashOTPCode`; dua jalur verifikasi mencari dengan hash |
| `database/migrations/20261226000001_otp_logs_code_holds_hashed_digest.sql` | `otp_logs.code` `VARCHAR(10)` → `VARCHAR(64)` |
| `internal/service/auth_service_otp_storage_test.go` | test baru (merah lebih dulu) |
| `internal/service/auth_service_otp_delivery_test.go` | satu asersi membandingkan hash, bukan kode |

## Mengapa ini P0

`otp_logs.code` menyimpan kode enam digit apa adanya dan verifikasi mencocokkannya di
SQL (`postgres_repository.go:334,340`). Kode OTP adalah kredensial masuk; siapa pun
yang bisa membaca tabel itu — kueri dukungan, cadangan, replika tertinggal — dapat
memakai kode yang masih berlaku. `HashOTPCode` sudah ada di repo tetapi hanya dipakai
jalur Google.

## Yang perlu diperiksa pengulas

1. **Keserempakan kedua sisi.** Menyimpan hash tanpa mengubah verifikasi akan
   mematikan login dan reset password sepenuhnya. Keempat jalur diubah dalam satu
   commit. Mohon pastikan tidak ada jalur kelima yang membandingkan `otp_logs.code`
   langsung — pencarian saya hanya menemukan `postgres_repository.go:334,340` dan satu
   `UPDATE is_used`.
2. **Baris lama.** Enam digit yang sudah tersimpan tidak dapat diubah menjadi hash,
   jadi baris itu berhenti cocok seketika. Karena OTP berumur lima menit, dampaknya
   hanya pada pengguna yang sedang menunggu kode tepat saat deploy. Kalau pemilik ingin
   nol dampak, alternatifnya adalah periode transisi dua kolom — sengaja tidak dipilih
   karena goal melarang struktur paralel.
3. **Migrasi dan rollback.** `Down` sengaja tidak memangkas kolom: memangkas akan
   memotong hash yang masih hidup dan mematikan OTP yang sedang berjalan. Rollback
   harus membersihkan `otp_logs` secara sadar lebih dulu.
4. **Pepper.** Hash bergantung pada `OTP_HASH_PEPPER`. Di produksi nilainya wajib ada
   (`otpPepper` menolak kosong bila `ENVIRONMENT=production`); bila pepper berubah,
   semua OTP yang tertunda berhenti berlaku. Itu perilaku yang diinginkan, tetapi perlu
   diketahui saat rotasi rahasia.

## Bukti yang dijalankan

```
sebelum: --- FAIL: TestRequestOTPStoresAHashNotTheCode
         otp_logs.code holds the plaintext code "731007"
sesudah: go build ./...  -> exit 0
         go test ./...   -> seluruh paket auth-service ok
```

## Tidak diuji (NOT_RUN)

Migrasi belum dijalankan terhadap database sungguhan; belum ada test HTTP end-to-end
yang membuktikan kode terkirim lolos verifikasi terhadap Postgres.
