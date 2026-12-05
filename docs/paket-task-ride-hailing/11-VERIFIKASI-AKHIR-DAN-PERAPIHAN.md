# PAKET 11: Verifikasi Akhir dan Perapihan (Fase M dan N)

**Bagian dari:** TASK MASTER Tembus Ride-Hailing dan Perbaikan Audit LANCAR (`TASK-MASTER-TEMBUS-RIDE-HAILING-2026.md`)
**Repo:** `yogisyahroni/LANCAR` (branch dasar: `staging`)
**Task dalam paket ini:** AUD-007, AUD-008, AUD-009, RH-009, RH-018, RH-031

## Cara memakai paket ini

1. Baca `00-INDEX-ATURAN-DAN-KEPUTUSAN.md` dan `AGENTS.md` lebih dulu. Nomor bagian di paket ini (2.x, 3.x, 8.x, 9) merujuk ke berkas indeks tersebut.
2. Cek prasyarat di bawah. Jika belum terpenuhi, jangan mulai. Laporkan sebagai `BLOCKED` sesuai kontrak `AGENTS.md`, lalu kerjakan hal lain yang tidak terblokir.
3. Kerjakan **satu TASK-ID dalam satu waktu**: READ, INSPECT, PLAN, IMPLEMENT, VERIFY, EVIDENCE. Satu task, satu branch, satu PR.
4. Tulis evidence di `docs/task-evidence/<ID>.md` dengan frontmatter yang sama seperti `OPS-2026-004`.

## Prasyarat

Paket 01 sampai 10 sudah COMPLETE atau PARTIAL dengan alasan tercatat. AUD-009 dan RH-009 adalah verifikasi lintas paket, kerjakan terakhir.

**Blocker untuk:** Public Rollout.

## Keputusan terkait (dari bagian 2 indeks)

Bila kolom "Keputusan" kosong, pakai default dan tandai `UNVERIFIED` di evidence.

| # | Pertanyaan | Default sementara | Keputusan |
|---|---|---|---|
| 2.17 | Produk asuransi penumpang dan jaminan pengemudi | Placeholder konfigurasi, skema dan nominal dari legal dan penyedia asuransi | |
| 2.18 | Rekaman audio perjalanan, preferensi gender, fitur aksesibilitas kendaraan | Tidak ada kode sebelum memo keputusan legal dan privasi disetujui | |
| 2.20 | Cakupan platform | Android customer, Android driver, dan admin dashboard. Web customer hanya memastikan tidak rusak (RH-031). Tidak ada klien iOS di repo ini, jadi di luar lingkup | |

## Konteks

Ditemukan pada commit `8f0371c`. Repo punya analisis parity (`docs/industry-parity-analysis-2026.md`, `task-global-industry-parity-2026.md`), tetapi benchmark-nya delivery (Grab/Gojek untuk pengantaran), bukan ride-hailing. Celah di bawah adalah praktik umum Grab/Gojek/Uber/Bolt untuk ride-hailing, sepengetahuan penyusun.

---

## TASK

### AUD-007: Rapikan guard idempotency `Deposit` (LOW)

- **Lokasi:** `backend/payment-service/internal/service/wallet_service.go` (`Deposit`)
- **Masalah:** blok guard idempotency adalah kode mati (`_ = alreadyDeposited; _ = err`) dengan komentar yang menyesatkan. Perlindungan nyata berasal dari unique `ledger_journals.idempotency_key` (`LEDGER-DEP-<referenceID>`). `referenceID` kosong menghasilkan key bersama `LEDGER-DEP-`.
- **Perbaikan:** tolak `referenceID` kosong, hapus kode mati, perbarui komentar agar menjelaskan mekanisme sebenarnya, dan pastikan duplikat dikembalikan sebagai sukses idempoten (bukan error 500) bila referensi dan jumlahnya sama.
- **Acceptance criteria:**
  - [ ] Webhook ganda dengan referensi sama → satu kredit saldo, respons sukses.
  - [ ] `referenceID` kosong → ditolak.

### AUD-008: Jangan menyamarkan error di repository wallet (LOW)

- **Lokasi:** `backend/payment-service/internal/repository/postgres_repository.go` (`UpdateBalance`, `UpdateHold`, `UpdateHoldMinimum`, `CreateTransaction`, `GetTransactions`)
- **Masalah:** bila query ke `customer_wallets` error (bukan sekadar 0 baris), kode lanjut mencoba `courier_wallets`, sehingga error DB tertutup. `CreateTransaction` memilih tabel dari query `EXISTS` dengan fallback saat error.
- **Perbaikan:** fallback ke tabel courier hanya jika hasilnya 0 baris. Error nyata dikembalikan ke caller. Pertimbangkan membawa tipe wallet (customer/courier) secara eksplisit.
- **Acceptance criteria:**
  - [ ] Test dengan error DB tersimulasi → error terpropagasi, tidak ada tulis ke tabel yang salah.

### AUD-009: Verifikasi item yang belum diaudit

Untuk tiap butir: periksa, beri status `PASS/FAIL/PARTIAL/NOT_FOUND` dengan bukti, dan buat task perbaikan baru bila `FAIL`.

- [ ] **Authz/IDOR:** setiap endpoint REST, WebSocket channel, dan event handler memeriksa role dan kepemilikan resource (order, lokasi, payout, saldo) di order-service, payment-service, merchant-service, auth-service, dan admin-service.
- [ ] **Snapshot tarif terkunci saat accept:** quote/breakdown (lihat `pricing_service.go` sekitar baris 441) tidak berubah bila konfigurasi tarif diubah setelah order diterima; angka quote, UI, dan ledger settlement konsisten.
- [ ] **Pemakaian `TotalAmount float64`** di `internal/infrastructure/integration_gateway_client.go:79`: tidak dipakai untuk kalkulasi uang.
- [ ] **Kill switch per vertikal** (`internal/featureflags/reader.go`, `IsKillSwitchActive`): terpasang di jalur create order, dispatch, dan pricing untuk tiap vertikal.
- [ ] **Rekonsiliasi wallet vs ledger** (`admin-service/src/controllers/walletReconciliation.controller.ts`): benar membandingkan saldo wallet dengan jumlah jurnal ledger dan menandai selisih.
- [ ] **Ingest lokasi** (`redis_repository.go:90` `GeoAdd`, `handler/tracking_handler.go`): ada throttle/validasi frekuensi, riwayat tidak membanjiri DB transaksional, tidak ada listener/memory leak saat koneksi putus-sambung.
- [ ] **Circuit breaker/timeout order-service:** circuit breaker saat ini hanya ada di admin-service dan integration-gateway. Periksa semua HTTP/gRPC client di order-service (timeout eksplisit, retry terbatas dengan backoff + jitter, fallback).
- [ ] **Silent failure dan kebocoran error:** cari `catch` kosong, `_ = err`, dan respons yang membocorkan stack trace/SQL.
- [ ] **Secrets:** scan ulang dengan tool khusus (misal `gitleaks`), termasuk riwayat git, `.env`, dan file deploy.

### RH-009: Verifikasi menyeluruh

Berikan status `PASS/FAIL/PARTIAL/NOT_FOUND` dengan bukti untuk tiap butir:

- [ ] Audit authz/IDOR pada seluruh endpoint dan WebSocket ride-hailing (penumpang dan driver hanya melihat order dan lokasi miliknya).
- [ ] Idempotency pada `create_order`, `accept`, `arrive`, `start_trip`, `complete`, `cancel`.
- [ ] Tes konkurensi: accept ganda, cancel vs complete, re-dispatch saat accept.
- [ ] Tidak ada `float64` pada kalkulasi uang di seluruh jalur baru.
- [ ] Snapshot tarif tidak berubah oleh perubahan konfigurasi.
- [ ] Rekonsiliasi snapshot, jurnal, dan saldo wallet.
- [ ] Tidak ada rahasia yang tertulis di kode atau migrasi (jalankan `gitleaks`).
- [ ] Tidak ada kebocoran stack trace atau SQL ke respons klien.
- [ ] Regresi seluruh vertikal lain.
- [ ] RH-010 sampai RH-018: tiap acceptance criteria punya bukti test.
- [ ] NIK mentah tidak ada di kolom DB, log, respons API, maupun backup (grep dan query pengecekan).

### RH-018: Keputusan privasi, aksesibilitas, dan kepatuhan (P2/P3)

Hasil task ini adalah **memo keputusan**, bukan kode, sampai disetujui legal dan pemilik produk.

- **Rekaman audio perjalanan opsional:** dampak UU PDP, consent kedua pihak, retensi, akses.
- **Preferensi gender (misalnya opsi driver perempuan):** gender customer sudah ditambahkan di commit `394ca94`, gender driver tidak ditemukan. Perlu penilaian hukum (diskriminasi, data sensitif) sebelum desain.
- **Aksesibilitas:** `PARITY-2026-011` (conformance, P0 di repo) berlaku untuk seluruh layar ride baru. Fitur kendaraan (kursi anak, akses kursi roda) tidak ditemukan di repo; putuskan apakah masuk beta.
- **Acceptance criteria:**
  - [ ] Memo keputusan untuk tiap butir dengan rekomendasi, risiko, dan penanggung jawab.
  - [ ] Layar ride baru lolos audit aksesibilitas yang sama dengan standar repo.

### RH-031: Customer web dan landing page (P2)

- **Lingkup:** web customer hanya perlu **tidak rusak**: riwayat dan detail order yang memuat ride harus tampil aman (nama kelas, tarif, status), tanpa fitur pemesanan di web (2.20). Perbarui `landing-page` setelah peluncuran.
- **Acceptance criteria:**
  - [ ] Test: order ride di riwayat web tidak menyebabkan error render.
  - [ ] Keputusan tertulis bila pemesanan web ditunda.

---

## Rujukan ke paket lain

Task berikut disebut di paket ini tetapi ada di paket lain:

- Paket 05: RH-010

---

## Definition of Done paket

- [ ] Seluruh task (AUD-007, AUD-008, AUD-009, RH-009, RH-018, RH-031) berstatus `COMPLETE` dengan evidence, atau `PARTIAL`/`BLOCKED` dengan alasan dan langkah lanjutan yang spesifik.
- [ ] Semua acceptance criteria tiap task punya bukti test (bukan klaim).
- [ ] `make test` dan `make lint` hijau, serta `graphify update .` dijalankan setelah perubahan kode.
- [ ] Test regresi vertikal lain (paket, makanan, tambal ban, towing, agregator) lolos.
- [ ] Nilai yang masih `UNVERIFIED` dan pertanyaan terbuka dicatat di evidence.
- [ ] Laporan paket memakai format bagian 9 indeks (tabel status, daftar `UNVERIFIED`, pertanyaan terbuka).
