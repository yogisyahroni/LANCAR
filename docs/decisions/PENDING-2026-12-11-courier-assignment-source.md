# KEPUTUSAN DIPERLUKAN — Model Penugasan Kurir Jangka Panjang (bukan MVP)

**Status:** MENUNGGU KEPUTUSAN PEMILIK (revisi 2 — kerangka production, menggantikan revisi 1)
**Dibuka oleh:** RH-024 (2026-12-10); dibuktikan hidup oleh RH-017 (2026-12-11)
**Tanggal:** 2026-12-11

---

## 0. Kesimpulan riset: ini bukan pilihan MVP vs long-term

Riset ulang menemukan bahwa **skema produksi sudah diputuskan di ERD** — yang belum
selesai adalah penulisan jalannya. Fakta-fakta:

| # | Fakta | Sumber |
|---|---|---|
| 1 | `order_legs` adalah unit eksekusi yang dirancang penuh: `leg_number 1..3` (multi-drop), `assigned_fee_idr`, `penalty_idr`, `idle_compensation_idr`, 4 kompensasi lain, `sla_deadline`, `assigned_at/started_at/completed_at`, UNIQUE(order_id, leg_number) | `ERD_FINAL_v1.1.md` §2.6 (disetujui) |
| 2 | 6 trigger produksi hidup di `order_legs`: sinkronisasi **earnings kurir** (`sync_courier_delivery_earning`), incentive, enforcement finalize, snapshot komponen earning, guard settlement | DB `pg_trigger` |
| 3 | Relay membaca kurir **per leg** (`GetCourierIDForOrderLeg`); merchant-service join leg 1; read model order-service me-resolve `order.CourierID` dari leg 1 (4 titik) | kode |
| 4 | **Tidak ada satu pun kode produksi yang membuat baris leg.** Semua `INSERT INTO order_legs` ada di test fixture dan satu migration perbaikan (`git log -G`) | git history |
| 5 | Bukti skala: order 3 hari terakhir — p2p `completed` 5 order **tanpa leg**, p2p `assigned` 3 **tanpa leg**, ride `no_courier_found` 8 tanpa leg. Baris leg yang ada berasal dari seed/lama atau seed uji saya | DB query |
| 6 | Dua query dispatch menanyakan `orders.courier_id` — **kolom yang tidak pernah ada** (`GetActiveCourierOrder`, fallback read di assign): error `42703` ditelan senyap | `postgres_dispatch_repository.go:70,86` |
| 7 | `order_events` **sudah append-only** dan mencatat `actor_id, actor_role, from_status, to_status, reason, idempotency_key, metadata` untuk setiap transisi — termasuk accept, ghost-release, cancel | `postgres_order_transition_repository.go:369` |
| 8 | Trigger earnings **aman terhadap leg tanpa kurir**: `IF NEW.courier_id IS NULL THEN RETURN NEW` | fungsi trigger |
| 9 | Reassignment sudah jadi konsep sistem: `ClearCourier` (ghost release FOOD-BIKE-066), retry dari `failed_delivery`, race accept AUD-002 | kode |

**Artinya:** `order_legs` bukan ide MVP saya — itu desain ERD yang disetujui, sudah
terikat ke earnings, relay, enforcement, dan read model. Cacatnya adalah **lifecycle
leg tidak pernah ditulis**: order lahir tanpa leg, accept menulis ke leg yang tidak
ada (no-op senyap), dan sebagian kode menulis ke kolom `orders.courier_id` imajiner.
Setiap order baru hari ini adalah **utang produksi**: earning kurir tidak tersinkron
via trigger, feed kurir, relay, dan kepemilikan semuanya buta terhadap order itu.

## 1. Keputusan yang diminta pemilik

### Keputusan 1 — Sumber kebenaran penugasan *(rekomendasi: legs = state sekarang, order_events = sejarah)*

- `order_legs` = **keadaan penugasan saat ini** (kurir siapa, fee berapa, status leg,
  SLA). Sudah dirancang ERD dan sudah dikonsumsi 4 lapisan.
- `order_events` = **sejarah penugasan append-only** (siapa, kapan, dari-status,
  ke-status, alasan). Sudah ada; tidak perlu tabel sejarah baru.
- **Menolak** denormalisasi `orders.courier_id` (Opsi B revisi 1): menciptakan dua
  sumber kebenaran yang harus disinkronkan, dan trigger earnings tetap membaca leg —
  drift antara keduanya adalah kelas bug yang sama yang sedang kita perbaiki.
- **Menolak** memakai `preferred_courier_id` sebagai penugasan: maknanya preferensi
  pelanggan, kolom mati tanpa pembaca.
- **Menolak** tabel assignment baru: menduplikasi peran leg + order_events.

### Keputusan 2 — Invarian ditegakkan di database, bukan hanya di kode *(rekomendasi: ya)*

Production-grade berarti tidak ada jalur kode yang bisa mengulang cacat ini senyap.
Migration menambahkan trigger/CHECK:

1. Order pada status aktif (`searching|accepted|driver_arrived|on_trip|preparing|picked_up|in_transit|assigned`)
   **wajib punya leg 1** — dilanggar = INSERT gagal, bukan diam.
2. Leg berstatus `assigned|picked_up|in_transit|delivering` **wajib** `courier_id NOT NULL`
   dan `assigned_at NOT NULL`.
3. Order `accepted|driver_arrived|on_trip` **wajib** leg-1 `courier_id NOT NULL`
   (kepemilikan selalu terbaca).
4. Leg tidak boleh membawa `courier_id` saat order masih `searching` (penugasan
   hanya lahir bersama transisi accept — satu tempat, satu transaksi).

### Keputusan 3 — Siapa yang boleh menulis leg *(rekomendasi: hanya boundary transisi)*

Semua perubahan leg (create saat create-order, assign saat accept, clear saat
ghost-release/reject, status saat picked_up/delivered) terjadi **di dalam transaksi
transisi order** yang sudah ada — bukan dari handler/service terpisah. Ini menutup
race dan menjamin order_events + leg selalu konsisten.

### Keputusan 4 — Multi-leg sekarang *(rekomendasi: leg 1 = leg eksekusi utama semua vertikal hari ini)*

Skema menampung 3 leg untuk multi-drop/relay masa depan; jangan membangun jalur
multi-leg sebelum fiturnya ada, tapi **jangan juga** mendesain ulang skema — leg 1
sudah cukup untuk semua vertikal yang hidup. Fitur multi-drop nanti tinggal mengisi
leg 2..3 dengan aturan yang sama.

### Keputusan 5 — Pemulihan utang data *(rekomendasi: backfill + rekonsiliasi berkala)*

1. Migration backfill: buat leg-1 untuk semua order pada status aktif yang belum
   punya leg; order terminal dibiarkan (leg tidak dibutuhkan untuk pembacaan, tapi
   earnings historis yang hilang perlu dikuantifikasi terpisah).
2. Pekerjaan rekonsiliasi (nightly / SQL check): order aktif tanpa leg, leg status
   yang menyimpang dari order status, leg `assigned` tanpa kurir → alert, bukan
   perbaikan senyap.
3. **Audit earnings historis**: order `completed/delivered` tanpa leg berarti
   `sync_courier_delivery_earning` tidak pernah jalan untuk mereka — perlu dihitung
   berapa earning kurir yang tertunggak dan apakah perlu settlement manual. Ini
   konsekuensi uang; minta keputusan pemilik apakah audit ini masuk lingkup sekarang.

### Keputusan 6 — Perbaikan kode yang menyertai *(tidak opsional bila Keputusan 1 disetujui)*

- Create repo: INSERT leg-1 dalam transaksi create.
- `transitionOrderTx`: guard keras — `request.CourierID != ""` dengan leg absen =
  **gagal eksplisit** (bukan no-op senyap seperti sekarang).
- Rewrite `GetActiveCourierOrder` dan fallback read di assign service ke leg
  (menghapus dua query ke kolom imajiner).
- No-show/cancel/detail tidak berubah — mereka sudah membaca read model yang benar.

## 2. Dampak per lapisan (Keputusan 1+2+3+5+6)

| Lapisan | Dampak |
|---|---|
| DB | 1 migration (backfill + 4 invarian trigger), 1 migration down |
| order-service | create repo, transition guard, 2 rewrite query; test integrasi per invarian |
| merchant-service, admin, web, Android, notifikasi | NO_IMPACT (mereka sudah membaca leg / kontrak tak berubah) |
| Earnings | Mulai mengalir benar untuk order baru; historis butuh audit (Keputusan 5.3) |
| Observability | Alert rekonsiliasi + metric leg/order drift |

## 3. Ringkasan pertanyaan untuk pemilik

1. Setujui **legs = state, order_events = sejarah** (Keputusan 1)?
2. Setujui **invarian ditegakkan di DB** dengan 4 aturan di Keputusan 2?
3. Penulisan leg hanya lewat boundary transisi (Keputusan 3)?
4. Leg 1 sebagai leg utama hari ini; multi-leg menunggu fiturnya (Keputusan 4)?
5. **Audit earnings historis** untuk order completed-tanpa-leg: masuk lingkup
   sekarang atau dicatat sebagai follow-up berbayar waktu?

Estimasi implementasi Keputusan 1–4 + 6: ± 2 hari termasuk migration, test invarian,
dan rekonsiliasi. Keputusan 5.3 (audit uang historis) terpisah dan bisa dikerjakan
paralel setelah backfill.
