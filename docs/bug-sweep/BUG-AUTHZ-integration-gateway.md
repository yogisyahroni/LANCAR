# BUG-AUTHZ-integration-gateway — kunci internal gagal-TERBUKA pada rute yang memindahkan uang

Status: **FIXED** (1 akar masalah, 3 test regresi)

Ditemukan oleh sapuan AUTHZ-SWEEP (`docs/bug-sweep/AUTHZ-SWEEP.md`).

## Akar masalah

`backend/integration-gateway/cmd/api/main.go` mendefinisikan middleware kunci internal sebagai
closure di dalam `main`:

```go
authMiddleware := func(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expectedKey := os.Getenv("INTERNAL_API_KEY")
		if expectedKey != "" {              // ← bila kosong, pemeriksaan DILEWATI
			providedKey := r.Header.Get("X-Internal-Api-Key")
			if providedKey != expectedKey {
				http.Error(w, "Unauthorized internal request", http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
```

Kondisi `expectedKey != ""` membuat autentikasi **bergantung pada konfigurasi yang benar**. Bila
variabel lingkungan itu tidak ada — lupa diisi pada environment baru, terhapus saat deploy, atau
salah nama — middleware tidak memeriksa apa pun dan meneruskan seluruh permintaan.

Tidak ada pengaman lain: `INTERNAL_API_KEY` tidak divalidasi saat start, jadi `os.Getenv` yang
kosong tidak menggagalkan proses.

## Dampak

Enam belas dari dua puluh rute dibungkus middleware ini. Yang paling berbahaya:

| Rute | Akibat bila gate terbuka |
|---|---|
| `POST /api/internal/payment/disburse` | memindahkan uang ke rekening merchant — jumlahnya ditentukan pemanggil |
| `POST /api/internal/payment/invoice` | membuat tagihan atas nama platform |
| `POST /api/internal/otp/send-wa`, `/otp/send-sms` | membakar biaya OTP provider secara tak terbatas |
| `POST /api/internal/logistics/create-order` | membuat order nyata di provider logistik |

Empat rute tanpa middleware adalah dua webhook provider (diautentikasi tanda tangan provider di
`webhook_common.go`) dan dua probe (`/health`, `/ready`) — keduanya wajar.

## Perbaikan

1. Middleware diekstrak dari closure `main` ke `internal/authz/internal_auth.go`, **apa adanya
   lebih dulu**, supaya cacatnya dapat dibuktikan dengan test sebelum diperbaiki. Closure di
   dalam `main` tidak dapat diuji sama sekali — itu sebabnya cacat ini tidak pernah ketahuan.
2. Diubah menjadi **gagal-tertutup**: kunci kosong menjawab **503** (`internal authentication is
   not configured`). 503, bukan 401, karena ini salah konfigurasi server, bukan kredensial
   pemanggil — membedakannya mempercepat pengenalan insiden.
3. Perbandingan kunci memakai `subtle.ConstantTimeCompare`, sehingga panjang dan isi kunci tidak
   dapat ditebak lewat pengukuran waktu respons.

## Bukti test — gagal sebelum, lulus sesudah

`internal/authz/internal_auth_test.go`:

```text
# SEBELUM perbaikan
--- FAIL: TestEmptyConfiguredKeyMustNotOpenInternalRoutes (0.00s)
    kunci internal kosong meloloskan permintaan ke rute internal; konfigurasi yang
    hilang mengubah gateway menjadi tanpa autentikasi
--- PASS: TestWrongKeyIsRejected
--- PASS: TestCorrectKeyPassesThrough
FAIL	tembus/integration-gateway/internal/authz

# SESUDAH perbaikan
--- PASS: TestEmptyConfiguredKeyMustNotOpenInternalRoutes
--- PASS: TestWrongKeyIsRejected
--- PASS: TestCorrectKeyPassesThrough
ok  	tembus/integration-gateway/internal/authz
```

Ketiga kasus diperlukan, bukan hanya yang pertama:

- **kunci kosong** → menegakkan fail-closed (inti cacatnya);
- **kunci salah** → mencegah regresi menjadi terlalu longgar saat memperbaiki;
- **kunci benar** → mencegah perbaikan yang memutus layanan internal.

## Verifikasi

```text
go build ./...                         exit 0
go test ./... (integration-gateway)    5 paket ok, 0 FAIL
rute terbungkus middleware             16 dari 20 (4 sisanya webhook + probe, beralasan)
```

## Yang tetap terbuka, dan tidak diklaim

1. **Validasi saat start.** Kunci kosong kini menolak permintaan (503), tetapi service tetap
   mulai. Menolak start sepenuhnya akan lebih tegas; belum dilakukan karena mengubah perilaku
   orkestrasi dan berada di luar perbaikan ini.
2. **Rotasi kunci.** Kunci dibaca sekali saat start, jadi rotasi menuntut restart. Belum ada
   mekanisme rotasi dua-kunci.
3. **Topologi jaringan.** Klaim bahwa rute `/api/internal/*` tidak dapat dijangkau langsung dari
   luar bergantung pada konfigurasi compose/ingress yang **belum saya verifikasi** — UNVERIFIED.
