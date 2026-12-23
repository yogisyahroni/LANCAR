# DOMAIN PROFILE LANCAR

Dokumen ini menjelaskan cara bisnis LANCAR bekerja, supaya perubahan kode tidak benar secara teknis tetapi salah secara bisnis.

Aturan tag (wajib):

- `CONFIRMED`: dinyatakan pemilik, tertulis di dokumen produk (PRD/ERD), atau terbukti di kode/migrasi. Sertakan sumber.
- `ASSUMED`: inferensi agen. Hanya pemilik yang boleh mengubahnya menjadi `CONFIRMED`.
- Angka yang belum diputuskan ditandai `UNVERIFIED` dan tidak boleh dianggap final.

Dokumen ini bukan nasihat hukum. Pertanyaan legal, pajak, dan perlindungan data tetap milik pemilik atau profesional yang berwenang.

---

## 1. MODEL BISNIS

LANCAR adalah platform logistik hyperlocal dengan tiga vertikal: paket on-demand (P2P), food delivery, dan ride-hailing. Selain itu ada vertikal mitra: tambal ban, towing, dan aggregator 3PL. Model pendapatannya adalah komisi platform dari setiap transaksi, ditambah biaya layanan lain yang dikonfigurasi admin.

Model relay 2-kaki dan 3-kaki **bukan** model aktif dan tidak akan pernah dibangun. `CONFIRMED` dari KEPUTUSAN PEMILIK 2026-12-11 (`docs/decisions/PENDING-2026-12-11-courier-assignment-source.md` seksi 0), ditegakkan di `database/migrations/20260526000002_retire_relay_models_p2p_only.sql` (flag `model_two_legs`, `model_three_legs`, `three_legs_relay` dimatikan dan ditandai `retired`) dan `database/migrations/20261223000002_retire_relay_models_residue.sql` (baris konfigurasi pensiun dihapus, constraint disempitkan). Order baru dengan model itu ditolak di `backend/order-service/internal/domain/quote.go` (`ValidateRequestedModels`).

| Klaim | Tag | Sumber |
|---|---|---|
| Customer membayar harga final order (tarif + biaya lain) ke platform, bukan langsung ke kurir | CONFIRMED | PRD_FINAL_v1.1.md Seksi 11, alur pembayaran order |
| Platform memotong komisi dari tarif kurir; sisanya menjadi hak kurir | CONFIRMED | `backend/order-service/internal/domain/ride_dispatch.go:168-174`, `ride_incentive_fraud.go:257-287` |
| Komisi ride dihitung server, bukan dari klien | CONFIRMED | `order-service` ride pricing/settlement; klien hanya menampilkan kutipan |
| Semua parameter ekonomi dapat diubah admin, tidak ada parameter fixed di kode | CONFIRMED | KEPUTUSAN PEMILIK 2026-12-09 (RH-020 AC3) |
| Tarif resmi ride (angka rupiah per km, tarif dasar, batas surge) | UNVERIFIED | Belum ada keputusan pemilik (keputusan 2.5 di paket 10) |
| Nominal biaya batal/no-show penumpang | UNVERIFIED | Belum diputuskan (brief 2.9) |

---

## 2. AKTOR DAN PERAN

| Aktor | Peran utama | Sumber |
|---|---|---|
| Customer | Memesan, membayar, melacak, mengajukan klaim/dispute | PRD Seksi 2.1 |
| Kurir (mitra) | Menerima order, pickup, antar, menerima payout | PRD Seksi 2.2 |
| Admin operasional | Memantau order, menangani dispute, mengatur zona/harga/SLA | PRD Seksi 2.3 |
| Super admin / founder | Konfigurasi global, kebijakan, akses finansial penuh | PRD Seksi 2.4 |
| Merchant (food) | Menyiapkan pesanan, menerima settlement merchant | ERD food, `merchant-web/` |
| Merchant (tambal ban, towing, aggregator) | Menyediakan layanan mitra | ERD v1.4 Aggregator |

Catatan implementasi: identity kurir dapat muncul sebagai `users.id` atau `courier_profiles.id` tergantung tabel. Lihat `domain_identity` di bagian glosarium.

---

## 3. LIFECYCLE INTI

Status kanonis ada di `backend/order-service/internal/domain/order.go:8-47`. Semua transisi status wajib lewat `TransitionOrder` / `TransitionOrderBatch` (`domain/order_transition.go`), tidak boleh update kolom status langsung.

### 3.1 Paket (P2P)

```
pending_payment -> searching -> accepted -> pickup_arrived -> picking_up -> picked_up
-> delivering -> delivered
```

Cabang: `cancelled`, `failed_delivery`, `return_to_sender`, `no_courier_found`. Setiap order paket memiliki tepat satu leg eksekusi: `order_legs.leg_number` dikunci `= 1` oleh `database/migrations/20261211000002_order_legs_single_leg.sql`. `CONFIRMED` dari `order.go`, PRD Seksi 9, dan migrasi tersebut.

Satu-satunya model paket yang dijual adalah P2P. Model relay 2-kaki/3-kaki (handoff antar kurir berantai) dibatalkan pemilik sebelum dibangun: tidak pernah ada status `in_relay`, tidak ada handoff rantai, dan tidak ada pemanggilan multi-leg. Kode yang masih memetakan `two_legs`/`three_legs` ke kategori `package_on_demand` hanya melayani baris historis; permintaan baru dengan model itu ditolak `ValidateRequestedModels`. `CONFIRMED` dari KEPUTUSAN PEMILIK 2026-12-11 dan migrasi `20261223000002`.

### 3.2 Food

```
pending_payment -> pending_merchant -> preparing -> ready_for_pickup
-> searching -> accepted -> ... -> delivered
```

`pending_merchant` dan `preparing` adalah status food yang tidak dipakai vertikal lain. `scheduled` menahan order food terjadwal sampai worker mengaktifkannya. `CONFIRMED` dari komentar `order.go:12-18` dan `FB-123`.

### 3.3 Ride-hailing

```
pending_payment -> searching -> accepted -> driver_arrived -> on_trip -> completed
```

Cabang: `cancelled`, `cancelled_by_customer`, `cancelled_by_driver`, `cancelled_no_driver`, `no_courier_found`. `driver_arrived -> on_trip` memerlukan boarding PIN penumpang (`OrderTransitionRequest.BoardingPIN`, `domain/order_transition.go:31-33`). Status ride hanya dipakai order dengan `service_category = 'ride_hailing'`. `CONFIRMED` dari `order.go:39-46` dan `docs/paket-task-ride-hailing/`.

Catatan: vertikal ride berada di belakang feature flag `ride_hailing`, default MATI. `CONFIRMED` dari blueprint dan `feature_flags`.

---

## 4. ALIRAN UANG

### 4.1 Prinsip umum

- Semua nominal uang disimpan sebagai `int64` dalam minor unit (rupiah = 1). Dilarang `float64` untuk nominal. `CONFIRMED` dari invariant repo dan migration baseline.
- Persentase dihitung dengan `domain.Money` / basis points, bukan floating point. `CONFIRMED`.
- Kebenaran uang dan status adalah server-authoritative. Klien tidak boleh mengirim tarif, jarak, komisi, atau status final. `CONFIRMED` dari kontrak order-service.
- Ledger bersifat append-only. `UPDATE`/`DELETE` ditolak trigger: "Ledger is append-only. UPDATE and DELETE are strictly forbidden. Use reversal journals for corrections." Koreksi hanya lewat jurnal reversal. `CONFIRMED` dari `database/baseline/tembus_baseline_20261207000001.sql:2748`.
- Setiap jurnal wajib seimbang (total debit = total kredit). `CONFIRMED` dari `ValidateLedgerEntries`.

### 4.2 Pricing

Formula PRD untuk paket (`PRD_FINAL_v1.1.md:723-733`):

```
HARGA_FINAL = (HARGA_DASAR + BIAYA_BERAT_DIMENSI)
              x (1 + FAKTOR_JAM)
              x (1 + FAKTOR_CUACA)
              x (1 + FAKTOR_DEMAND)
              x (1 - LOYALTY_DISCOUNT)
              [dibulatkan ke atas ke Rp500]
```

| Klaim | Tag | Sumber |
|---|---|---|
| Kenaikan dynamic pricing dibatasi +40% dari harga dasar (anti predatory pricing, Permenkomdigi 8/2025) | CONFIRMED | PRD `FR-PRICE-008` |
| Harga terkunci setelah pembayaran | CONFIRMED | PRD `FR-PRICE-009` |
| Surge ride mengikuti formula biaya sama dan tunduk batas yang dapat dikonfigurasi | ASSUMED | Turunan dari keputusan RH-020, angka belum final |
| Pembulatan ke Rp500 berlaku untuk semua vertikal | ASSUMED | PRD menyebut paket; perlu konfirmasi untuk ride |

### 4.3 Komisi dan insentif ride

Formula kanonis ada di `domain/ride_dispatch.go:168-174`:

```
C0   = F * commission_rate
floor = max(floor_amount, F * floor_rate), capped C0
I0   = min(rate_per_km * max(0, km - threshold), max_subsidy)
take = min(I0, max(0, C0 - floor))
promo = min(I0 - take, available promo budget)
C    = C0 - take
driver_net = F - C + promo
```

Keterangan: `F` tarif, `C` komisi yang diakui, `I0` insentif jemput maksimum, `take` bagian insentif yang dipotong dari komisi, `promo` bagian insentif dari `PROMO_BUDGET`, `driver_net` payout kurir.

Jurnal settlement ride (`domain/ride_incentive_fraud.go:268-287`):

```
debit  unearned_revenue            F
debit  pickup_incentive_expense    promo   (bila insentif tidak ditahan)
credit courier_payable             driver_net
credit platform_fee_revenue        C
```

`CONFIRMED` dari kode dan unit test `ride_settlement_legs_test.go`.

| Klaim | Tag | Sumber |
|---|---|---|
| Komisi motor maksimum 8%, floor 4% | ASSUMED / UNVERIFIED | Default sementara PAKET 03, menunggu pemilik |
| Bonus jemput dibayar dari `PROMO_BUDGET`, bukan dari tarif penumpang | ASSUMED / UNVERIFIED | Default PAKET 03 |
| Key jurnal settlement ride `settle:<order_id>` (varian reconciliation `ride-settle:<order_id>`) | CONFIRMED | repository settlement dan integration test |
| Akun insentif jemput `pickup_incentive_expense` kode `5007` | CONFIRMED | default PAKET 03 dan jurnal ride |

### 4.4 Fund splitting PRD (paket)

`PRD_FINAL_v1.1.md:850-863`:

```
Dana Masuk (setelah MDR 0.7%) = Harga_Final x 0.993
  - Dana PPN 1.1%      -> Rekening PPN
  - Dana Cuaca 2%      -> Reserve account
  - Dana Asuransi      -> Pool asuransi
  - Dana Operasional   -> Rekening utama
```

Payout kurir otomatis H+1 setelah order selesai. `Tag: CONFIRMED` untuk formula PRD; `ASSUMED` untuk apakah pembagian ini sudah diterapkan penuh di kode untuk semua vertikal.

### 4.5 Payout

| Klaim | Tag | Sumber |
|---|---|---|
| Payout kurir otomatis H+1 setelah order selesai | CONFIRMED (kebijakan) | PRD `FR-PAY-012` |
| Payout memotong saldo `courier_payable` dan menulis `courier_payout_expense` | CONFIRMED | `payment-service` ledger dan baseline trigger |
| Ambang minimum payout, jadwal, dan biaya transfer | UNVERIFIED | Konfigurasi admin; angka belum dibekukan |

### 4.6 Refund dan pembatalan

| Skenario | Kebijakan | Tag |
|---|---|---|
| Batal sebelum kurir assign | Refund 100% | CONFIRMED (PRD `FR-PAY-020`) |
| Batal setelah assign, sebelum pickup | Refund 80%, 20% biaya batal | CONFIRMED (PRD) |
| Batal setelah pickup | Tidak bisa batal, hanya dispute | CONFIRMED (PRD) |
| Merchant menolak atau timeout (food) | Refund 100% ke customer | CONFIRMED (`refund_service.go:147`) |
| SLA breach | Voucher/kompensasi dari penalti kurir | CONFIRMED (PRD `FR-PAY-021`), nominal `UNVERIFIED` |
| Waktu proses refund | Maksimum 3 hari kerja | CONFIRMED (PRD `FR-PAY-023`) |

Jurnal refund memakai `escrow_holding` dan `customer_refund_payable` (`refund_service.go:210-211`, `519-520`), dengan reversal/kompensasi bila sebagian.

### 4.7 Wallet customer

Deposit menulis `cash_main` debit dan `customer_wallet_liability` kredit. Pembayaran order mendebit `customer_wallet_liability` dan mengkredit `unearned_revenue`; settlement memindahkan `unearned_revenue` ke `courier_payable` dan `platform_fee_revenue`. `CONFIRMED` dari `payment-service/internal/service/wallet_service.go` dan `order_consolidation.go`.

---

## 5. SERVICE LEVEL (SLA)

| Leg | Default | Sumber | Tag |
|---|---|---|---|
| Pickup leg | 30 menit sejak assign | PRD `FR-RELAY-020` | CONFIRMED (kebijakan) |
| Relay leg (kurir B) | 45 menit sejak handover | PRD | CONFIRMED (kebijakan) |
| Last-mile leg | 60 menit sejak handover | PRD | CONFIRMED (kebijakan) |
| Alert sebelum breach | 5 menit | PRD `FR-RELAY-022` | CONFIRMED |
| Penalti breach | 20% fee dipotong | PRD `FR-RELAY-023` | CONFIRMED (kebijakan), penerapan `UNVERIFIED` |
| Idle time >10 menit | Rp2.000 per 15 menit dari fee kurir terlambat | PRD `FR-RELAY-024` | CONFIRMED (kebijakan), nominal perlu konfirmasi |
| Dispatch tanpa kurir 5 menit | Expand radius ke zona adjacent | PRD `FR-RELAY-012` | CONFIRMED |
| Dispatch tanpa kurir 10 menit | Tawarkan tunggu atau cancel refund penuh | PRD `FR-RELAY-013` | CONFIRMED |
| Tawaran kurir (ride) | TTL fallback 300 detik untuk STANDARD | Kode `ride_dispatch_service.go` | CONFIRMED untuk fallback, `UNVERIFIED` untuk kebijakan final |
| Tawaran kurir (on-demand) | 90 detik | `_shared.ts` `ON_DEMAND_OFFER_TTL_SECONDS` | CONFIRMED |

---

## 6. EKSEPSI DUNIA NYATA

Hal yang harus ditangani kode dan operasi, bukan hanya happy path:

- Pembayaran gagal, kedaluwarsa, atau dobel bayar (idempotensi referensi).
- Order dibatalkan setelah kurir menerima; refund sebagian dan kompensasi kurir.
- Tidak ada kurir tersedia; order `no_courier_found` dan refund.
- Relay gagal di titik temu; kurir pengganti, kompensasi idle time.
- Merchant food menolak atau tidak merespons sampai timeout.
- Paket hilang/rusak; klaim asuransi setelah konfirmasi admin (PRD `FR-PAY-022`).
- Kurir kehilangan koneksi atau GPS mati; posisi stale, dispatch berhenti.
- Penipuan: akun ganda, manipulasi insentif, GPS spoofing, promo abuse.
- Sengketa/chargeback setelah payout; dana dispute reserve.
- Bencana cuaca; bonus dari dana cuaca tanpa mengubah harga order berjalan.
- Pemadaman vendor (payment, peta, KYC, push); fallback dan antrean ulang.

---

## 7. ATURAN DAN KEPATUHAN

| Area | Aturan | Tag |
|---|---|---|
| Perlindungan data | UU PDP Indonesia; consent, retensi, hak penghapusan disebut PRD `FR-SEC-009` | CONFIRMED (kebijakan), implementasi per fitur |
| NIK | NIK mentah tidak boleh ada di DB, log, respons API, atau backup; hanya hash/HMAC | CONFIRMED (keputusan RH-010) |
| Biometrik | Consent dan dasar hukum face match ke Dukcapil | UNVERIFIED, menunggu keputusan legal pemilik |
| Pajak | PPN 1.1% dan rekap per masa pajak (PRD `FR-WEB-055`) | CONFIRMED (kebijakan), tarif aktual perlu verifikasi pajak |
| Pembayaran | QRIS via Midtrans/Xendit; MDR 0.7% sebagai asumsi PRD | CONFIRMED (pilihan gateway), angka MDR `UNVERIFIED` |
| Asuransi kurir | Iuran wajib dan cakupan menurut Perpres 27/2026 | UNVERIFIED, menunggu keputusan legal pemilik |
| Anti predatory pricing | Batas surge +40%, Permenkomdigi 8/2025 | CONFIRMED (PRD), penerapan per vertikal perlu bukti |
| Keamanan | OWASP ASVS/Top 10, TLS, token JWT, rate limit | CONFIRMED (PRD Seksi 12) |

---

## 8. METRIK YANG DIPANTAU

- Order per jam, kurir aktif, rata-rata waktu delivery, SLA compliance rate (PRD `FR-WEB-015`).
- Persentase order `no_courier_found`, waktu sampai assign, acceptance rate kurir.
- Selisih saldo wallet vs jurnal (rekonsiliasi), payout pending/processed/completed.
- Refund outstanding dan waktu penyelesaian.
- MDR, PPN terutang, saldo dana cuaca, saldo pool asuransi (PRD `FR-WEB-055..057`).
- Insiden keselamatan ride (SOS), waktu respons, status penyelesaian.
- Fraud: duplikat akun, anomali insentif, GPS tidak masuk akal.

---

## 9. GLOSARIUM

| Istilah | Arti |
|---|---|
| Order | Unit transaksi customer. Sejak relay dibatalkan, satu order hanya punya satu leg eksekusi. |
| Leg | Segmen pengiriman untuk satu kurir. `leg_number` dikunci `= 1`; relay berantai tidak ada. |
| Model | Jenis layanan aktif: P2P, food, grocery, ride, dan mitra (tambal ban, towing, aggregator). `two_legs`/`three_legs` hanya nilai historis, bukan pilihan yang dijual. |
| `hub_and_spoke` | Route model milik produk aggregator 3PL (`tembus_aggregator`, `price_mode = quote`), bukan sisa relay. Dipakai untuk ekspedisi antar-kota. |
| `service_category` | Kategori kanonis order: `package_on_demand`, `food`, `tambal_ban`, `aggregator`, `towing`, `ride_hailing`. |
| `can_ride` | Nama katalog/kapabilitas untuk ride, bukan nama feature flag. Feature flag ride adalah `ride_hailing`. |
| Escrow | Dana customer yang sudah dibayar tetapi belum menjadi pendapatan/payout. |
| `unearned_revenue` | Liabilitas pesanan yang sudah dibayar, belum diselesaikan. |
| `courier_payable` | Utang platform ke kurir atas order yang sudah diselesaikan. |
| `customer_wallet_liability` | Saldo wallet customer yang menjadi kewajiban platform. |
| Settlement | Pengakuan pendapatan, komisi, dan payout kurir setelah order selesai. |
| Reversal | Jurnal koreksi yang membalik jurnal salah; satu-satunya cara mengoreksi ledger. |
| Dispatch | Proses menawarkan order ke kurir dan menetapkan pemenang. |
| Snapshot tawaran | `driver_offer_snapshots` untuk ride, `courier_offer_dispatches` untuk on-demand. |
| Presence | Status ketersediaan kurir; stale setelah 600 detik. |
| `courier_profiles.id` vs `users.id` | Dua identitas kurir yang dipakai tabel berbeda; query lintas tabel harus menjangkau keduanya. |
| Relay score | Skor kurir untuk prioritas matching dan penalti SLA. |
| Boarding PIN | PIN 4 digit penumpang untuk memulai trip ride. |
| Promo budget | Anggaran platform untuk insentif jemput, terpisah dari tarif penumpang. |

---

## 10. PIHAK KETIGA

| Pihak | Fungsi | Status |
|---|---|---|
| Midtrans / Xendit | Payment gateway QRIS dan settlement | Pilihan bisnis, kredensial milik pemilik |
| Firebase Cloud Messaging / APNs | Push notification | Kredensial milik pemilik |
| Google Maps / peta | Geocoding, routing, jarak | Kredensial milik pemilik |
| BMKG / Open-Meteo | Data cuaca untuk pricing dan dana cuaca | PRD `FR-PRICE-004` |
| Verihubs (atau vendor setara) | Face match KYC kurir | Kontrak `UNVERIFIED` |
| Dukcapil | Sumber data kependudukan untuk KYC | Akses legal `UNVERIFIED` |
| BPJS Ketenagakerjaan | Asuransi kurir | Skema dan iuran `UNVERIFIED` |
| Bank / dompet digital | Payout kurir | Integrasi `UNVERIFIED` |
| TURN server | Relay WebRTC panggilan ride | Sudah ada, kredensial milik pemilik |

---

## 11. KEPUTUSAN TERBUKA (perlu pemilik)

1. Tarif ride resmi: tarif dasar, per km, batas surge, pembulatan. (keputusan 2.5)
2. Nominal biaya batal dan no-show penumpang. (brief 2.9)
3. Nominal dan cakupan asuransi kurir serta iuran wajib. (keputusan 2.8, Perpres 27/2026)
4. Produk asuransi penumpang dan nominalnya. (keputusan 2.17)
5. Angka minimum versi klien dan persentase staged rollout. (keputusan 2.21)
6. Dasar hukum dan retensi biometrik KYC, serta kontrak vendor face match.
7. Ambang minimum dan jadwal payout kurir.
8. Apakah fund splitting PRD (PPN 1.1%, dana cuaca 2%, MDR 0.7%) berlaku untuk ride dan food, atau hanya paket.

Sampai keputusan ini ada, implementasi memakai default konservatif yang ditandai `UNVERIFIED` dan dapat diubah admin.

---

## 12. CARA MEMAKAI DOKUMEN INI

- Sebelum mengubah alur uang, status, atau hak aktor, cek klaim di sini.
- Jika kode dan dokumen berbeda, anggap kode sebagai kondisi saat ini dan catat perbedaannya sebagai pertanyaan pemilik.
- Jangan menaikkan `ASSUMED` menjadi `CONFIRMED` tanpa pernyataan pemilik.
- Setiap keputusan bisnis baru yang disetujui pemilik harus ditambahkan ke bagian 11 (dihapus dari daftar terbuka) dan ke `01 Projects/LANCAR/LANCAR — Technical Decisions Log.md` di vault.
