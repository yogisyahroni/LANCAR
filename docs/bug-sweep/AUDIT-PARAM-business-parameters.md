# AUDIT-PARAM — parameter bisnis: mana yang configurable, mana yang masih literal

Status: **RESOLVED** — keputusan pemilik 2026-12-17 diambil dan diterapkan; sisa yang tidak
bisa dikerjakan tanpa konsumen nyata dicatat di §Yang tetap terbuka.
Latar: keputusan pemilik 2026-12-17 yang menuliskan aturan di `AGENTS.md` §6.1 dan
global contract §3B.8. Dokumen ini adalah audit pertama terhadap aturan itu.

## Keputusan pemilik dan penerapannya

| Pertanyaan | Keputusan | Diterapkan |
|---|---|---|
| `platform_fee_pct` persen atau fraksi? | **Persen** | migrasi `20261216000002`, 3 pemanggil diselaraskan |
| Literal uang dipindah ke config? | **Ya** | `tip_service`, `service_adjustment_service`, `driver_points_service` + seed |
| 4 key tanpa UI? | **Bangun panelnya** | seksi "Platform & Courier Fees" di panel Wallet & Fees |

### 1. `platform_fee_pct` diseragamkan ke PERSEN

Akhirnya jelas mana yang salah: data memang **fraksi**, dan jalur food salah karena memakai
`MultiplyPercent` pada nilai fraksi. Keputusan pemilik adalah memakai **persen**, sehingga
datanya yang dikonversi — bukan helper-nya.

Migrasi `20261216000002_platform_fee_pct_percent.sql`:

```text
SEBELUM  products: 0.0150,0.0300   orders: 0.00,0.02,0.03
SESUDAH  products: 1.5000,3.0000   orders: 0.00,2.00,3.00
```

Pemanggil diselaraskan dalam paket yang sama — `pricing_service.go` yang tadinya memakai
`MultiplyFloatRate` (benar untuk fraksi) kini memakai `MultiplyPercent`. Mengubah salah satu
sisi saja akan menggeser tagihan 100× ke arah sebaliknya, jadi keduanya harus satu commit.

Constraint `CHECK (platform_fee_pct >= 0 AND platform_fee_pct <= 100)` dipasang supaya salah
satuan berikutnya tertangkap, bukan diam-diam lolos.

Dikunci test: order Rp30.000 dengan 1,5% menghasilkan **Rp450**
(`platform_fee_percent_test.go`).

### 2. Fallback yang menimpa nol dihapus

`if platformFeePct <= 0 { platformFeePct = 10 }` di `food_order_service.go` dan
`food_quote_service.go` dihapus. Nol adalah nilai sah (promo biaya layanan gratis);
menggantinya diam-diam menagih pelanggan 10% yang tidak pernah dipilih siapa pun.
Dikunci test `TestPlatformFeeZeroStaysZero`.

### 3. Literal uang dipindah ke config

| Sebelum | Sekarang | Key config |
|---|---|---|
| `minTipAmountIDR = 1000` | `tipBounds()` | `tip_min_amount_idr` |
| `maxTipAmountIDR = 200000` | `tipBounds()` | `tip_max_amount_idr` |
| `maxServiceAdjustmentDeltaIDR = 10_000_000` | `maxDeltaIDR()` | `service_adjustment_max_delta_idr` |
| `minBonusPayoutIDR = 10000` | `minBonusPayout()` | `driver_points_min_bonus_payout_idr` |

Nilai seed **sama** dengan literal yang digantikan, jadi tidak ada perubahan perilaku —
yang berubah hanya siapa yang berwenang mengubahnya. Nol tetap dihormati di ketiganya;
tidak ada satu pun yang memperlakukan 0 sebagai "belum diatur".

`TipService` dan `ServiceAdjustmentService` sebelumnya tidak punya akses config sama sekali;
keduanya kini menerima `ConfigRepository`.

### 4. Panel admin untuk key yang tadinya tanpa UI

Seksi baru "Platform & Courier Fees" di panel **Wallet & Fees**
(`admin-dashboard/src/pages/settings/walletfees.tsx`) mencakup:
`platform_fee_pct`, `min_platform_fee_idr`, `courier_payout_fee_idr`,
`ride_payout_min_withdrawal_idr`, `pricing_min_commission_floor_idr_ride_hailing`.

Semuanya memakai `updateConfigMutation` → `PATCH /admin/settings/:key` yang sudah ada.
Field persen diberi keterangan eksplisit "1,5 berarti 1,5%. Bukan fraksi 0,015" supaya
kesalahan konvensi tidak terulang dari sisi UI.

Verifikasi: `npx tsc -b` OK, `npx eslint src/pages/settings/walletfees.tsx` OK.

## Ringkasan

| Kategori | Jumlah |
|---|---|
| Key config uang di `system_configs` | 174 total, ≥30 terkait uang |
| Key uang **punya** permukaan admin (API + UI) | 11 dari 15 sampel |
| Key uang **tanpa** permukaan UI | 4 |
| Literal uang di kode produksi | 10 |
| Literal persen/rate di kode produksi | 22 |
| **Temuan kritis** | **1** (diperbaiki 2026-12-17 setelah keputusan pemilik) |

Kabar baiknya: mekanismenya **sudah ada dan bekerja**. `PATCH /admin/settings/:key`
(`backend/admin-service/src/routes/admin.routes.ts:134`, dengan `requireTotp`),
`updateConfigMutation` di `admin-dashboard/src/pages/useSettingsData.ts:190`, dan panel
`walletfees`/`insurance`/`parameters` benar-benar memanggilnya untuk key uang nyata
(`insurance_premium_rate`, `withdrawal_fee_customer`, dst).

Jadi masalahnya bukan "belum ada UI". Masalahnya adalah **literal di kode yang membayangi
config**, dan **satu inkonsistensi satuan** yang membuat angka config tidak bermakna.

## TEMUAN KRITIS (SUDAH DIPERBAIKI) — `platform_fee_pct`: satuan tidak konsisten 100×

> **Status: FIXED.** Pemilik memilih satuan persen; data dimigrasi dan tiga pemanggil
> diselaraskan. Bagian ini dipertahankan sebagai catatan bagaimana temuan itu dibuktikan,
> bukan sebagai daftar hal yang belum dikerjakan.

### Bukti

1. `Money.MultiplyPercent` menyatakan kontraknya eksplisit
   (`internal/domain/money.go:119`):
   > `// MultiplyPercent applies a percentage expressed in human units (for example, 2.5 means 2.5%)`

2. Database menyimpan **fraksi**, bukan persen:

   ```
   delivery_service_products.platform_fee_pct
   food_delivery    0.0150     <- dibaca sebagai 0,015%
   tambal_ban_motor 0.0300     <- dibaca sebagai 0,030%
   ```

   `system_configs` juga campur: `admin_fee_pct = 5` (persen) tetapi
   `merchant_transaction_fee_pct = 0.025` (fraksi).

3. Tidak ada konversi di jalur pemakaian. `food_order_service.go:319` memakai nilai itu
   langsung:

   ```go
   platformFeePct := svc.PlatformFeePct
   if platformFeePct <= 0 { platformFeePct = 10 }
   platformFeeMoney, err := domain.LegacyIDR(subtotal).MultiplyPercent(platformFeePct)
   ```

   Pencarian `PlatformFeePct * 100` di seluruh `internal/` → **nol hasil**.

4. Diukur dengan eksekusi, bukan perkiraan
   (`internal/domain/platform_fee_convention_audit_test.go`):

   ```
   subtotal Rp30000
   dengan nilai DB apa adanya (0.0150)  -> biaya Rp5
   dengan konversi fraksi->persen (1.5) -> biaya Rp450
   ```

   Selisih **100×**. Biaya platform Rp5 dari order Rp30.000 bukan angka yang masuk akal;
   Rp450 (1,5%) masuk akal.

5. Tidak ada validasi rentang di kode, dan tidak ada `CHECK` pada
   `delivery_service_products.platform_fee_pct` (constraint lain ada, kolom ini tidak).

### Kenapa saat audit saya tidak memperbaikinya sendiri

Perbaikan yang benar bergantung pada mana yang dimaksudkan:

- **Opsi A** — nilai DB salah, seharusnya `1.5` / `3.0`. Perbaikan = migrasi UPDATE data.
- **Opsi B** — nilai DB benar sebagai fraksi, kode salah karena tidak mengalikan 100.
  Perbaikan = ubah pembacaan.

Keduanya mengubah tagihan nyata sebesar 100× dan itu keputusan bisnis pemilik. **Pemilik
kemudian memilih Opsi A (persen)** dan penerapannya ada di §Keputusan pemilik di atas.

Test audit yang meninggalkan jejak rasio 100× tetap dipertahankan, sehingga siapa pun yang
menyeragamkan konvensi lagi akan melihat angkanya bergeser dan tidak bisa melakukannya
diam-diam.

**Dampak saat ini tidak dapat dipastikan tanpa data order nyata.** Query ke `orders` untuk
`food_delivery` dengan `platform_fee_pct` terisi mengembalikan **nol baris** di database uji,
jadi saya tidak bisa menyatakan "tagihan pelanggan sekarang salah". Yang terbukti adalah
inkonsistensi konvensinya.

## Temuan lain

### Literal uang di kode (10) — bertentangan dengan aturan §6.1 poin 1

| Lokasi | Nilai | Catatan |
|---|---|---|
| `domain/incident_liability.go:90` | `InsidenDefaultsDeathBenefitIDR = 1_000_000` | santunan kematian; seharusnya config, sama seperti iuran BPJS |
| `service/tip_service.go:15-16` | `minTipAmountIDR = 1000`, `maxTipAmountIDR = 200000` | batas tip = parameter bisnis |
| `domain/ride_payout_withdrawal.go:23-31` | floor/ceiling/default penarikan | sebagian sudah ada key `ride_payout_min_withdrawal_idr` |
| `domain/ride_waiting_fee.go:48-65` | default & ceiling biaya tunggu | ada key config terpisah |
| `service/driver_points_service.go:31` | `minBonusPayoutIDR = 10000` | ambang bonus |
| `service/service_adjustment_service.go:14` | `maxServiceAdjustmentDeltaIDR = 10_000_000` | plafon koreksi |

### Fallback yang menimpa nol sah (2) — melanggar §6.1 poin 2

`food_order_service.go:319` dan `food_quote_service.go:251` memakai
`if platformFeePct <= 0 { = 10 }` — pola yang persis dilarang aturan baru: nilai `0`
yang sah (mis. promo gratis biaya layanan) akan diam-diam diganti 10%.

**Ini logika bisnis yang salah terlepas dari audit satuan di atas**, dan bisa diperbaiki
tanpa menunggu keputusan pemilik — tetapi saya belum melakukannya di ronde ini agar tidak
mencampur perbaikan perilaku dengan perubahan data yang masih menunggu keputusan.

### Key uang tanpa permukaan UI (4)

`courier_payout_fee_idr`, `min_platform_fee_idr`,
`pricing_min_commission_floor_idr_ride_hailing`, `ride_payout_min_withdrawal_idr` —
ada di `system_configs` tetapi tidak dirujuk di `admin-dashboard/src` mana pun. Menurut
§6.1 poin 4, parameter ini **belum configurable dalam praktik**: mengubahnya masih butuh
insinyur.

### Literal persen lain (22) — sebagian sah

Banyak di antaranya bukan parameter bisnis melainkan skala/rumus
(`ridePercentScale = 100`, `discountPct = 0`, inisialisasi variabel). Penyaringan lebih lanjut
perlu dilakukan sebelum menyebutnya pelanggaran; saya tidak mengklaim ke-22 itu semua salah.

## Reproduksi

```bash
# 1. Konvensi persen di kode
grep -n "MultiplyPercent applies" backend/order-service/internal/domain/money.go

# 2. Nilai di database (fraksi)
docker exec tembus-db psql -U postgres -d tembus -c \
  "SELECT code, platform_fee_pct FROM delivery_service_products ORDER BY code;"

# 3. Tidak ada konversi
grep -rn "PlatformFeePct \* 100\|PlatformFeePct / 100" backend/order-service/internal/

# 4. Bukti terukur
cd backend/order-service && go test ./internal/domain -run TestPlatformFeeConventionImpact -v
```

## Yang tetap terbuka setelah keputusan dijalankan

1. **Santunan kematian (`InsidenDefaultsDeathBenefitIDR`)** tetap sebagai konstanta domain.
   Bukan karena diabaikan: `DefaultIncidentLiabilityPolicy()` **tidak dipakai satu pun jalur
   produksi** — hanya test. Memindahkannya ke config sekarang akan menghasilkan kode mati yang
   membaca key tanpa ada yang memakainya. Ia harus dipindahkan bersamaan dengan saat kebijakan
   sanksi insiden mulai dipakai, dan itu pekerjaan L8/L13, bukan pekerjaan audit ini.
2. **Key yang nilainya 0 dan sah** tidak diberi nilai seed paksa. Contoh
   `pricing_min_commission_floor_idr_ride_hailing = 0` berarti "tanpa lantai komisi", dan
   itu keputusan yang berlaku sampai diubah.
3. **22 literal persen lainnya** belum disaring satu per satu. Sebagian besar adalah skala
   rumus (`ridePercentScale = 100`) atau inisialisasi, bukan parameter bisnis. Menyebut
   ke-22-nya pelanggaran tanpa memeriksa satu per satu akan menjadi klaim tanpa bukti.

## Batas audit ini

- Ini audit permukaan: saya memeriksa konvensi, pemakaian, dan permukaan UI. Saya **tidak**
  memverifikasi angka mana yang sesuai regulasi — tidak ada akses web, dan itu domain legal.
- Data order nyata tidak tersedia di DB uji, sehingga dampak ke pelanggan **UNVERIFIED**.
- Saya tidak mengklaim seluruh 174 key config sudah dipetakan; 15 key terkait uang disampel
  dan diperiksa satu per satu.
