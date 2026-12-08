# UX-WALKTHROUGH-1 — Maestro login→home→booking (stack lokal)

## Status: PARTIAL-PASSED (login & home PASS penuh; booking entry PASS; pemilihan alamat PARTIAL dengan temuan bug baru)

Tanggal: 2026-12-09. Perangkat: emulator `Pixel_6_Pro_customer` (AVD Pixel 6 Pro, API 34), app `com.tembus.customer` (debug, BASE_URL `http://10.0.2.2:18080/api/v1/` → gateway lokal).

## Konteks self-unblock

- Akun UAT owner (`MOBILE_UAT_EMAIL/PASSWORD`) tidak valid untuk backend target (401 `invalid_customer_password_login` — pesan disamarkan oleh desain security auth-service).
- Stack lokal sudah jalan (gateway 18080, auth 18081, order, db). `register/start` di lokal langsung mengembalikan token (dev mode) → dibuat akun walkthrough `e2e.walkthrough.walkthrough-0312@bawain.my.id` / `Walkthrough123!` (password login diverifikasi HTTP 200 via curl sebelum diuji di app).

## Bukti langkah

| Langkah | Hasil | Bukti |
|---|---|---|
| Register akun lokal via API | 200 + token | docker logs tembus-auth |
| Rebuild APK → stack lokal | BUILD SUCCESSFUL, installDebug sukses | `/tmp/install-local.log`, 4m37s |
| Onboarding skip | SKIP button hanya `content-desc` (bukan text) — `tapOn: text:` maestro gagal; tap koordinat (1224,234) sukses | `docs/ux-audit-runtime/19-onb5.xml` (desc "Lewati onboarding"), `20-after-skip.xml` |
| **Login via Maestro** | **PASS (EXIT=0)** — email+password diketik, tombol Masuk, login screen hilang | `maestro-login6.log`, flow `walkthrough-login-tmp.yaml` |
| Home terautentikasi, live data | GET orders 200, addresses 200, delivery-services 200 (12.9KB payload), reverse-geocode lokasi live ("Kebayoran Baru") | `21-home.xml`, gateway logs, `21-home-after-login.png` |
| Booking entry (Kirim Paket) | Step 1 "Rute & Armada" render: wizard 2 step, row pickup/tujuan, voucher, CTA terkunci "Alamat pickup dan tujuan wajib diisi" (validasi benar) | `22-booking-step1.png`, `22-booking.xml` |
| Sheet pickup + pencarian geocode | Field + tombol "Cari lokasi" render; geocode API lokal sehat: `GET /api/v1/maps/geocode?query=Monas` → 200 + hasil TomTok | `23-pickup-sheet.xml`, curl 200 (results TomTom) |
| **Pemilihan alamat pickup via UI** | **PARTIAL — 2 hambatan** (lihat temuan) | `40-47*.xml`, log runs |

## Temuan baru (bug kandidat)

### UX-BKG-2 (BARU): Alamat tersimpan tidak muncul di sheet booking

- **Gejala**: Sheet "Ambil paket di mana?" tidak menampilkan seksi "Alamat tersimpan" walaupun API `GET /api/v1/customer/addresses` (dipanggil app, HTTP 200) mengembalikan 3 alamat — termasuk 1 alamat `kind="pickup"` (`Monas Pickup`, dibuat via API `POST /customer/addresses` → 201).
- **Analisis kode**: `BookingViewModel.loadAddressBook()` hanya dipanggil di `init` (BookingViewModel.kt:281). Sheet pickup/tujuan menyaring `state.addressBook` (BookingModalSheets.kt:57,105). Jika instance ViewModel hidup lebih lama dari pembuatan alamat (nav-scoped lintas entry), address book tidak pernah di-refresh — alamat baru tidak pernah muncul sampai proses app di-restart.
- **Dampak UX**: Pengguna yang baru menambah alamat (mis. dari Address Book atau saat order sebelumnya) harus restart app agar alamatnya muncul saat booking — bertentangan dengan pola Gojek/Grab (daftar alamat selalu fresh saat sheet dibuka).
- **Rekomendasi perbaikan**: panggil `loadAddressBook()` saat sheet pickup/tujuan dibuka (`onPickupSheetShown` / efek saat `showPickupSheet=true`), atau refresh saat `BookingScreen` re-entered (LaunchedEffect(Unit)).

### Catatan keterbatasan automation (bukan bug app)

- Tap tombol "Cari lokasi" tidak tercapai oleh test-driver: koordinat uiautomator tampak (766,2360) tetapi saat IME terbuka tap tersebut mendarat di keyboard (menyisipkan karakter) — bounds Compose tidak mencerminkan offset IME di emulator ini. Tab-focus + Enter juga tidak memicu. Geocode API sendiri terbukti sehat (curl 200 + hasil TomTom), jadi hambatan ini murni lapisan interaksi automation.
- Maestro `hideKeyboard` menekan BACK dan menutup seluruh ModalBottomSheet (perilaku back-first pada ModalBottomSheet) — flow `walkthrough-booking-tmp.yaml` disesuaikan.

## Kepatuhan

- Tidak ada secret yang dicetak: email/password akun walkthrough adalah fixture e2e lokal (bukan kredensial owner).
- File flow temp (`walkthrough-login-tmp.yaml`, `walkthrough-booking-tmp.yaml`, `maestro-login-local.yaml`) sengaja TIDAK di-commit (referensi akun temp + di luar konvensi suite maestro committed).
- CI untuk push ini: dokumen saja (docs-only) — Evidence Gate & Security diharapkan lolos; Mobile Apps CI/CD gagal pre-existing (merchant release asset).

## Kesimpulan

- Login→home: **terverifikasi end-to-end via Maestro di stack lokal** (bukti objektif: log maestro EXIT=0 + dump XML + gateway logs).
- Booking entry + validasi form: **terverifikasi**.
- Pemilihan alamat: **diblok oleh UX-BKG-2** (bug kandidat nyata) + keterbatasan tap automation. Lanjutannya: perbaiki UX-BKG-2, ulangi walkthrough hingga step armada/checkout.

---

## Update lanjutan (2026-12-09, sesi kedua)

### UX-BKG-3 — DIPERBAIKI & TERVERIFIKASI RUNTIME ✅

- **Perbaikan**: `viewModel.loadAddressBook()` dipanggil saat `LaunchedEffect(initialOpen)` (BookingScreen.kt) dan pada `onPickupClick`/`onDestinationClick` sebelum sheet dibuka.
- **Verifikasi runtime**: setelah rebuild+install, Maestro `verify-bkg3-tmp.yaml` → chip **"Monas Pickup"** terlihat di sheet pickup (EXIT=0), dipilih, lalu "Bundaran HI" dipilih untuk tujuan; step 1 menampilkan kedua alamat terisi (`49-step1-filled.xml`, `48-bkg3-fixed.png`). EXIT=0 pada kedua flow.

### UX-BKG-4 — BARU (P0): Harga calculate-all tidak pernah tampil di app

- **Gejala**: Setelah alamat pickup+tujuan terpilih dan tier paket "Kecil" dipilih, UI tetap "Pilih service setelah harga tampil" dan harga "-"; CTA "Pilih" (pilih layanan) tetap disabled.
- **Bukti sisi server**: `POST /api/v1/customer/orders/calculate-all` dari app → **HTTP 200** (903ms / 692ms), berulang 4× dalam 5 menit. Reproduksi curl dengan payload ekuivalen → 200 + **6 estimasi valid** dengan `route_snapshot.provider = tomtom_routing_two_wheeler_traffic_aware_cache`, polyline 324 char, `distance_km = 3.93`, harga wajar (Rp 22.300–48.772).
- **Bukti sisi klien**: state `priceBreakdowns` tetap kosong (`ServiceInlinePreview` menampilkan "-" → `isPricingReady == false`).
- **Investigasi awal**:
  - Ditemukan & diperbaiki **defect parse nyata**: `price_components['requested_hole_count']` dikirim **null** oleh API sementara model app mendeklarasikan `Map<String, Long>` → `JsonDecodingException` membatalkan seluruh parse respons. Fix: `Map<String, Long?>` di `CustomerModels.kt` (`PriceBreakdown.priceComponents` & `priceComponentsMinor`). **Unit test baru** `CalculateAllResponseParseTest` dengan fixture respons API asli (`calculate_all_fixture.json`) membuktikan parse gagal sebelum fix dan lulus sesudahnya (BUILD SUCCESSFUL).
  - Setelah fix di-install, harga TETAP tidak tampil → penyebab tersisa belum terkonfirmasi. Kandidat: (a) varian respons untuk payload app masih menabrak field lain, (b) respons didiscard oleh guard `calculationVersion != routeCalculationVersion` karena `invalidateQuote()` terpanggil ulang (gateway melihat calculate-all berulang), (c) loop invalidasi ringan. Butuh capture respons app (proxy/log) untuk konfirmasi.
- **Dampak**: booking on-demand tidak bisa lanjut ke step armada/checkout di lingkungan lokal; pengguna melihat harga "-" terus.
- **Langkah lanjut (owner/next session)**: tambahkan logging/error surfacing di `BookingViewModel.calculateRoute()` (saat ini kegagalan parse hanya menghasilkan `Result.failure` yang tidak terlihat di UI karena error banner tidak tampak di dump), lalu ulangi walkthrough hingga step 2.

### Status walkthrough akhir

| Tahap | Status |
|---|---|
| Onboarding skip | ✅ (tap koordinat; tombol skip hanya content-desc) |
| Login (Maestro, kredensial valid) | ✅ EXIT=0 |
| Home terautentikasi + data live | ✅ (orders/addresses/delivery-services 200; reverse geocode "Kebayoran Baru") |
| Booking step 1 entry + validasi CTA | ✅ |
| Pemilih alamat (chip tersimpan) | ✅ setelah fix UX-BKG-3 |
| Harga & pemilihan layanan | ❌ UX-BKG-4 (terdokumentasi, dengan test parse + fixture) |
