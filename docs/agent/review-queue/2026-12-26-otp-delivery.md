# REVIEW — pengiriman OTP customer kini benar-benar terjadi

**Tag:** `[REVIEW:pii]`
**Tanggal:** 2026-12-26
**Pemicu:** perubahan pada jalur identitas yang menyentuh nomor telepon dan kode OTP (§14.10).

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `internal/service/auth_service.go` | field `otpProvider`, `SetOTPProvider`, dan pengiriman setelah `SaveOTP` di `RequestOTP` |
| `cmd/api/main.go` | penyuntikan provider ke `AuthService` pada kedua cabang (`:349`, `:357`) |
| `internal/service/auth_service_otp_delivery_test.go` | 2 test regresi |

## Mengapa ini P0

`RequestOTP` menyimpan kode lalu selesai tanpa memanggil provider apa pun.
`AuthService` bahkan tidak punya field provider. Rute yang memakainya dipanggil oleh
login/daftar customer web, login/daftar merchant web, dan Android customer — semuanya
berakhir di layar yang meminta kode yang tidak pernah dikirim.

## Yang perlu diperiksa pengulas

1. **Saluran dan tujuan.** Pengiriman memakai `OTPChannelSMS` dengan
   `OTPPurposeRegistrationPhone`. `RequestOTP` melayani login maupun pendaftaran,
   jadi label purpose itu tidak sepenuhnya akurat untuk login. Bila pemilik ingin
   purpose terpisah, `RequestOTP` perlu menerima parameter atau memakai purpose netral.
   Tidak saya ubah karena itu mengubah kontrak handler.
2. **Kunci idempotensi.** Diturunkan dari `hashSensitiveIdentifier(phone + "|" + code)`.
   Retry dengan kode sama tidak mengirim SMS kedua; dua permintaan yang wajar (kode
   baru) tetap terkirim. Periksa apakah provider di balik integration-gateway
   menghormati kunci ini atau mengabaikannya.
3. **Perilaku baru saat provider tidak ada.** `RequestOTP` kini mengembalikan galat
   "OTP delivery is not configured" alih-alih sukses diam-diam. Setiap lingkungan
   yang memanggil `NewAuthService` tanpa `SetOTPProvider` akan menolak permintaan OTP.
   Di repo ini hanya `cmd/api/main.go` yang membangunnya dan sudah disuntik, tetapi
   harness test atau skrip lain di luar repo bisa terdampak.
4. **PII di log.** Kode OTP tidak pernah dicetak pada jalur ini (hanya
   `recipient_hash` dan `expires_in_seconds`). `DryRunOTPProvider` tetap mencetak
   kode ke stdout, dan itulah alasan ia tidak dijadikan default di dalam service.

## Bukti yang dijalankan

```
go test ./internal/service/ -run 'TestRequestOTP(DeliversTheCodeItStored|FailsWhenDeliveryFails)' -v  -> 2/2 PASS
go build ./...   -> exit 0
go test ./...    -> seluruh paket auth-service ok
```

Sebelum perbaikan kedua test gagal dengan pesan "SendOTP was called 0 times" dan
"returned nil although the OTP provider failed".

## Tidak diuji (NOT_RUN)

Pengiriman nyata ke nomor asli lewat Zenziva/integration-gateway: butuh kunci
provider milik pemilik. Test memakai provider palsu, jadi ia membuktikan wiring,
bukan perilaku provider.
