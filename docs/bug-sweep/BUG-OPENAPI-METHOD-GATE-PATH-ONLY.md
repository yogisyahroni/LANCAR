# Gerbang kontrak `payment-service` hanya mengunci path, bukan metode

**Status:** SELESAI — gerbang metode ditambahkan dan diuji mutasi.
**Tanggal:** 2026-12-27 (UTC).
**Klasifikasi:** jalur uang, kontrak API, `[REVIEW:authz]`.

## Masalahnya

`backend/payment-service/internal/contract/openapi_contract_test.go` membandingkan **himpunan path** dua arah
antara registrasi rute dan `docs/api/payment-service.openapi.json`. Itu sudah benar dan berguna, tetapi
metode tidak ditegakkan di sana. Akibatnya penanda `x-method-source: handler-guard` di kontrak bisa
menyimpang dari kode tanpa membuat CI merah — metode kontrak hanya **dipercaya**, tidak dibuktikan.

Kelas kesalahan ini bukan hipotetis: ronde sebelumnya menemukan `/api/v1/bnpl/loans/{id}` tercatat POST
padahal `GetLoan` murni pembacaan, dan `/api/v1/wallet/balance` juga tercatat POST sebelum guard-nya
dipindah ke handler. Keduanya lolos gerbang path.

## Perbaikannya

`backend/payment-service/internal/contract/openapi_method_guard_test.go`:

1. Membaca kontrak, mengambil setiap operasi berpenanda `handler-guard`.
2. Mengambil nama handler dari `description` (format yang sudah dipakai generator: ``Handler: `GetLoan` ``).
3. Mengumpulkan guard nyata di body handler itu — `r.Method != http.MethodX`, `r.Method == http.MethodX`,
   dan `requireMethod(w, r, http.MethodX)`.
4. Gagal bila metode yang tercatat tidak ada di antara guard itu.

Operasi `unverified` sengaja **tidak** diklaim; jumlahnya dicetak supaya tidak diam-diam bertambah:

```
openapi_method_guard_test.go:180: handler-guard operations verified against source: 28; unverified (not claimed): 3
--- PASS: TestHandlerGuardClaimsMatchHandlerSource (0.00s)
ok  	tembus/payment-service/internal/contract	0.537s
```

Tiga sisanya adalah `/health`, `/swagger/`, dan `/webhooks/{provider}` — rute infrastruktur, bukan operasi
bisnis.

## Uji mutasi (AGENTS.md §15.8)

Satu metode di kontrak dibalik (`bnpl/loans/{id}` dari GET menjadi POST) tanpa mengubah handler:

```
--- FAIL: TestHandlerGuardClaimsMatchHandlerSource/post_/api/v1/bnpl/loans/{id}
    openapi_method_guard_test.go:172: spec records method "post" for /api/v1/bnpl/loans/{id}
    but GetLoan guards [helper:Get]
```

Setelah kontrak dipulihkan, paket kontrak kembali `ok`. Jadi gerbang ini menolak penyimpangan nyata,
bukan hanya lulus pada keadaan sekarang.

## Dua kesalahan saya sendiri dalam proses ini, dan cara saya menutupnya

1. **Jalur berkas salah satu tingkat** — test gagal membaca kontrak (`The system cannot find the path
   specified`). Diperbaiki dengan menyejajarkan ke `openapi_contract_test.go`: naik empat tingkat dari
   direktori test, bukan menurunkan `root`.
2. **Perbandingan metode salah huruf besar/kecil** — kontrak menulis `post`, regex Go menangkap `Post`,
   sehingga 28 operasi tampak "tidak cocok" padahal cocok. Diperbaiki dengan perbandingan tanpa beda
   huruf. Kedua kegagalan itu milik test saya, bukan milik kode produksi.

## Yang tidak diklaim

- Gerbang ini memverifikasi **keberadaan** guard untuk metode tercatat, bukan bahwa perilaku 405 benar di
  runtime — itu dibuktikan test handler terpisah (`wallet_method_test.go`, `bnpl_method_test.go`,
  `wallet_internal_method_test.go`).
- Tiga operasi `unverified` tetap tidak terverifikasi.
- `wallet_handler.go` masih 656 baris; gerbang line budget repo hanya mencakup `backend/order-service`.

## Tabel klaim

| Klaim | Label | Sumber |
|---|---|---|
| Gerbang path tidak memeriksa metode | VERIFIED | `openapi_contract_test.go:25-30` menyatakan cakupannya path saja |
| Gerbang metode baru hijau pada kontrak sekarang | VERIFIED | perintah `go test -run TestHandlerGuardClaimsMatchHandlerSource`, kutipan di atas |
| Gerbang gagal saat metode kontrak dibalik | VERIFIED | kutipan asersi mutan di atas |
| 28 operasi terverifikasi, 3 tidak diklaim | VERIFIED | keluaran `t.Logf` pada run yang sama |
| Paket kontrak hijau setelah pemulihan | VERIFIED | `go test ./internal/contract/` → `ok` |
