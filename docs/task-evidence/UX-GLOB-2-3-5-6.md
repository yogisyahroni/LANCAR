---
task_id: UX-GLOB-2-3-5-6
status: COMPLETE

# frontmatter_added_retroactively: 2026-12-20 — status disalin dari badan dokumen, bukan diverifikasi ulang.

reality_2026_003: PARTIAL
reality_2026_011: PARTIAL
implementation_ref: NONE
tests: PARTIAL
integration: PARTIAL
e2e: PARTIAL
migration: N/A
migration_na_reason: "Tidak ada perubahan skema yang diklaim berkas ini."
observability: PARTIAL
security_privacy: PARTIAL
rollback_recovery: NOT_RUN
task_scope_external_proof_required: false
external_runtime_validation: PARTIAL
unproven_requirements: "Lihat bagian bukti di badan dokumen; berkas ini tidak memisahkan secara eksplisit mana yang terbukti dan mana yang belum."
known_blockers: "Tidak dicatat sebagai blocker terpisah di berkas ini."
locally_actionable_remaining: "Lihat badan dokumen; sisa pekerjaan disebut dalam narasi, bukan sebagai daftar terpisah."
unblock_condition: "Tidak dinyatakan."
dependency_chain_blocked: false
next_eligible_task: NONE
updated_at: 2026-12-20
---
# UX-GLOB-2/3/5/6 — Tokenisasi warna, pemetaan eksplisit, dead code, sinkron doc

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §3.2–3.6; backlog #6, #19, #20.
**Status:** COMPLETE (task-local verification, lingkup konservatif terdokumentasi)
**Tanggal:** 2026-12-08

## UX-GLOB-2 — Tokenisasi warna (pass konservatif)

Baseline: 201 titik `Color(0x…)` di `ui/screens/`. Pass konservatif mengonvergensikan
**keluarga warna yang objektif sama** ke token kanonik `theme/Color.kt`
(sistem token light+dark yang sudah WCAG-audited) — 30 file, dengan import
otomatis:

| Shade mentah | → Token | Alasan |
|---|---|---|
| `EAF6F0, EAF5EE, E4F4EC, DDF5E8, E6F0E8, E0EBE2` | `PrimarySoft` (E8F5EE) | satu keluarga hijau lembut |
| `FFF0E7, FFF3E8, FFF8F2` | `AccentSoft` (FFF1E6) | satu keluarga oranye lembut |
| `FF7A00, EF6C00` | `OrangeCta` (FF6A00) | CTA oranye |
| `E85D04, E86A1D, E75B19, E2472F, E95700` | `OrangeCtaDeep` (E95700) | varian pressed |
| `07884A` | `Primary` (006437) | hijau tombol bayar |
| `EF4444, E5484D, B91C1C` | `Error` (B91C1C) | destruktif; kontras naik |
| `4CAF50, 15803D` | `Success` (15803D) | sukses |
| `162119, 111713, 003822` | `OnBackground` / `OnOrangeCta` | teks gelap di atas terang |

Hasil terukur: **201 → 137** titik mentah (-32%). Sisa 137 adalah long tail
(±100 shade one-off dekoratif & teks-on-dark spesifik frame) yang **tidak**
diswap buta: memetakannya memerlukan keputusan desain visual per kasus +
verifikasi runtime light/dark. Ditandai untuk pass desain berikutnya, bukan
diklaim selesai.

```
grep -rhoE "Color\(0x" ui/screens/ | wc -l  → 137 (dari 201)
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 3m 33s
```

## UX-GLOB-3 — Pemetaan berbasis label → field eksplisit

1. `TembusNavigationItem` + field `phoneBarIcon: ImageVector?` — Dashboard
   menyetel ikon bar bawah lewat map data (bukan `when("beranda")`).
   Fallback string dipertahankan hanya untuk pemanggil lama, berkomentar.
2. `TembusHomeServiceTile` + parameter `subtitle: String?` — semua tile Home
   kini mengirim subtitle eksplisit; `when(label.lowercase())` hanya fallback.

## UX-GLOB-5 — Dead code UI dihapus (~19 KB)

Terukur tanpa pemanggil sebelum dihapus (grep): `UnifiedHeroHeader`,
`TembusBrandHeaderRow`, `TembusHomeTopBar`, `HomeHeroPromoBanner`,
`TembusBrandMark`, `WalletAction` (DashboardHomeComponents), `ActiveOrdersSection`,
`ActiveOrderCard` (DashboardOrderSections — hanya dipakai section mati),
legacy param `TembusHomeServiceGrid.onPickupClick`. Verifikasi pasca-hapus:
grep = 0; kompilasi hijau.

## UX-GLOB-6 — DESIGN.md §12 disinkronkan dengan implementasi

§12 diperbarui: kartu order aktif paling atas, header generasi Figma terang,
grid 2×3 dengan tile "Cari", urutan section aktual — dengan catatan keputusan
bertanggal. Tidak ada lagi dua kebenaran desain.

## Verifikasi akhir bersama

```
./gradlew :app:testDebugUnitTest   → BUILD SUCCESSFUL
66 suites, 286 tests, 0 failures, 0 errors, 0 skipped
```

## Cakupan & follow-up

- QA visual light/dark untuk pass tokenisasi (shade konvergen) — release follow-up.
- Long tail 137 shade one-off: pass desain berikutnya dengan keputusan visual.

---

## QA Runtime Emulator (2026-12-09, follow-up visual)

Emulator `emulator-5554` (Pixel 6 Pro AVD) + `installDebug` (BASE_URL staging
HTTPS). Screenshot & dump di `docs/ux-audit-runtime/`. Vision tool tidak
tersedia (HTTP 403) — QA memakai dump hierarki uiautomator (objektif).

| Permukaan | Hasil |
|---|---|
| Home (pasca sweep tipografi+token) | Semua section render; teks node h=84px sehat; placeholder "Cari layanan…" (SRC-1) live; tile "Cari" ada (SRC-3) |
| Search no-match (SRC-2) | Ketik "zzzqqq" → judul `Tidak ada hasil untuk "zzzqqq"` + chip saran tampil (dump 04) |
| Filter Aktivitas (HIST-1) | "Berlangsung" → PESANAN AKIF tampil & RIWAYAT disembunyikan; "Selesai" → sebaliknya + empty state jelas (dump 08–09) |
| Food home (46 warna dikonvergensikan) | Render penuh, tanpa crash (dump 12) |
| Aggregator (banner di-sweep) | Render penuh, tanpa crash (dump 14) |
| Anomali "teks 8px" | Terkonfirmasi artifact item masuk viewport saat dump; setelah scroll render normal h=84px |

CI push `0f699d19`: Evidence Gate ✅, Security ✅, Coverage ✅, CI/CD Staging ✅;
Mobile Apps CI/CD dipantau terminal.
