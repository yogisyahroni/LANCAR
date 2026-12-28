# ROUTE REACHABILITY — panggilan klien vs jalur gateway ke service

Dibangkitkan `scripts/route_reachability.mjs`. **Jangan disunting tangan.**

Total panggilan unik: **722**.

| Status | Jumlah |
|---|---|
| TERJANGKAU | 484 |
| TIDAK_TERJANGKAU | 34 |
| UNKNOWN | 204 |

Kelas kegagalan:

| Kelas | Jumlah | Tindakan |
|---|---|---|
| Gateway mengarah ke service yang salah (handler ada di service lain) | 13 | perbaiki policy gateway / pindahkan handler |
| Handler tidak ada di service mana pun | 21 | bangun endpoint atau matikan pemanggilnya |

## TIDAK TERJANGKAU (gateway menuju service yang tidak mendaftarkan path)

| Klien | Metode | Path | Gateway | Terdaftar di | Sumber |
|---|---|---|---|---|---|
| admin-dashboard | GET | `/api/v1/admin/ads/audit` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/ads/CommerceAds.tsx` |
| admin-dashboard | GET | `/api/v1/admin/ads/campaigns` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/ads/CommerceAds.tsx` |
| admin-dashboard | POST | `/api/v1/admin/ads/campaigns` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/ads/CommerceAds.tsx` |
| admin-dashboard | GET | `/api/v1/admin/ads/inventory` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/ads/CommerceAds.tsx` |
| admin-dashboard | GET | `/api/v1/admin/courier-applications` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/CourierApplications.tsx` |
| admin-dashboard | PATCH | `/api/v1/admin/courier-incentive-campaigns` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/CourierGrowthConfig.tsx` |
| admin-dashboard | PATCH | `/api/v1/admin/courier-retention/retraining` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/CourierRetention.tsx` |
| admin-dashboard | PATCH | `/api/v1/admin/courier-tier-configs` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/CourierGrowthConfig.tsx` |
| admin-dashboard | POST | `/api/v1/admin/crm/loyalty/accounts` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/PlatformOperations.tsx` |
| admin-dashboard | PATCH | `/api/v1/admin/driver-penalties` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/DriverWalletHold.tsx` |
| admin-dashboard | PATCH | `/api/v1/admin/finance/merchant-settlements/merchants` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/MerchantSettlements.tsx` |
| admin-dashboard | GET | `/api/v1/admin/incidents` | admin-service | order-service | `admin-dashboard/src/pages/IncidentBenefits.tsx` |
| admin-dashboard | GET | `/api/v1/admin/incidents` | admin-service | order-service | `admin-dashboard/src/pages/settings/IncidentList.tsx` |
| admin-dashboard | PATCH | `/api/v1/admin/incidents` | admin-service | order-service | `admin-dashboard/src/pages/settings/IncidentList.tsx` |
| admin-dashboard | POST | `/api/v1/admin/incidents` | admin-service | order-service | `admin-dashboard/src/pages/settings/IncidentReportForm.tsx` |
| admin-dashboard | POST | `/api/v1/admin/incidents/benefits` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/IncidentBenefits.tsx` |
| admin-dashboard | GET | `/api/v1/auth/courier/registration-links` | admin-service | **tidak ada di mana pun** | `admin-dashboard/src/pages/CourierPublicRegistration.tsx` |
| android-app (kurir) | GET | `/api/v1/courier/availability-state` | admin-service | order-service | `android-app/app/src/main/java/com/tembus/courier/data/api/TEMBUSApiService.kt` |
| android-app (kurir) | PUT | `/api/v1/courier/availability-state` | admin-service | order-service | `android-app/app/src/main/java/com/tembus/courier/data/api/TEMBUSApiService.kt` |
| android-app (kurir) | PUT | `/api/v1/courier/radius` | admin-service | order-service | `android-app/app/src/main/java/com/tembus/courier/data/api/TEMBUSApiService.kt` |
| android-app (kurir) | POST | `/api/v1/courier/service-adjustments` | admin-service | order-service | `android-app/app/src/main/java/com/tembus/courier/data/api/TEMBUSApiService.kt` |
| android-app (kurir) | POST | `/api/v1/courier/service-report/proof` | order-service | admin-service | `android-app/app/src/main/java/com/tembus/courier/data/api/TEMBUSApiService.kt` |
| android-app (kurir) | POST | `/api/v1/orders/pod/upload` | order-service | admin-service | `android-app/app/src/main/java/com/tembus/courier/data/api/TEMBUSApiService.kt` |
| android-app-customer | GET | `/api/v1/customer/couriers/{param}` | order-service | **tidak ada di mana pun** | `android-app-customer/app/src/main/java/com/tembus/customer/data/api/TEMBUSApiService.kt` |
| android-app-customer | GET | `/api/v1/customer/tambal-ban/materials` | order-service | admin-service | `android-app-customer/app/src/main/java/com/tembus/customer/data/api/TEMBUSApiService.kt` |
| android-app-merchant | POST | `/api/v1/auth/merchant-portal/login/start` | admin-service | auth-service | `android-app-merchant/app/src/main/java/com/tembus/merchant/data/api/TEMBUSApiService.kt` |
| android-app-merchant | PATCH | `/api/v1/mobile/chats/orders/{param}/conversation/read` | admin-service | **tidak ada di mana pun** | `android-app-merchant/app/src/main/java/com/tembus/merchant/data/api/TEMBUSApiService.kt` |
| frontend (customer web) | PUT | `/api/v1/auth/web/orders/bulk/row` | admin-service | **tidak ada di mana pun** | `frontend/src/components/orders/bulk/ReviewStep.tsx` |
| frontend (customer web) | DELETE | `/api/v1/auth/web/orders/bulk/rows` | admin-service | **tidak ada di mana pun** | `frontend/src/components/orders/bulk/ReviewStep.tsx` |
| frontend (customer web) | GET | `/api/v1/auth/web/orders/bulk/status` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/orders/bulk/page.tsx` |
| frontend (customer web) | GET | `/api/v1/auth/web/orders/resi/bulk/download` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | POST | `/api/v1/auth/web/orders/resi/bulk/generate` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | GET | `/api/v1/auth/web/orders/resi/bulk/status` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | GET | `/api/v1/logistics/tariff` | admin-service | order-service | `frontend/src/hooks/useLogisticsTariff.ts` |

## UNKNOWN (butuh penyelesaian tertulis)

| Tujuan menurut gateway | Jumlah | Penyelesaian |
|---|---|---|
| (tidak ada policy) | 113 | path tidak cocok dengan policy mana pun — perlu policy baru atau path memang bukan milik gateway |
| ads-service | 9 | service tujuan belum masuk daftar `SERVICE_SOURCES` di skrip — tambahkan, jangan dianggap terjangkau |
| merchant-service | 74 | service tujuan belum masuk daftar `SERVICE_SOURCES` di skrip — tambahkan, jangan dianggap terjangkau |
| search-service | 8 | service tujuan belum masuk daftar `SERVICE_SOURCES` di skrip — tambahkan, jangan dianggap terjangkau |

## Rincian per klien

### admin-dashboard — 287/324 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| GET | `/api/v1/admin/ads/audit` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/admin/ads/campaigns` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/admin/ads/campaigns` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/admin/ads/inventory` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/admin/courier-applications` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/admin/courier-incentive-campaigns` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/admin/courier-retention/retraining` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/admin/courier-tier-configs` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/admin/couriers/performance` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/crm/loyalty/accounts` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/admin/driver-penalties` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/admin/finance/merchant-settlements/merchants` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/admin/incidents` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/admin/incidents` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/admin/incidents` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/admin/incidents` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/admin/incidents/benefits` | admin-service | TIDAK_TERJANGKAU |
| DELETE | `/api/v1/admin/meeting-points` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/meeting-points` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/meeting-points` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/admin/meeting-points` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/ride/pricing` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/admin/ride/pricing` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/admin/ride/promo-budget` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/ride/vehicle-catalog` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/ride/vehicle-catalog` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/admin/ride/vehicles` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/admin/search/merchandising` | search-service | UNKNOWN |
| POST | `/api/v1/admin/search/merchandising` | search-service | UNKNOWN |
| GET | `/api/v1/admin/search/quality` | search-service | UNKNOWN |
| GET | `/api/v1/admin/search/synonyms` | search-service | UNKNOWN |
| POST | `/api/v1/admin/search/synonyms` | search-service | UNKNOWN |
| GET | `/api/v1/auth/courier/registration-links` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/ride/abuse/appeals` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/ride/abuse/appeals/pending` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/ride/incentive-holds/pending` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/search` | search-service | UNKNOWN |

### android-app (kurir) — 77/88 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/password-reset/confirm` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/password-reset/request` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/courier/availability-state` | admin-service | TIDAK_TERJANGKAU |
| PUT | `/api/v1/courier/availability-state` | admin-service | TIDAK_TERJANGKAU |
| PUT | `/api/v1/courier/radius` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/courier/service-adjustments` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/courier/service-report/proof` | order-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/experience/manifest` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/orders/pod/upload` | order-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/proofs/requirements` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/ride/driver/algorithm-explanations` | (tidak ada policy) | UNKNOWN |

### android-app-customer — 61/133 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/ads/clicks` | ads-service | UNKNOWN |
| POST | `/api/v1/ads/impressions` | ads-service | UNKNOWN |
| GET | `/api/v1/ads/placements/{param}` | ads-service | UNKNOWN |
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
| GET | `/api/v1/customer/couriers/{param}` | order-service | TIDAK_TERJANGKAU |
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
| … | (32 baris lagi) | | |

### android-app-merchant — 8/77 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/merchant-portal/login/start` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/refresh` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/compliance/consents` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/compliance/policy` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/experience/manifest` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/merchant/ads` | ads-service | UNKNOWN |
| POST | `/api/v1/merchant/ads` | ads-service | UNKNOWN |
| POST | `/api/v1/merchant/ads/{param}/active` | ads-service | UNKNOWN |
| POST | `/api/v1/merchant/ads/{param}/clone` | ads-service | UNKNOWN |
| POST | `/api/v1/merchant/ads/{param}/lifecycle` | ads-service | UNKNOWN |
| GET | `/api/v1/merchant/ads/performance` | ads-service | UNKNOWN |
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
| … | (29 baris lagi) | | |

### frontend (customer web) — 44/71 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/login/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/send` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/pin/set` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/auth/presign` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/auth/web/orders/bulk/row` | admin-service | TIDAK_TERJANGKAU |
| DELETE | `/api/v1/auth/web/orders/bulk/rows` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/auth/web/orders/bulk/status` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/auth/web/orders/resi/bulk/download` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/auth/web/orders/resi/bulk/generate` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/auth/web/orders/resi/bulk/status` | admin-service | TIDAK_TERJANGKAU |
| DELETE | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| PATCH | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/addresses` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/location-requests` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/location-requests` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/orders` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/orders` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/customer/profile` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/profile/photo` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/customer/promos/eligible` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/customer/security/pin` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/logistics/tariff` | admin-service | TIDAK_TERJANGKAU |
| PATCH | `/api/v1/profile/bank` | (tidak ada policy) | UNKNOWN |
| GET | `/api/v1/resi/render` | (tidak ada policy) | UNKNOWN |

### merchant-web — 7/29 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/auth/customer/register/start` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/send` | (tidak ada policy) | UNKNOWN |
| POST | `/api/v1/auth/otp/verify` | (tidak ada policy) | UNKNOWN |
| PUT | `/api/v1/merchant/bank-account` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/branches` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/branches` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/branches` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/dining/reservations` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/dining/tables` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/dining/tables` | merchant-service | UNKNOWN |
| PUT | `/api/v1/merchant/menu` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu/publish` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/menu/rollback` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/orders` | merchant-service | UNKNOWN |
| DELETE | `/api/v1/merchant/promos` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/promos` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/promos` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/register` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/reviews` | merchant-service | UNKNOWN |
| PATCH | `/api/v1/merchant/staff` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/staff` | merchant-service | UNKNOWN |
| POST | `/api/v1/merchant/withdraw` | merchant-service | UNKNOWN |

