# BUG-APPLE-JWKS-TEST-FLAKY — fixtur JWKS menghasilkan kunci cacat 1 dari 125 run

Status: **FIXED** (fixtur diperbaiki, diuji deterministik 200 run).
Ditemukan: 2026-12-27, saat `Coverage Gate` merah pada SHA `73077a74`.

## Gejala

`Coverage Gate` gagal pada commit yang tidak menyentuh paket terkait:

```
##[error]go test backend/auth-service FAILED (exit 1)
  FAIL TestAppleTokenVerifierAcceptsValidES256Token
  --- FAIL: TestAppleTokenVerifierAcceptsValidES256Token (0.00s)
  FAIL\ttembus/auth-service/internal/service\t1.275s
```

Di mesin lokal test yang sama hijau 20/20, termasuk setelah guard metode di
`internal/handler` ditambahkan — paket yang sama sekali berbeda.

## Akar masalah (terukur, bukan dugaan)

Fixtur JWKS mengencode koordinat kunci dengan `big.Int.Bytes()`, yang membuang
byte nol di depan:

```go
"x": base64.RawURLEncoding.EncodeToString(key.X.Bytes())   // apple_verifier_test.go:32-33, 75-76
```

`ecdsa.ParseUncompressedPublicKey` menuntut titik SEC 1 tepat 65 byte
(`0x04 || X || Y`), sedangkan koordinat P-256 yang lebih pendek dari 32 byte
membuat titiknya menjadi 64 byte dan ditolak
(`internal/service/apple_verifier.go:183`).

Frekuensi diukur, bukan dikira-kira — 50.000 kunci P-256 acak:

```
P-256 keys with a coordinate shorter than 32 bytes: 399/50000 => 0.7980% (1 in 125)
example short key: len(x)=31 len(y)=32 uncompressed=64 bytes (P-256 requires exactly 65)
```

Jadi suite ini gagal secara acak sekitar **1 dari 125 run**. Itulah sebabnya ia
lolos berkali-kali di lokal lalu jatuh di CI.

## Kenapa ini berbahaya, bukan sekadar "flaky"

Pesan galatnya **menyesatkan**. Verifier melaporkan:

```
token is unverifiable: error while executing keyfunc: apple token: unknown key ID
```

"unknown key ID" membaca seperti masalah JWKS/provider atau kid yang salah,
padahal kuncinya sah dan hanya kehilangan satu byte padding. Orang yang melihat
CI merah akan mencurigai kode verifikasi, bukan fixtur test.

## Perbaikan

1. Helper `jwkCoordinate` mem-pad koordinat menjadi tepat 32 byte (format JWK
   P-256), dipakai **semua** fixtur (empat tempat, bukan hanya yang gagal).
2. Test baru `TestAppleTokenVerifierAcceptsShortCoordinateKey` **memaksa**
   kasus koordinat pendek alih-alih menunggu kejadian acak, jadi cacatnya tidak
   lagi bergantung keberuntungan.

Tidak ada kode produksi yang diubah: pencarian `\.X\.Bytes\(\)|\.Y\.Bytes\(\)`
menemukan empat tempat, **semuanya** di berkas test.

## Bukti yang dijalankan

Merah lebih dulu — helper padding dimatikan sementara:

```
--- FAIL: TestAppleTokenVerifierAcceptsShortCoordinateKey
    kunci dengan koordinat pendek harus diterima, dapat
    apple token: signature or claims invalid: token is unverifiable:
    error while executing keyfunc: apple token: unknown key ID
    (len x=31, y=32 sebelum padding)
```

Sesudah perbaikan:

```
go test ./internal/service/ -run 'TestAppleTokenVerifier' -count=200   -> ok  1.346s
go vet ./...                                                          -> exit 0
go test ./... -count=1                                                -> 6 paket ok
```

## Catatan untuk pemeriksa

Kalau `Coverage Gate` merah lagi pada `auth-service` dengan pesan `unknown key ID`
atau `TestAppleTokenVerifier...`, periksa lebih dulu apakah fixtur baru
mengencode koordinat tanpa `jwkCoordinate`. Jangan langsung mencurigai
`apple_verifier.go`.
