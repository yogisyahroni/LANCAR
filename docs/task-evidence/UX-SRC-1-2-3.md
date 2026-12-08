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
