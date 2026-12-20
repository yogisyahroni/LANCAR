---
task_id: UX-SRC-1-2-3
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
# UX-SRC-1/2/3 — Scope search jujur, no-match state, tile "Lainnya"

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.3, backlog #5.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

1. Search bar Home menjanjikan "Cari layanan, makanan, **atau lokasi**" tetapi
   `TembusUniversalSearchScreen` tidak mencari lokasi — janji tidak dipenuhi.
2. Query yang tidak match menampilkan pesan generik tanpa echo query dan tanpa
   saran — membingungkan user (layar terlihat sama dengan awal).
3. Tile Home "Lainnya" membuka Search yang berisi 5 intent = 5 layanan yang
   sudah tampil di Home (IA mismatch).

## Perubahan

1. **UX-SRC-1** `main/DashboardHomeComponents.kt` — placeholder jadi
   "Cari layanan…"; `contentDescription` "Cari layanan TEMBUS" (janji = isi).
2. **UX-SRC-2** `main/TembusUniversalSearchScreen.kt` — state no-match kini:
   title `Tidak ada hasil untuk "<query>"` + baris chip saran (kelima intent)
   yang tap-nya mengisi field pencarian. Blank query tetap menampilkan daftar.
3. **UX-SRC-3** Tile Home `Lainnya` → **`Cari`** (ikon `Search`, subtitle
   "Semua layanan") — label kini menjelaskan isinya; tidak ada lagi janji grid
   layanan tambahan yang tidak ada.

## Unit test (terukur)

`TembusUniversalSearchIntentTest.kt` — 4 kasus: blank query → 5 intent;
"makanan" → food_delivery; "bocor" → tambal_ban; "zzzqqqxxx" → kosong (memicu
state no-match). `TEMBUS_SEARCH_INTENTS` di-`internal`-kan agar testable.

```
./gradlew :app:testDebugUnitTest --tests "...TembusUniversalSearchIntentTest"
BUILD SUCCESSFUL in 3m 49s — tests=4 failures=0 errors=0
```

## Cakupan & follow-up

- Perluasan search ke merchant/order (opsi lain di audit) bukan bagian task ini;
  opsi tersebut diarahkan ke roadmap produk bila diperlukan.
- `TembusSearchIntent` subtitle mapping `when(label)` masih string-based —
  ditangani UX-GLOB-3.
