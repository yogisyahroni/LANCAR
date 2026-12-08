# UX-AUTH-1/2, UX-AGG-1, UX-RIDE-1 — Konsolidasi OTP, ukur aggregator, funnel ride

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.2, §2.5, §2.10; backlog #11, #14, #16.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## UX-AUTH-2 — Resend countdown & error spesifik ✅ (terverifikasi sudah lengkap)

Kedua layar OTP sudah punya resend dengan countdown 60 detik yang terkunci
selama countdown (`OtpScreen` "Kirim ulang (N)"; `OtpVerifyScreen`
"Kirim ulang dalam Ns" + reset digit), dan pesan error ditampilkan di dekat
input. Tidak ada perubahan yang jujur diperlukan.

## UX-AUTH-1 — Konsolidasi OTP ✅

**Verifikasi:** dua layar memakai dua ViewModel berbeda (`AuthViewModel` vs
`GoogleAuthViewModel`) dengan perilaku verify berbeda (manual vs auto) — merge
layar penuh akan mengubah perilaku flow autentikasi. Yang terduplikasi dan
berisiko drift adalah **logika digit + field UI**, dan itulah yang
dikonsolidasikan:

1. **Baru** `auth/OtpDigitInputLogic.kt` — helper murni: paste terdistribusi
   dari index aktif (dipotong ke panjang OTP), digit non-numeric diabaikan,
   backspace menghapus kotak sebelumnya bila aktif kosong.
2. **Baru** `auth/OtpDigitField.kt` — satu composable digit field (superset:
   paste, state focused/success/error) dipakai kedua layar. `OtpBox` lama
   (OtpScreen) dan `OtpDigitBox` lama (OtpVerifyScreen) dihapus — OtpScreen
   otomatis naik kelas (dapat paste, border state lebih jelas).
3. Kedua layar kini memanggil logic yang sama untuk change/backspace/paste;
   pemindahan fokus tetap di layar.

**Unit test** `OtpDigitInputLogicTest.kt` — 7 kasus (digit tunggal, paste
terdistribusi, paste terpotong, non-digit, backspace aktif/previous/noop):

```
./gradlew :app:testDebugUnitTest --tests "...OtpDigitInputLogicTest"
BUILD SUCCESSFUL in 3m 50s — tests=7 failures=0 errors=0
```

## UX-AGG-1 — Ukur langkah aggregator ✅ (terukur: sudah memenuhi target)

Alur terukur dari kode (`AggregatorScreen.kt`): Home tile → layar tunggal
ber-stepper (bukan multi-layar) dengan auto-init pickup dari Address Book →
sheet tujuan (1 pilih) → pilih quote ekspedisi (inline) → Lanjut → sheet
review → order. Untuk 1 paket ≈ **5–6 ketukan** (target ≤8). Foto paket
(maks 3) **tidak memblokir** `continueAggregator()` — tidak ada syarat foto
pada validasi, jadi tidak ada langkah yang bisa ditunda. "Pangkas langkah"
tidak diterapkan karena tidak ada langkah berlebih yang terukur — temuan
audit tidak dimanufakturkan.

## UX-RIDE-1 — Funnel telemetry ride ✅ (gap terverifikasi & ditutup)

**Verifikasi (terukur):** `RideFunnelTelemetry` mendefinisikan 7 event, tetapi
`DRIVER_FOUND`, `COMPLETED`, dan `CANCELLED` **tidak pernah terekam** —
`RideStageViewModel` menandai driver found hanya untuk konsumsi layar, tanpa
`record`; pembatalan sukses tidak merekam apa pun.

**Perubahan** (`RideStageViewModel.kt`): inject `RideFunnelSink`;
`DRIVER_FOUND` direkam sekali saat stage `WAITING_ARRIVAL`; `COMPLETED`
sekali saat stage `COMPLETE`; `CANCELLED` saat pembatalan customer sukses.
Atribut standar dipakai tanpa identifier pesanan (kontrak privasi telemetri).

**Unit test** (`RideStageViewModelTest.kt` diperluas dengan `FakeRideFunnelSink`)
— 9 kasus total (6 lama + 3 baru: driver_found sekali, completed sekali pada
polling ulang, cancel sekali):

```
./gradlew :app:testDebugUnitTest --tests "...RideStageViewModelTest"
BUILD SUCCESSFUL in 4m 16s — tests=9 failures=0 errors=0
```

## Cakupan & follow-up

- Runtime funnel ride end-to-end (event sampai backend analitik) butuh
  staging — QA follow-up; task-local membuktikan rekaman event di VM.
- SCREEN_VIEW per layar ride masih belum direkam — dicatat sebagai follow-up
  kecil; event lifecycle utama sudah tertutup.
