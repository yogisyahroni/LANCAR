# KEPUTUSAN DIPERLUKAN — Model Penugasan Kurir Jangka Panjang

**Status:** MENUNGGU KEPUTUSAN PEMILIK (revisi 3 — rantai relay dibatalkan pemilik, single-leg dikunci)
**Dibuka oleh:** RH-024 (2026-12-10); dibuktikan hidup oleh RH-017 (2026-12-11)
**Tanggal:** 2026-12-11

---

## 0. Keputusan pemilik yang SUDAH masuk (tidak perlu diputuskan lagi)

**Rantai relay (P2P 2-Kaki / 3-Kaki) dibatalkan dan tidak akan pernah dibangun.**
Riset ulang atas keputusan ini menemukan:

- Rantai relay **tidak pernah punya kode**: tidak ada status `in_relay`, tidak ada
  handoff antar kurir untuk rantai, tidak ada pemanggilan multi-leg. Yang pernah
  hidup hanya konsep PRD dan `leg_number CHECK (1,2,3)` di skema.
- `HandoffToken` yang ada di kode adalah **FOOD-2026-010 contactless PoD** (bukti
  serah terima kurir→penerima), bukan rantai relay — tetap hidup, jangan disentuh.
- Yang bernama "relay" dan **hidup** di codebase adalah sistem lain yang menumpang
  nama: `relay_score` = **skor kualitas kurir** (dispatch scoring, admin console,
  PerformanceScreen kurir, task worker), dan `relayRepo` = gabungan skor + **match
  lock dispatch** + **resolusi kurir untuk payout**. Ini bukan rantai relay dan
  tidak dihapus.
- **Konsekuensi skema sudah dieksekusi**: migration
  `20261211000002_order_legs_single_leg.sql` mengunci `leg_number = 1`
  (semua 29 baris existing sudah leg 1; guard menolak bila ada data lain).
  Multi-leg resmi mati — bukan "menunggu fitur".

## 1. Masalah, dibuktikan hidup (tetap berdiri tanpa relay)

1. `POST /api/v1/couriers/orders/accept?id=...` mengubah status ke `accepted`, tetapi
   **penugasan kurir tidak tersimpan di mana pun** yang dibaca read model:
   `orders` tak punya kolom `courier_id`, `order_legs` kosong, dan transisi accept
   hanya menjalankan `UPDATE order_legs ... WHERE order_id = $2` — tanpa baris,
   **no-op senyap**.
2. Akibatnya `order.CourierID` NULL untuk setiap order ride baru → semua pemeriksaan
   kepemilikan kurir (no-show, cancel driver, detail order) menolak semua kurir.
3. **Tidak ada kode produksi yang membuat baris leg** (`git log -G`). Order p2p
   `completed` dan `assigned` tiga hari terakhir lahir tanpa leg.
4. Dua query dispatch membaca `orders.courier_id` — kolom yang tidak pernah ada
   (`postgres_dispatch_repository.go:70,86`), error `42703` ditelan senyap.

**Konsumen `order_legs` yang hidup (tanpa relay):**

| Konsumen | Untuk apa |
|---|---|
| Read model order-service (4 titik) | `order.CourierID` → kepemilikan kurir |
| 6 trigger DB | **Earnings kurir** (`sync_courier_delivery_earning`), incentive, enforcement, snapshot komponen, guard settlement |
| merchant-service | join leg 1 untuk tampilan order |
| Dispatch/courier feed | `GetCourierIDForOrderLeg` dipakai **payout** untuk menentukan kurir yang dibayar; `ReleaseGhostedOrder` membersihkan leg saat ghost |
| Feed kurir Android | status leg menentukan pekerjaan aktif |

## 2. Keputusan yang masih diminta pemilik

### Keputusan 1 — Sumber kebenaran penugasan *(rekomendasi: legs = state sekarang, order_events = sejarah)*

- `order_legs` = keadaan penugasan saat ini (sudah dirancang ERD §2.6 dan dikonsumsi
  5 lapisan di atas).
- `order_events` = sejarah append-only (aktor, from/to, alasan, idempotency) — sudah ada.
- Menolak denormalisasi `orders.courier_id` (dua sumber kebenaran) dan menolak
  tabel assignment baru (duplikat peran).

### Keputusan 2 — Invarian ditegakkan di database *(rekomendasi: ya)*

Migration trigger/CHECK supaya tak ada jalur kode yang mengulang cacat senyap:

1. Order status aktif (`searching|accepted|driver_arrived|on_trip|preparing|picked_up|in_transit|assigned`)
   wajib punya leg 1.
2. Leg `assigned|picked_up|in_transit|delivering` wajib `courier_id NOT NULL` + `assigned_at NOT NULL`.
3. Order `accepted|driver_arrived|on_trip` wajib leg-1 berkurir.
4. Leg tak boleh berkurir saat order masih `searching`.

### Keputusan 3 — Penulisan leg hanya lewat boundary transisi *(rekomendasi: ya)*

Create leg di transaksi create-order; assign/clear/status leg di transaksi transisi
order yang sudah ada. Tanpa handler/service terpisah.

### Keputusan 4 — Pemulihan utang data *(rekomendasi: backfill + rekonsiliasi)*

1. Backfill leg-1 untuk order aktif tanpa leg.
2. Rekonsiliasi berkala (nightly SQL check): order aktif tanpa leg, leg menyimpang
   dari status order, leg assigned tanpa kurir → alert.
3. **Audit earnings historis** (soal uang): order `completed/delivered` tanpa leg
   berarti `sync_courier_delivery_earning` tidak pernah jalan untuk mereka.
   Perlu dihitung dan diputuskan: settlement manual atau dicatat sebagai kerugian
   data uji.

### Keputusan 5 — Perbaikan kode pendamping *(tidak opsional bila K1 disetujui)*

- Create repo: INSERT leg-1 dalam transaksi create.
- `transitionOrderTx`: guard keras — `request.CourierID != ""` dengan leg absen =
  gagal eksplisit.
- Rewrite `GetActiveCourierOrder` + fallback read assign ke leg.
- **Opsional kebersihan nama**: `relay_score`/`relayRepo` menumpang nama fitur yang
  sudah dibatalkan. Rename ke `courier_score`/`courier_performance_repo` adalah
  kejujuran skema jangka panjang, tapi menyentuh DB + API + admin web + Android.
  Pisahkan sebagai tugas rename sendiri bila disetujui.

## 3. Dampak per lapisan (K1–K3 + K5 wajib)

| Lapisan | Dampak |
|---|---|
| DB | backfill + 4 invarian trigger (single-leg sudah terpasang) |
| order-service | create repo, transition guard, 2 rewrite query, test invarian |
| merchant-service, admin, web, Android, notifikasi | NO_IMPACT |
| Earnings | Order baru mengalir benar; historis butuh K4.3 |
| Observability | Alert rekonsiliasi + metric drift |

## 4. Ringkasan jawaban yang diminta

1. K1 legs=state + order_events=sejarah — setuju?
2. K2 invarian DB 4 aturan — setuju?
3. K3 penulisan hanya via boundary transisi — setuju?
4. K4.3 audit earnings historis — masuk lingkup sekarang atau follow-up?
5. K5 rename `relay_score` → `courier_score` — sekalian atau tugas terpisah?

Estimasi K1–K3 + K5-wajib: ± 2 hari. K4.3 dan rename terpisah.

## 5. Keputusan final (2026-12-11, semua dikerjakan dan terverifikasi)

- **K1–K3** (legs = state, invarian DB 4 aturan, penulisan via boundary transisi):
  diimplementasi (migration 20261211000003 + write-path decision 3) — lihat
  `docs/task-evidence/LEG-2026-001.md`.
- **K4.2**: job rekonsiliasi nightly + alert terimplementasi dan ter-wire
  (`LEG_RECONCILIATION_INTERVAL`, `LEG_RECONCILIATION_ALERT_USER_ID`;
  runbook: `docs/runbooks/leg-reconciliation-alert-and-score-alias.md`).
- **K4.3**: audit historis dijalankan pada DB stack nyata. Disposisi sesuai
  praktik industri (ledger append-only): **tanpa clawback, tanpa fabrikasi
  state** — A (360.000 IDR / 18 order) dan B (220.000 IDR / 12 kredit)
  direkam sebagai varians warisan yang diketahui dalam
  `docs/audits/2026-12-11-leg-earnings-reconciliation.md`; pencegahan
  ulangan terkirim sebagai decision 4.4 (guard DELETE leg).
- **K4.4 (baru, dari temuan audit)**: guard penghapusan leg di bawah order
  hidup — migration 20261211000005.
- **K5**: rename `relay_score` → `courier_score` diterapkan lintas DB,
  order-service, auth-service, admin-service TS, dan model Android dalam satu
  push; JSON menyajikan `courier_score` otoritatif + `relay_score` alias
  deprecated yang dikunci flag `DEPRECATED_RELAY_SCORE_ALIAS` (default `on`,
  dimatikan jadi flip config — runbook idem). URL admin lama
  `/admin/relay-score/override` menjadi alias deprecated yang terlog;
  path otoritatif `/admin/courier-score/override`.
