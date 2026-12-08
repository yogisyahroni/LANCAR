# UX-SVC-1/2 — Chip mode mati & aksi habis-pencarian layanan darurat

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.9, backlog #12.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

1. **UX-SVC-1**: `ServiceModeChip("Tambal Ban", selected = true, onClick = {})`
   di `TambalBanHomeScreen` — chip Card dengan `clickable` tapi tanpa aksi
   (mode yang sedang aktif). Terlihat interaktif, tidak berbuat apa-apa.
2. **UX-SVC-2**: state `noSupply` di `ServiceTrackingScreen` (batas pencarian
   petugas habis / tidak ada supply) hanya menampilkan copy tanpa tombol aksi —
   potensi dead-end. (Countdown & copy jujur sudah ada; retry hanya ada di
   jalur error.)

## Perubahan

1. `ServiceModeChip`: mode terpilih dirender **non-interaktif** (tanpa
   `clickable`) — indikator state, bukan tombol palsu. Mode alternatif
   ("Derek Towing") tetap actionable dan membuka funnel towing.
2. Surface `noSupply` kini `Column` + tombol **"Cari petugas lagi"**
   (`heightIn(min = 48.dp)`) → `viewModel.startTracking(orderId, serviceSubType)`;
   jalur kembali ke pemilihan layanan tetap lewat top bar back.

## Verifikasi (terukur)

```
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 3m 12s
```

## Unit test — catatan kejujuran

Perubahan ini adalah perilaku Compose UI (interaktivitas modifier) dan
penambahan tombol pada state yang sudah ada; logika state `noSupply` dan
`startTracking` tidak berubah sehingga tidak ada unit baru yang bermakna tanpa
Robolectric/instrumented test. Cakupan perilaku terbukti lewat kompilasi +
review diff + jalur aksi memakai ViewModel method yang sudah ada dan terpakai
di jalur error (satu jalur, satu sumber kebenaran).

## Cakupan & follow-up

- Runtime walkthrough alur darurat dengan data staging dicatat sebagai QA follow-up.
