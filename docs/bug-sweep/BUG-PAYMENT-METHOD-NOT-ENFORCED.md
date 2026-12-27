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

## Ronde ketiga — endpoint dompet internal dan `GetBalance`

Tujuh endpoint dompet internal memindahkan uang sungguhan (hold, SOS, tip) dan tidak satu pun memeriksa
`r.Method`. Test merah lebih dulu:

```
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/hold-autorefill  GET 401, want 405
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/hold-deduct      GET 401, want 405
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/hold-minimum     GET 401, want 405
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/sos-penalty      GET 401, want 405
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/sos-reward       GET 401, want 405
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/tip              GET 401, want 405
--- FAIL: TestWalletInternalMutationsRejectWrongMethod/tip-refund       GET 401, want 405
```

Status 401 (bukan 405) menunjukkan pemeriksaan kunci internal berjalan **sebelum** metode diperiksa —
dengan kata lain permintaan salah metode sudah mencapai batas autentikasi internal.

Tujuh mutasi kini dijaga POST di dalam handler, dan `GetBalance` dijaga GET. Kontrak juga mencatat
`/api/v1/wallet/balance` sebagai POST sebelumnya, karena generator hanya membaca body handler sementara
penjagaan `GetBalance` dulu hanya ada di router; kini tercatat `GET` dengan `handler-guard`.

### Batasan uji yang harus disebut

Asersi "GET lolos pada `GetBalance`" saya buang setelah test itu **panic**, bukan gagal asersi:

```
panic: runtime error: invalid memory address or nil pointer dereference
```

Penyebabnya test saya sendiri: dengan `NewWalletHandler(nil)`, jalur GET yang sah memang menyentuh
service dan panic. Menuntut "GET tidak 405" tanpa service asli tidak bisa dibuktikan, jadi yang diuji
hanya penolakan metode salah (`TestGetBalanceRejectsNonGetMethod`). Membuktikan jalur GET yang sah
butuh service palsu, dan itu belum dibuat.

Hasil regenerasi:

```
rute terbaca : 31
metode terverifikasi handler-guard : 28   (sebelumnya 20, awalnya 8)
metode unverified                  : 3    (/health, /swagger/, /webhooks/{provider})
```

Tiga sisanya adalah rute infrastruktur, bukan operasi bisnis: `/health` memakai fungsi inline,
`/swagger/` pembungkus pustaka, dan `/webhooks/{provider}` menangani verifikasi tanda tangan per
provider sehingga metodenya ditentukan di dalam handler webhook itu sendiri. Tidak ada klaim bahwa
ketiganya sudah terverifikasi.

## Yang tidak diklaim

- **Rute BNPL sudah ditutup di ronde lanjutan** (lihat bagian di bawah). Endpoint internal
  (`/api/internal/payment/*`, `/api/internal/wallet/*`) masih menerima metode apa pun dan **belum**
  diperbaiki.
- **Kontrak OpenAPI hanya menegakkan path.** Gerbang `internal/contract/openapi_contract_test.go`
  membandingkan himpunan path dua arah; metode dicatat manual. Menambah `RequireMethod` tidak membuat
  gerbang itu memeriksa metode.
- **`wallet_handler.go` kini 656 baris**, di atas ambang 650 yang dipakai untuk `order-service`. Gerbang
  repo hanya mencakup `backend/order-service` (`scripts/check-order-service-line-budget.sh:8`), jadi ini
  tidak memerahkan CI — tetapi tetap dicatat sebagai utang yang harus dirapikan.
- Kode galat 405 belum masuk dokumen kontrak; perlu regenerasi bila gerbang diperluas ke metode.

## Ronde lanjutan — BNPL dan akar masalah di generator

Rute BNPL punya cacat yang sama, dan test merah membuktikannya lebih dulu:

```
--- FAIL: TestBnplHandlersRejectWrongMethod/check-eligibility  GET diterima 400, want 405
--- FAIL: TestBnplHandlersRejectWrongMethod/create-loan        GET diterima 400, want 405
--- FAIL: TestBnplHandlersRejectWrongMethod/cancel-loan        GET diterima 400, want 405
--- FAIL: TestBnplHandlersRejectWrongMethod/disburse           GET diterima 400, want 405
--- FAIL: TestBnplHandlersRejectWrongMethod/repay-installment  GET diterima 400, want 405
--- FAIL: TestBnplHandlersRejectWrongMethod/mark-overdue       GET diterima 400, want 405
--- FAIL: TestGetLoanIsReadOnlyGet
    POST diterima pada GetLoan dengan status 400, want 405
```

Ketujuh handler BNPL kini dijaga: enam mutasi memakai POST, dan `GetLoan` memakai **GET** karena ia
murni pembacaan (`bnpl_handler.go:168-192`). Arah metode `GetLoan` diverifikasi dari tiga sumber
independen sebelum diubah: isi handler (mengambil view lalu membalas 200 tanpa mutasi), test yang sudah
ada (`bnpl_handler_test.go:66,81` memanggilnya dengan GET), dan `docs/task-evidence/PARITY-2026-005.md:221`
yang mencatatnya `GET /api/v1/bnpl/loans/{id}`.

### Akar masalahnya ada di generator, bukan di handler

`scripts/api/generate_payment_openapi.py:106-119` menyimpulkan metode dari guard di body handler:

```python
if len(not_methods) == 1 and not eq_methods:
    return [not_methods[0].lower()], "handler-guard"
...
return ["post"], "unverified"
```

Karena `GetLoan` tidak punya guard, generator menulis `post` — itulah sebabnya kontrak mencatat POST
untuk endpoint pembacaan. Menyunting JSON hasil bangkitan akan hilang pada regenerasi berikutnya, jadi
yang diperbaiki adalah sumbernya: guard di handler, **dan** pola `requireMethod(w, r, http.MethodX)`
ditambahkan ke generator (sebelumnya hanya `r.Method != http.MethodX` yang dikenali, sehingga penjagaan
lewat helper bersama akan tetap tercatat `unverified`).

Hasil regenerasi:

```
rute terbaca : 31
path unik    : 31
metode terverifikasi handler-guard : 20      (sebelumnya 8)
metode unverified                  : 11
```

Seluruh rute BNPL kini `handler-guard`, termasuk `GET /api/v1/bnpl/loans/{id}`.

Bukti: `go build` exit 0, `go vet ./...` exit 0, `go test ./...` payment-service **8 paket ok** termasuk
gerbang kontrak.

**Yang masih belum:** sebelas operasi bersumber `unverified` (endpoint internal `/api/internal/payment/*`
dan `/api/internal/wallet/*`), dan `wallet_handler.go` masih 656 baris.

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
