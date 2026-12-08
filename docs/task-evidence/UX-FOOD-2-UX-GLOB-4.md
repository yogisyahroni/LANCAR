# UX-FOOD-2 + UX-GLOB-4 — Touch target ≥48dp & pembersihan kontrol mati/dekoratif

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §3.4 & backlog #3.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

Touch target visual <48dp (Material 3 / WCAG 2.5.5):

| Lokasi | Sebelum |
|---|---|
| `food/FoodHomeScreen.kt:285` — ikon keranjang | 34dp |
| `food/FoodHomeScreen.kt` — ikon Akun (`TembusIconButton` + `Modifier.size(32.dp)` override) | 32dp |
| `history/OrderHistoryScreen.kt:580,583` — tombol chat & call di kartu order | 40dp |
| `profile/ProfileScreen.kt:616` — tombol withdraw | 32dp |
| `profile/WalletTopUpScreen.kt:203` — refresh saldo | 28dp |

Kontrol mati/dekoratif:
- `profile/PaymentMethodsScreen.kt` — tombol **"Riwayat"** `onClick = {}`, `enabled = false`: placeholder fitur yang tidak ada (tidak ada layar ledger wallet di app). Standar industri: jangan menampilkan kontrol yang tak pernah aktif.
- `main/DashboardHomeComponents.kt` (search bar Home) — ikon `GridView` dekoratif tanpa fungsi.

## Keputusan klasifikasi (mengapa beberapa `onClick = {}` dibiarkan)

- `TembusNavigationItem(..., selected = true, onClick = {})` di Messages/Notifications/Profile/History bottom bar: klik tab yang **sudah aktif** memang no-op — konvensi standar, bukan dead control.
- `CallControlTile` dengan `enabled = false` + label eksplisit "BELUM TERSEDIA": indikator state yang jujur, bukan kontrol palsu.

## Perubahan

1. Lima `IconButton` di atas → `Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp)`.
2. Tombol "Riwayat" placeholder dihapus (komentar kode menjelaskan alasannya).
3. Ikon GridView dekoratif dihapus dari search bar Home.

## Verifikasi (terukur)

```
grep -rn "IconButton(" screens/ | grep "Modifier.size(" | grep -v sizeIn → 0 hasil
grep -rn "onClick = {}" screens/ --include=*.kt
   → hanya tab nav aktif (konvensi) & CallControlTile disabled eksplisit
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 3m 29s
```

## Cakupan & follow-up

- Chip "Tambal Ban" `onClick = {}` ditangani di task UX-SVC-1 (butuh keputusan
  perilaku mode, bukan sekadar sweep).
- QA visual runtime untuk header Food (ikon lebih besar) dicatat sebagai follow-up QA.
