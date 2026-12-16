# AUDIT-PARAM — parameter bisnis: mana yang configurable, mana yang masih literal

Status: **PARTIAL** — 1 temuan kritis (keputusan pemilik), sisanya terdaftar
Latar: keputusan pemilik 2026-12-17 yang menuliskan aturan di `AGENTS.md` §6.1 dan
global contract §3B.8. Dokumen ini adalah audit pertama terhadap aturan itu.

## Ringkasan

| Kategori | Jumlah |
|---|---|
| Key config uang di `system_configs` | 174 total, ≥30 terkait uang |
| Key uang **punya** permukaan admin (API + UI) | 11 dari 15 sampel |
| Key uang **tanpa** permukaan UI | 4 |
| Literal uang di kode produksi | 10 |
| Literal persen/rate di kode produksi | 22 |
| **Temuan kritis** | **1** |

Kabar baiknya: mekanismenya **sudah ada dan bekerja**. `PATCH /admin/settings/:key`
(`backend/admin-service/src/routes/admin.routes.ts:134`, dengan `requireTotp`),
`updateConfigMutation` di `admin-dashboard/src/pages/useSettingsData.ts:190`, dan panel
`walletfees`/`insurance`/`parameters` benar-benar memanggilnya untuk key uang nyata
(`insurance_premium_rate`, `withdrawal_fee_customer`, dst).

Jadi masalahnya bukan "belum ada UI". Masalahnya adalah **literal di kode yang membayangi
config**, dan **satu inkonsistensi satuan** yang membuat angka config tidak bermakna.

## TEMUAN KRITIS — `platform_fee_pct`: satuan tidak konsisten 100×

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

### Kenapa saya TIDAK memperbaikinya

Perbaikan yang benar bergantung pada mana yang dimaksudkan:

- **Opsi A** — nilai DB salah, seharusnya `1.5` / `3.0`. Perbaikan = migrasi UPDATE data.
- **Opsi B** — nilai DB benar sebagai fraksi, kode salah karena tidak mengalikan 100.
  Perbaikan = ubah pembacaan.

Keduanya mengubah tagihan nyata sebesar 100×. Itu **keputusan bisnis pemilik**, bukan
keputusan agen. Saya menandainya sebagai OWNER_QUESTION, bukan mengubahnya diam-diam.

Yang saya tinggalkan: test audit yang mencatat rasio 100× itu, sehingga siapa pun yang
menyeragamkan konvensi akan melihat angkanya bergeser dan tidak bisa melakukannya diam-diam.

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

## Yang perlu diputuskan pemilik

1. **`platform_fee_pct`: persen atau fraksi?** Bila persen, nilai DB harus dimigrasi
   (0.015 → 1.5). Bila fraksi, kode harus mengalikan 100 saat membaca. Salah memilih berarti
   tagihan bergeser 100×.
2. **Batas tip, santunan kematian, plafon koreksi** — pindahkan ke config sekarang, atau
   tetap sebagai konstanta dengan alasan tertulis?
3. **4 key tanpa UI** — bangun panel adminnya, atau terima bahwa mengubahnya butuh deploy?

## Batas audit ini

- Ini audit permukaan: saya memeriksa konvensi, pemakaian, dan permukaan UI. Saya **tidak**
  memverifikasi angka mana yang sesuai regulasi — tidak ada akses web, dan itu domain legal.
- Data order nyata tidak tersedia di DB uji, sehingga dampak ke pelanggan **UNVERIFIED**.
- Saya tidak mengklaim seluruh 174 key config sudah dipetakan; 15 key terkait uang disampel
  dan diperiksa satu per satu.
