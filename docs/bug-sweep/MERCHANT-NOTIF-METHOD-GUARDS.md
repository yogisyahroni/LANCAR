# MERCHANT-NOTIF-METHOD-GUARDS — merchant-service dan notification-service

**Status:** SELESAI untuk rute terverifikasi di kedua service; rute tanpa pemanggil terverifikasi = UNKNOWN.
**Tanggal:** 2026-12-28. **Klasifikasi:** `[REVIEW:authz]`.

## merchant-service

`internal/handler/method_guard.go` (baru): `AllowMethod(method, next)` → 405 + `Allow` + JSON error,
handler tidak dijalankan; `HealthOK` badan `/health`.

Dipasang di `cmd/api/main.go` (9 rute, metode dari pemanggil nyata — daftar di
`cmd/api/method_guard_contract_test.go`):

| Rute | Metode | Sumber |
|---|---|---|
| merchant/food-docs | PUT | android-app-merchant `TEMBUSApiService.kt:155` |
| operating-hours/closures | POST | `TEMBUSApiService.kt:101` |
| operating-hours/closures/{id} | DELETE | `TEMBUSApiService.kt:106` |
| menu/upload | POST | `TEMBUSApiService.kt:169` + merchant-web `MenuEditor.tsx:113` |
| merchant/upload | POST | `TEMBUSApiService.kt:176` |
| menu/{id}/inventory | PUT | `TEMBUSApiService.kt:212` |
| ads/performance | GET | `TEMBUSApiService.kt:405` |
| staff/accept | POST | `TEMBUSApiService.kt:443` |
| /health | GET | Dockerfile HEALTHCHECK |

UNKNOWN (tanpa pemanggil, sengaja tidak dijaga): `operating-state/{id}/override`,
`menu-categories/{id}`, `menu/{id}/moderation`, `device-sessions/{id}/{sessionId}`.

CancelOrder/GetOrderCounts sebelumnya sudah diperbaiki (`BUG-MERCHANT-ORDER-METHOD-NOT-ENFORCED.md`).

## notification-service

`internal/api/handler.go`: helper `requireMethod(w, r, method)` mengembalikan 405 + `Allow`
(RFC 9110 §15.5.6) dan dipakai di `EnqueueNotification` (POST), `ListNotifications` (GET),
`MarkNotificationRead` (POST), dan `/health` (GET; pemanggil = probe compose).
`internal/api/method_guard_test.go` (baru) mengunci perilakunya.

## Bukti

```
cd backend/merchant-service && go build ./... && go test ./... -count=1      -> PASS
cd backend/notification-service && go build ./... && go test ./... -count=1  -> PASS
```

## Belum

Uji mutasi per service dan audit rute lain tanpa pemanggil (UNKNOWN) — belum dijalankan ronde ini.
