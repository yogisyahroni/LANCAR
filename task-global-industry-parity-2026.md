# Task - TEMBUS Global Industry Parity 2026

**Status:** OPEN
**Priority:** P0 -> P3
**Baseline branch:** `staging`
**Baseline commit:** `0591c284`
**Scope:** Menutup gap kapabilitas yang belum punya pemilik di backlog mana pun, dibandingkan dengan benchmark global on-demand delivery / marketplace super-app.

Referensi analisis: `docs/industry-parity-analysis-2026.md`.
Master lain tetap berlaku dan **tidak digantikan**:
`task-food-marketplace-parity-2026.md` (parity utama) dan `task-enterprise-grade-hardening-2026.md` (hardening).

## Cara Pakai

- Semua checkbox tetap kosong sampai implementasi, test, observability, dan acceptance criteria benar-benar selesai.
- Setiap TASK-ID wajib punya evidence di `docs/task-evidence/<TASK-ID>.md` dan lulus
  `python scripts/tasks/validate_task_evidence.py --master task-global-industry-parity-2026.md`.
- REALITY-2026-003 dan REALITY-2026-011 wajib PASS untuk COMPLETE.
- Namespace `PARITY` dipakai karena belum terpakai. Namespace yang sudah dipakai master lain:
  FOOD, ADMEXP, ADS, APP, GLOB, AGG, SECPLAT, COURIER, REALITY, DS, ECON, CRM, SAFE, PAYPLAT,
  MERCH, MOBILE, COMM, GEO, SEARCH, REP, QA, CORE, PKG, TOW, OPS, SEC, TIRE, HYGIENE, REL, DX,
  VISUAL, PERF, PROD, UX, DATA, ICON, WEB, OBS.
- Task di sini **tidak menaikkan** acceptance criteria task lama. Task lama yang bersinggungan
  disebut sebagai dependency atau sumber reuse.
- Gap yang bersifat verifikasi lingkungan (staging, provider, cloud) bukan bagian master ini.
  Itu tetap release follow-up di master asalnya.

---

# 1. KECERDASAN MARKETPLACE

## PARITY-2026-001 - Production model serving & lifecycle [P0]

**Benchmark:** Grab, Gojek, Uber Eats, DoorDash menjalankan ETA, ranking, fraud, dan demand forecast
sebagai layanan inferensi produksi dengan registry, versioning, canary, dan drift monitoring.

**Reality saat ini:** `backend/ml-service` adalah PoC (`FastAPI(title="TEMBUS ML Service (PoC)", version="0.1.0")`),
hanya `/health`, `/predict/fraud`, `/features/extract`. Fraud berbasis aturan (`speed_kmh > 120` -> 0.6,
`location_jump_km > 5`). Tidak dirutekan lewat `api-gateway`; hanya loopback di `docker-compose.yml:1077`.

**Reuse, jangan ulang:**
- `DATA-2026-102` Feature Store / ML Ops Foundation (COMPLETE)
- `PROD-2026-004` Personalization Foundation (COMPLETE)
- `GLOB-2026-006` Marketplace intelligence (COMPLETE)

**Files to edit**
- `backend/ml-service/main.py`
- `backend/ml-service/Dockerfile`
- `backend/ml-service/requirements.txt`
- `docker-compose.yml`
- `backend/api-gateway` (routing ML hanya untuk endpoint internal)

**Recommended new files**
- `backend/ml-service/internal/model/registry.py`
- `backend/ml-service/internal/model/eta.py`
- `backend/ml-service/internal/model/ranking.py`
- `backend/ml-service/internal/model/fraud.py`
- `backend/ml-service/internal/service/inference.py`
- `backend/ml-service/internal/service/monitor.py`
- `backend/ml-service/tests/test_inference.py`
- `database/migrations/<ts>_ml_model_registry.sql`

**Checklist**
- [ ] Model registry menyimpan versi model, metrik evaluasi, dataset referensi, dan status (`staging`, `production`, `retired`).
- [ ] ETA model dilatih dari data historis order dan dievaluasi dengan metrik error yang dideklarasikan sebelum dipakai.
- [ ] Ranking model dilatih dari data eksposur dan konversi, dengan evaluasi offline yang dilaporkan.
- [ ] Fraud model memakai fitur dari feature store, bukan aturan hardcoded, dan tetap menyediakan fallback rule-based saat model tidak tersedia.
- [ ] Inferensi online punya target latency terdokumentasi dan diukur, dengan timeout serta fallback deterministik.
- [ ] Canary atau shadow mode tersedia: model baru berjalan paralel sebelum menggantikan produksi.
- [ ] Drift monitoring membandingkan distribusi fitur produksi dengan dataset referensi dan memicu alert saat melewati ambang.
- [ ] Setiap keputusan dispatch/ETA/ranking mencatat `model_version` dan `decision_source` agar dapat diaudit.
- [ ] Rollback ke versi model sebelumnya terbukti lewat test.
- [ ] Tidak ada kebocoran data pribadi ke artefak model, log, atau metrik.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-001.md`.

**Acceptance:** minimal satu model (ETA atau ranking) melayani trafik nyata lewat gateway dengan registry, canary, drift alert, dan rollback yang terbukti.

---

## PARITY-2026-002 - Hybrid search retrieval & ranking quality [P1]

**Benchmark:** marketplace global memakai hybrid retrieval (full-text + trigram + vector) dengan
learning-to-rank dan personalisation di atasnya.

**Reality saat ini:** `backend/search-service/internal/repository/postgres.go:188-194` memberi ranking
hardcoded `"organic-v1"` plus boost promoted item. Tidak ada `pg_trgm`, `tsvector`, embedding,
atau sinyal personalisasi di jalur ranking.

**Reuse:** `SEARCH-2026-004`, `FOOD-2026-014`, `FOOD-2026-022` (COMPLETE, kontrak dan plumbing).

**Files to edit**
- `backend/search-service/internal/repository/postgres.go`
- `backend/search-service/internal/service/search.go`
- `backend/search-service/internal/domain/search.go`

**Recommended new files**
- `database/migrations/<ts>_search_indexes.sql`
- `backend/search-service/internal/repository/retrieval_test.go`
- `backend/search-service/internal/service/ranking_test.go`

**Checklist**
- [ ] Index retrieval dibuat dengan migration: trigram untuk toleransi typo, `tsvector` untuk full-text, dan kolom embedding bila vector search dipakai.
- [ ] Query memakai hybrid scoring (lexical + fuzzy + vector) dengan bobot yang dapat dikonfigurasi, bukan `organic-v1` hardcoded.
- [ ] Typo dan variasi ejaan Bahasa Indonesia menghasilkan hasil relevan pada test yang dideklarasikan.
- [ ] Personalisasi memakai sinyal riwayat order dan preferensi tanpa membocorkan data lintas pengguna.
- [ ] Promoted item tetap punya slot terdokumentasi dan tidak menenggelamkan hasil organik secara tidak wajar.
- [ ] Evaluasi relevansi diukur dengan metrik yang dideklarasikan (mis. precision@k) pada query set tetap.
- [ ] Fallback ke ranking organik saat index atau model tidak tersedia.
- [ ] Latency pencarian diukur dan tidak melewati target yang dideklarasikan.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-002.md`.

**Acceptance:** hasil pencarian untuk query nyata membaik terhadap baseline `organic-v1` pada query set tetap, dengan metrik yang dilaporkan dan dapat diulang.

---

## PARITY-2026-003 - Cross-vertical multi-order batching [P1]

**Benchmark:** Grab, Gojek, DoorDash menumpuk beberapa order dalam satu perjalanan kurir lintas vertikal
dengan constraint kapasitas, arah, dan SLA per order.

**Reality saat ini:** `food_batches` hanya punya `order_a_id` dan `order_b_id` (tepat dua order),
khusus food, dikunci `merchant_id`. `batch_dispatch` dan `multi_order` 0 hit.
`order_consolidation.go` adalah pemecahan god-file, bukan batching.

**Reuse:** `GLOB-2026-006` (batching compatibility pada level matching food).

**Files to edit**
- `backend/order-service/internal/service/matching_service.go`
- `backend/order-service/internal/service/food_batch_service.go`
- `backend/order-service/internal/repository/food_batch_repository.go`
- `backend/order-service/internal/domain/order.go`

**Recommended new files**
- `database/migrations/<ts>_delivery_batch_generic.sql`
- `backend/order-service/internal/domain/delivery_batch.go`
- `backend/order-service/internal/service/batch_planner.go`
- `backend/order-service/internal/service/batch_planner_test.go`

**Checklist**
- [ ] Model batch generik mendukung lebih dari dua order dan lebih dari satu vertikal.
- [ ] Constraint kapasitas (berat, volume, jumlah titik) ditegakkan di server, bukan hanya di klien.
- [ ] Constraint arah dan jarak antar titik ditegakkan saat pembentukan batch.
- [ ] SLA per order dipertahankan: penambahan order ke batch tidak boleh melanggar ETA janji order yang sudah ada.
- [ ] Biaya kurir dialokasikan per order dalam batch dengan aturan yang terdokumentasi dan dapat direkonsiliasi.
- [ ] Pembatalan atau kegagalan satu order dalam batch tidak merusak order lain.
- [ ] Batching dapat dimatikan per vertikal dan per pasar lewat konfigurasi.
- [ ] Test membuktikan penolakan batch yang melanggar kapasitas, arah, atau SLA.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-003.md`.

**Acceptance:** satu perjalanan kurir dapat membawa order dari minimal dua vertikal berbeda tanpa melanggar SLA dan tanpa salah alokasi biaya.

---

# 2. PEMBAYARAN & PEMBIAYAAN

## PARITY-2026-004 - Payment method breadth [P1]

**Benchmark:** kartu, VA multi-bank, gerai retail, QRIS multi-acquirer, dompet, dan direct debit,
biasanya lewat empat kanal akuirer atau lebih.

**Reality saat ini:** hanya Midtrans dan Xendit
(`backend/payment-service/cmd/api/main.go:104`, `internal/handler/webhook_handler.go:22`).
Tidak ada Doku, Nicepay, atau Duitku.

**Reuse:** `PAYPLAT-*` (ledger, settlement, rekonsiliasi, provider health).

**Files to edit**
- `backend/payment-service/cmd/api/main.go`
- `backend/payment-service/internal/handler/webhook_handler.go`
- `backend/payment-service/internal/service/payment_service.go`
- `backend/payment-service/internal/domain/payment.go`

**Recommended new files**
- `backend/payment-service/internal/provider/<provider>.go` (satu adapter per provider baru)
- `backend/payment-service/internal/provider/<provider>_test.go`
- `database/migrations/<ts>_payment_channel_catalog.sql`

**Checklist**
- [ ] Katalog metode pembayaran didefinisikan sebagai data, bukan kondisi hardcoded di handler.
- [ ] Minimal satu akuirer tambahan terintegrasi penuh: create, callback, status query, refund.
- [ ] Verifikasi signature callback per provider dilakukan dengan test yang membuktikan penolakan signature salah.
- [ ] Status provider dipetakan ke status kanonik, termasuk penanganan status `UNKNOWN`.
- [ ] Idempotency berlaku lintas provider sehingga retry tidak menciptakan pembayaran ganda.
- [ ] Metode yang tidak tersedia untuk suatu pasar tidak ditampilkan ke pengguna.
- [ ] Provider health dan fallback antar provider terbukti lewat test.
- [ ] Raw payload provider disimpan sesuai kebijakan retensi dan tanpa data sensitif yang dilarang.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-004.md`.

**Acceptance:** minimal tiga provider aktif dengan alur create, callback, refund, dan rekonsiliasi yang terbukti, tanpa perubahan pada ledger kanonik.

---

## PARITY-2026-005 - BNPL / paylater dan merchant working capital [P2]

**Benchmark:** Grab PayLater, Gojek PayLater, SPayLater adalah produk inti untuk keranjang besar.

**Reality saat ini:** `paylater` 0 hit, `bnpl` 0 hit. Tidak ada tabel, route, atau provider.

**Catatan:** butuh mitra pembiayaan dan keputusan bisnis. Implementasi lokal tetap bisa mencapai
kontrak, eligibility, dan pencatatan tanpa mitra aktif.

**Files to edit**
- `backend/payment-service/internal/domain/payment.go`
- `backend/order-service/internal/service/order_create.go`

**Recommended new files**
- `database/migrations/<ts>_bnpl_foundation.sql`
- `backend/payment-service/internal/service/bnpl_service.go`
- `backend/payment-service/internal/service/bnpl_service_test.go`
- `backend/payment-service/internal/provider/bnpl/<partner>.go`

**Checklist**
- [ ] Model data BNPL mencakup limit, tenor, bunga atau biaya, jadwal angsuran, dan status pinjaman.
- [ ] Eligibility ditentukan server-side dari aturan yang dapat dikonfigurasi, bukan dari klien.
- [ ] BNPL sebagai metode pembayaran terhubung ke ledger kanonik tanpa membuat sumber kebenaran kedua.
- [ ] Pencairan dana ke merchant tercatat terpisah dari kewajiban pelanggan.
- [ ] Angsuran yang gagal masuk ke alur penagihan yang terdokumentasi.
- [ ] Pembatalan atau refund order membalik jadwal angsuran secara konsisten.
- [ ] Kontrak adapter mitra didefinisikan sehingga mitra dapat ditukar tanpa mengubah domain.
- [ ] Test membuktikan invarian saldo: total angsuran = pokok + biaya, dan ledger seimbang.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-005.md`.

**Acceptance:** BNPL berjalan end-to-end dengan mitra sandbox atau simulator resmi, dengan invarian ledger terbukti dan refund yang konsisten.

---

# 3. KOMUNIKASI & PERANGKAT

## PARITY-2026-006 - In-app masked voice calling (VoIP) [P2]

**Benchmark:** Grab dan Gojek menyediakan panggilan suara tertutup di dalam aplikasi antara
pelanggan dan kurir tanpa membocorkan nomor telepon.

**Reality saat ini:** `masked_call` hanya nilai enum kanal
(`backend/order-service/internal/domain/communication.go:39`,
`backend/admin-service/src/services/orderCommunication.ts:66`). `webrtc` 0 hit, `voice_call` 0 hit.

**Reuse:** `COMM-*` (chat, notifikasi, preferensi kanal).

**Files to edit**
- `backend/order-service/internal/domain/communication.go`
- `backend/order-service/internal/service/communication_service.go`
- `backend/api-gateway` (signalling route)

**Recommended new files**
- `backend/order-service/internal/service/voice_session_service.go`
- `backend/order-service/internal/service/voice_session_service_test.go`
- `database/migrations/<ts>_voice_sessions.sql`
- `android-app-customer/.../voice/VoiceCallManager.kt`

**Checklist**
- [ ] Sesi panggilan dibuat server-side dengan token berumur pendek dan terikat pada order serta kedua pihak.
- [ ] Nomor telepon asli tidak pernah dikirim ke klien dalam bentuk apa pun.
- [ ] Signalling berjalan lewat kanal terautentikasi dan ditolak untuk pihak di luar order.
- [ ] Panggilan berakhir otomatis saat order selesai atau sesi kedaluwarsa.
- [ ] Log dan metrik mencatat durasi serta kegagalan tanpa merekam isi panggilan.
- [ ] Penolakan dan fallback (mis. chat) bekerja saat media relay tidak tersedia.
- [ ] Test membuktikan token kedaluwarsa dan token milik order lain ditolak.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-006.md`.

**Acceptance:** panggilan suara pelanggan ke kurir berjalan di dalam aplikasi dengan nomor tersamarkan dan otorisasi per order yang terbukti.

---

## PARITY-2026-007 - Android home-screen widget & live ongoing surface [P2]

**Benchmark:** Grab, Gojek, Uber Eats memasang widget home screen dan ongoing notification /
Live Activity yang bisa dilacak tanpa membuka aplikasi.

**Reality saat ini:** `appwidget`, `GlanceAppWidget`, `LiveActivity` masing-masing 0 hit.
Tracking hanya di dalam aplikasi dan halaman web `/track/[token]`.

**Files to edit**
- `android-app-customer/app/src/main/AndroidManifest.xml`
- `android-app-customer/app/src/main/java/com/tembus/customer/ui/MainActivity.kt`
- `android-app-customer/app/build.gradle.kts`

**Recommended new files**
- `android-app-customer/app/src/main/java/com/tembus/customer/widget/OrderStatusWidget.kt`
- `android-app-customer/app/src/main/java/com/tembus/customer/widget/OrderStatusWorker.kt`
- `android-app-customer/app/src/main/res/xml/order_status_widget_info.xml`
- `android-app-customer/app/src/main/java/com/tembus/customer/notification/OngoingOrderNotification.kt`

**Checklist**
- [ ] Widget menampilkan status order aktif dan waktu perkiraan tiba.
- [ ] Widget memperbarui dirinya lewat worker dengan interval yang menghormati batas baterai dan kuota sistem.
- [ ] Widget menampilkan keadaan kosong yang jelas saat tidak ada order aktif.
- [ ] Ongoing notification menampilkan progres dan membuka layar tracking yang benar saat ditekan.
- [ ] Ongoing notification berhenti saat order selesai, dibatalkan, atau kedaluwarsa.
- [ ] Widget dan notification tidak menampilkan data pribadi yang tidak perlu di layar kunci.
- [ ] Perilaku terverifikasi pada emulator dengan screenshot dan `uiautomator dump`.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-007.md`.

**Acceptance:** widget home screen dan ongoing notification menampilkan status order nyata dan terverifikasi di emulator, termasuk keadaan kosong dan keadaan selesai.

---

# 4. PERLUASAN VERTIKAL

## PARITY-2026-008 - Vertical breadth: grocery, pharmacy, retail, bills/PPOB [P2]

**Benchmark:** super-app regional menambahkan grocery, pharmacy, retail, dan tagihan/PPOB
di atas fondasi food dan parcel.

**Reality saat ini:** CHECK `orders.service_category` hanya mengizinkan `package_on_demand`,
`food`, `tambal_ban`, `aggregator`, `towing`. Tidak ada kategori grocery, pharmacy, retail, atau bills.
`ppob` 4 hit insidental tanpa tabel atau route.

**Catatan:** ini keputusan bisnis. Implementasi lokal dapat mencapai katalog, fulfillment,
dan kontrak tanpa komitmen mitra.

**Files to edit**
- `database/migrations/<ts>_order_service_category_vertical.sql`
- `backend/order-service/internal/domain/order.go`
- `backend/order-service/internal/service/quote_service.go`
- `backend/search-service/internal/domain/search.go`

**Recommended new files**
- `backend/order-service/internal/domain/vertical_catalog.go`
- `backend/order-service/internal/service/vertical_quote_service.go`
- `backend/order-service/internal/service/vertical_quote_service_test.go`

**Checklist**
- [ ] Satu vertikal baru (grocery atau pharmacy) berjalan end-to-end: katalog, keranjang, quote, order, fulfillment.
- [ ] Constraint `service_category` diperluas lewat migration yang dapat di-rollback.
- [ ] Aturan fulfillment vertikal baru (suhu, kedaluwarsa, berat, pengganti item) ditegakkan di server.
- [ ] Quote vertikal baru memakai mesin harga kanonik, bukan perhitungan terpisah.
- [ ] Pencarian dan discovery menampilkan vertikal baru tanpa merusak ranking food.
- [ ] Merchant dapat di-onboard ke vertikal baru lewat alur yang ada, bukan alur kedua.
- [ ] Vertikal baru dapat dimatikan per pasar lewat konfigurasi.
- [ ] Test membuktikan order vertikal baru tidak dapat dibuat saat vertikal dimatikan.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-008.md`.

**Acceptance:** minimal satu vertikal baru menyelesaikan satu order nyata di lingkungan lokal dengan katalog, harga, dan fulfillment yang terbukti.

---

## PARITY-2026-009 - Dine-in / table reservation [P3]

**Benchmark:** Meituan dan Grab (dine-in) menyediakan reservasi meja dan pemesanan di tempat.

**Reality saat ini:** `dine_in` 0 hit, `dinein` 0 hit, `table_booking` 0 hit.
`reservation` 105 hit tetapi seluruhnya inventory reservation dan campaign reservation.

**Files to edit**
- `backend/order-service/internal/domain/order.go`
- `backend/admin-service/src/services/merchant*.ts`

**Recommended new files**
- `database/migrations/<ts>_table_reservations.sql`
- `backend/order-service/internal/service/reservation_service.go`
- `backend/order-service/internal/service/reservation_service_test.go`

**Checklist**
- [ ] Model reservasi meja mencakup merchant, slot waktu, jumlah tamu, dan status.
- [ ] Ketersediaan slot dihitung server-side dan tidak dapat di-booking ganda pada waktu bersamaan.
- [ ] Reservasi terhubung ke order dine-in tanpa memakai state machine delivery.
- [ ] Pembatalan dan no-show tercatat dengan aturan yang dapat dikonfigurasi.
- [ ] Merchant dapat mengelola slot dan kapasitas dari surface merchant yang ada.
- [ ] Concurrency test membuktikan dua permintaan bersamaan untuk slot yang sama hanya menghasilkan satu reservasi.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-009.md`.

**Acceptance:** satu slot meja dapat direservasi, dibatalkan, dan ditandai no-show dengan bukti penolakan double booking pada permintaan bersamaan.

---

# 5. LAYANAN PELANGGAN & AKSESIBILITAS

## PARITY-2026-010 - AI customer support & merchant assistant [P3]

**Benchmark:** pada 2026 mayoritas marketplace besar menjalankan agen AI untuk tier-1 support
dan asisten merchant (menu, harga, promosi, insight).

**Reality saat ini:** tidak ada integrasi LLM di backend. Pencarian `openai|anthropic|gemini|llm|chatbot`
pada `backend` hanya menghasilkan file test, lockfile, dan aset gambar.

**Catatan:** butuh keputusan biaya, tata kelola data, dan kebijakan eskalasi manusia.

**Files to edit**
- `backend/admin-service/src/services/` (jalur support yang ada)
- `frontend/src/components/` (surface bantuan)

**Recommended new files**
- `backend/support-ai-service/cmd/api/main.go`
- `backend/support-ai-service/internal/service/triage.go`
- `backend/support-ai-service/internal/service/triage_test.go`
- `backend/support-ai-service/internal/guardrail/redact.go`
- `database/migrations/<ts>_support_ai_conversations.sql`

**Checklist**
- [ ] Triage menjawab pertanyaan tier-1 dari basis pengetahuan yang dikurasi, dengan sitasi sumber.
- [ ] Eskalasi ke agen manusia terjadi otomatis saat keyakinan rendah atau topik sensitif.
- [ ] Data pribadi diredaksi sebelum dikirim ke penyedia model.
- [ ] Tidak ada tindakan irreversible (refund, pembatalan, perubahan payout) yang dieksekusi tanpa persetujuan.
- [ ] Percakapan dan keputusan tercatat untuk audit dan evaluasi kualitas.
- [ ] Evaluasi kualitas dijalankan pada set pertanyaan tetap dengan metrik yang dideklarasikan.
- [ ] Biaya per percakapan diukur dan dibatasi lewat kuota.
- [ ] Prompt injection dari input pengguna tidak dapat mengubah kebijakan sistem, dibuktikan dengan test.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-010.md`.

**Acceptance:** agen support menjawab pertanyaan tier-1 dengan sitasi, mengeskalasi kasus sensitif, dan tidak dapat mengeksekusi tindakan irreversible, dibuktikan dengan test.

---

## PARITY-2026-011 - Accessibility conformance closure [P0]

**Benchmark:** aplikasi marketplace global menargetkan WCAG 2.1 AA untuk web dan TalkBack/VoiceOver
yang terverifikasi perangkat untuk mobile.

**Reality saat ini:** `artifacts/customer-mobile-uiux-audit-2026/05-accessibility-findings.md` mencatat
112 `contentDescription = null` di 37 file dan menyatakan sendiri bahwa verifikasi TalkBack
belum selesai. Web punya 62 file dengan `aria-`/`role=` tetapi tanpa bukti audit kontras dan keyboard.

**Catatan:** ini gap yang bisa dikerjakan lokal dengan emulator yang sudah tersedia.

**Files to edit**
- `android-app-customer/app/src/main/java/com/tembus/customer/ui/screens/**`
- `frontend/src/app/**`
- `merchant-web/src/**`

**Recommended new files**
- `docs/accessibility/wcag-2.1-aa-conformance-2026.md`
- `frontend/e2e/accessibility-conformance.spec.ts`
- `android-app-customer/app/src/androidTest/.../TalkBackSemanticsTest.kt`

**Checklist**
- [ ] Setiap `contentDescription = null` yang termasuk kontrol interaktif diberi label atau digabung semantiknya.
- [ ] TalkBack pass dijalankan di emulator untuk alur kritis: daftar, login, buat order, tracking, pembayaran.
- [ ] Kontras warna diukur dan memenuhi 4.5:1 untuk teks normal dan 3:1 untuk teks besar di semua surface utama.
- [ ] Seluruh alur kritis dapat diselesaikan hanya dengan keyboard, dengan indikator fokus yang terlihat.
- [ ] Target sentuh minimal 44dp pada kontrol Android dan 44px pada web.
- [ ] Dialog menutup dengan Escape dan memindahkan fokus dengan benar.
- [ ] Audit otomatis (axe atau setara) dijalankan di web dengan hasil yang dilaporkan per halaman.
- [ ] Temuan yang tidak diperbaiki dicatat dengan alasan, bukan dihapus dari laporan.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-011.md`.

**Acceptance:** laporan konformansi WCAG 2.1 AA per surface dengan bukti TalkBack di emulator, pengukuran kontras, dan audit otomatis web, serta daftar temuan tersisa yang eksplisit.

---

## PARITY-2026-012 - Dark mode completeness [P1]

**Benchmark:** Grab, Gojek, Uber Eats menyediakan dark mode penuh dan konsisten di semua surface.

**Reality saat ini:** hanya 9 file di `frontend/src` memakai varian `dark:`. Android punya
`darkColorScheme` di `ui/theme/Theme.kt`, tetapi tidak ada `values-night` dan tidak ada bukti
seluruh layar teruji.

**Reuse:** `VISUAL-2026-002` dan `DS-2026-002` (COMPLETE, kontrak token light dan dark).

**Files to edit**
- `frontend/src/app/**` (seluruh layar)
- `frontend/src/components/**`
- `merchant-web/src/**`
- `admin-dashboard/src/**`
- `android-app-customer/app/src/main/java/com/tembus/customer/ui/screens/**`

**Checklist**
- [ ] Tidak ada warna literal di luar token semantik pada layar yang sudah dimigrasi.
- [ ] Seluruh layar kritis dapat diuji dalam mode gelap tanpa teks atau ikon yang hilang kontras.
- [ ] Mode gelap mengikuti preferensi sistem dan dapat diubah manual, dengan pilihan yang tersimpan.
- [ ] Kedua mode berfungsi penuh; tidak ada kontrol yang hanya bekerja di satu mode.
- [ ] Screenshot bukti diambil untuk setiap layar kritis pada kedua mode.
- [ ] Kontras pada mode gelap memenuhi ambang yang sama dengan mode terang.
- [ ] Android menyediakan `values-night` atau padanan Compose yang konsisten dengan token web.
- [ ] Evidence: `docs/task-evidence/PARITY-2026-012.md`.

**Acceptance:** setiap layar kritis lolos pemeriksaan kontras dan tampilan pada kedua mode, dengan bukti screenshot dan tanpa warna literal di luar token.

---

## Ringkasan Prioritas

| Prioritas | Task-ID | Judul |
|---|---|---|
| P0 | PARITY-2026-011 | Accessibility conformance closure |
| P0 | PARITY-2026-001 | Production model serving & lifecycle |
| P1 | PARITY-2026-002 | Hybrid search retrieval & ranking quality |
| P1 | PARITY-2026-004 | Payment method breadth |
| P1 | PARITY-2026-003 | Cross-vertical multi-order batching |
| P1 | PARITY-2026-012 | Dark mode completeness |
| P2 | PARITY-2026-005 | BNPL / paylater dan merchant working capital |
| P2 | PARITY-2026-006 | In-app masked voice calling |
| P2 | PARITY-2026-007 | Android widget & live ongoing surface |
| P2 | PARITY-2026-008 | Vertical breadth: grocery, pharmacy, retail, bills |
| P3 | PARITY-2026-009 | Dine-in / table reservation |
| P3 | PARITY-2026-010 | AI customer support & merchant assistant |
