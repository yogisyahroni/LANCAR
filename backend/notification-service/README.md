# Notification Service (pilot — RISK-REM-R2)

Ekstraksi pertama dari admin-service mengikuti playbook Strangler Fig
(docs/RISK_REMEDIATION_PLAN_2026-12-07.md). **Production-grade sejak fase 1:**
kontrak contract-first, fail-closed config, idempotency wajib, graceful shutdown.

## Status

| Fase | Isi | Status |
| --- | --- | --- |
| 1 | Kontrak OpenAPI + skeleton HTTP + tabel milik service + unit test | ✅ selesai 2026-12-07 |
| 2 | Dual-write: admin-service mengirim intent yang sama; hasil dibandingkan | belum |
| 3 | Shadow routing via gateway + feature flag | belum |
| 4 | Cutover per-endpoint + kill switch | belum |

## Kontrak

`internal/api/contract.yaml` — sumber kebenaran surface HTTP. Parity
kontrak↔router dipaksa oleh `TestRouterMatchesContract` (contract path yang
tidak terdaftar = test gagal).

| Endpoint | Fungsi |
| --- | --- |
| `POST /internal/v1/notifications` | Enqueue intent (idempotent via `idempotency_key`, header `X-Internal-API-Key`) |
| `GET /v1/notifications?user_id=&limit=` | List (reader internal) |
| `POST /v1/notifications/{id}/read` | Mark read (idempotent) |
| `GET /health`, `GET /ready` | Probe |

## Menjalankan

```bash
# unit test (tanpa DB/RabbitMQ — pure logic + httptest)
cd backend/notification-service && go test ./...

# compose (ops-in lewat profile pilot)
docker compose --profile notification-pilot up -d notification-service
```

## Keputusan desain penting

- **Fail-closed config**: `ENVIRONMENT`, `DATABASE_URL` wajib; `INTERNAL_API_KEY`
  wajib di production (unit test membuktikan).
- **Idempotency**: `UNIQUE(idempotency_key)` + `ON CONFLICT ... RETURNING (xmax = 0)`
  — replay intent yang sama mengembalikan hasil pertama, bukan duplikat.
- **Tabel milik service sendiri** (`notification_intents`, `notifications`) —
  tidak share tabel admin-service selama dual-write (best practice ekstraksi:
  jangan couple data sejak awal).
- **Tidak ada secret di kode/kontrak.**

## Evidence

Lihat `docs/RISK_REMEDIATION_PLAN_2026-12-07.md` → RISK-REM-R2.
