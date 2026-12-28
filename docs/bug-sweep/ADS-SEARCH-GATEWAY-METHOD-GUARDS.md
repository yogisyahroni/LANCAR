# Penjagaan metode HTTP — WP-10 (ads-service, search-service, integration-gateway)

**Tanggal:** 2026-12-27 (UTC).
**Klasifikasi:** `[REVIEW:authz]` untuk rute admin/internal; tidak ada perubahan skema atau uang.
**Status:** SELESAI di sisi kode dan test untuk rute yang pemanggilnya terverifikasi.

## Masalahnya

Ketiga service mendaftarkan rute lewat `http.ServeMux` (`HandleFunc` / `Handle`), yang menerima
metode HTTP apa pun. Rute yang tidak punya pemeriksaan `r.Method` (baik di mux maupun handler)
meneruskan permintaan salah metode sampai ke validasi, autentikasi, bahkan repository.

Pola perbaikan mengikuti `backend/payment-service/internal/middleware/require_method.go`:
guard kecil di paket `internal/middleware`, dipasang saat registrasi rute, menjawab `405` dengan
header `Allow` sebelum handler disentuh.

## Ringkasan per service

| Service | Rute diperiksa | Ditutup | UNKNOWN (tanpa pemanggil, tidak dijaga) | Infrastruktur |
|---|---:|---:|---:|---:|
| ads-service | 19 | 3 | 0 | 2 (`/health`, `/ready`) |
| search-service | 11 | 5 | 2 (`/api/v1/search/history`, `/internal/v1/search/index-events`) | 2 (`/health`, `/ready`) |
| integration-gateway | 20 | 4 | 1 (`/api/internal/maps/providers`) | 2 (`/health`, `/ready`) |

Rute yang sudah menolak metode di handler/main sebelumnya tidak dihitung sebagai "menerima metode
apa pun" dan tidak diubah (kecuali `synonyms`/`merchandising` yang kini juga dijaga di lapisan rute
agar `Allow` dan penolakan `PUT`/`DELETE` konsisten).

## ads-service

Inventaris: `backend/ads-service/cmd/api/main.go:70-187` (dipindah ke `cmd/api/routes.go`).

Rute ditutup:

| Rute | Metode | Sumber pemanggil |
|---|---|---|
| `/api/v1/ads/placements/{placement}` | `GET` | `android-app-customer/.../TEMBUSApiService.kt:640` (`@GET`), juga `internal/auth/gateway_test.go:17` |
| `/api/v1/admin/ads/inventory` | `GET` | `admin-dashboard/src/pages/ads/CommerceAds.tsx:33` (`api.get`) |
| `/api/v1/admin/ads/audit` | `GET` | `admin-dashboard/src/pages/ads/CommerceAds.tsx:34` (`api.get`) |

UNKNOWN: tidak ada pada rute bisnis. `/health` dan `/ready` adalah probe infrastruktur.

Bukti merah sebelum guard (test `cmd/api/routes_method_test.go`):

```
--- FAIL: TestGuardedRoutesRejectWrongMethod/placements  POST ...: status = 200, want 405
--- FAIL: TestGuardedRoutesRejectWrongMethod/inventory   POST ...: status = 401, want 405
--- FAIL: TestGuardedRoutesRejectWrongMethod/audit       POST ...: status = 401, want 405
```

Setelah guard: `go build ./...` exit 0; `go test ./... -count=1` hijau di semua paket.
Mutasi satu guard (hapus `RequireMethod` pada `placements`) → test gagal (`status = 200, want 405`),
lalu dikembalikan.

Berkas diubah/ditambah:
- `backend/ads-service/cmd/api/main.go` (registrasi rute pindah ke `newMux`)
- `backend/ads-service/cmd/api/routes.go` (baru, 131 baris, termasuk guard)
- `backend/ads-service/internal/middleware/require_method.go` (baru, 35 baris)
- `backend/ads-service/cmd/api/routes_method_test.go` (baru, 54 baris)
- `backend/ads-service/internal/handler/ads_authz_test.go` (path pembacaan rute mengikuti `routes.go`)
- `backend/ads-service/internal/handler/ads_handler.go` **tidak disentuh** (598 baris, di atas 300).

## search-service

Inventaris: `backend/search-service/cmd/api/main.go:47-70` (dipindah ke `cmd/api/routes.go`).

Rute ditutup:

| Rute | Metode | Sumber pemanggil |
|---|---|---|
| `/api/v1/search` | `GET` | `android-app-customer/.../TEMBUSApiService.kt:15` (`@GET`) |
| `/api/v1/search/autocomplete` | `GET` | `android-app-customer/.../TEMBUSApiService.kt:27` (`@GET`) |
| `/api/v1/admin/search/synonyms` | `GET, POST` | `admin-dashboard/src/pages/SearchDiscovery.tsx:22` (`GET`) dan `:38` (`POST`) |
| `/api/v1/admin/search/merchandising` | `GET, POST` | `SearchDiscovery.tsx:26` (`GET`) dan `:43` (`POST`) |
| `/api/v1/admin/search/quality` | `GET` | `SearchDiscovery.tsx:35` (`GET`) |

UNKNOWN (tidak dijaga, sesuai aturan "tanpa pemanggil jangan menebak"):
- `/api/v1/search/history` — tidak ada pemanggil di `frontend/src`, `merchant-web/src`,
  `admin-dashboard/src`, `android-app*/TEMBUSApiService.kt`, atau `docs/api/*.json`. Handler
  membedakan `DELETE` (clear) vs lainnya (list), tetapi arah metode belum terbukti dari pemanggil.
- `/internal/v1/search/index-events` — tidak ada pemanggil nyata di sumber yang diperiksa
  (hanya disebut di catatan evidence).

Rute `/internal/v1/search/rebuild` dan `/api/v1/admin/search/rebuild` sudah menolak non-`POST`
di handler (`Rebuild`), dan `/health`/`/ready` adalah probe infrastruktur.

Bukti merah sebelum guard (test `cmd/api/routes_method_test.go`):

```
--- FAIL: TestGuardedRoutesRejectWrongMethod/search  POST /api/v1/search: status = 400, want 405
panic: runtime error: invalid memory address or nil pointer dereference
  pada TestGuardedRoutesRejectWrongMethod/autocomplete (mencapai repository.ListSynonyms)
```

Setelah guard: `go build ./...` exit 0; `go test ./... -count=1` hijau.
Mutasi satu guard (hapus `RequireMethod` pada `/api/v1/search`) → test gagal (`status = 400,
want 405`), lalu dikembalikan.

Berkas diubah/ditambah:
- `backend/search-service/cmd/api/main.go`
- `backend/search-service/cmd/api/routes.go` (baru, 36 baris)
- `backend/search-service/internal/middleware/require_method.go` (baru, 36 baris)
- `backend/search-service/cmd/api/routes_method_test.go` (baru, 62 baris)
- `backend/search-service/internal/handler/http.go` tidak diubah (274 baris, tidak diperbesar).

## integration-gateway

Inventaris: `backend/integration-gateway/cmd/api/main.go:141-186` (dipindah ke `cmd/api/routes.go`).

Rute ditutup:

| Rute | Metode | Sumber pemanggil |
|---|---|---|
| `/api/internal/payment/invoice` | `POST` | `backend/payment-service/internal/service/wallet_invoice.go:42` (`http.MethodPost`) |
| `/api/internal/payment/disburse` | `POST` | `backend/payment-service/internal/service/disbursement_service.go:60` (`"POST"`); `backend/order-service/internal/service/merchant_settlement_disburse_service.go:190` (`http.MethodPost`) |
| `/api/internal/maps/distance-matrix` | `POST` | `backend/order-service/internal/repository/maps_repository.go:52,134` (`http.MethodPost` via `doMapsRequest`) |
| `/api/internal/maps/optimize-waypoints` | `POST` | `backend/order-service/internal/repository/maps_repository.go:52,181` (`http.MethodPost` via `doMapsRequest`) |

UNKNOWN:
- `/api/internal/maps/providers` — hanya disebut di catatan evidence; tidak ada pemanggil nyata
  di sumber yang diperiksa. Tidak dijaga.

Rute lain (`otp/*`, `payment/disburse/{id}`, `logistics/*`, `pos/*`, `webhook`) sudah memiliki
pemeriksaan `r.Method` di handler; `/health` dan `/ready` probe infrastruktur.

Bukti merah sebelum guard (test `cmd/api/routes_method_test.go`, dengan `X-Internal-Api-Key` sah):

```
--- FAIL: TestGuardedRoutesRejectWrongMethod/invoice            GET ...: status = 400, want 405
--- FAIL: TestGuardedRoutesRejectWrongMethod/disburse           GET ...: status = 400, want 405
--- FAIL: TestGuardedRoutesRejectWrongMethod/distance-matrix    GET ...: status = 400, want 405
--- FAIL: TestGuardedRoutesRejectWrongMethod/optimize-waypoints GET ...: status = 400, want 405
```

Setelah guard: `go build ./...` exit 0; `go test ./... -count=1` hijau di 8 paket.
Mutasi satu guard (hapus `RequireMethod` pada `invoice`) → test gagal (`status = 400, want 405`),
lalu dikembalikan.

Berkas diubah/ditambah:
- `backend/integration-gateway/cmd/api/main.go`
- `backend/integration-gateway/cmd/api/routes.go` (baru, 78 baris)
- `backend/integration-gateway/internal/middleware/require_method.go` (baru, 35 baris)
- `backend/integration-gateway/cmd/api/routes_method_test.go` (baru, 50 baris)

## Perintah verifikasi

```
cd backend/ads-service && go build ./... && go test ./... -count=1            -> ok
cd backend/search-service && go build ./... && go test ./... -count=1         -> ok
cd backend/integration-gateway && go build ./... && go test ./... -count=1    -> ok
```

## Tabel klaim

| Klaim | Label | Sumber |
|---|---|---|
| Ketiga service memakai `ServeMux` tanpa metode pada rute yang ditutup | VERIFIED | `cmd/api/main.go` sebelum refaktor + test merah |
| Tiga rute ads ditutup `GET` dengan 405 + `Allow` | VERIFIED | test `TestGuardedRoutesRejectWrongMethod` hijau |
| Lima rute search ditutup sesuai metode pemanggil | VERIFIED | test route hijau; pemanggil dikutip di atas |
| Empat rute integration ditutup `POST` setelah auth kunci internal | VERIFIED | test route hijau dengan `X-Internal-Api-Key` |
| `history`, `index-events`, `maps/providers` belum punya pemanggil nyata | VERIFIED | grep lintas sumber yang diperiksa; tidak ada hasil |
| Mutasi satu guard per service menggagalkan test | VERIFIED | tiga run mutasi, masing-masing exit 1, lalu dikembalikan |
| Tidak ada berkas di atas 300 baris yang diperbesar | VERIFIED | `wc -l` berkas baru/ubah; `ads_handler.go` tidak disentuh |
