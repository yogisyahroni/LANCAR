# ORDER-METHOD-GUARDS — penegakan metode HTTP di order-service

**Status:** SELESAI untuk 14 rute terverifikasi; rute tanpa pemanggil terverifikasi dibiarkan (UNKNOWN).
**Tanggal:** 2026-12-28. **Service:** `backend/order-service`. **Klasifikasi:** `[REVIEW:authz]` (permukaan rute).

## Masalah

Rute order-service didaftarkan dengan `a.mux.HandleFunc("/path", ...)` tanpa pola ber-metode, dan
`BaseChain` tidak memeriksa `r.Method` (hanya CORS, header keamanan, correlation id, logger, recovery).
Metode salah karena itu masuk ke badan handler dan berhenti di validasi/identitas (400/401), bukan 405.

## Perbaikan

- `internal/middleware/require_method.go` (baru): `RequireMethod(method, next)` menolak metode lain
  dengan 405 + header `Allow` sebelum handler dipanggil (pola sama dengan payment-service).
- Dipasang di lapisan rute (bukan per-handler) supaya rute baru tidak lolos hanya karena penulis lupa.
- 14 rute dijaga, metode dari pemanggil nyata (daftar di `cmd/api/route_method_guard_test.go`):

  GET `/api/v1/admin/communications/delivery-health`, `/api/v1/customer/nearby-couriers`,
  `/api/v1/customer/tambal-ban/home`, `/api/v1/customer/couriers/`, `/api/v1/customer/tambal-ban/search`,
  `/api/v1/admin/incidents/{id}/benefits`, `/api/v1/orders/poll`;
  PUT `/api/v1/courier/radius`;
  POST `/api/v1/courier/service-report/tambal-ban`, `/api/v1/courier/service-report/towing`,
  `/api/v1/admin/incidents/benefits/{id}/disburse`, `/api/v1/admin/incidents/benefits/{id}/receive`,
  `/api/v1/internal/communications/events`, `/api/v1/orders/{id}/chats/report`.

- `cmd/api/route_method_guard_test.go` (baru): memeriksa pemasangan guard di sumber pendaftaran rute
  (`phase_routes_*.go`), karena router berada di package main dan membangun app penuh butuh DB/Redis.
- `internal/middleware/require_method_test.go` (baru): perilaku 405 + `Allow` + handler tidak dijalankan.

## Bukti

```
cd backend/order-service && go build ./... && go test ./... -count=1   -> PASS (2026-12-28)
```

## Belum

Rute yang tidak punya pemanggil terverifikasi tidak diberi guard (metode tidak boleh ditebak).
Audit ulang daftar rute untuk memastikan tidak ada rute lain tanpa guard adalah pekerjaan lanjutan.
