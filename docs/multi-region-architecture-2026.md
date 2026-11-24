# Multi-Region Architecture Plan — TEMBUS (REL-2026-004)

## Tujuan
Menyediakan rencana multi-region (minimal active-passive) untuk TEMBUS agar siap scale dan DR.

## Keputusan Saat Ini
- Region primer: Indonesia (Jakarta) — data residency UU PDP.
- Region sekunder: Singapore (DR/warm standby) — latency rendah, compliance acceptable untuk DR.
- Strategi: active-passive (primer melayani traffic, sekunder standby dengan replikasi).

## Komponen

### 1. Traffic Management
- DNS weighted routing (Cloudflare Load Balancer) dengan health check.
- Failover otomatis jika primer unhealthy > 60s.
- Sticky session tidak diperlukan (stateless API + Redis shared).

### 2. Data Layer
- Postgres: streaming replication (primary -> replica) dengan lag monitoring.
- Read replica di sekunder (async, lag < 5s target).
- Redis: replication + sentinel, atau managed (ElastiCache/Memorystore).
- Object storage: cross-region replication (S3/GCS).

### 3. Application Layer
- Container image sama di kedua region (registry multi-region).
- Config via env per region (REGION=primary/secondary).
- Feature flag untuk traffic shifting.

### 4. Data Residency (UU PDP)
- Data personal user (PII, lokasi, pembayaran) hanya di region Indonesia.
- Sekunder hanya menyimpan data agregat/anonim untuk DR, atau enkripsi dengan key di primer.
- Backup cross-border harus encrypted + approved.

### 5. RTO/RPO Target
- RTO: < 15 menit (failover DNS + promote replica).
- RPO: < 5 menit (async replication lag).

### 6. Mekanisme Traffic Shifting (Diimplementasi)

Mekanisme shifting bukan lagi hanya rencana. Konfigurasi edge yang benar-benar
jalan ada di `deploy/traffic-shift/nginx.conf`:

- Upstream `tembus-admin` weight 90, `tembus-admin-standby` weight 10.
- `max_fails=1 fail_timeout=5s` plus `proxy_next_upstream` membuat backend yang
  mati dikeluarkan dari rotasi dan request dialihkan ke backend yang hidup.
- Header `X-Edge-Upstream` menampilkan backend yang melayani, sehingga split dan
  failover bisa diukur, bukan diasumsikan.
- Layer DNS/ALB (Cloudflare Load Balancer) memilih region, konfigurasi edge ini
  memilih backend di dalam region. Prinsip weighted-nya sama.

Hasil drill 2026-11-24 (`docker-compose` stack, `deployment_environment=development`):

| Fase | Hasil terukur |
|---|---|
| Split 120 request | 108 primary / 12 standby, share 0.90 / 0.10, 0 gagal |
| Failover (primary dimatikan) | 40/40 dilayani standby, 0 gagal, shift 2.02 s |
| Recovery (primary dinyalakan) | primary sehat dalam 4.17 s, 0 gagal, share kembali 0.65 lalu konvergen ke 0.90 |

Log hasil: `docs/task-evidence/traffic-shift-drill-results.json`.
Runner: `scripts/chaos/traffic-shift-drill.ps1`.

Batas yang jujur: drill ini membuktikan mekanisme shifting dan failover di level
edge pada satu region. Failover antar-region belum dibuktikan karena region
sekunder, replica Postgres, dan Cloudflare Load Balancer belum diprovision.

## Tahapan Implementasi

1. **Fase 1 (sekarang):** single region + backup cross-region (S3 replication). RTO ~hours.
2. **Fase 2:** warm standby di Singapore dengan Postgres replica + DNS failover. RTO ~15 min.
3. **Fase 3:** active-active untuk read-heavy (tracking) dengan conflict resolution. RTO ~minutes.

## Biaya Estimasi (Fase 2)
- Region sekunder (compute + DB replica + Redis): ~$500-1000/bulan.
- Cross-region data transfer: ~$100-300/bulan tergantung volume.
- Total tambahan: ~$600-1300/bulan.

## Action Items
- [ ] Provision region sekunder (compute + DB replica). Status 2026-11-24: belum, butuh akses cloud/owner.
- [ ] Setup streaming replication + lag monitoring. Status 2026-11-24: belum, menunggu region sekunder.
- [ ] Setup DNS failover (Cloudflare LB). Status 2026-11-24: mekanisme weighted sudah jalan di edge (`deploy/traffic-shift/nginx.conf`); aktivasi Cloudflare LB belum.
- [ ] Drill failover (RTO/RPO measurement). Status 2026-11-24: drill edge PASS (shift 2.02 s, 0 request gagal); drill antar-region belum.
- [ ] Dokumen runbook failover. Status 2026-11-24: belum; `docs/on-demand-incident-runbook.md` baru menutup insiden per-layanan.

## Catatan
- Multi-region aktif-active memerlukan penyelesaian conflict resolution (idempotency key sudah ada, membantu).
- Data residency harus divalidasi legal sebelum cross-border replication.