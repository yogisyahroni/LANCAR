# TEMBUS - Global Industry Parity Analysis 2026

**Date:** 2026-11-29
**Scope:** TEMBUS (repo folder `lancar`) dibandingkan dengan benchmark global industri on-demand delivery / marketplace super-app.
**Baseline commit:** `0591c284` (`origin/staging`)
**Nature:** analysis only. Dokumen ini tidak mengubah acceptance criteria master mana pun.

---

## 1. Metode

Perbandingan dilakukan pada level **perilaku sistem**, bukan pada level "tabel ada atau tidak".
Database live berisi 451 tabel, sehingga sebagian besar domain kapabilitas sudah punya schema.
Klaim "gap" di dokumen ini hanya sah bila memenuhi minimal satu dari:

1. Tidak ada route / service / handler yang melayani kapabilitas tersebut.
2. Ada kode, tetapi hanya berupa enum, kolom, atau PoC, tanpa alur end-to-end.
3. Ada alur, tetapi kedalamannya jauh di bawah benchmark (mis. ranking hardcoded, bukan retrieval).

Klaim "sudah ada" wajib menyebut bukti konkret (file, tabel, atau nilai enum).

### Benchmark yang dipakai

| Kelompok | Produk acuan |
|---|---|
| On-demand delivery super-app Asia Tenggara | Grab, Gojek |
| Food delivery global | Uber Eats, DoorDash, Deliveroo, Meituan |
| On-demand logistics / last-mile | Lalamove, Borzo, Stuart, Bolt Food |
| Marketplace dengan BNPL dan dompet | Grab (PayLater), Gojek (PayLater), Shopee (SPayLater) |

Yang dibandingkan adalah **kapabilitas yang dimiliki mayoritas pemain di segmen ini**, bukan fitur eksperimental satu pemain.

### Aturan bukti

Setiap baris gap menyebut bukti negatif (apa yang tidak ditemukan) atau bukti positif (apa yang ada tetapi dangkal).
Tidak ada angka atau statistik yang dikarang. Hitungan keyword adalah hasil `git grep` pada commit baseline.

---

## 2. Ringkasan Verdict

| # | Domain | Verdict |
|---|---|---|
| 1 | Order lifecycle, state machine, actor authorization | PARITY |
| 2 | Dispatch, matching, ETA, supply-demand | PARITY (deterministik), GAP (ML serving) |
| 3 | Live tracking, geo, routing | PARITY |
| 4 | Payments, ledger, settlement, reconciliation | PARITY (kedalaman), GAP (breadth metode) |
| 5 | Courier onboarding, payouts, insurance, tips | PARITY |
| 6 | Merchant operations, menu, inventory, POS/KDS | PARITY |
| 7 | Promo, voucher, loyalty, membership, referral | PARITY |
| 8 | Ads platform | PARITY |
| 9 | Safety, SOS, evidence, dispute | PARITY |
| 10 | Search & discovery | GAP (retrieval quality) |
| 11 | ML / personalisation | GAP (PoC only) |
| 12 | Batching / multi-order | GAP (food-only, 2 order) |
| 13 | Payment method breadth | GAP |
| 14 | BNPL / merchant financing | GAP |
| 15 | In-app masked voice calling | GAP |
| 16 | Android widget / live ongoing surface | GAP |
| 17 | Vertical breadth (grocery, pharmacy, retail, bills) | GAP |
| 18 | Dine-in / table reservation | GAP |
| 19 | AI support & merchant assistant | GAP |
| 20 | Accessibility conformance | GAP (belum diaudit tuntas) |
| 21 | Dark mode completeness | GAP (parsial) |
| 22 | i18n / localisation | PARITY (2 locale) |
| 23 | Observability, SLO, chaos, backup | PARITY |
| 24 | Security, fraud/risk engine, compliance, tax | PARITY |
| 25 | Developer platform (webhook, API key) | PARITY |

---

## 3. Domain yang Sudah Setara (jangan dibuat task baru)

Bagian ini penting agar backlog tidak diduplikasi. Semua item di bawah sudah punya TASK-ID
COMPLETE di `task-food-marketplace-parity-2026.md` atau `task-enterprise-grade-hardening-2026.md`.

| Kapabilitas | Bukti |
|---|---|
| Scheduled order | `backend/order-service/internal/domain/order.go:81-84`, `scheduled_order_worker`, `food_repository.go:1005-1031` (FB-123) |
| Membership | tabel `crm_membership_plans`, `food_membership_plans` |
| Referral | tabel `crm_referral_policies`, `referral_rewards` |
| Loyalty | tabel `loyalty_accounts`, `loyalty_ledger_entries`, `loyalty_tier_configs` |
| Ads + invalid traffic | `ads_billing_events`, `ads_invalid_traffic_reviews`, `ads_experiment_exposures` |
| Experimentation & feature flag | `experiments`, `experiment_assignments`, `experiment_exposures`, `feature_flags`, `feature_flag_logs` |
| Safety / SOS | `safety_incidents`, `courier_sos_incidents`, `courier_sos_helpers`, `safety_share_tokens`, `safety_emergency_contacts`, `safety_evidence` |
| Courier payout + reconciliation | 9 tabel `courier_payout_*` + `courier_payout_reconciliation_runs` |
| Insurance | `order_insurance`, `order_insurance_claims`, `courier_insurance` |
| Tips | `driver_tips` |
| Merchant ops | `merchant_operating_hours`, `merchant_operating_state_events`, `merchant_menu_item_schedules`, `merchant_onboarding_reviews`, `merchant_quality_review_events`, `food_inventory_reservations` |
| Chat & dispute | `order_chats`, `order_conversations`, `chat_messages`, `order_chat_read_receipts`, `dispute_chats` |
| Developer webhook | `developer_webhook_subscriptions`, `developer_webhook_deliveries` |
| Tax / e-Faktur | `tax_rules`, `tax_efaktur_exports`, `user_tax_profiles` |
| Dynamic pricing / surge | `backend/order-service/internal/service/dynamic_pricing.go`, tabel `dynamic_pricing_logs`, `pricing_configs`, `pricing_recommendations` |
| Halal metadata | kolom `merchants.halal_status`, `halal_cert_number`, `halal_expiry_date` |
| i18n foundation | `frontend/src/i18n/{config,content,format,messages,server}.ts` + `messages/{id-ID,en-US}.ts`; Android `res/values` + `res/values-en` |
| Android offline | Room + `CustomerResyncWorker` + `NetworkReliabilityPolicy` + `NetworkStatus` |
| Observability | SLO dashboard `tembus-slo`, `observability/slo.yaml`, promtool-verified alerts |

Catatan: `dynamic_pricing.go` dan `pricing_configs` membuktikan surge/dynamic pricing **sudah ada**,
meskipun kata `surge` hanya muncul di dokumen PRD dan skill, bukan di kode backend.

---

## 4. Gap Register (yang benar-benar belum setara)

### PARITY-2026-001 - Production model serving & lifecycle

**Benchmark:** Grab, Gojek, Uber Eats, DoorDash menjalankan model ETA, ranking, fraud, dan demand forecast
sebagai layanan inferensi produksi dengan registry, versioning, canary, dan drift monitoring.

**TEMBUS reality:** `backend/ml-service` adalah PoC. Isinya hanya `main.py` + `test_features.py`,
dengan `FastAPI(title="TEMBUS ML Service (PoC)", version="0.1.0")`. Endpoint hanya `/health`,
`/predict/fraud`, `/features/extract`. Logika fraud berbasis aturan: `speed_kmh > 120` memberi skor 0.6,
`location_jump_km > 5` memicu sinyal. Tidak ada model ETA terlatih, tidak ada ranking model,
tidak ada demand forecast, tidak ada dispatch optimisation, tidak ada price elasticity.
Service ini juga tidak dirutekan lewat `api-gateway`; di `docker-compose.yml:1077` ia hanya di-bind ke loopback.

**Yang sudah ada dan harus dipakai, bukan diulang:** `DATA-2026-102` (Feature Store / ML Ops Foundation,
COMPLETE), `PROD-2026-004` (Personalization Foundation, COMPLETE), `GLOB-2026-006`
(Marketplace intelligence, COMPLETE, 284 baris domain + 163 baris service).

**Gap sesungguhnya:** belum ada jalur dari feature store ke model terlatih ke inferensi online
yang dipakai keputusan order. Keputusan dispatch/ETA/ranking saat ini deterministik dan rule-based.

### PARITY-2026-002 - Hybrid search retrieval & ranking quality

**Benchmark:** marketplace global memakai full-text + trigram + vector hybrid retrieval dengan
learning-to-rank dan personalisation di atasnya.

**TEMBUS reality:** `backend/search-service/internal/repository/postgres.go:188-194` memberi ranking
hardcoded `"organic-v1"` dengan boost untuk promoted item. Tidak ditemukan `pg_trgm`, `tsvector`,
embedding, atau sinyal personalisasi di jalur ranking.

**Sudah ada:** `SEARCH-2026-004` dan `FOOD-2026-014` (Discovery/ranking) COMPLETE, `FOOD-2026-022`
(Personalized ranking) COMPLETE. Jadi kontrak dan plumbing ada; yang belum ada adalah
kualitas retrieval di lapisan database.

### PARITY-2026-003 - Cross-vertical multi-order batching

**Benchmark:** Grab, Gojek, DoorDash menumpuk beberapa order dalam satu perjalanan kurir lintas vertikal
(makanan + paket + belanja) dengan constraint kapasitas, arah, dan SLA per order.

**TEMBUS reality:** tabel `food_batches` hanya punya `order_a_id` dan `order_b_id`
(tepat dua order), khusus food, dengan `merchant_id` sebagai kunci. `batch_dispatch` dan `multi_order`
memiliki 0 hit di seluruh repo. `order_consolidation.go` adalah pemecahan god-file, bukan batching.

**Sudah ada:** `GLOB-2026-006` mencakup "batching compatibility" pada level keputusan matching food.
Yang belum ada adalah model batch generik lintas vertikal dengan kapasitas dan SLA.

### PARITY-2026-004 - Payment method breadth

**Benchmark:** Grab, Gojek, Shopee mendukung kartu, VA multi-bank, gerai retail, QRIS multi-acquirer,
dompet, dan direct debit, biasanya lewat 4 atau lebih kanal akuirer.

**TEMBUS reality:** hanya Midtrans dan Xendit
(`backend/payment-service/cmd/api/main.go:104`, `internal/handler/webhook_handler.go:22`).
Tidak ada Doku, Nicepay, atau Duitku.

**Sudah ada:** `PAYPLAT` (7/10 COMPLETE) menutup ledger, settlement, rekonsiliasi, dan health provider.
Yang belum ada adalah cakupan kanal pembayaran itu sendiri.

### PARITY-2026-005 - BNPL / paylater dan merchant working capital

**Benchmark:** Grab PayLater, Gojek PayLater, SPayLater adalah produk inti untuk keranjang besar.

**TEMBUS reality:** `paylater` 0 hit, `bnpl` 0 hit di seluruh repo. Tidak ada tabel, route, atau
provider BNPL. `PAYPLAT` dan `ECON` tidak mencakup produk kredit.

### PARITY-2026-006 - In-app masked voice calling (VoIP)

**Benchmark:** Grab dan Gojek menyediakan panggilan suara tertutup di dalam aplikasi antara
pelanggan dan kurir tanpa membocorkan nomor telepon.

**TEMBUS reality:** `masked_call` hanya muncul sebagai nilai enum kanal komunikasi
(`backend/order-service/internal/domain/communication.go:39`,
`backend/admin-service/src/services/orderCommunication.ts:66`). `webrtc` 0 hit, `voice_call` 0 hit.
Tidak ada signalling, TURN/STUN, atau media relay.

**Sudah ada:** `COMM` (10/10 COMPLETE) menutup chat, notifikasi, dan preferensi kanal.

### PARITY-2026-007 - Android home-screen widget & live ongoing surface

**Benchmark:** Grab, Gojek, Uber Eats memasang widget home screen untuk status order dan
ongoing notification / Live Activity yang bisa dilacak tanpa membuka aplikasi.

**TEMBUS reality:** `appwidget`, `GlanceAppWidget`, `LiveActivity` masing-masing 0 hit.
Tracking hanya tersedia di dalam aplikasi dan lewat halaman web `/track/[token]`.

### PARITY-2026-008 - Vertical breadth: grocery, pharmacy, retail, bills/PPOB

**Benchmark:** super-app regional sudah menambahkan grocery, pharmacy, retail, dan tagihan/PPOB
di atas fondasi food dan parcel.

**TEMBUS reality:** CHECK constraint `orders.service_category` hanya mengizinkan
`package_on_demand`, `food`, `tambal_ban`, `aggregator`, `towing`. Tidak ada kategori
grocery, pharmacy, retail, atau bills. `ppob` hanya 4 hit insidental, tanpa tabel atau route.
Tidak ada tabel bergenre grocery/pharmacy/retail di 451 tabel live.

**Sudah ada:** fondasi merchant, menu, inventory reservation, dan quote yang bisa dipakai ulang.
Gap-nya adalah model katalog dan fulfillment untuk vertikal baru, bukan fondasi marketplace.

### PARITY-2026-009 - Dine-in / table reservation

**Benchmark:** Meituan, Grab (dine-in), dan OpenTable-class fitur menyediakan reservasi meja
dan pemesanan di tempat.

**TEMBUS reality:** `dine_in` 0 hit, `dinein` 0 hit, `table_booking` 0 hit. `reservation` 105 hit
tetapi seluruhnya merujuk pada inventory reservation dan campaign reservation, bukan meja.

### PARITY-2026-010 - AI customer support & merchant assistant

**Benchmark:** pada 2026 mayoritas marketplace besar menjalankan agen AI untuk tier-1 support
dan asisten merchant (menu, harga, promosi, insight).

**TEMBUS reality:** tidak ada integrasi LLM di backend. Pencarian `openai|anthropic|gemini|llm|chatbot`
pada `backend` hanya menghasilkan file test, lockfile, dan aset gambar, bukan implementasi.
Support masih berbasis chat manusia (`order_chats`, `dispute_chats`) dan `admin-service` broadcast.

### PARITY-2026-011 - Accessibility conformance closure

**Benchmark:** aplikasi marketplace global menargetkan WCAG 2.1 AA untuk web dan TalkBack/VoiceOver
yang terverifikasi perangkat untuk mobile.

**TEMBUS reality:** `artifacts/customer-mobile-uiux-audit-2026/05-accessibility-findings.md` mencatat
**112 `contentDescription = null` di 37 file**, dan menyatakan sendiri bahwa
"Device/TalkBack verification is blocked on emulator (Phase 4 cannot be honestly completed statically)".
Web punya 62 file dengan `aria-`/`role=`, tetapi tidak ada bukti audit kontras dan keyboard end-to-end.
`admin-dashboard/e2e/accessibility.spec.ts` ada, namun cakupannya hanya admin.

**Catatan penting:** ini gap yang **bisa dikerjakan lokal** dengan emulator yang sudah tersedia
(`Pixel_6_Pro_customer`), bukan blocker eksternal.

### PARITY-2026-012 - Dark mode completeness

**Benchmark:** Grab, Gojek, Uber Eats menyediakan dark mode penuh dan konsisten di semua surface.

**TEMBUS reality:** hanya 9 file di `frontend/src` memakai varian `dark:`. Android punya
`darkColorScheme` di `ui/theme/Theme.kt`, tetapi tidak ada `values-night` dan tidak ada bukti
seluruh layar teruji. `VISUAL-2026-002` (Semantic color/token contract for both Light and Dark)
sudah COMPLETE pada level token, sehingga gap-nya adalah penerapan token ke seluruh layar.

---

## 5. Yang Sengaja Tidak Dijadikan Task

| Item | Alasan |
|---|---|
| Carbon emission tracking / offset | Diferensiasi, bukan standar wajib segmen. `carbon` 2 hit. Tidak menghalangi parity operasional. |
| EV charging network | Bukan bagian lini bisnis TEMBUS saat ini (delivery + towing + tambal ban). |
| Multi-currency runtime | Sudah dicakup `GLOB-2026-002` (COMPLETE) pada level model. Aktivasi pasar baru masuk `GLOB-2026-014` release gate. |
| Locale tambahan di luar `id-ID` / `en-US` | Fondasi i18n ada dan dua locale sudah terpasang. Menambah locale adalah keputusan ekspansi pasar, bukan gap parity. |
| Live Activity iOS | TEMBUS belum punya klien iOS. Yang relevan adalah Android ongoing surface (PARITY-2026-007). |
| Voice ordering / conversational commerce | Belum menjadi standar wajib segmen; bergantung pada PARITY-2026-010. |
| Marketplace multi-vendor retail catalog penuh | Tercakup sebagai ruang lingkup PARITY-2026-008, bukan task terpisah. |

---

## 6. Gap vs Backlog yang Sudah Ada

Sebagian gap di atas **bersinggungan** dengan task yang sudah ada tetapi belum tuntas.
Untuk itu setiap task baru menyebut task lama yang harus diselesaikan lebih dulu atau dipakai ulang.

| Gap baru | Task lama yang bersinggungan | Status lama |
|---|---|---|
| PARITY-2026-001 | `DATA-2026-102`, `PROD-2026-004`, `GLOB-2026-006` | COMPLETE (fondasi) |
| PARITY-2026-002 | `SEARCH-2026-004`, `FOOD-2026-014`, `FOOD-2026-022` | COMPLETE (kontrak) |
| PARITY-2026-003 | `GLOB-2026-006` | COMPLETE (food matching) |
| PARITY-2026-004 | `PAYPLAT-*` | 7/10 COMPLETE |
| PARITY-2026-008 | `FOOD-*`, `MERCH-*`, `GLOB-2026-001` | COMPLETE (fondasi) |
| PARITY-2026-011 | `QA-*`, `VISUAL-*` | COMPLETE (tooling) |
| PARITY-2026-012 | `VISUAL-2026-002`, `DS-2026-002` | COMPLETE (token) |

Tidak ada task baru yang menggantikan atau menaikkan acceptance criteria task lama.
Task baru hanya menambah kapabilitas yang belum punya pemilik di backlog mana pun.

---

## 7. Prioritas yang Diusulkan

| Prioritas | Task | Alasan |
|---|---|---|
| P0 | PARITY-2026-011 | Aksesibilitas adalah risiko kepatuhan dan bisa dikerjakan lokal sekarang. |
| P0 | PARITY-2026-001 | Dispatch/ETA/ranking saat ini deterministik; ini pembeda utama efisiensi biaya. |
| P1 | PARITY-2026-002 | Ranking hardcoded membatasi konversi dan monetisasi ads. |
| P1 | PARITY-2026-004 | Breadth pembayaran langsung memengaruhi conversion rate checkout. |
| P1 | PARITY-2026-003 | Batching menurunkan biaya per order, dampak langsung ke unit economics. |
| P1 | PARITY-2026-012 | Dark mode parsial terlihat sebagai produk setengah jadi. |
| P2 | PARITY-2026-005 | BNPL butuh mitra pembiayaan dan keputusan bisnis. |
| P2 | PARITY-2026-006 | VoIP butuh penyedia media relay. |
| P2 | PARITY-2026-007 | Widget menaikkan retensi, bukan blocker operasional. |
| P2 | PARITY-2026-008 | Ekspansi vertikal adalah keputusan bisnis. |
| P3 | PARITY-2026-009 | Dine-in di luar fokus delivery saat ini. |
| P3 | PARITY-2026-010 | AI support bergantung pada keputusan biaya dan tata kelola data. |

---

## 8. Batasan Analisis

1. Perbandingan dilakukan dari dalam repo: kode, migration, tabel live, dan dokumen.
   Perilaku produk kompetitor tidak diuji langsung; acuan adalah kapabilitas yang terdokumentasi publik.
2. Hitungan keyword adalah indikator, bukan bukti final. Setiap klaim negatif sudah diverifikasi
   dengan pemeriksaan kedua (file, constraint, atau route) sebelum dimasukkan ke register.
3. Status task lama diambil dari frontmatter `docs/task-evidence/<TASK-ID>.md`, bukan dari checkbox master.
4. Dokumen ini tidak menilai kualitas UI secara visual. Penilaian visual ada di `artifacts/` dan `VISUAL-*`.
5. Kapabilitas yang statusnya BLOCKED karena alasan staging/provider (mis. `AGG`, `PKG`, `CORE`)
   tidak dihitung sebagai gap parity produk, karena gap-nya bersifat verifikasi lingkungan.
