# Audit `market_code` lintas tabel

**Tanggal:** 2026-12-21

## Konvensi yang terbukti berbeda

Diukur langsung dari database (bukan dari nama kolom atau komentar kode):

| Tabel | Nilai tersimpan | Catatan |
|---|---|---|
| `merchants` | `ID`, `ID-JK` (huruf besar) | trigger `guard_merchant_onboarding_state` meng-`UPPER` |
| `merchant_market_verification_requirements` | `ID`, `ID-JK` (huruf besar) | ikut konvensi merchant |
| `courier_market_configs` | `id` (huruf kecil) | tidak dinormalisasi trigger |

Empat fungsi trigger menyentuh `UPPER` pada `market_code`:
`validate_merchant_commission_contract`, `snapshot_food_merchant_commercial_terms`,
`guard_merchant_onboarding_state`, `transition_merchant_onboarding`.

Jadi konvensi huruf besar berlaku untuk merchant, huruf kecil untuk konfigurasi market.
Perbandingan lintas keduanya **wajib** menormalkan.

## Perbandingan lintas tabel yang ditemukan

Seluruh backend hanya punya tiga tempat yang membandingkan `market_code` antar tabel:

| # | Lokasi | Perbandingan | Status |
|---|---|---|---|
| 1 | `order-service/internal/repository/merchant_settlement_repository.go:268-274` | `lower(c.market_code) = lower(m.market_code)` + fallback `c.metadata->'legacy_zone_market_codes' @> to_jsonb(ARRAY[upper(m.market_code)])` | **Aman** — sudah menormalkan kedua sisi, termasuk alias historis |
| 2 | `merchant-service/internal/repository/merchant_quality_repository.go:85-86` (`QualityScore`) | `p.market_code = m.market_code` | **Risiko — diperbaiki** |
| 3 | `merchant-service/internal/repository/postgres_report_repository.go:488` | `LOWER(contract.market_code) = LOWER(COALESCE(NULLIF(m.market_code, ''), $2::text))` | **Diperkeras (defensif)** — bug-nya tidak dapat direproduksi, lihat catatan di bawah |

### Bukti risiko nomor 2

Diukur pada database bersih, kebijakan bertuliskan huruf kecil `'id'` melawan
merchant `'ID'`:

| Perbandingan | Kebijakan cocok |
|---|---:|
| `p.market_code = m.market_code` | **0** |
| `lower(p.market_code) = lower(m.market_code)` | **1** |

Artinya: kebijakan market spesifik **tidak pernah terpilih**. `QualityScore` lalu
jatuh ke kebijakan `'*'`. Ini gagal secara diam-diam — tidak ada error, tidak ada
log; merchant hanya mendapat kebijakan default dan skor kualitasnya dihitung
dengan bobot/ambang yang bukan untuk market-nya.

## Perbaikan

`QualityScore` kini menormalkan kedua sisi:

```sql
AND (LOWER(p.market_code) = LOWER(m.market_code) OR p.market_code = '*')
ORDER BY CASE WHEN LOWER(p.market_code) = LOWER(m.market_code) THEN 0 ELSE 1 END,
         p.effective_from DESC, p.created_at DESC
```

Prioritas market spesifik di `ORDER BY` ikut dinormalkan: tanpa itu, dua kebijakan
yang sama-sama cocok bisa dipilih berdasarkan `effective_from` saja.

## Test regresi

`backend/merchant-service/internal/repository/market_code_normalisation_test.go`

Test membuat merchant sendiri, menulis `market_code` huruf kecil pada `INSERT`
supaya trigger meng-upper-nya, lalu:

1. memastikan nilai tersimpan benar-benar berhuruf besar (kalau tidak, test akan
   hampa dan langsung gagal);
2. menyisipkan kebijakan market-spesifik berhuruf kecil yang **lebih tua** dari
   kebijakan `'*'`, sehingga hanya prioritas market yang bisa memilihnya;
3. memanggil `QualityScore` **produksi** dan menuntut kebijakan itulah yang terpilih;
4. membuktikan perbandingan tanpa `lower()` menghasilkan 0 baris, dan dengan
   `lower()` menghasilkan 1.

### Tiga cacat di test ini yang harus dicatat

Test ini **gagal tiga kali** sebelum benar, dan ketiganya jenis kesalahan yang
sama: harness yang tidak menguji kode yang dijaga.

1. **Menjalankan salinan SQL**, bukan `QualityScore`. Tiga mutasi yang mencabut
   `LOWER()` tetap "HIDUP" karena yang diuji bukan query produksi.
2. **Memilih merchant sembarang** (`ORDER BY created_at LIMIT 1`) yang kebetulan
   sudah berhuruf kecil, sehingga perbandingan tanpa normalisasi tetap cocok.
   Sekarang test mensyaratkan `market_code <> lower(market_code)`.
3. **Cleanup salah urutan** — policy dihapus sebelum scorecard yang mereferensikannya,
   galat FK ditelan `_, _ =`, dan sisa policy dari run sebelumnya memenangi
   pemilihan pada run berikutnya. Sekarang cleanup menghapus scorecard lebih dulu
   dengan mematikan trigger imutabilitas (pola yang sama dengan test quality yang
   sudah ada), lalu policy.

## Bukti mutasi

| # | Mutasi | Hasil |
|---|---|---|
| 1 | Cabut `LOWER()` pada perbandingan (bug asli) | **TERBUNUH** |
| 2 | Normalisasi hanya sisi kebijakan | **TERBUNUH** |
| 3 | Cabut prioritas market spesifik di `ORDER BY` | **TERBUNUH** |

Hasil: **3 terbunuh, 0 hidup** — diverifikasi setelah ketiga cacat test di atas diperbaiki.

## Data dan skema

**Tidak ada data atau skema yang diubah.** Perbaikan ini murni di sisi query
(menormalkan perbandingan saat dibaca). Tidak ada migrasi, tidak ada backfill,
tidak ada penulisan ulang `market_code` yang sudah ada.

Normalisasi data secara permanen (mis. menyamakan konvensi di
`courier_market_configs`) sengaja **tidak** dilakukan di sini: itu perubahan data
yang berjalan dan harus lewat migrasi bertahap tersendiri, lengkap dengan
penulisan ganda (dual-write) selama masa transisi.

## Sisa risiko

- `postgres_report_repository.go:488` kini memakai `LOWER()` di kedua sisi. Perlu
  dicatat jujur bahwa **bug-nya tidak dapat direproduksi** pada skema sekarang:
  trigger `trg_validate_merchant_commission_contract` menjalankan
  `NEW.market_code := UPPER(...)` saat kontrak ditulis, dan
  `merchants.market_code` NOT NULL dengan default `'ID-JK'`. Jadi tidak ada jalur
  di mana kedua sisi bertemu dengan konvensi berbeda di data tersimpan.
  Perubahan ini murni **pengerasan defensif**: join tidak boleh bergantung pada
  trigger di tabel lain yang terus meng-upper nilai. Testnya
  (`commission_market_normalisation_test.go`) membuktikan kontrak market spesifik
  terpilih alih-alih tarif standar, dan **tidak** membuktikan proteksi terhadap
  bug yang tidak ada — mencabut `LOWER()` tidak membuat test itu gagal.
- Audit ini menyisir perbandingan `kolom = kolom` dan lookup market pada query
  pembaca. Perbandingan di kode Go terhadap string literal (mis.
  `if market == "ID"`) tidak tercakup.
