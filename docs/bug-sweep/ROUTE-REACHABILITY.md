# ROUTE REACHABILITY — panggilan klien vs jalur gateway ke service

Dibangkitkan `scripts/route_reachability.mjs`. **Jangan disunting tangan.**

Total panggilan unik: **777**.

| Status | Jumlah |
|---|---|
| TERJANGKAU | 569 |
| TIDAK_TERJANGKAU | 4 |
| UNKNOWN | 204 |

Kelas kegagalan:

| Kelas | Jumlah | Tindakan |
|---|---|---|
| Gateway mengarah ke service yang salah (handler ada di service lain) | 0 | perbaiki policy gateway / pindahkan handler |
| Handler tidak ada di service mana pun | 4 | bangun endpoint atau matikan pemanggilnya |

## TIDAK TERJANGKAU (gateway menuju service yang tidak mendaftarkan path)

| Klien | Metode | Path | Gateway | Terdaftar di | Sumber |
|---|---|---|---|---|---|
| android-app-merchant | PATCH | `/api/v1/mobile/chats/orders/{param}/conversation/read` | admin-service | **tidak ada di mana pun** | `android-app-merchant/app/src/main/java/com/tembus/merchant/data/api/TEMBUSApiService.kt` |
| frontend (customer web) | GET | `/api/v1/auth/web/orders/resi/bulk/download` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | POST | `/api/v1/auth/web/orders/resi/bulk/generate` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | GET | `/api/v1/auth/web/orders/resi/bulk/status` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |

## UNKNOWN (butuh penyelesaian tertulis)

| Tujuan menurut gateway | Jumlah | Penyelesaian |
|---|---|---|
| (tidak ada policy) | 117 | path tidak cocok dengan policy mana pun — perlu policy baru atau path memang bukan milik gateway |
| merchant-service | 79 | service tujuan belum masuk daftar `SERVICE_SOURCES` di skrip — tambahkan, jangan dianggap terjangkau |
| search-service | 8 | service tujuan belum masuk daftar `SERVICE_SOURCES` di skrip — tambahkan, jangan dianggap terjangkau |

## Rincian per klien

### admin-dashboard — 335/357 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| PUT | `/api/v1/admin/couriers/{param}/tier` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/couriers/performance` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/meeting-points` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/meeting-points` | (tidak ada policy) | UNKNOWN |
| DELETE | `/api/v1/admin/meeting-points/{param}` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/admin/meeting-points/{param}` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/ride/pricing` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/admin/ride/pricing` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/admin/ride/promo-budget` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/ride/vehicle-catalog` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/ride/vehicle-catalog` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/ride/vehicles/{param}/service-class` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/ride/vehicles/{param}/verification` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/search/merchandising` | search-service | UNKNOWN |
| POST | `/api/v1/admin/search/merchandising` | search-service | UNKNOWN |
| GET | `/api/v1/admin/search/quality` | search-service | UNKNOWN |
| GET | `/api/v1/admin/search/synonyms` | search-service | UNKNOWN |
| POST | `/api/v1/admin/search/synonyms` | search-service | UNKNOWN |
| POST | `/api/v1/ride/abuse/appeals/{param}/review` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/ride/abuse/appeals/pending` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/ride/incentive-holds/pending` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/search` | search-service | UNKNOWN |

### android-app (kurir) — 83/88 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/password-reset/confirm` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/password-reset/request` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/experience/manifest` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/proofs/requirements` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/ride/driver/algorithm-explanations` | (tidak ada policy) | UNKNOWN |

### android-app-customer — 66/133 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/google/complete` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/google/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/login/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/otp/send` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/otp/verify` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/send` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/password-reset/confirm` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/password-reset/request` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/auth/presign` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| DELETE | `/api/v1/customer/addresses/{param}` | (tidak ada policy) | UNKNOWN |
| PATCH | `/api/v1/customer/addresses/{param}` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/banners` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/delivery-services` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/disputes` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/experience/events` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/incoming-packages` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/location-requests` | (tidak ada policy) | UNKNOWN |
| DELETE | `/api/v1/customer/location-requests/{param}` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/location-requests/{param}` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/loyalty` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/orders` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/orders/{param}` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/cancel` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/merchant-rating` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/package-photo` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/payment` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/payment/check` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/orders/{param}/payment/status` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/rating` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/retry-matching` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/roadside-photo` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/orders/{param}/safety-center` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/safety-incidents` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/safety-share` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/sos` | (tidak ada policy) | UNKNOWN |
| … | (27 baris lagi) | | |

### android-app-merchant — 15/77 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/refresh` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/compliance/consents` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/compliance/policy` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/experience/manifest` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/merchant/bank-account` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/busy` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/context` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/device-sessions/{param}` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/enforcement` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/enforcement/appeals` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/finance-statement` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/food-docs` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/integrations/pos` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/menu` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/menu-categories` | merchant-service | UNKNOWN |
| DELETE | `/api/v1/merchant/menu/{param}` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/menu/{param}` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu/{param}/availability` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/menu/{param}/inventory` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/menu/{param}/variants` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/menu/{param}/variants` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu/upload` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/operating-hours` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/operating-hours` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/operating-hours/closures` | merchant-service | UNKNOWN |
| DELETE | `/api/v1/merchant/operating-hours/closures/{param}` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/order-settings/auto-accept` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/orders` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/accept` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/orders/{param}/items` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/orders/{param}/items` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/items/unavailable` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/ready` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/reject` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/orders/{param}/struk` | merchant-service | UNKNOWN |
| GET | `/api/v1/merchant/orders/counts` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/pause` | merchant-service | UNKNOWN |
| … | (22 baris lagi) | | |

### frontend (customer web) — 61/86 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/login/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/send` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/pin/set` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/auth/presign` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/auth/web/orders/resi/bulk/download` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/auth/web/orders/resi/bulk/generate` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/auth/web/orders/resi/bulk/status` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| DELETE | `/api/v1/customer/addresses/{param}` | (tidak ada policy) | UNKNOWN |
| PATCH | `/api/v1/customer/addresses/{param}` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/location-requests` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/location-requests/{param}` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/orders/{param}/safety-center` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/safety-incidents` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders/{param}/sos` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/profile` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/customer/profile` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/profile/photo` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/promos/eligible` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/security/pin` | (tidak ada policy) | UNKNOWN |
| PATCH | `/api/v1/profile/bank` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/resi/render/{param}` | (tidak ada policy) | UNKNOWN |

### merchant-web — 9/36 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/send` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/merchant/bank-account` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/branches/{param}` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/branches/{param}/{param}` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/branches/{param}/staff/{param}` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/dining/reservations/{param}/no-show` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/dining/tables` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/dining/tables/{param}` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/menu/{param}/variants` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu/publish` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu/rollback` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/accept` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/cancel` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/items/unavailable` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/ready` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/reject` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders/{param}/substitution` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/promos` | merchant-service | UNKNOWN |
| DELETE | `/api/v1/merchant/promos/{param}` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/promos/{param}/active` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/register` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/reviews/{param}/reply` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/staff/{param}` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/staff/{param}/{param}` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/withdraw` | merchant-service | UNKNOWN |

