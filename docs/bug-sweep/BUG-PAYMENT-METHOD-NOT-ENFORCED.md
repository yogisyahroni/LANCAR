# Metode HTTP tidak ditegakkan pada endpoint dompet `payment-service`

**Status:** SELESAI di sisi kode dan test. Temuan sampingan (anggaran baris) dicatat, tidak diklaim selesai.
**Tanggal:** 2026-12-27 (UTC).
**Klasifikasi:** jalur uang, `[REVIEW:authz]`.

## Masalahnya

Rute `payment-service` didaftarkan lewat `mux.HandleFunc` (`cmd/api/main.go:189-222`), yang menerima
metode HTTP apa pun. `middleware.BaseChain` (`base_middleware.go:200-202`) hanya merangkai
CorrelationID, RequestLogger, MutationAudit, dan Recovery — **tidak ada penegakan metode**.
`MutationAuditMiddleware` memang memakai `r.Method` (`:159`), tetapi hanya untuk memutuskan apakah
audit ditulis, bukan untuk menolak permintaan.

Akibatnya `GET /api/v1/wallet/topup` masuk ke logika top-up. Dibuktikan test merah lebih dulu:

```
--- FAIL: TestWalletMutationsRejectWrongMethod/topup
    /api/v1/wallet/topup: GET diterima dengan status 400, want 405
--- FAIL: TestWalletMutationsRejectWrongMethod/deposit
    /api/v1/wallet/deposit: GET diterima dengan status 400, want 405
--- FAIL: TestWalletMutationsRejectWrongMethod/withdraw
    /api/v1/wallet/withdraw: GET diterima dengan status 401, want 405
--- FAIL: TestWalletMutationsRejectWrongMethod/refund
    /api/v1/wallet/refund: GET diterima dengan status 401, want 405
```

Status 400/401 membuktikan handler sudah membaca body dan memeriksa identitas — dengan kata lain
permintaan salah metode sudah menyentuh jalur uang sebelum ditolak.

## Perbaikannya — dua lapisan

1. **Lapisan rute:** `middleware.RequireMethod` / `RequirePost` (`internal/middleware/require_method.go`),
   dipasang pada lima rute dompet di `cmd/api/main.go`. Menjawab 405 dengan header `Allow` sebelum
   handler dipanggil, dan rute yang ditambahkan nanti tidak lolos karena penulisnya lupa.
2. **Lapisan handler:** `requireMethod` (`internal/handler/require_method.go`), dipanggil di awal
   `TopUp`, `Deposit`, `Refund`, dan `Withdraw`. Lapisan ini perlu karena handler juga dipanggil
   langsung dari test dan jalur internal, di mana mux tidak ikut campur — persis kondisi yang membuat
   test tetap merah setelah perbaikan lapisan rute saja.

Bukti hijau setelah perbaikan:

```
go build ./...                        -> exit 0
go test ./internal/handler/ -run TestWalletMutations -> ok
go vet ./...                          -> exit 0
go test ./... -count=1                -> ok di 8 paket (contract, domain, handler,
                                          middleware, provider, provider/bnpl,
                                          repository, service)
```

Kontrol negatif ikut diuji: `POST` pada `topup` **tidak** ditolak 405, sehingga penjagaan tidak
menutup metode yang benar.

## Yang tidak diklaim

- **Rute lain belum dijaga.** BNPL (`/api/v1/bnpl/*`, `/api/internal/bnpl/*`) dan endpoint internal
  (`/api/internal/payment/*`, `/api/internal/wallet/*`) masih menerima metode apa pun. Kelas celah yang
  sama berlaku di sana dan **belum** diperbaiki; ini pekerjaan berikutnya, bukan sesuatu yang selesai.
- **Kontrak OpenAPI hanya menegakkan path.** Gerbang `internal/contract/openapi_contract_test.go`
  membandingkan himpunan path dua arah; metode dicatat manual. Menambah `RequireMethod` tidak membuat
  gerbang itu memeriksa metode.
- **`wallet_handler.go` kini 656 baris**, di atas ambang 650 yang dipakai untuk `order-service`. Gerbang
  repo hanya mencakup `backend/order-service` (`scripts/check-order-service-line-budget.sh:8`), jadi ini
  tidak memerahkan CI — tetapi tetap dicatat sebagai utang yang harus dirapikan.
- Kode galat 405 belum masuk dokumen kontrak; perlu regenerasi bila gerbang diperluas ke metode.

## Tabel klaim

| Klaim | Label | Sumber |
|---|---|---|
| Rute dompet menerima metode apa pun sebelum perbaikan | VERIFIED | test merah, status 400/401 |
| `BaseChain` tidak menegakkan metode | VERIFIED | `base_middleware.go:200-202` |
| `MutationAuditMiddleware` memakai metode hanya untuk audit | VERIFIED | `base_middleware.go:156-161` |
| Penjagaan rute menjawab 405 dengan header `Allow` | VERIFIED | `internal/middleware/require_method.go` |
| Handler juga dijaga untuk pemanggil langsung | VERIFIED | `internal/handler/require_method.go` + 4 handler |
| Seluruh paket payment-service hijau | VERIFIED | `go test ./... -count=1`, 8 paket ok |
| Rute BNPL dan internal masih terbuka | VERIFIED | tidak ada `RequireMethod` pada registrasinya di `main.go:199-222` |
| Gerbang line budget hanya mencakup order-service | VERIFIED | `scripts/check-order-service-line-budget.sh:8` |
