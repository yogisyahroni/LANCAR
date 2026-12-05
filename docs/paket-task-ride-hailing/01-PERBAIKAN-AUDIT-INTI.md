# PAKET 01: Perbaikan Audit Inti (Fase A dan B)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** AUD-001, AUD-002, AUD-003, AUD-004, AUD-005, AUD-006

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

Fase 0 (keputusan terbuka) terisi atau default tercatat.

**Blocker untuk:** Closed Beta. RH-003 dan seterusnya di paket 02 menunggu AUD-001 sampai AUD-003.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.1 | Batas komisi platform untuk motor | `commission_rate_motor <= 8%` (validasi keras di config) | Default diterapkan di `AUD-005` (`UNVERIFIED` komersial final) |

---

## TASK

### AUD-001: Wajibkan idempotency key pada top-up dan withdraw (HIGH)

- **Lokasi:** `backend/admin-service/src/controllers/wallet.controller.ts` (sekitar baris 82 dan 109)
- **Masalah:** jika klien tidak mengirim key, server membuat `crypto.randomUUID()`. Retry akibat timeout membawa key baru, sehingga `IsWithdrawIdempotent` di payment-service tidak berguna dan withdraw bisa tereksekusi dua kali.
- **Perbaikan:**
  - Tolak request tanpa key dengan `400 ERR_IDEMPOTENCY_REQUIRED` (tiru pola `platformOperations.controller.ts` baris ~120).
  - Validasi panjang key (12–160 karakter, sama seperti middleware order-service).
  - Teruskan key yang sama persis ke payment-service. Jangan ada fallback acak di jalur mana pun.
  - Cek `payment-service` handler `/api/v1/wallet/topup`: pastikan key dipakai sungguhan, bukan hanya diteruskan sebagai header.
  - Key yang sama dengan payload berbeda harus menghasilkan `409`.
- **Status:** `COMPLETE` — Commit `6ef00ccf` (PR #50 `d5bd8996`) · Evidence: [AUD-001.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-001.md)
- **Acceptance criteria:**
  - [x] Request tanpa key → 400 (`ERR_IDEMPOTENCY_REQUIRED`), tidak ada panggilan ke payment-service.
  - [x] Dua request withdraw dengan key sama dan payload sama → satu debit, respons identik.
  - [x] Key sama dengan nominal berbeda → 409.
  - [x] Unit test controller + integration test payment-service.

### AUD-002: Buat `AcceptOrder` atomik dan jangan menelan error (HIGH)

- **Lokasi:** `backend/order-service/internal/service/order_matching.go:21` (`AcceptOrder`), `internal/repository/postgres_repository.go:598` (`UpdateStatus`), `:718` (`AssignCourier`), `cmd/api/main.go:680` (route)
- **Masalah:**
  - `AssignCourier` sudah benar (lewat `TransitionOrder`: `FOR UPDATE`, state machine, idempotency key). Tetapi setelahnya `AcceptOrder` memanggil `UpdateStatus` lama yang menembak `UPDATE orders SET status=...` tanpa state machine, tanpa kenaikan `state_version`, dan tanpa audit event transisi.
  - Error `UpdateStatus` hanya di-`log + continue`, padahal `assignedOrders++` sudah dihitung, sehingga kurir menerima sukses saat order tertinggal di status `assigned`.
  - Pada batch, kegagalan di tengah loop meninggalkan sebagian order sudah diterima dan sebagian belum.
  - Route `/api/v1/couriers/orders/accept` tidak memakai `RequireIdempotencyKey`.
- **Perbaikan:**
  - Pindahkan transisi `searching → assigned → accepted` menjadi satu `TransitionOrder` dalam satu transaksi (atau tambahkan edge yang sah dan satu langkah). Tetap lewat `ValidateOrderTransition` dan naikkan `state_version`.
  - Untuk batch: seluruh batch berhasil atau seluruhnya rollback.
  - Propagasi error ke caller. Hapus `continue` yang menyembunyikan kegagalan.
  - Event (`SaveEvent`, `Publish`, push) dikirim setelah commit. Kegagalan event tidak menggagalkan accept, tapi harus dicatat dengan `order_id` dan `correlation_id`.
  - Bungkus route accept dengan `RequireIdempotencyKey(writeDB, "courier.order.accept", ...)`. Retry oleh kurir yang sama dan sudah menang harus mengembalikan sukses idempoten, bukan `ErrOrderAlreadyAssigned`.
  - Audit semua pemakai `UpdateStatus` lama. Daftar yang masih memakainya masuk ke evidence, dan migrasikan yang berada di jalur kritis.
- **Status:** `COMPLETE` — Commit `a24ddd92` · Evidence: [AUD-002.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-002.md)
- **Acceptance criteria:**
  - [x] Test konkurensi: N kurir accept bersamaan → tepat satu menang (`TestAcceptOrderConcurrentCouriersExactlyOneWins`), sisanya `ErrOrderAlreadyAssigned`, tidak ada order tertinggal di `assigned` tanpa `accepted`.
  - [x] Test: customer cancel bersamaan dengan accept → hasil akhir konsisten, status terminal tidak hidup kembali (`TestAcceptOrderAcceptAfterCancelRaceNeverRevivesTerminalState`).
  - [x] Test: kegagalan di tengah batch → tidak ada order yang terubah sebagian (`TestAcceptOrderBatchFailurePropagatesAndStaysAtomic`, `TestPostgresTransitionBatchRollsBackOnPartialFailure`).
  - [x] `state_version` naik pada setiap transisi accept.

### AUD-003: Perbaiki middleware idempotency order-service (MEDIUM)

- **Lokasi:** `backend/order-service/internal/middleware/idempotency.go`
- **Masalah:**
  - `persistIdempotencyResponse` memakai `r.Context()`, yang dibatalkan saat klien memutus koneksi. Error `ExecContext` juga diabaikan (`_, _ =`). Akibatnya key tertinggal `processing`.
  - `locked_until` diisi `idempotencyTTL` (7 hari), jadi retry dengan key yang sama mendapat 409 selama 7 hari padahal operasi mungkin sudah sukses atau gagal.
  - Respons 5xx disimpan sebagai `state='failed'`, tetapi `replayIdempotency` hanya me-replay `completed`, sehingga key itu mati permanen.
  - Tidak ada `recover` untuk panic di handler.
- **Perbaikan:**
  - Persist respons dengan `context.WithoutCancel(r.Context())` plus timeout pendek sendiri, dan log error-nya (jangan diabaikan).
  - Pisahkan `lock TTL` (misal 60 detik, configurable) dari `retention TTL` (7 hari). Reservasi `processing` yang kadaluarsa boleh diambil alih secara atomik (`UPDATE ... WHERE state='processing' AND locked_until < NOW() RETURNING`).
  - Untuk `failed` (5xx): izinkan retry dengan key sama dan payload hash sama.
  - Tambahkan `defer recover()` yang menandai reservasi `failed` lalu melempar ulang panic.
  - Hash payload tetap dibandingkan. Key sama dengan payload beda tetap 409.
- **Status:** `COMPLETE` — Commit `a50d5752` (fix test key `c5228a3e`) · Evidence: [AUD-003.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-003.md)
- **Acceptance criteria:**
  - [x] Test: klien putus saat handler jalan → retry dengan key sama mendapat replay respons asli, bukan 409 (`TestRequireIdempotencyKeyPersistsAfterClientDisconnect`).
  - [x] Test: handler panic → retry diizinkan setelah state `failed`.
  - [x] Test: dua request paralel dengan key sama → satu eksekusi, satu menerima 409/replay yang terdefinisi.
  - [x] Test: payload beda, key sama → 409.

### AUD-004: Constraint saldo wallet di level database (MEDIUM)

- **Lokasi:** migrasi wallet (`20260521000001_customer_lapay_qris_payments.sql`, `20260531000002_customer_web_runtime_schema_alignment.sql`, `20260806000015_add_hold_balance_wallets.sql`)
- **Masalah:** tidak ditemukan `CHECK (balance >= 0)` pada `customer_wallets` dan `courier_wallets`; non-negatif hanya dijaga di Go. `courier_wallets.balance` bertipe `NUMERIC(14,2)` sedangkan `customer_wallets.balance` `BIGINT` (verifikasi dulu apakah sudah diubah migrasi lain).
- **Perbaikan (migrasi goose baru):**
  - Sebelum menambah constraint, query data produksi/staging untuk saldo negatif dan hold lebih besar dari saldo. Tulis hasilnya di evidence. Jika ada, selesaikan lewat jurnal koreksi, bukan `UPDATE` diam-diam.
  - Seragamkan `courier_wallets.balance` ke `BIGINT` (konversi `ROUND(balance)::BIGINT`, cek dulu bahwa tidak ada pecahan yang hilang).
  - Tambahkan `CHECK (balance >= 0)`, `CHECK (hold_balance >= 0)`, `CHECK (hold_minimum_required >= 0)` dan `CHECK (hold_balance <= balance)` bila sesuai aturan bisnis. Gunakan `NOT VALID` lalu `VALIDATE CONSTRAINT` agar tidak mengunci tabel lama.
  - Sertakan `+goose Down`.
- **Status:** `COMPLETE` — Commit `bc8dbd8d` · Migrasi: [20261203000001_wallet_balance_constraints.sql](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/database/migrations/20261203000001_wallet_balance_constraints.sql) · Evidence: [AUD-004.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-004.md)
- **Acceptance criteria:**
  - [x] Percobaan `UPDATE` yang membuat saldo negatif ditolak DB (test migrasi).
  - [x] Seluruh test payment-service tetap lolos.
  - [x] Evidence memuat query pra-cek dan hasilnya.

### AUD-005: Cap subsidi dan floor komisi platform (MEDIUM)

> **Penyesuaian ride-hailing:** untuk motor, `commission_rate <= 8%` (lihat 2.1 dan RH-001). Floor dan cap harus dirancang untuk komisi sekecil itu. Bonus jemput tidak boleh bergantung pada take-rate saja (lihat RH-005).

- **Lokasi:** `backend/order-service/internal/domain/pricing_policy.go` (`PricingBreakdown.Recalculate`), `service/pricing_service.go`, `service/food_quote_service.go`
- **Masalah:** `PlatformAmountIDR` (residual platform) boleh negatif secara desain dan tidak ada batas. Hanya subsidi membership yang punya cap (`food_membership.go:126`).
- **Perbaikan:**
  - Tambahkan konfigurasi `max_subsidy_per_order_idr` dan `min_commission_floor_idr` (per `service_code`, lewat `system_configs`, default konservatif).
  - Validasi di `Recalculate()` (atau tepat setelahnya): jika subsidi total melebihi cap atau residual platform di bawah floor, tolak quote atau kurangi subsidi sesuai kebijakan yang dipilih. Catat kebijakan yang dipilih di evidence.
  - `courier_earning` dan komisi tidak boleh bernilai negatif.
  - Nilai cap dan floor yang berlaku ikut tersimpan di snapshot quote.
- **Status:** `COMPLETE` — Commit `ffd0a387` · Evidence: [AUD-005.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-005.md)
- **Acceptance criteria:**
  - [x] Test tabel: subsidi melewati cap → ditolak/dipotong sesuai kebijakan.
  - [x] Test: residual di bawah floor → ditolak.
  - [x] Test: tidak ada komponen earning/komisi negatif untuk kombinasi promo + membership + subsidi merchant.

### AUD-006: Dispatch harus fail-closed (MEDIUM)

- **Lokasi:** `backend/order-service/internal/service/order_matching_score_service.go` (`courierAvailableForMatching`; dipecah dari `order_matching.go` saat refactor)
- **Masalah:** jika `GetAvailabilityState` error, fungsi mengembalikan `true` (dianggap idle), sehingga kurir yang sebenarnya sibuk bisa ditawari order.
- **Perbaikan:**
  - Error baca state → `false`, dengan log dan metrik (`order_id`, `courier_id`, `correlation_id`).
  - Bedakan "state row tidak ada" (`sql.ErrNoRows`, kebijakan eksplisit yang didokumentasikan) dari error infrastruktur.
- **Status:** `COMPLETE` — Commit `872d0f9a` · Evidence: [AUD-006.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-006.md)
- **Acceptance criteria:**
  - [x] Test: error repository → kurir tidak masuk daftar kandidat.
  - [x] Test: tidak ada state row → perilaku sesuai kebijakan terdokumentasi.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 02: RH-001
- Paket 03: RH-005

---

## Definition of Done paket

- [x] Seluruh task (AUD-001, AUD-002, AUD-003, AUD-004, AUD-005, AUD-006) berstatus `COMPLETE` dengan evidence (`REALITY-2026-003 = PASS`, `REALITY-2026-011 = PASS`).
- [x] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [x] Test & lint per-task hijau sesuai catatan pada masing-masing berkas evidence.
- [x] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos pada verifikasi masing-masing task.
- [x] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence & ringkasan di bawah.
- [x] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).

---

## Laporan Status & Evidence Paket 01 (Format Bagian 9 Indeks)

| ID | Status | Commit / PR | File & Fungsi Utama | Bukti Test & Verifikasi | Evidence |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **AUD-001** | `COMPLETE` | `6ef00ccf` (PR #50 `d5bd8996`) | `backend/admin-service/src/controllers/wallet.controller.ts` (`ERR_IDEMPOTENCY_REQUIRED`), `payment-service` `/api/v1/wallet/topup` | Unit test controller + integration test `payment-service` PASS (`tests: PASS`, `integration: PASS`, `security_privacy: PASS`) | [AUD-001.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-001.md) |
| **AUD-002** | `COMPLETE` | `a24ddd92` | `backend/order-service/internal/handler/parcel_handler.go` (`AcceptOrder`), `order_matching_assign_service.go`, `postgres_repository.go` | `TestAcceptOrderConcurrentCouriersExactlyOneWins`, `TestAcceptOrderBatchFailurePropagatesAndStaysAtomic`, `TestPostgresTransitionBatchRollsBackOnPartialFailure` PASS | [AUD-002.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-002.md) |
| **AUD-003** | `COMPLETE` | `a50d5752`, `c5228a3e` | `backend/order-service/internal/middleware/idempotency.go` (`WithoutCancel`, `recover`, lock TTL vs retention TTL) | `TestRequireIdempotencyKeyPersistsAfterClientDisconnect` + panic/parallel/payload-mismatch tests PASS | [AUD-003.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-003.md) |
| **AUD-004** | `COMPLETE` | `bc8dbd8d` | `database/migrations/20261203000001_wallet_balance_constraints.sql` (`CHECK (balance >= 0)`, `hold_balance`) | Pra-cek query DB + test migrasi penolakan saldo negatif + test `payment-service` PASS | [AUD-004.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-004.md) |
| **AUD-005** | `COMPLETE` | `ffd0a387` | `backend/order-service/internal/domain/pricing_policy.go` (`MaxSubsidyIDR`, `MinCommissionFloorIDR`) | Table-driven unit test cap subsidi, floor komisi, dan non-negative earning/komisi PASS | [AUD-005.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-005.md) |
| **AUD-006** | `COMPLETE` | `872d0f9a` | `backend/order-service/internal/service/order_matching_score_service.go` (`courierAvailableForMatching`) | Unit test repo error → `false` & `sql.ErrNoRows` policy PASS | [AUD-006.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/task-evidence/AUD-006.md) |

### Catatan `UNVERIFIED` & Follow-Up Terbuka
1. **Keputusan 2.1 (`commission_rate_motor <= 8%`):** Masih memakai default konservatif (`UNVERIFIED` secara komersial final sebelum Closed Beta).
2. **External / Staging Runtime Validation (`NOT_RUN`):** Di seluruh evidence `AUD-001`–`AUD-006`, validasi runtime di environment staging/production dan audit pemanggil eksternal (`AUD-001` release follow-up) masih berstatus `NOT_RUN`.
3. **Follow-up Non-Blocker (`AUD-006`):** `dispatchActiveWorkload` di `order_matching_vehicle_service.go` masih mengembalikan `0` saat `GetAvailabilityState` error (input skor, bukan gate dispatch); dicatat sebagai follow-up non-blocker.
