# UX/UI Audit — Customer App Home & Alur

**Tanggal:** 2026 audit session · **Lingkup:** `android-app-customer` — Home (Dashboard) + alur navigasi utama
**Metode:** Audit kode UI (Compose) + peta navigasi, dibandingkan terhadap DESIGN.md (source of truth) dan pola standar industri (Gojek/Grab/Shopee/DoorDash, Material Design 3, WCAG 2.1). Bukti = baris kode spesifik, bukan asumsi.
**Status bukti:** MEASURED (dibaca dari kode). Tidak ada screenshot runtime home yang dianalisis; `window_dump.xml` di root modul adalah dump layar Login, bukan Home.

---

## 1. Ringkasan Eksekutif

**Verdict: STRUKTUR SUDAH BENAR, EKSEKUSI VISUAL DI BAWAH STANDAR.**

Perasaan "aneh" yang Anda rasakan valid dan bisa dijelaskan dengan 3 akar masalah:

1. **Tipografi terlalu kecil dan tidak konsisten** — home memakai teks 7–10sp secara luas (standar industri: caption minimum 11–12sp, body 14sp). Ini penyebab #1 kesan "sempit/murahan".
2. **Warna hardcoded menembus design system** — belasan hex literal (`0xFF003D27`, `0xFFEAF6F0`, dst.) tersebar di komponen home, sehingga kartu-kartu punya "bahasa warna" yang tidak seragam dan berisiko rusak di dark mode.
3. **Tumpukan promosi/lokasi yang berlebihan** — sampai 3–4 permukaan banner dengan gaya visual berbeda + 2 baris lokasi yang melakukan aksi sama, di atas-the-fold.

Yang **sudah benar** (dan di atas rata-rata proyek sejenis): state design (empty/loading/error lengkap, tidak ada data sintetis), semantic a11y (`contentDescription`, `Role.Button`), pull-to-refresh, banner jaringan lambat, gating fitur ride yang fail-closed, dan struktur informasi home yang menjawab 4 pertanyaan DESIGN.md §12.

---

## 2. Benchmark: Standar Industri Home Aplikasi Delivery/Super-app

Kriteria yang dipakai Gojek, Grab, Shopee, DoorDash, Uber pada home mereka:

| # | Kriteria | Standar | LANCAR Home | Status |
|---|----------|---------|-------------|--------|
| 1 | Order aktif muncul paling atas | Kartu order aktif sebelum konten lain | `CompactActiveOrdersSummaryCard` pertama setelah header | ✅ |
| 2 | Satu baris lokasi, tap → pilih alamat | 1 row, jelas, ≥44dp | 2 baris (pill di samping brand + baris "LOKASI ANDA"), aksi sama, teks 9–10sp | ❌ |
| 3 | Search bar menonjol, teks ≥14sp | Placeholder terbaca | Tinggi 40dp, placeholder 11sp, ikon GridView dekoratif tanpa fungsi | ⚠️ |
| 4 | Maks 1–2 banner, gaya visual seragam | 1 komponen promo | Hero statis + carousel + DynamicHomeRenderer + legacy `GlobalBannerCard` = hingga 4 permukaan, 3 gaya berbeda | ❌ |
| 5 | Tipografi: body ≥14sp, caption ≥11–12sp | Material 3 / HIG | 7sp, 8sp, 9sp, 10sp digunakan luas | ❌ |
| 6 | Touch target ≥48dp (Material/WCAG 2.5.5) | 48dp | Tombol top-up 27dp, CTA "Lacak Live" 28dp, search 40dp | ❌ |
| 7 | Empty state yang jujur & berarah | Tidak ada data palsu | `EmptyActiveOrderCard`, `QuickRepeatEmptyState`, empty strip kuliner — semua benar | ✅ |
| 8 | Bottom nav 5 tab, ikon+label | 5 destinasi | 5 tab (Beranda/Aktivitas/Pesan/Notifikasi/Akun) | ✅ |
| 9 | Dark mode aman | Semua warna via token | Banyak hex literal light-only | ❌ |
| 10 | Feedback jaringan (offline/slow) | Banner + retry | `CustomerNetworkRecoveryBanner` + slow detect 5s | ✅ |

**Skor: 4 dari 10 kriteria lolos penuh.** Ini menjelaskan kenapa terasa "standar tapi aneh" — kerangkanya benar, lapisan visualnya tidak.

---

## 3. Temuan UI Home (dengan bukti)

### 3.1 Tipografi — MASALAH UTAMA (P0)

Ukuran font yang terukur di komponen home:

| Elemen | Ukuran | Seharusnya |
|---|---|---|
| Badge tile "24 Jam"/"Cepat" | 7sp (lineHeight 8sp) | ≥11sp |
| Subtitle tile ("Kuliner Hangat", "Darurat Siaga") | 7sp | ≥11sp atau dihapus |
| Label wallet "SALDO TEMBUS-PAY" | 8sp | 11–12sp |
| Status pill order aktif | 8sp | 11–12sp |
| Tagline "CEPAT & SIAGA" | 8sp | dihapus (noise) |
| Meta kartu merchant (rating, jarak, nama) | 8–9sp | 11–12sp |
| Baris "LOKASI ANDA" + alamat | 9–10sp | 12–13sp |
| CTA "Semua (N)", "Lacak Live", "Pesan" | 9sp | 12sp |
| Placeholder search | 11sp | 14sp |

Dampak: teks terkecil di industri (7–9sp ≈ teks legal/disclaimer), padahal dipakai untuk **informasi inti** (saldo, status order, ETA, rating). Empat ukuran header berbeda (14/15/16/18/20sp) dipakai untuk level section yang setara → hierarki tidak bisa dibaca.

### 3.2 Warna hardcoded menembus design system (P1)

Token `DESIGN.md` §3 ada dan dipakai sebagian, tapi komponen home mengandung hex literal:

- `FigmaPromoBanner`: `0xFF003D27` (kartu), `0xFFA7C4B6` (body), `0xFF1E654A`, `0xFFB8D8C7` (dekorasi lingkaran)
- `WalletCard`: `0xFF006640`, `0xFFE4F4EC`, `0xFFA9D4C0`, `0xFF1B7A59`
- `TembusHomeServiceTile`: `0xFFEAF6F0`, `0xFFFFF0E7`, `0xFFFFEAE6`, `0xFFE75B19`, `0xFFE2472F`
- `TembusFoodRecommendationStrip`: `0xFFEAF5EE`, `0xFFFFF0E7`
- `DashboardScreen` (hero fallback): `0xFFD4F73C`, `0xFF003822`

Konsekuensi: (a) kartu promo hijau-gelap vs kartu konten putih vs tile soft-pastel = 3 "bahasa visual" dalam satu scroll; (b) warna light-only ini kemungkinan gagal di dark theme; (c) melanggar aturan proyek sendiri ("no parallel design systems", AGENTS.md §8).

### 3.3 Duplikasi baris lokasi (P1)

`FigmaHomeHeader` me-render **dua** elemen lokasi yang keduanya `clickable → onLocationClick`:
1. Pill kecil di sebelah wordmark brand (10sp)
2. Baris "LOKASI ANDA — {alamat}" (9sp) + baris error lokasi di bawahnya

Standar Gojek/Grab: satu baris lokasi yang jelas. Dua baris kecil bertumpuk + pesan error 10sp = area header terasa ramai dan "pecah".

### 3.4 Tumpukan banner (P1)

Urutan render di `DashboardScreen`:
`FigmaPromoBanner` (hero, kartu hijau gelap) → `TembusHeroCarousel` (banner CMS, kartu primaryContainer + dots oranye) → `DynamicHomeRenderer` (bisa render section banner lagi dari manifest) → `GlobalBannerCard` (legacy, kartu primaryContainer lagi).

Tiga gaya visual berbeda untuk konsep yang sama ("promosi"), berpotensi tampil bertumpuk dalam satu layar. Standar industri: satu sistem carousel.

### 3.5 IA: tile "Lainnya" membuka Search (P1)

`TembusHomeServiceGrid.onMoreClick = onSearchClick`. Isi `TembusUniversalSearchScreen` saat kosong = 5 intent yang **identik dengan 5 tile yang sudah ada di home** (pickup, food, aggregator, tambal ban, towing). User yang menekan "Lainnya" melihat daftar layanan yang sama → loop kosong. Standar: "Lainnya" = grid layanan lengkap; atau tile di-rename "Cari".

### 3.6 Touch target (P1)

- Tombol top-up wallet: `IconButton` 27dp (harus ≥48dp)
- CTA pill "Lacak Live"/"Semua": tinggi 28dp
- Search bar: 40dp
- Pill voucher: text-only ~22dp

### 3.7 Yang sudah baik (pertahankan)

- Semantic a11y di hampir semua elemen interaktif (`contentDescription`, `role = Role.Button`) — termasuk deskripsi kontekstual lokasi ("Pilih area dan aktifkan lokasi" vs "Lokasi aktif X. Ubah area").
- Empty state jujur: tidak ada order/merchant/rating sintetis; kartu kosong mengarahkan ke aksi.
- Banner offline/slow/retrying dengan retry manual.
- `SharedTransition` untuk indikator nav + reset pill nav saat kembali (fix UIUX-2026-002 sudah ada).
- Gating ride fail-closed (flag + versi + geofence).

---

## 4. Temuan Alur (Flow)

### 4.1 Peta navigasi yang terverifikasi dari kode

| Dari | Aksi | Tujuan (RootNavGraph) | Status |
|---|---|---|---|
| Bottom nav | Beranda | `popBackStack(Dashboard)` | ✅ benar (tidak menumpuk stack) |
| Bottom nav | Aktivitas | `Screen.History` | ✅ |
| Bottom nav "Pesan" | — | `Screen.Messages` (inbox chat per-order) | ✅ runtime benar, ⚠️ naming (lihat 4.2) |
| Bottom nav | Notifikasi | `Screen.Notifications` | ✅ |
| Bottom nav | Akun | `Screen.Profile` | ✅ |
| Kartu order aktif | 1 order → Lacak; >1 → Aktivitas | `Tracking` / `History` | ✅ pola standar |
| Empty order | "Pesan" | `Booking?open=kirim` | ✅ |
| Tile layanan | Kirim/Agregator/Food/TambalBan/Towing/Ride | masing-masing funnel | ✅ |
| "Lainnya" | — | Universal Search | ⚠️ IA mismatch (3.5) |
| Wallet | Top up / Voucher | `WalletTopUp` / `Promos` | ✅ |
| "Lihat semua" Paket Masuk | — | `History` | ⚠️ label menjanjikan daftar paket masuk khusus; tujuan = layar riwayat umum (perlu verifikasi apakah History punya filter paket masuk) |
| Food strip | Merchant | `FoodMerchantDetail` | ✅ |
| Onboarding → Auth → Dashboard | start destination dari ViewModel | ✅ pola standar |

### 4.2 Naming drift "business" vs "Pesan" (P2, risiko bug masa depan)

- `NavItem("business", "Pesan", ...)` — key internal "business" tapi label "Pesan", dan di-wire ke `Screen.Messages`.
- `Screen.Business` → `BusinessScreen` = fitur **Profil Bisnis & E-Faktur** (form registrasi toko), benar-benar fitur lain, diakses dari Profile.
- Dead code header lama (`UnifiedHeroHeader`, `TembusBrandHeaderRow`, `TembusHomeTopBar`) tidak pernah dirender — implementasi DESIGN.md §12 (header hijau gelap) ada tapi mati, sementara yang hidup adalah `FigmaHomeHeader` (header terang). Ini sumber kebingungan desain: **dua generasi header hidup berdampingan dalam satu file.**

### 4.3 Urutan section home: implementasi vs DESIGN.md §12

DESIGN.md §12: grid → carousel → order aktif → repeat → merchant.
Implementasi: **order aktif dulu** → grid → hero → carousel → dynamic → repeat → merchant → paket masuk.

Implementasi lebih baik daripada doc (order aktif di atas = standar Gojek/Grab). **Tindakan: update DESIGN.md §12 agar cocok**, jangan turunkan implementasi.

### 4.4 Kerapuhan teknis yang berdampak UX

- `TembusHomeServiceTile` memetakan subtitle lewat `when (label.lowercase())` — jika label dilokalisasi/diubah, subtitle salah/hilang. Subtitle sebaiknya parameter tersendiri.
- `TembusNavigationItem.bottomBarIcon()` memetakan ikon berdasarkan **string label** ("beranda" → GridView). Rentan sama. Ikon Beranda berupa grid juga tidak konvensional (standar: ikon rumah).

---

## 5. Rekomendasi Prioritas

### P0 — langsung terasa (perbaiki dulu)
1. **Naikkan ramp tipografi.** Floor 11sp untuk caption/badge/meta, 14sp body. Konkret: badge tile 7→11sp, subtitle tile 7→11sp (atau hapus), label wallet 8→11sp, pill status 8→11sp, meta merchant 9→11sp, placeholder search 11→14sp. Satu pass di `DashboardHomeComponents.kt` + `DashboardOrderSections.kt`.
2. **Satukan baris lokasi.** Hapus pill lokasi di samping brand; pertahankan satu baris "📍 {area}" tinggi ≥48dp yang membuka pemilih area.
3. **Satukan sistem banner.** Satu komponen carousel untuk semua promo (hero + CMS + global). Matikan `FigmaPromoBanner` statis dan `GlobalBannerCard` ketika carousel aktif.

### P1 — konsistensi & kualitas
4. Tokenisasi semua hex literal → `MaterialTheme.colorScheme.*` / token DESIGN.md; audit dark mode.
5. "Lainnya" → layar grid layanan lengkap; atau rename tile menjadi "Cari" bila memang menuju search.
6. Touch target ≥48dp untuk top-up, CTA pill, voucher, search.
7. Hapus dead header (`UnifiedHeroHeader`, `TembusBrandHeaderRow`, `TembusHomeTopBar`) — pilih satu arah header, catat keputusannya di Technical Decisions Log.
8. Hapus tagline "CEPAT & SIAGA" dan ikon GridView dekoratif di search bar (noise tanpa fungsi).

### P2 — kebersihan
9. Rename `NavItem("business"...)` → `"messages"`; pertimbangkan rename `Screen.Business` → `Screen.BusinessProfile` agar tidak tertukar.
10. Ikon Beranda → outline Home; ganti pemetaan ikon berbasis string label menjadi field di `TembusNavigationItem`.
11. Subtitle tile jadi parameter eksplisit, bukan `when(label)`.
12. Update DESIGN.md §12 (urutan section aktual + header terang) atau balikkan implementasi — jangan biarkan doc dan kode berbeda.

---

## 6. Kesimpulan

- **Apakah sudah standar global?** Kerangka informasi ya (order aktif dulu, 5-tab nav, empty state jujur, a11y semantics). Eksekusi visual tidak: tipografi 7–10sp, warna hardcoded, tumpukan banner, dan touch target <48dp berada di bawah standar Material 3 maupun praktik Gojek/Grab/Shopee.
- **Apakah alurnya benar?** Ya — semua pengait navigasi home terverifikasi benar ke tujuannya, termasuk tab "Pesan" yang memang menuju inbox. Yang bermasalah bukan alur, melainkan penamaan internal, satu IA mismatch ("Lainnya"→Search), dan dua generasi header yang hidup bersamaan.
- Perasaan "aneh" Anda paling mungkin berasal dari **kombinasi teks kecil + banyak kartu berbeda gaya + dua baris lokasi** di satu layar. Perbaikan P0 (tipografi + lokasi + banner) sendirian sudah mengubah kesan keseluruhan secara signifikan.

*Bukti baris kode tersedia pada: `DashboardScreen.kt`, `DashboardHomeComponents.kt`, `DashboardOrderSections.kt`, `TembusSurfaces.kt`, `TembusUniversalSearchScreen.kt`, `RootNavGraph.kt`, `Screen.kt`, `DESIGN.md` §3/§11/§12.*
