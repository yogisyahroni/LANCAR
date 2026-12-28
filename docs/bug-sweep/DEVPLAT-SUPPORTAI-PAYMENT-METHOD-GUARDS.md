# DEVPLAT-SUPPORTAI-PAYMENT-METHOD-GUARDS — developer-platform, support-ai, payment

**Status:** SELESAI untuk celah terverifikasi. **Tanggal:** 2026-12-28. **Klasifikasi:** `[REVIEW:authz]`.

## developer-platform-service

Rute dilayani satu `Handler`; `internal/method_guard.go` (baru) memuat:

- `RequireMethod` untuk `/health` dan `/ready` (GET; pemanggil Dockerfile:18, compose:867).
- `/internal/developer/clients`: metode diperiksa lebih dulu → 405 + `Allow: POST`; kunci internal
  diperiksa sesudahnya → 401. Sebelumnya metode salah dijawab 401 ("tidak berwenang").
- `dispatchPublic` dan `handleWebhooks`: 405 kini membawa header `Allow` (dihitung dari bentuk path).

`internal/handler.go` tidak bertambah baris (baseline 602). Test:
`internal/method_guard_test.go` (baru).

## support-ai-service

`internal/handler/require_method.go` (baru) menambah header `Allow` pada 405 (sebelumnya 405 tanpa
`Allow`) dan menjaga `/health` agar GET saja (probe Dockerfile:38, compose:704).
Dipakai di `SendMessage` (POST), `GetConversation` (GET), `Health` (GET).
Test: `internal/handler/require_method_test.go` (baru) — merah dulu pada asersi `Allow`.

## payment-service

- `/webhooks/{provider}`: pemanggil nyata mengirim POST; sebelumnya `Webhook()` tidak pernah membaca
  `r.Method` (klaim "metode ditentukan di dalam handler" di dokumen lama salah). Guard dua lapis:
  `middleware.RequireMethod(POST)` di `cmd/api/main.go` + `requireMethod` di `Webhook()`.
  Test: `internal/handler/webhook_method_test.go` (baru).
- `/health`: GET saja (probe Dockerfile:62, compose:908).

## Bukti

```
cd backend/developer-platform-service && go build ./... && go test ./... -count=1  -> PASS
cd backend/support-ai-service && go build ./... && go test ./... -count=1          -> PASS
cd backend/payment-service && go build ./... && go test ./... -count=1             -> PASS
```

## Belum

Uji mutasi per service belum dijalankan ronde ini; `docs/api/payment-service.openapi.json` tetap
mencatat `/webhooks/{provider}` sebagai `unverified` — perlu penyelarasan dengan status sekarang.
