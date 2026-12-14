# F5 — Di mana biaya tunggu hidup (keputusan)

**Tanggal:** 2026-12-14
**Status:** DIPUTUSKAN untuk lapisan data; integrasi settlement menyusul
**Terkait:** F5 (`docs/task-evidence/F5.md`), L1 (batas 8%), RH-016 (hold insentif)

## Pertanyaan

Biaya tunggu hanya diketahui **setelah** driver tiba dan perjalanan dimulai. Tapi fare ride dibekukan **saat penawaran** dan kolomnya tidak dapat diubah. Jadi di mana angka itu disimpan?

## Fakta yang membatasi pilihan (diperiksa, bukan diasumsikan)

| Fakta | Bukti |
|---|---|
| `driver_offer_snapshots.fare_amount_idr` tidak dapat diubah | trigger `prevent_driver_offer_snapshot_mutation` → `'driver_offer_snapshots pricing columns are immutable'` |
| Fare dibekukan saat penawaran, bukan saat selesai | `ride_dispatch.go:277` "written once at offer time and finalized at accept"; `finalizeRideOffer` dipanggil setelah accept |
| Settlement membaca fare dari snapshot, **bukan** dari `orders.total_price_idr` | `postgres_ride_settlement_repository.go:104` memilih `s.fare_amount_idr` dari snapshot `finalized` |
| `orders` tidak punya kolom pembayaran | hanya ada harga: `base_price_idr`, `total_price_idr`, `platform_fee_idr`, `distance_fee_idr`, `surge_fee_idr` |
| Penagihan penumpang terjadi di payment-service (`payment_intents`), bukan di order-service | tidak ada `payment_status` di `orders`; intent punya state sendiri `CREATED…CAPTURED…SETTLED` |
| `on_trip_at` kini terisi pada transisi `on_trip` | commit `fbdafb65`, dibuktikan di Postgres |

Konsekuensi langsung: **biaya tunggu tidak boleh dilipat ke fare**, karena fare yang dipakai settlement adalah baris immutable yang ditulis sebelum driver menunggu. Melipatnya berarti mengubah baris yang justru dirancang untuk tidak berubah.

## Opsi yang dipertimbangkan

### Opsi A — kolom baru pada snapshot, diisi saat finalisasi accept
Finalisasi accept terjadi tepat setelah accept, **sebelum** driver tiba. Pada titik itu biaya tunggu belum ada. Ditolak: tidak ada nilai untuk diisi.

### Opsi B — kolom baru pada `orders`, dibekukan saat settlement
Settlement berjalan di transaksi yang sama dengan jurnal. Biaya tunggu dihitung dari `driver_arrived_at` → `on_trip_at` (keduanya sudah tersimpan) dan policy yang berlaku, lalu **disimpan ke `orders`** agar angka yang dijurnal dapat direproduksi persis dari barisnya, bukan dihitung ulang dari konfigurasi yang bisa berubah.

### Opsi C — hitung ulang setiap kali struk dibuka, tanpa menyimpan
Ditolak: struk yang dibuka bulan depan akan menampilkan angka berbeda bila nominal per menit diubah. Untuk uang, struk harus dapat direproduksi.

## Keputusan

**Opsi B.** Biaya tunggu hidup sebagai kolom tersendiri `orders.waiting_fee_idr` yang dibekukan pada saat settlement, **bukan** sebagai perubahan pada fare snapshot.

Alasan:

1. **Tidak menyentuh baris immutable.** Fare snapshot tetap satu-satunya sumber angka yang ditulis saat penawaran; biaya tunggu tidak memaksa trigger kehilangan gunanya.
2. **Tidak mengubah komisi.** Komisi tetap dihitung dari fare. Karena biaya tunggu adalah *biaya jasa layanan transportasi* (bukan biaya layanan aplikasi), menambahkannya ke penyebut hanya **menurunkan** share 8% — tidak pernah melanggarnya. Ini sesuai L1.
3. **Jurnal tetap seimbang.** Biaya tunggu masuk sebagai pasangan leg tersendiri (debit `unearned_revenue`, kredit `courier_payable`) — ia sampai ke driver lewat payout, tidak berhenti di platform.
4. **Reproducible.** Angka yang dijurnal tersimpan pada baris order, sehingga struk dan jurnal tidak dapat berbeda pendapat.

## Dampak

| Lapisan | Dampak |
|---|---|
| Skema | kolom baru `orders.waiting_fee_idr BIGINT NULL` |
| Settlement | membaca/menulis kolom ini; menambah pasangan leg bila > 0 |
| Struk | baris "biaya tunggu" sebagai sub-baris transportasi |
| Komisi 8% | tidak berubah; share hanya bisa turun |
| Config | tiga key yang sudah dideklarasikan di domain + clamp |

## Cara mengubah keputusan

Nominal per menit dan ceiling adalah konfigurasi (`ride_waiting_fee_per_minute_idr`, `ride_waiting_fee_grace_seconds`, `ride_waiting_fee_ceiling_idr`). Default **0** — artinya tidak menagih siapa pun sampai pemilik menetapkan nominal. Mengubah tempat penyimpanan berarti mengubah settlement, bukan sekadar config.

## Status verifikasi

- Aturan biaya tunggu: **terbukti** (21 test).
- Fold ke fare: **terbukti** di tingkat builder, tetapi **tidak dipakai** jalur penawaran karena keputusan ini.
- Kolom penyimpanan: migrasi ditambahkan pada ronde ini.
- Integrasi settlement: **belum** — langkah berikutnya.
- Nominal: **UNVERIFIED**, menunggu keputusan pemilik (brief §2.9).

## Risiko terbuka

1. Settlement harus memperlakukan biaya tunggu sebagai biaya transportasi; salah klasifikasi akan menggeser batas 8%.
2. `driver_arrived_at` atau `on_trip_at` yang NULL (data defect) harus menghasilkan biaya nol dan tercatat sebagai anomali data — bukan biaya yang dikarang.
3. Bila penagihan penumpang kelak terjadi **sebelum** settlement, biaya tunggu harus masuk ke alur capture, bukan ditambahkan setelahnya. Saat ini tidak ada capture di order-service, jadi risiko ini belum aktif.

## TEMUAN 2026-12-14: risiko 3 ternyata SUDAH AKTIF — integrasi settlement diblokir

Risiko nomor 3 di atas ditulis sebagai kemungkinan. Saat hendak menyambung settlement, ternyata ia sudah menjadi keadaan yang berjalan. Bukti terukur dari database:

```text
payments : status=paid   amount_idr=13260   created_at=2026-12-10 01:18:31   paid_at=01:18:31
orders   : total_price_idr=13260            created_at=01:04:18              updated_at=01:32:58
```

Dua hal yang dibuktikan baris itu:

1. **Jumlah tagihan sama persis dengan fare snapshot** (`13260`), bukan fare final. Artinya yang ditagih ke penumpang adalah harga yang dibekukan saat penawaran.
2. **Tagihan sudah `paid` pada `01:18:31`**, yaitu sekitar 14 menit **sebelum** order tersentuh terakhir pada `01:32:58` (saat completion). Jadi uang penumpang masuk lebih dulu, perjalanan selesai kemudian.

Dan jalur penagihan setelah perjalanan **tidak ada** di order-service:

```text
# tidak ditemukan sama sekali di backend/order-service/internal
customer_wallets | customer_wallet_transactions | debitCustomer | chargeCustomer   -> (tidak ada)

# yang ditulis insertRideSettlementLedger hanya:
INSERT ledger_journals, INSERT ledger_entries,
INSERT courier_earnings_ledger (x2), INSERT/UPDATE courier_wallets, INSERT courier_wallet_transactions
```

## Konsekuensi: menulis biaya tunggu di settlement akan mencetak uang

`BuildRideSettlementLegs` sekarang menghitung payout sebagai `Fare + Waiting − Commission`, dan `creditRideDriverWallet` mengkredit driver sebesar payout itu. Bila `WaitingFeeIDR` diisi pada settlement:

- driver menerima uang untuk waktu tunggu,
- tetapi **tidak ada pemasukan** yang pernah ditagihkan ke penumpang untuk itu,
- sehingga saldo driver bertambah sementara platform menanggungnya sebagai kerugian tanpa dasar transaksi.

Itu bukan sekadar bug angka; itu memindahkan uang tanpa sumbernya. Karena itu **integrasi settlement DIHENTIKAN di sini secara sengaja**, bukan diselesaikan setengah jalan.

## Yang harus ada sebelum biaya tunggu boleh dijurnal

Urutannya tidak bisa dibalik — menagih dulu, baru menjurnal:

1. **Keputusan produk/legal tentang basis penagihan.** Apakah biaya tunggu ditagih (a) sebagai tagihan tambahan setelah perjalanan, (b) dengan menahan dana (authorize) di awal lalu menagih sesuai pemakaian, atau (c) tidak ditagih sama sekali dan menjadi beban platform. Ketiganya menghasilkan alur uang yang berbeda, dan brief §2.9 belum memutuskan nominalnya.
2. **Mekanisme penagihan nyata** sesuai pilihan di atas: endpoint capture tambahan, atau alur authorize-and-capture di payment-service, atau keputusan eksplisit bahwa biaya tunggu disubsidi platform (dengan anggaran yang tercatat).
3. **Baru setelah itu** settlement menulis `orders.waiting_fee_idr` dan mengoper nilainya ke `buildRideSettlementLedgerEntries`.

## Yang TIDAK boleh dilakukan

- Mengisi `WaitingFeeIDR` di settlement tanpa jalur penagihan. Ini yang akan menghasilkan uang tanpa sumber.
- Mengubah `payments.amount_idr` setelah `paid`. Itu mengubah bukti tagihan yang sudah lunas.
- Menurunkan nominal menjadi 0 lalu mengklaim fitur selesai. Default 0 berarti "tidak menagih", dan itu bukan F5 selesai — itu F5 belum aktif.

## Status

Aturan, kolom, keputusan penempatan, dan pembentuk leg sudah terbukti (28 test). Integrasi settlement **diblokir** oleh ketiadaan jalur penagihan, dan blokir ini dicatat di `docs/task-evidence/F5.md`.
