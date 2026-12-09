# LANCAR/TEMBUS — Deep-Dive vs Standar Industri Global (Ride-Hailing, On-Demand, Darurat, Food)

**Tanggal:** 2026-12-07
**Baseline HEAD diverifikasi:** `a4b61c4c` (`staging`)
**Sifat:** analisis independen, baris-per-baris terhadap kode, bukan ringkasan dokumen.
Dokumen lama `docs/industry-parity-analysis-2026.md` (baseline `0591c284`) sudah basi di beberapa
titik (ml-service sudah bukan PoC); dokumen ini adalah superset yang mencerminkan HEAD sekarang.

---

## 1. Metode

Klaim di bawah hanya sah bila memenuhi salah satu:
- **PARITY** = ada alur end-to-end yang bisa dilacak route → service → domain → repository → tabel.
- **PARTIAL** = ada kode, tetapi dangkal, atau cakupannya lebih sempit dari benchmark.
- **GAP** = tidak ada route/service, atau hanya enum/kolom/PoC.

Angka yang dikutip adalah hasil pengukuran langsung pada working tree ini (bukan estimasi).

### Skala repo terukur

| Metrik | Nilai |
|---|---|
| Go LOC backend | 153.755 |
| Service Go | 13 (order 83.075 · merchant 22.486 · auth 14.118 · payment 12.564 · integration-gateway 6.904 · sisanya <3k) |
| Service non-Go | `api-gateway` (Node), `admin-service` (Node), `ml-service` (Python) |
| Migrasi SQL | 421 (`database/migrations`) + baseline |
| Test file Go | 277 (29 di antaranya `*integration_test.go`) |
| Evidence doc | 464 (`docs/task-evidence`) |
| Android Kotlin | courier 306 · customer 360 · merchant 118 file |
| Frontend | Next.js 16, 32 route page; merchant-web; admin-dashboard; landing-page |
| Coverage gate | order-service **21,0%**, frontend **13,1%**, auth 16,2%, payment 14,8% (mean 29,4%) |
| Build | `go build ./...` pada `routing-service` → **exit 0** (diverifikasi) |

---

## 2. Scorecard vs standar global

Skala: 1 = belum ada, 3 = cukup untuk skala kecil, 5 = setara Uber/Grab/Gojek/DoorDash.

| # | Kapabilitas | Standar industri | Nilai | Verdict |
|---|---|---:|---:|---|
| **RIDE-HAILING** ||||
| 1 | Dispatch scoring multi-faktor | 5 | **4** | PARITY |
| 2 | Chained / sequential offer | 5 | **4** | PARITY |
| 3 | Geo indexing (nearby supply) | 5 | **4** | PARITY |
| 4 | ETA prediction (ML) | 5 | **2** | PARTIAL |
| 5 | Surge / dynamic pricing ber-zona | 5 | **4** | PARITY |
| 6 | Supply positioning & driver incentives | 5 | **2** | PARTIAL |
| 7 | Trip lifecycle & cancellation policy | 5 | **4** | PARITY |
| 8 | Masked in-app calling | 4 | **1** | GAP |
| **ON-DEMAND DELIVERY** ||||
| 9 | Order state machine per-vertical | 5 | **5** | PARITY |
| 10 | Batching multi-order | 5 | **3** | PARTIAL |
| 11 | Courier onboarding, payout, insurance | 5 | **5** | PARITY |
| 12 | Idempotency + outbox | 5 | **5** | PARITY |
| 13 | Event backbone | 5 | **3** | PARTIAL |
| 14 | Real-time tracking fan-out | 5 | **4** | PARITY |
| 15 | 3PL fallback (JNE/J&T/AnterAja) | 4 | **5** | PARITY+ |
| **DARURAT / SAFETY** ||||
| 16 | SOS in-app | 5 | **4** | PARITY |
| 17 | Emergency contact & trip share | 5 | **4** | PARITY |
| 18 | Koneksi layanan darurat 112/911 | 5 | **1** | GAP |
| 19 | Safety agent callback + audio evidence | 5 | **2** | PARTIAL |
| 20 | Anti-fraud darurat (pricing protection) | 4 | **5** | PARITY+ |
| **FOOD** ||||
| 21 | Menu + variant + option | 5 | **5** | PARITY |
| 22 | Merchant acceptance & prep time | 5 | **4** | PARITY |
| 23 | Prep-time aware dispatch | 5 | **4** | PARITY |
| 24 | Ghost kitchen / fake order detection | 4 | **4** | PARITY |
| 25 | Search relevance & ranking | 5 | **3** | PARTIAL |
| **PLATFORM** ||||
| 26 | Observability (OTel, SLO, alert rules) | 5 | **4** | PARITY |
| 27 | Security (RBAC, audit, mTLS, rate limit, PII) | 5 | **4** | PARITY |
| 28 | Test coverage inti (money/dispatch) | 5 | **2** | PARTIAL |
| 29 | Multi-market / multi-currency foundation | 4 | **4** | PARITY |
| 30 | i18n | 3 | **4** | PARITY |

**Rata-rata tertimbang: 3,6 / 5** — di atas standar "on-demand startup skala nasional",
di bawah "global super-app".

---

## 3. Yang benar-benar setara industri (bukti kode)

### 3.1 Dispatch scoring — desainnya sama dengan pendekatan Uber/Grab

`backend/order-service/internal/domain/marketplace_intelligence.go:34-47`

```
ETAWeight 0.16 · DistanceWeight 0.10 · VehicleWeight 0.09 · CapabilityWeight 0.11
WorkloadWeight 0.10 · AcceptanceWeight 0.09 · CompletionWeight 0.09
MarketplaceWeight 0.10 · ReliabilityWeight 0.06 · FoodMatchingWeight 0.10
```

10 fitur ternormalisasi (jumlah bobot dinormalisasi lewat `Normalized()`), plus
`ApplyModelDispatchETA()` di baris 196 yang **menimpa skor ETA dengan prediksi model**
dan tetap menyimpan `model_version` + `decision_source` untuk audit. Ini pola
"rule score dengan ML overlay" yang persis dipakai Uber (rule-based dispatch + ML ETA)
dan Grab. Bukan hardcoded single-factor.

### 3.2 Chained dispatch dengan snapshot yang dibekukan

`backend/order-service/internal/domain/ride_dispatch.go`

- Precedence eksplisit `CHAINED > THRESHOLD_PICKUP > STANDARD` (baris 20-24) — match ke Grab "driver sedang trip, boleh di-chain".
- `DispatchDistanceBasis` menyimpan **basis jarak** yang dipakai saat offer (`chain_dropoff` vs `live_gps_at_offer`), dengan alasan tertulis di komentar: *"The basis is stored so a later GPS update cannot silently change the number the driver accepted."* Ini penyelesaian masalah fairness dispatch yang sering jadi bug produksi di platform besar.
- Offer lifecycle `offered → finalized | released | expired` + `reservation_expires_at` wajib ada untuk chained **offered** (baris 385-386) — mencegah double-booking driver.
- Semua jarak integer meter, bukan float, dan input negatif ditolak (`ErrRideDispatchInvalidInput`) — keputusan dispatch deterministik dan reproducible.

### 3.3 Geo stack

- PostGIS GIST: `idx_orders_pickup`, `idx_orders_dropoff`, `idx_courier_loc_spatial` (`database/migrations/00001_init_schema.sql:141-224`).
- Zone polygon resolution `ST_Covers(polygon, point::geography)` dengan `market_code` (`backend/routing-service/internal/routing/zone_resolver.go:19-27`).
- Redis GEO untuk nearby: `GeoAdd`/`GeoSearch` pada key `courier_locations` (`backend/order-service/internal/repository/redis_repository.go:90-98`).
- Partisi tabel lokasi: `20260708000001_fix_courier_locations_partitions.sql`, `20261125000001_partition_audit_and_proof_tables.sql`.

Ini stack geo yang sama dengan yang dipakai Gojek/Grab (PostGIS + Redis GEO), bukan in-memory loop.

### 3.4 Reliability: idempotency + outbox + circuit breaker

- `event_outbox` + `api_idempotency_keys` (dengan `UNIQUE(scope, actor_key, idempotency_key)` dan `state, locked_until`) di `database/migrations/20260522000001_scale_foundation_idempotency_outbox.sql`.
- Circuit breaker + retry HTTP per-provider: `backend/integration-gateway/internal/provider/{circuit_breaker,retry_http}.go`.
- Bulkhead per service di gateway: `api-gateway/dist/serviceResilience.js` (`mlBreaker`, `mlBulkhead`).
- 47 referensi rate-limit di backend.

Kombinasi outbox + idempotency key + bulkhead adalah **tiga dari empat** pola yang wajib
ada di platform pembayaran on-demand (yang keempat: saga kompensasi — lihat §4.5).

### 3.5 Real-time fan-out yang benar untuk scale-out

WebSocket handler tidak menyimpan state lokal: `h.eventBus.Subscribe(ctx, topic)`
(`websocket_handler.go:252`), dan `redisEventBus` memakai Redis Pub/Sub
(`infrastructure/eventbus/event_bus.go:20-49`). Ini pola "stateless socket node + Redis fan-out"
— bisa horizontal scale tanpa sticky session per room. Benar.

### 3.6 Penyelesaian darurat yang sadar-etika (di atas standar)

`backend/order-service/internal/service/dynamic_pricing.go:49-60`:

```go
case serviceCode == string(domain.CanonicalRideHailing):
    ceiling = 1.5
case strings.HasPrefix(serviceCode, "tambal_ban"), strings.HasPrefix(serviceCode, "towing"):
    // Emergency/roadside pricing is intentionally protected below ordinary
    // package experimentation to avoid exploiting urgent demand.
    ceiling = 1.20
```

Layanan darurat (tambal ban, towing) **dibatasi lebih rendah** (1,20) daripada ride (1,50),
dengan alasan tertulis anti-eksploitasi. Selain itu ada `ProtectedCapMultiplier` yang
independen dari `CeilingMultiplier`, sehingga eksperimen pricing tidak bisa menembus batas
perlindungan konsumen. Mayoritas kompetitor tidak punya guardrail ini secara eksplisit di kode.

### 3.7 Food: kedalaman katalog nyata

`merchant_menu_categories` → `merchant_menu_items` → `menu_item_variants` → `menu_item_variant_options`
(baseline SQL baris 12162-12504), plus `merchant_menu_item_schedules`, `food_inventory_reservations`,
`food_prep_worker` (FOOD-BIKE-022), `food_batch_worker` (FB-088), `scheduled_order_worker` (FB-123),
`ghost_detection_worker` (FOOD-BIKE-066), `sla_worker`. Ini bukan menu table tunggal — ini
model katalog yang sama dengan yang dipakai platform food delivery serius.

### 3.8 State machine eksplisit dan per-vertical

`order_state_machine.go` + `order_state_machine_ride.go` mendefinisikan transisi yang diizinkan
sebagai adjacency map literal (baris 62-78), termasuk `no_courier_found → searching` untuk retry
dan `*_cancelled_by_customer/driver/no_driver` terpisah. Actor authorization per transisi,
bukan `if status == X` tersebar di handler. Ini praktik yang benar.

---

## 4. Gap nyata (berurut dampak)

### 4.1 [P0] Test coverage inti jauh di bawah standar

`ci/coverage-thresholds.json` di-pin ke baseline terukur: order-service **20,9%**,
payment-service **14,7%**, auth-service **16,2%**. Untuk platform yang memindahkan uang dan
menentukan harga, benchmark industri adalah **70-85%** pada domain money/dispatch, dengan
gate lebih tinggi daripada rata-rata repo (bukan satu floor untuk seluruh service).

Catatan jujur: 29 integration test dan 277 test file menunjukkan budaya test ada, dan gate
di-pin ke angka riil (tidak dikarang). Tapi "gate PASS" di sini berarti "tidak turun dari 21%",
bukan "aman". Ini risiko terbesar di repo ini.

**Perbaikan:** floor terpisah per-paket, bukan per-service. Target realistis bertahap:
`service/pricing`, `service/order_create`, `domain/ride_dispatch`, `domain/delivery_batch`,
`service/refund`, `repository/postgres_order_transition` → 80% dulu, karena itu jalur uang.

### 4.2 [P0] Tidak ada koneksi ke layanan darurat (112/911) dan tidak ada SLA agen safety

`courier_sos_incidents`, `courier_sos_helpers`, `safety_emergency_contacts`, `safety_share_tokens`,
`safety_evidence` semuanya ada, dan `sos_service.go` melakukan geo-radius PostGIS 5 km →
push FCM ke maksimal 5 kurir terdekat. Itu **peer-help**, bukan **emergency response**.

Yang tidak ditemukan (grep negatif pada `backend`, `android-app`, `android-app-customer`):
- Tidak ada integrasi/telepon ke nomor darurat negara (112/110/119) atau handoff ke dispatch center.
- Tidak ada SLA timer yang meng-eskalasi insiden `broadcasted` ke admin/agen safety setelah N detik.
  `sos_service.go:166` hanya cek `Status == broadcasted`; tidak ada worker eskalasi.
- Tidak ada perekaman audio pra-insiden otomatis (standar Uber/Lyft/Gojek "safety recording").
- `safety_emergency_contacts` dipakai untuk kontak keluarga, bukan untuk otoritas.

Untuk domain "darurat" ini gap paling serius: SOS yang hanya memanggil rekan kurir
bisa memberi rasa aman yang tidak sesuai kemampuan sistem.

**Perbaikan:** (1) worker eskalasi `broadcasted → escalated_to_ops` dengan timer yang
diukur, (2) tombol panggil 112 via `ACTION_CALL`/`tel:` dengan nomor per-market,
(3) rekam audio lokal terenkripsi yang hanya diunggah saat SOS aktif, (4) SLA agen
safety yang masuk SLO dashboard.

### 4.3 [P1] "ML" masih model linear 2-koefisien

`backend/ml-service/internal/model/eta.py`:

```
DEFAULT_INTERCEPT_SECONDS = 180.0
DEFAULT_SECONDS_PER_METER = 0.143
```

"Trained by closed-form least squares" — artinya regresi linear satu fitur (jarak).
`ranking.py` = CTR dengan smoothing 20, `fraud.py` = 5 fitur + fallback rule.

Secara rekayasa ini **jujur dan benar** (metrik dideklarasikan sebelum dipakai, ada
fallback deterministik, ada registry + canary + drift monitor, ada timeout 2 detik di
`mlclient/dispatch_model.go:36`). Secara benchmark, Uber (DeepETA/Routenet) dan Grab
memakai model spatio-temporal dengan fitur lalu lintas real-time, turn-by-turn, dan
historis per-jam. Selisih akurasi ETA berjam-jam sibuk bisa 3-8 menit — itu berdampak
langsung ke kepuasan customer dan acceptance rate driver.

**Perbaikan:** fitur tambahan lebih penting daripada ganti model — jam-dalam-hari,
historis ETA per zone/OD-pair, lalu lintas provider, cuaca (surge worker sudah
mengonsumsi `weather`!). Gradient boosting di atas fitur itu sudah cukup mengejar
sebagian besar gap.

### 4.4 [P1] Batching masih greedy insertion, belum optimizer

`delivery_batch.go:230-252` — `TryFormDeliveryBatch` menerima seed lalu mencoba kandidat
satu per satu secara inkremental dan membuang yang melanggar kapasitas/arah/SLA.

Benchmark: DoorDash/Uber Eats memakai cheapest-insertion + routing solver, dengan
prediksi *savings* untuk memutuskan bundle vs solo. Greedy insertion bisa menghasilkan
bundle yang lebih mahal daripada alternatif yang tersedia, khususnya saat ada 3+ order
berebut satu kurir.

Catatan: pemisahan batching generik (`deliveryBatchWorker`, PARITY-2026-003) dari batching
food (`foodBatchWorker`) sudah benar — itu keputusan desain yang matang. Yang kurang adalah
optimalisasinya.

### 4.5 [P1] Event backbone RabbitMQ, bukan log terpartisi

Tidak ada Kafka/Redpanda di seluruh `backend` (grep `kafka` = 0 hasil). Yang ada:
RabbitMQ + `redisEventBus` + `event_outbox` + `datalake-worker`.

Untuk skala sekarang ini **cukup dan lebih murah dioperasikan**. Tapi ada tiga konsekuensi
yang akan menggigit saat volume naik: (a) tidak ada replay historis untuk melatih ulang
model, (b) tidak ada consumer group dengan offset terurut per partisi (ordering per
order_id harus dijamin manual), (c) `datalake-worker` harus menarik dari queue, bukan
membaca stream. Semua kompetitor di daftar benchmark memakai Kafka/Kinesis.

**Keputusan yang disarankan:** jangan migrasi sekarang. Tapi pastikan `event_outbox`
menyimpan payload penuh dan retensi panjang, supaya migrasi ke Kafka nanti hanya
perlu menambah producer, bukan backfill.

### 4.6 [P1] Tidak ada supply positioning / incentive engine

`surge_worker.go` menghitung multiplier per zone dari demand/supply/weather/acceptance/ETA
setiap 5 menit dan menyimpannya ke Redis `surge_multiplier:<zone>`. Itu **pricing**.
Yang tidak ada: arahan repositioning ke driver ("pergi ke Tebet, 12 order menunggu"),
quest/misi harian, atau bonus bertingkat. Grab/Gojek/Uber menjalankan ini sebagai
loop tertutup untuk menaikkan acceptance rate — dan acceptance rate sudah jadi fitur
di `DispatchScoringPolicy` (0.09), tapi tidak ada mekanisme yang **memperbaikinya**.

### 4.7 [P2] Pencarian & ranking relevansi

`backend/search-service` 1.713 LOC. Tidak ada vektor/embedding retrieval, tidak ada
learning-to-rank; ranking pakai CTR tersmoothing. Untuk food discovery, ini di bawah
standar (Meituan/DoorDash memakai embedding + LTR). Sudah tercatat sebagai
PARITY-2026-002 dan verdict-nya konsisten.

### 4.8 [P2] Masked voice calling tidak ada

Tidak ada VoIP/masking provider. Chat dalam aplikasi ada (`order_chats`, `chat_messages`,
`chat_service.go`), tetapi customer dan kurir tidak bisa saling telepon tanpa membuka
nomor asli. Grab/Gojek/Lalamove semuanya punya ini karena nomor asli = risiko privasi
dan vektor fraud. Ini gap privasi, bukan kenyamanan.

### 4.9 [P2] Hal kecil tapi menggigit

- `routing-service/internal/routing/selector.go:56` — pesan error user hardcoded Indonesia
  dengan komentar sendiri: `// This would ideally be translated via i18n`. i18n frontend
  sudah ada (`frontend/src/i18n/*`), backend belum.
- `ml-service` dikecualikan dari coverage gate (`"ml-service": "python -m unittest without coverage.py"`).
- `backend/api-gateway` dan `backend/admin-service` 0 LOC Go (Node) — bukan masalah, tapi
  coverage-nya terukur terpisah dan lebih rendah dari rata-rata.
- `go.mod` order-service mendeklarasikan `go 1.26.10`, sedangkan toolchain lokal `go1.24.3`.
  Build `routing-service` lolos; ini perlu diverifikasi ulang untuk order-service agar
  build CI tidak bergantung pada toolchain yang lebih baru dari developer.

---

## 5. Verdict per vertikal

### Ride-hailing — 3,6/5
Fondasinya (dispatch scoring, chained offer, snapshot fairness, surge ber-zona, state machine,
geo stack) setara desain Grab/Uber. Yang membuatnya belum "global" adalah ETA model
(linear) dan tidak adanya supply positioning. Untuk pasar Indonesia dengan armada awal,
ini sudah layak produksi.

### On-demand delivery — 4,0/5
Ini lini terkuat. Idempotency + outbox + circuit breaker + bulkhead + 3PL fallback
(JNE/J&T/AnterAja dengan status mapper dan webhook registry) adalah kombinasi yang
sering tidak dimiliki pemain lokal. Batching dan event backbone adalah batas atasnya.

### Darurat — 3,0/5
SOS peer-help + geo-radius + kontak darurat + pricing protection di atas rata-rata.
Tetapi tanpa jalur ke 112 dan tanpa SLA eskalasi agen, klaim "darurat" belum bisa
dipertanggungjawabkan ke pengguna. Ini yang harus dikerjakan sebelum fitur ini dipromosikan.

### Food — 3,8/5
Katalog (variant/option/schedule/inventory reservation), prep-time worker, batching,
ghost detection, SLA, scheduled order — ini kedalaman yang benar. Kekurangan di
discovery/ranking dan optimalitas batching.

---

## 6. Rekomendasi berurut (hanya yang berdampak)

1. **Floor coverage per-paket** untuk `pricing`, `order_create`, `ride_dispatch`,
   `delivery_batch`, `refund`, `postgres_order_transition` → 80%. Bukan per-service.
2. **Worker eskalasi SOS** + panggilan 112 per market + rekaman audio opt-in.
   Tanpa ini, jangan pasarkan vertikal darurat.
3. **Fitur ETA**, bukan ganti model: jam-dalam-hari, historis OD-pair, lalu lintas provider,
   cuaca (surge worker sudah ambil weather — pakai di ETA juga).
4. **Insertion heuristic dengan savings estimate** pada batching, ganti loop greedy.
5. **Simpan payload penuh di `event_outbox`** + retensi panjang, supaya migrasi Kafka
   nanti tidak butuh backfill.
6. **Supply positioning loop** minimal: push notifikasi zona panas + quest harian,
   ukur dampaknya ke `AcceptanceRate` yang sudah jadi fitur dispatch.
7. **Masked calling** lewat provider (Telnyx/Twilio proxy) — ini juga menutup vektor fraud.

---

## 7. Ringkasan satu paragraf

LANCAR bukan proyek yang "cuma CRUD dengan nama besar". Di tiga area ia benar-benar
mengikuti cara platform global membangun: dispatch scoring multi-faktor dengan ML overlay
dan audit `model_version`, reliability stack (outbox + idempotency key + circuit breaker +
bulkhead + Redis fan-out), dan katalog food berlapis. Yang membuatnya belum setara global
adalah hal-hal yang **tidak terlihat di demo**: cakupan test pada jalur uang (21%), model ETA
yang masih regresi linear dua koefisien, batching greedy, dan — paling serius untuk
positioning "darurat" — tidak adanya koneksi ke layanan darurat negara maupun SLA eskalasi
agen safety. Tiga item pertama adalah pekerjaan teknik biasa. Item keempat adalah utang
tanggung jawab produk.
