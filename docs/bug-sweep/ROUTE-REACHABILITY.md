# ROUTE REACHABILITY - panggilan klien vs jalur gateway ke service

Dibangkitkan `scripts/route_reachability.mjs`. **Jangan disunting tangan.**

Total panggilan unik: **777**.

| Status | Jumlah |
|---|---|
| TERJANGKAU | 773 |
| TIDAK_TERJANGKAU | 3 |
| UNKNOWN | 1 |

Kelas kegagalan:

| Kelas | Jumlah | Tindakan |
|---|---|---|
| Gateway mengarah ke service yang salah (handler ada di service lain) | 0 | perbaiki policy gateway / pindahkan handler |
| Handler tidak ada di service mana pun | 3 | bangun endpoint atau matikan pemanggilnya |

## TIDAK TERJANGKAU (gateway menuju service yang tidak mendaftarkan path)

| Klien | Metode | Path | Gateway | Terdaftar di | Sumber |
|---|---|---|---|---|---|
| frontend (customer web) | GET | `/api/v1/auth/web/orders/resi/bulk/download` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | POST | `/api/v1/auth/web/orders/resi/bulk/generate` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |
| frontend (customer web) | GET | `/api/v1/auth/web/orders/resi/bulk/status` | admin-service | **tidak ada di mana pun** | `frontend/src/app/(portal)/resi/page.tsx` |

## UNKNOWN (butuh penyelesaian tertulis)

| Klien | Metode | Path | Gateway | Handler terdaftar di | Penyelesaian |
|---|---|---|---|---|---|
| android-app-customer | POST | `/api/v1/payment/wallet/withdraw` | (tidak ada route gateway) | **tidak ada di mana pun** | tidak ada route/proxy gateway (Express 404) dan handler tidak ada di service mana pun; tindakan: bangun endpoint atau matikan pemanggil |

## Rincian per klien

### admin-dashboard - 357/357 TERJANGKAU

Semua panggilan terjangkau.

### android-app (kurir) - 88/88 TERJANGKAU

Semua panggilan terjangkau.

### android-app-customer - 132/133 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| POST | `/api/v1/payment/wallet/withdraw` | (tidak ada route gateway) | UNKNOWN |

### android-app-merchant - 77/77 TERJANGKAU

Semua panggilan terjangkau.

### frontend (customer web) - 83/86 TERJANGKAU

| Metode | Path | Gateway | Status |
|---|---|---|---|
| GET | `/api/v1/auth/web/orders/resi/bulk/download` | admin-service | TIDAK_TERJANGKAU |
| POST | `/api/v1/auth/web/orders/resi/bulk/generate` | admin-service | TIDAK_TERJANGKAU |
| GET | `/api/v1/auth/web/orders/resi/bulk/status` | admin-service | TIDAK_TERJANGKAU |

### merchant-web - 36/36 TERJANGKAU

Semua panggilan terjangkau.

