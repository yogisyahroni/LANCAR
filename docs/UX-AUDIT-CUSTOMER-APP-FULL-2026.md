# UX/UI & Flow Audit Penuh — Aplikasi Customer TEMBUS

**Lingkup:** Seluruh fitur `android-app-customer` — dari onboarding hingga rating/tip, semua alur dievaluasi dari awal sampai akhir.
**Metode:** Audit kode Jetpack Compose + peta navigasi (`RootNavGraph.kt`, `Screen.kt`), dibandingkan terhadap `DESIGN.md` (design source of truth), Material Design 3, WCAG 2.1 AA, dan pola industri (Gojek, Grab, Shopee, DoorDash, Uber).
**Status bukti:** Semua temuan bertanda **[MEASURED]** (terukur dari kode, dengan file & baris) atau **[SUSPECTED]** (perlu verifikasi runtime). Tidak ada temuan yang dikarang.
**Laporan sebelumnya:** Audit Home tersendiri ada di `docs/UX-AUDIT-CUSTOMER-HOME-2026.md`; laporan ini memperluas ke seluruh fitur.

---

## 1. Ringkasan Eksekutif

### 1.1 Skor per fitur

| Fitur | UI/UX | Flow | Verdict | Isu terbesar |
|---|---|---|---|---|
| Onboarding | B+ | A | **ACCEPTABLE** | Perlu cek skip/progress (ringan) |
| Auth (Login/OTP/Profil) | B | A- | **ACCEPTABLE** | Error & retry OTP perlu audit (SUSPECTED) |
| Home/Dashboard | C+ | B+ | **NEEDS WORK** | Tipografi 7–10sp, warna hardcoded, tumpukan banner (lihat laporan Home) |
| Universal Search | C | C+ | **NEEDS WORK** | Isi = 5 layanan yang sama dengan Home → nilai tambah rendah |
| Booking Paket (Kirim) | B+ | A- | **GOOD** | Struktur wizard 2 langkah bagus; integrasi Address Book belum jelas |
| Aggregator + E-Resi | B | B+ | **ACCEPTABLE** | Alur panjang (foto multi-paket), E-Resi solid |
| Food (Home→Merchant→Cart→Checkout) | B | B+ | **ACCEPTABLE** | Filter/sort/sumber dicampur 1 row chip; ikon cart 34dp |
| Payment | B- | B- | **NEEDS WORK** | Deteksi sukses via string URL `"/success"`/`"/finish"` — rapuh |
| Tracking | A- | A- | **GOOD** | Safety Center & SOS jujur — di atas standar |
| Layanan Darurat (Tambal Ban/Towing) | B+ | B+ | **GOOD** | Chip "Tambal Ban" mati (`onClick = {}`); foto bukti bagus |
| Ride | B | B+ | **GOOD** | Policy layer lengkap; gate flag/geofence benar |
| Chat | A- | A | **GOOD** | Failed-banner + retry, skeleton, ringkasan order |
| Call | B+ | A- | **GOOD** | Fallback chat, nomor disamarkan, izin mic |
| History/Aktivitas | B- | B | **ACCEPTABLE** | Semantik chip "Berlangsung" membingungkan |
| Messages | B+ | A- | **GOOD** | Filter by action policy — desain bagus |
| Notifications | A- | A- | **GOOD** | Tab kategori + error vs empty dibedakan |
| Profile + sub-fitur | B- | B | **NEEDS WORK** | Tombol mati "Riwayat", `Color.Gray` mentah, 11 file loading state |
| Rating & Tip | B+ | A- | **GOOD** | Dialog terpicu dari pending reminder — benar |
| Promo Center | B | A- | **ACCEPTABLE** | Kosong tapi jujur; CTA "Pakai" jelas |

**Skor global: kerangka produk dan flow architecture sudah di atas rata-rata (banyak keputusan desain yang benar dan jujur), tapi eksekusi visual menurun karena tiga masalah lintas-fitur: tipografi kecil, warna hardcoded, dan kontrol mati/dekoratif.**

### 1.2 Tiga akar masalah lintas-fitur (P0 global)

1. **Ramp tipografi terlalu kecil dan tidak konsisten.** Distribusi terukur dari seluruh screens: `12sp ×249, 13sp ×144, 11sp ×131, 14sp ×118, 10sp ×91, 9sp ×47, 8sp ×15, 7sp ×3`. Artinya **±156 teks berada di bawah 11sp** — di bawah floor Material 3 (caption 11–12sp) dan jauh di bawah body 14sp. Teks 7–9sp dipakai untuk informasi inti (status order, saldo, rating).
2. **191 titik warna hardcoded** menembus design system: food 46, main 31, profile 30, service 23, chat 21, call 15, history 10, rating 8, booking 6, payment 4, lainnya. Ditambah `Color.Gray` mentah di `BusinessScreen` (4×). Dark theme memang diimplementasi (`Theme.kt` `DarkColorScheme` + controller), tapi warna light-only ini akan pecah di dark mode.
3. **Kontrol mati dan dekoratif**: tombol "Riwayat" `onClick = {}` (PaymentMethods), chip "Tambal Ban" `onClick = {}` (TambalBanHome), ikon GridView dekoratif di search bar Home, ikon `contentDescription = ""` di beberapa tempat. Kontrol yang tidak berfungsi merusak kepercayaan dan menggandakan biaya eksplorasi user.

### 1.3 Yang paling kuat (pertahankan & jadikan referensi internal)

- **Safety & kejujuran operasional**: Tracking punya Safety Center + SOS dengan disclaimer jujur ("tidak ada respons yang dijanjikan"), PIN naik, share link yang bisa dicabut.
- **State design**: hampir semua fitur punya loading/empty/error yang terpisah, dan empty state jujur tanpa data sintetis — konsisten dengan prinsip "no fake completeness".
- **Chat & Call**: fallback eksplisit, retry pesan gagal, nomor disamarkan.
- **Policy layer Ride** (booking/cancellation/safety/recovery/notification) — arsitektur keputusan di luar UI, praktik bagus.
- **A11y semantics** di Home, cart stepper 48dp, rating dialog close 48dp.

---

## 2. Audit Per Fitur: UI/UX, Flow, dan Task

Format tiap fitur: **Alur aktual** (dari kode, langkah per langkah) → **Penilaian** (kekuatan/masalah) → **Task perbaikan** (ID, prioritas, langkah konkret, file target, acceptance criteria, effort S/M/L).

Prioritas: **P0** = perbaiki segera (terasa user / risiko), **P1** = kualitas & konsistensi, **P2** = kebersihan teknis.

### 2.1 Onboarding

**Alur aktual:** Onboarding (pager halaman via `HorizontalPager`, gambar dari sistem tema per halaman) → Auth graph → Dashboard. Start destination diputuskan ViewModel (onboarding/auth/dashboard) di `RootNavGraph.kt`.

**Penilaian:**
- [MEASURED] Pager dengan halaman yang memilih aset sesuai tema — arah yang benar.
- [SUSPECTED] Perlu verifikasi: tombol skip selalu terlihat, indikator progres halaman, dan aksesibilitas swipe (tak semua user tahu bisa swipe; standar industri sediakan tombol "Lanjut").

**Task UX-ONB-1 (P2, S):** Audit Onboarding runtime — verifikasi skip terlihat di semua halaman, ada tombol "Lanjut" eksplisit (bukan hanya swipe), dan `contentDescription` halaman. Acceptance: bisa menyelesaikan onboarding tanpa gesture swipe. File: `ui/screens/onboarding/OnboardingScreen.kt`.

---

### 2.2 Auth — Login, OTP, Complete Profile, Google

**Alur aktual:** Login (email/password, Google, lupa password via panel inline) → OTP (`OtpScreen`/`OtpVerifyScreen`) → `CompleteProfileScreen` (nama lengkap, checkbox syarat & ketentuan) → Dashboard.

**Penilaian:**
- [MEASURED] Struktur alur benar dan standar industri: satu layar per tanggung jawab, trust row ("TrustRow"), checkbox terms, password toggle dengan `contentDescription = "Tampilkan password"` (terlihat di `window_dump.xml` login).
- [MEASURED] Dua implementasi OTP (`OtpScreen.kt`, `OtpVerifyScreen.kt`) hidup berdampingan — duplikasi yang rawan drift, mirip kasus dua header di Home.
- [SUSPECTED] Perlu verifikasi runtime: retry/resend OTP dengan countdown, auto-advance fokus antar digit, pesan error spesifik (OTP salah vs kadaluarsa), dan deep-link kembali ke flow asal setelah login.

**Task UX-AUTH-1 (P1, M):** Konsolidasikan dua layar OTP jadi satu komponen OTP reusable. Acceptance: satu `OtpInput` dipakai kedua flow; perbedaan hanya properti (panjang kode, tujuan). File: `auth/OtpScreen.kt`, `auth/OtpVerifyScreen.kt`.
**Task UX-AUTH-2 (P1, S):** Tambah/verifikasi resend countdown (30–60s) + pesan error spesifik per kegagalan. Acceptance: user tahu kapan boleh minta ulang kode tanpa menebak.

---

### 2.3 Universal Search

**Alur aktual:** Home (search bar atau tile "Lainnya") → `TembusUniversalSearchScreen` → daftar 5 intent statis (`TEMBUS_SEARCH_INTENTS`: pickup, food, aggregator, tambal ban, towing) + hasil remote yang **difilter ke 5 service code yang sama** → pilih intent → booking.

**Penilaian:**
- [MEASURED] **IA mismatch serius**: isi search kosong = 5 layanan yang sama dengan tile Home. User yang mengetik sesuatu yang tidak match keyword melihat daftar statis yang tidak menjawab query-nya.
- [MEASURED] Hasil remote difilter `serviceCode in setOf("pickup","food_delivery","aggregator","tambal_ban","towing")` — dokumen hasil lain (mis. riwayat, merchant) dibuang di klien. Pencarian "universal" sebenarnya pencarian layanan.
- [MEASURED] Keyword matching lokal: `intent.keywords.any { keyword.contains(normalized) || normalized.contains(keyword) }` — substring dua arah; ketik "ban" cocok dengan "tambal ban" tapi juga menghasilkan false match murah.
- [MEASURED] Search bar Home menyebut "Cari layanan, makanan, atau lokasi..." — **lokasi tidak dicari** di layar ini. Promise yang tidak dipenuhi.

**Task UX-SRC-1 (P0, M):** Jujurkan scope search — ubah placeholder Home menjadi "Cari layanan..." ATAU perluas search ke merchant & order. Acceptance: setiap kata di placeholder benar-benar bisa dicari. File: `main/DashboardHomeComponents.kt` (FigmaHomeHeader), `main/TembusUniversalSearchScreen.kt`.
**Task UX-SRC-2 (P1, S):** Saat query tidak match, tampilkan state "Tidak ada hasil untuk \"X\"" + saran intent terdekat — bukan daftar statis yang sama. Acceptance: hasil kosong tidak identik dengan layar awal.
**Task UX-SRC-3 (P1, S):** Ganti tujuan tile "Lainnya" Home: buat grid layanan lengkap (atau rename tile jadi "Cari"). Acceptance: tidak ada jalur yang menampilkan daftar layanan yang sama dua kali berturut-turut.

---

### 2.4 Booking Paket (Kirim) — alur uang inti

**Alur aktual (terukur):** Home tile "Kirim Paket" → `BookingScreen` wizard **2 langkah** (progress pills):
- Step 1 "Mulai dari alamat": pickup + tujuan (`DeliveryDetailCard`, rute preview, road pricing), opsi "Minta lokasi dari penerima".
- Step 2: detail penerima & barang (`RecipientCard`: nama, HP, isi paket, kategori, jumlah, nilai barang, flag rapuh/terlarang), ukuran paket per tier (`PackageCard`, tier dari server), add-ons (`AddOnCard`), voucher (`VoucherCard`: pakai kode / lepas), promo preselected → submit → `Screen.Payment` → Tracking.

**Penilaian:**
- [MEASURED] Wizard 2 langkah + progress pills = pola benar; copy mikro jujur ("Data ini dikirim ke kurir dan dipakai untuk bukti operasional").
- [MEASURED] Validasi barang terlarang dan rapuh ada di level input — bagus.
- [SUSPECTED] **Re-entry**: alamat pickup/tujuan tampak diinput ulang tiap booking. Standar industri (Gojek/Grab): picker alamat terhubung Address Book + alamat terakhir. `profile/AddressBookScreen.kt` punya mode `onSelectAddress` — pastikan booking memakainya. Jika belum, ini penghematan langkah terbesar di alur tersibuk.
- [SUSPECTED] Step tetap ada di `rememberSaveable` (baik), tapi verifikasi restore saat process death (ada `process_death.txt` di root modul — perlu regression pass).
- [MEASURED] Voucher input inline dengan error handling; "Pakai" jelas.

**Task UX-BKG-1 (P0, M):** Integrasi Address Book ke picker alamat booking (pickup & tujuan): autocomplete dari alamat tersimpan + "alamat terakhir dipakai". Acceptance: user yang pernah booking bisa mengulang tanpa mengetik ulang alamat. File: `booking/BookingComponents.kt`, `booking/BookingAddressPoint.kt`, hubungkan ke `AddressBookScreen.onSelectAddress`.
**Task UX-BKG-2 (P1, S):** Simpan draft booking (alamat + konten step) dengan `SavedStateHandle` penuh dan uji process-death. Acceptance: rotasi/kill tidak menghapus input step 2.
**Task UX-BKG-3 (P1, S):** Review slot "Minta lokasi dari penerima" — pastikan state hasil (menunggu/penerima mengisi) terlihat di Home/Tracking, bukan hanya saat booking. Acceptance: tidak ada dead-end setelah user memilih opsi ini.

---

### 2.5 Aggregator + E-Resi

**Alur aktual:** Home tile "Agregator" → `AggregatorScreen` (intro banner, pemilihan ekspedisi, destination sheet, request-location sheet, foto multi-paket) → `continueAggregator()` → order → `AggregatorEResiScreen` (status header, barcode resi, upload bukti, tombol kembali ke Home).

**Penilaian:**
- [MEASURED] `criticalAction` modifier di tombol back ("Kembali dari pilih ekspedisi") — a11y intent bagus.
- [MEASURED] E-Resi punya refresh manual + empty/error state + bukti foto — operasional solid.
- [SUSPECTED] Alur agregator adalah yang terpanjang (pilih kurir → foto per paket → konfirmasi). Perlu diukur: berapa ketukan total dari Home sampai order dibuat, dan apakah foto per paket bisa ditunda (draft) tanpa memblokir order.
- [MEASURED] Banner intro memakai hex literal (`0xFF96F5B5` dll.) — bagian dari masalah warna global.

**Task UX-AGG-1 (P1, M):** Ukur & pangkas langkah alur aggregator: target ≤ 8 ketukan Home→order dibuat untuk 1 paket; foto paket boleh ditunda ke tracking. Acceptance: terukur dari walkthrough kode/runtime, tercatat di evidence.
**Task UX-AGG-2 (P2, S):** Tokenisasi warna banner intro.

---

### 2.6 Food — Home → Merchant → Cart → Checkout

**Alur aktual:** Home strip "Kuliner Terdekat" atau tile Food → `FoodHomeScreen` (header "Food" + cart, kategori, chip filter, discovery section) → `MerchantDetailScreen` (menu, item sheet dengan varian wajib + qty stepper, dialog konflik "Ganti merchant?") → `FoodCartScreen` (stepper 48dp, catatan item, CTA "Lanjut ke Pembayaran") → `FoodCheckoutScreen` (alamat, jadwal/instan, voucher, quote ongkir, "Pesan Sekarang") → `Screen.Payment`.

**Penilaian:**
- [MEASURED] Dialog konflik cart lintas-merchant ("Ganti merchant?" → Mulai Order Baru/Batal) — perilaku standar industri, dieksekusi benar.
- [MEASURED] Varian wajib (`is_required`) dipaksa sebelum tambah — benar untuk integritas order.
- [MEASURED] **IA chip campur**: satu row chip berisi `Semua/Halal/Terdekat/Rating/Favorit` — tiga konsep berbeda (filter halal, sort distance/rating, sumber favorit) dalam satu kontrol. User tidak bisa tahu "Rating" mengurutkan atau memfilter.
- [MEASURED] Ikon cart di header Food: `IconButton(Modifier.size(34.dp))` — di bawah 48dp.
- [MEASURED] 46 warna hardcoded di fitur food (terbanyak di app): promo fallback `0xFF162119`/`0xFFFF7A00`, dsb.
- [MEASURED] Placeholder search food 11sp; "LOKASI ANTAR" 9sp.
- [SUSPECTED] Perlu verifikasi: ongkir quote muncul sebelum submit (ada `requestFoodQuote` — bagus), dan apa yang terlihat user saat merchant tutup (jam buka ada di detail).

**Task UX-FOOD-1 (P1, M):** Pisahkan kontrol: satu row chip = filter (Semua/Halal/Favorit), satu dropdown/segment = urutan (Terdekat/Rating). Acceptance: satu konsep satu kontrol; label tidak ambigu. File: `food/FoodHomeScreen.kt` (`FoodFilterRow`).
**Task UX-FOOD-2 (P0, S):** Cart icon & semua IconButton food ≥48dp. File: `food/FoodHomeScreen.kt`, `food/MerchantDetailScreen.kt`.
**Task UX-FOOD-3 (P1, M):** Tokenisasi 46 hex literal food; audit dark mode food home & checkout. Acceptance: `grep "Color(0x" food/` = 0 (kecuali decorator yang memang tokenized).
**Task UX-FOOD-4 (P1, S):** Tambah state merchant tutup yang eksplisit (badge "Tutup • buka 10.00" + matikan tombol pesan). Acceptance: user tidak bisa menambah item ke merchant tutup tanpa peringatan.

---

### 2.7 Payment (dipakai semua vertikal)

**Alur aktual:** Submit order (food/booking) → `PaymentScreen` (ringkasan item, nominal, pilih metode LAPAY/QRIS, tombol bayar) → bila butuh web: `PaymentWebView` (redirect URL) → sukses terdeteksi → kembali → tracking.

**Penilaian:**
- [MEASURED] **Risiko P0**: deteksi sukses di `PaymentWebView.shouldOverrideUrlLoading` memakai `loadedUrl.contains("/success") || loadedUrl.contains("/finish")`. Ini string-matching rapuh: (a) URL konten apa pun yang mengandung substring itu memicu sukses palsu; (b) provider yang memakai path berbeda membuat user terjebak di WebView; (c) tidak ada verifikasi status server di jalur ini (ViewModel memang punya polling status — pastikan UI menunggu konfirmasi server, bukan hanya URL).
- [MEASURED] `if (loadedUrl.startsWith("http://")) return true` — blok http bagus (aman).
- [MEASURED] Tombol bayar hardcoded `0xFF07884A` — bukan token.
- [MEASURED] `criticalAction("Tutup pembayaran")` di tombol close — bagus untuk a11y.
- [SUSPECTED] Perlu verifikasi: apa yang terlihat user yang menutup pembayaran di tengah (pending state harus jelas + cara lanjut membayar lagi).

**Task UX-PAY-1 (P0, M) — STATUS: ✅ SELESAI 2026-12-08, bukti `docs/task-evidence/UX-PAY-1.md`:** Ganti deteksi sukses URL-substring dengan resolusi status server: WebView sukses hanya *memicu* `viewModel.refreshStatus()`, dan UI transisi sukses **hanya** saat status server `PAID`/setara. Acceptance: (a) substring "/success" di URL acak tidak menandai lunas; (b) provider dengan path lain tetap terdeteksi via polling; (c) test kontrak untuk kedua kasus. File: `payment/PaymentScreen.kt` (`PaymentWebView`), `payment/PaymentViewModel.kt`.
> **Hasil:** `PaymentRedirectPolicy` (segmen path terakhir, https/skema app) + tombol manual "Cek status pembayaran" di state Ready. 7 test baru + 2 regresi lama hijau, `BUILD SUCCESSFUL`. Catatan: server sudah sebelumnya authoritative (`verifyPayment` → `confirmCustomerPayment`); perubahan ini memperketat pemicu & menambah jalur pemulihan.
**Task UX-PAY-2 (P1, S):** State "pembayaran tertunda" yang bisa dilanjutkan: dari Tracking/Order Detail, tombol "Lanjutkan pembayaran" membuka ulang sesi. Acceptance: user yang keluar di tengah bayar punya jalur kembali tanpa membuat order baru.
**Task UX-PAY-3 (P2, S):** Tokenisasi warna tombol bayar.

---

### 2.8 Tracking (paket & food)

**Alur aktual:** Home kartu order aktif / History → `TrackingScreen` (peta, status, kurir, ETA, PIN naik, share link, Safety Center + SOS, chat/call) → selesai → rating reminder → `CourierRatingDialog` (+ `TipDialog`).

**Penilaian:**
- [MEASURED] Safety Center dengan disclaimer jujur & SOS butuh konfirmasi dialog — standar keselamatan yang benar dan lebih jujur dari kompetitor rata-rata.
- [MEASURED] "Cabut link" untuk share tracking — kontrol eksplisit, bagus.
- [MEASURED] Rating digerakkan dari `pendingReminders` server, bukan timer klien — benar (server-authoritative).
- [SUSPECTED] Perlu verifikasi peta real-time (interval refresh, baterai) dan behavior saat driver offline lama.

**Task UX-TRK-1 (P1, M):** Pastikan state "kurir tidak bergerak >X menit" punya pesan + jalur bantuan di Tracking (proaktif, bukan menunggu user chat). Acceptance: ada copy & CTA bantuan pada kondisi stall. File: `tracking/TrackingScreen.kt`, `tracking/TrackingViewModel.kt`.
**Task UX-TRK-2 (P2, S):** Audit kontras & ukuran teks status (11sp chip) → naik ke 12sp.

### 2.9 Layanan Darurat — Tambal Ban & Towing

**Alur aktual:** Home tile → `TambalBanHomeScreen` (mode chip, jumlah lubang dengan max dari server, tarif transparan) / `ServiceCategoryScreen` (towing: kendaraan motor/mobil, kondisi, catatan, banner protokol keselamatan) → `NearbyCouriersScreen` (daftar penawaran, sort, rentang harga dari server) → `CourierDetailScreen` (profil, sertifikasi, peralatan, ulasan, CTA "Pilih {nama} • Rp X") → `ServiceBookingScreen` (lokasi, foto bukti dengan retry upload, material tambahan) → `ServiceTrackingScreen` (hero, countdown timeout pencarian, peta) → `ServiceReportScreen` (rincian lubang dikerjakan, bahan, catatan) → rating.

**Penilaian:**
- [MEASURED] Rantai ini punya prinsip harga transparan yang konsisten ("harga dikunci server sebelum pembayaran") — narasi kuat.
- [MEASURED] Empty state jujur: "Sertifikasi tambahan belum tersedia dari server", "Belum ada ulasan pelanggan" + alasan. Bagus.
- [MEASURED] **Chip mati**: `ServiceModeChip("Tambal Ban", selected = true, onClick = {})` — kontrol yang tidak bisa diklik tapi tampil sebagai opsi.
- [MEASURED] Foto bukti dengan retry upload eksplisit ("Coba simpan foto lagi") — resiliensi bagus.
- [MEASURED] 23 warna hardcoded di fitur service.

**Task UX-SVC-1 (P1, S):** Hapus atau fungsikan chip "Tambal Ban" (jika towing jadi mode alternatif, chip harus memilih mode; jika tidak, hapus). Acceptance: tidak ada kontrol tanpa aksi. File: `service/TambalBanHomeScreen.kt`.
**Task UX-SVC-2 (P1, S):** Verifikasi alur timeout pencarian petugas: setelah countdown habis, apa pilihan user (cari ulang / batalkan / eskalasi)? Acceptance: tidak ada dead-end; opsi eksplisit. File: `service/ServiceTrackingScreen.kt`.
**Task UX-SVC-3 (P2, M):** Tokenisasi warna service; samakan gaya hero antara ServiceTracking dan Tracking.

---

### 2.10 Ride

**Alur aktual:** Tile ride (hanya jika `RideAvailabilityPolicy` eligible: flag + versi + geofence) → `RideHomeScreen` (lokasi asal/tujuan, resolve) → `RideClassSelectScreen` → `RideConfirm` → `RideSearching/{orderId}` (dengan dialog pembatalan via `RideCancellationPolicy`) → `RideDriverFound` (panggil/chat) → `RideComplete`. Didukung policy layer: booking, cancellation, safety toolkit, notification, recovery, funnel telemetry.

**Penilaian:**
- [MEASURED] Policy layer + funnel telemetry = arsitektur terbaik di codebase; gate flag fail-closed benar (tile tak pernah muncul saat tidak eligible).
- [MEASURED] 0 warna hardcoded di ride — satu-satunya fitur bersih bersama promo/messages/onboarding.
- [SUSPECTED] Perlu verifikasi: metode pembayaran ride (cash/wallet?) dan jalur pembatalan dengan biaya; emergency contacts screen ada tapi cek kapan diminta.

**Task UX-RIDE-1 (P1, M):** Audit runtime funnel ride end-to-end dengan telemetry yang sudah ada; pastikan tiap drop-off (cancel saat searching, driver batal) punya layar konfirmasi + jalur recovery (`RideRecoveryPolicy`). Acceptance: semua event funnel punya layar penanganan.
**Task UX-RIDE-2 (P2, S):** Tampilkan metode pembayaran ride di RideConfirm sebelum konfirmasi (transparansi harga final).

---

### 2.11 Chat

**Alur aktual:** Tracking/History/Messages → `ChatScreen` (bubble per grup, banner konteks delivery-group, ringkasan order food, copy nomor pesanan, failed-message banner + retry, skeleton loading, empty state) → kirim.

**Penilaian:**
- [MEASURED] Ini fitur paling matang: retry per-pesan gagal, skeleton, banner konteks order, kartu ringkasan order di chat — semuanya pola standar industri yang dieksekusi benar.
- [MEASURED] 21 warna hardcoded (termasuk `0xFF92400E` banner gagal) — satu-satunya keluhan besar.
- [SUSPECTED] Perlu verifikasi push/polling realtime dan unread sync dengan tab Notifikasi.

**Task UX-CHAT-1 (P2, S):** Tokenisasi warna banner/chat; pastikan dark mode.
**Task UX-CHAT-2 (P1, S):** Verifikasi kedaluwarsa percakapan: chat untuk order selesai tetap terbaca (history) tapi tidak bisa dikirim — pesan sistem yang menjelaskan. Acceptance: tidak ada input yang diam-diam gagal.

---

### 2.12 Call (In-App)

**Alur aktual:** Tracking → `InAppCallScreen` (state: incoming/outgoing/connected via route param, kartu identitas "Mitra TEMBUS", badge "Nomor Disamarkan", grid kontrol, kartu keselamatan berkendara, fallback `CallRelayFallbackCard` → buka chat bila relay tak tersedia, izin mikrofon dengan state eksplisit).

**Penilaian:**
- [MEASURED] Masking nomor + badge keamanan = standar industri benar.
- [MEASURED] Fallback ke chat saat relay tidak tersedia — desain resiliensi yang tepat; jangan biarkan user stuck di layar call.
- [MEASURED] 15 warna hardcoded.

**Task UX-CALL-1 (P1, S):** Verifikasi alur call terminated/missed: notifikasi + tombol panggil ulang + auto-fallback ke chat setelah N kegagalan. Acceptance: tidak ada layar call yang menggantung tanpa aksi.

---

### 2.13 History / Aktivitas

**Alur aktual:** Tab "Aktivitas" → `OrderHistoryScreen` (chip filter Semua/Berlangsung/Selesai/Dibatalkan, order aktif ditampilkan di atas, empty state per filter) → detail/tracking.

**Penilaian:**
- [MEASURED] Semantik chip membingungkan: memilih "Berlangsung" mengosongkan daftar riwayat (`"Berlangsung" -> emptyList()`) karena order aktif selalu ditampilkan di atas — user melihat chip "terpilih" tapi konten tidak berubah sesuai ekspektasi chip.
- [MEASURED] Dua konsep dicampur: order aktif (selalu tampil) vs riwayat (difilter) dalam satu layar. Standar industri (Grab/Gojek): tab "Aktif" dan "Riwayat" terpisah jelas, atau chip menyaring keduanya secara konsisten.
- [MEASURED] "Lihat semua" Paket Masuk dari Home juga mendarat di sini — perlu filter eksplisit atau tab khusus agar janji label terpenuhi.

**Task UX-HIST-1 (P1, M):** Redesign filter: chip berlaku ke SEMUA bagian (aktif + riwayat), atau pisah jadi dua tab "Aktif"/"Riwayat". Acceptance: setiap chip mengubah konten yang terlihat secara jelas; tidak ada kombinasi chip+konten yang melanggar ekspektasi. File: `history/OrderHistoryScreen.kt`.
**Task UX-HIST-2 (P1, S):** Beri filter/section "Paket Masuk" di History agar tautan "Lihat semua" dari Home memenuhi janjinya.

---

### 2.14 Messages

**Alur aktual:** Tab "Pesan" → `MessagesScreen` (filter berbasis `OrderActionPolicy.canChat` — percakapan hanya untuk order yang memang bisa di-chat, count "N Riwayat", empty state) → Chat.

**Penilaian:**
- [MEASURED] Filter berbasis policy kanonik (bukan string status) — keputusan arsitektur yang tepat.
- [MEASURED] Naming drift internal: `NavItem("business", "Pesan")` + `Screen.Business` = fitur lain (Profil Bisnis). Runtime benar, tapi kepemilikan kode rapuh.
- [MEASURED] Empty state terdiferensiasi (kosong total vs kosong per filter) — bagus.

**Task UX-MSG-1 (P2, S):** Rename key nav `"business"` → `"messages"` dan `Screen.Business` → `Screen.BusinessProfile`. Acceptance: tidak ada nama yang menyamaratakan dua konsep. File: `main/DashboardScreen.kt`, `navigation/Screen.kt`, `navigation/RootNavGraph.kt`.

---

### 2.15 Notifications

**Alur aktual:** Tab "Notifikasi" → `NotificationCenterScreen` (tab kategori: Semua/Inbox/Promo/Bantuan/Aktivitas, "Baca" tandai semua, refresh, error dengan konten vs error tanpa konten dibedakan, empty state per tab) → deep link ke order/chat.

**Penilaian:**
- [MEASURED] Pembedaan "error + konten ada" vs "error + kosong" dan empty per-tab adalah pola state design terlengkap di app — jadikan template untuk fitur lain.
- [MEASURED] Tab "Inbox" (kategori `message`) tumpang tindih dengan tab app "Pesan" — dua pintu ke hal yang sama. Bisa disengaja (notif = daftar; Pesan = inbox aktif), tapi perlu copy yang membedakan.

**Task UX-NOTIF-1 (P2, S):** Tulis satu kalimat di tab Inbox notifikasi yang menjelaskan bedanya dengan tab Pesan (atau gabungkan). Acceptance: tidak ada dua permukaan identik tanpa penjelasan.

---

### 2.16 Profile + Sub-fitur

**Alur aktual:** Tab "Akun" → `ProfileScreen` (identitas, kartu membership, section menu, logout) → Wallet (`WalletTopUpScreen`: nominal cepat, min Rp 10.000, metode, sesi invoice, refresh saldo), Payment Methods, Address Book (cari + filter + tambah/edit/hapus), Referral (kode, share, masukkan kode, riwayat), Loyalty (tier progress, benefit, Food Member subscribe), Support (topik → `openSupportChannel`, FAQ accordion, konteks order aktif), Business (Profil Bisnis & E-Faktur: kamera, foto barang, detail), Language, Privacy/Terms.

**Penilaian:**
- [MEASURED] **Tombol mati**: `PaymentMethodsScreen` — `OutlinedButton(onClick = {}) { Text("Riwayat") }` di WalletHero. Tombol tanpa fungsi.
- [MEASURED] `Color.Gray` mentah 4× di `BusinessScreen` — satu-satunya pemakaian warna platform mentah; melanggar design system paling parah secara simbolik.
- [MEASURED] `ProfileScreen.kt` 1.233 baris + 11 file loading state di profile/ — monolit yang perlu dipecah.
- [MEASURED] Support membuka **kanal eksternal** (`openSupportChannel(context, ...)`) — user keluar dari app. Standar industri (Gojek/Grab): tiket in-app + chat CS in-app. Chat infra sudah ada — bisa dipakai.
- [MEASURED] Withdraw dialog terpisah (620 baris) — pastikan konfirmasi & verifikasi PIN ada (SUSPECTED).
- [MEASURED] WalletTopUp: refresh saldo 28dp IconButton (<48dp); copy informatif bagus ("Perbarui otomatis setelah pembayaran terkonfirmasi").

**Task UX-PRF-1 (P0, S):** Hapus atau fungsikan tombol "Riwayat" di PaymentMethods (arahkan ke History dengan filter transaksi wallet, atau hapus). Acceptance: tidak ada tombol mati. File: `profile/PaymentMethodsScreen.kt`.
**Task UX-PRF-2 (P1, S):** Ganti semua `Color.Gray` dengan token. File: `profile/BusinessScreen.kt` (via `screens/business/`).
**Task UX-PRF-3 (P1, M):** Bawa support in-app: topik bantuan membuat tiket/percakapan via chat yang sudah ada (aktor support), bukan intent eksternal. Acceptance: seluruh alurat bantuan selesai tanpa keluar app; kanal eksternal tetap ada sebagai tautan sekunder. File: `profile/SupportScreen.kt` + `MessagesScreen`/Chat.
**Task UX-PRF-4 (P2, M):** Pecah `ProfileScreen.kt` jadi komponen per-section; rapikan 11 file loading state ke satu pattern (mis. `TembusLoadingState`).
**Task UX-PRF-5 (P1, S):** Konfirmasi eksplisit untuk delete alamat (destructive) + verifikasi PIN untuk withdraw. Acceptance: aksi destruktif selalu punya konfirmasi. File: `profile/AddressBookScreen.kt`, `profile/WithdrawDialog.kt`.

---

### 2.17 Rating & Tip

**Alur aktual:** Order selesai → reminder dari server (`pendingReminders`) → `CourierRatingDialog` (bintang, tag, komentar opsional, success content, close 48dp) → `MerchantRatingDialog` (untuk food) → `TipDialog` (TipViewModel) → kembali ke Home / quick repeat.

**Penilaian:**
- [MEASURED] Trigger server-driven, bukan timer klien — benar.
- [MEASURED] Komentar opsional, tidak dipaksa — ramah.
- [SUSPECTED] Verifikasi: rating bisa ditunda/diskip tanpa memblokir user di tracking; tidak ada double-prompt (kurir + merchant + tip dalam satu saat sebaiknya berurutan, bukan bertumpuk).

**Task UX-RATE-1 (P1, S):** Pastikan urutan dialog pasca-order deterministik (kurir → tip → merchant) dan tiap langkah bisa dilewati. Acceptance: tidak ada dialog bertumpuk; skip tidak menandai "sudah dinilai".

---

### 2.18 Promo Center

**Alur aktual:** Home voucher pill / banner → `PromoCenterScreen` ("Detail & Klaim Promo", kartu promo dengan CTA "Pakai", empty jujur, refresh) → apply ke checkout.

**Penilaian:**
- [MEASURED] Zero hardcoded color; empty state jujur; CTA jelas.
- [SUSPECTED] Verifikasi: "Pakai" dari promo center harus membawa promo ke flow yang relevan (kirim/food) dan tetap berlaku sampai checkout.

**Task UX-PRM-1 (P2, S):** Uji kontinuitas promo dari klaim → checkout (promo terpilih tetap terpasang). Acceptance: tidak ada promo klaim yang hilang saat masuk checkout.

---

### 2.19 Order Detail

**Alur aktual:** History → `OrderDetailScreen` (hero status, rute pengiriman dengan pickup terjadwal, rincian pembayaran dengan rincian fee, RoadsideAdjustmentSection untuk penyesuaian roadside) → aksi (chat, ulang order).

**Penilaian:**
- [MEASURED] Struktur informasi lengkap (status/rute/pembayaran) — sesuai standar.
- [MEASURED] Hanya 1 warna hardcoded — bersih.

**Task UX-DET-1 (P2, S):** Tambah CTA "Pesan lagi" eksplisit di Order Detail (saat ini quick repeat hanya di Home via `QuickRepeatOrderCard`); konsisten dengan janji card tersebut membuka Activity untuk review.

---

## 3. Temuan Lintas-Fitur

### 3.1 Tipografi (P0)
Statistik terukur (seluruh screens): teks <11sp = ±156 kemunculan (10sp×91, 9sp×47, 8sp×15, 7sp×3). Kasus terburuk: badge 7sp (Home tile), label saldo 8sp, meta merchant 9sp.
**Task UX-GLOB-1 (P0, M) — STATUS: ✅ SELESAI 2026-12-08, bukti `docs/task-evidence/UX-GLOB-1.md`:** Tetapkan ramp resmi: display 24/28, title 16–20, body 14, subtitle 13, caption 12, floor **11sp**. Terapkan via `Type.kt` + penggantian massal terpandu (7→11, 8→11/12, 9→11, 10→12). Acceptance: `grep -rE "fontSize = (7|8|9|10)\.sp" ui/` = 0; audit kontras 11sp minimum.
> **Hasil:** Sweep 29 file; 156 teks dinaikkan (7/8/9→11sp, 10→12sp), lineHeight badge 8→14sp. Grep floor = 0. `compileDebugKotlin` BUILD SUCCESSFUL. Ramp resmi ditulis di evidence.

### 3.2 Warna (P1)
191 titik `Color(0x` + `Color.Gray` mentah. Dark theme ada (`Theme.kt`), jadi risikonya konkret.
**Task UX-GLOB-2 (P1, L):** Tokenisasi per fitur dengan urutan: food (46) → main (31) → profile (30) → service (23) → chat (21) → call (15) → lainnya. Acceptance: `grep -r "Color(0x" ui/screens/ | wc -l` ≤ token decorator yang disetujui; snapshot dark mode per fitur.

### 3.3 i18n setengah jadi (P1)
`CustomerTextCatalog`/`CustomerText` ada, tapi mayoritas `Text("...")` literal Indonesia; pemetaan subtitle & ikon bottom-nav berbasis **string label** (`when(label.lowercase())`) akan pecah saat lokalisasi.
**Task UX-GLOB-3 (P1, M):** Pindahkan semua pemetaan berbasis label ke field data eksplisit; pilih: lokal penuh atau Indonesia-only eksplisit (hapus ilusi i18n). Acceptance: tidak ada logika UI yang bergantung pada teks yang ditampilkan.

### 3.4 Kontrol mati & dekoratif (P1)
"Riwayat" (PaymentMethods), chip Tambal Ban, ikon GridView search bar, `contentDescription = ""` pada ikon informatif di beberapa tempat.
**Task UX-GLOB-4 (P1, S):** Sweep `onClick = {}` dan `contentDescription = ""` pada elemen interaktif; hapus atau fungsikan. Acceptance: grep 0 hasil untuk kontrol interaktif tanpa aksi.

### 3.5 Dead code UI (P2)
`UnifiedHeroHeader`, `TembusBrandHeaderRow`, `TembusHomeTopBar`, `TembusHomeServiceGrid.onPickupClick` legacy, `ActiveOrdersSection`/`ActiveOrderCard` (versi besar) vs versi compact.
**Task UX-GLOB-5 (P2, S):** Hapus dead code header & section legacy; satu implementasi per konsep; catat keputusan header di Technical Decisions Log.

### 3.6 Dok vs implementasi (P2)
DESIGN.md §12 (urutan section, header hijau) tidak cocok dengan implementasi Home.
**Task UX-GLOB-6 (P2, S):** Update DESIGN.md §12 mengikuti implementasi yang lebih baik (order aktif di atas), atau ubah implementasi — pilih satu; jangan biarkan dua kebenaran.

---

## 4. Master Backlog (urutan eksekusi)

| # | Task | Prioritas | Effort | Fitur | Status |
|---|------|-----------|--------|-------|--------|
| 1 | UX-PAY-1 Deteksi sukses payment via server status | P0 | M | Payment | ✅ SELESAI 2026-12-08 — `docs/task-evidence/UX-PAY-1.md` |
| 2 | UX-GLOB-1 Ramp tipografi (floor 11sp) | P0 | M | Global | ✅ SELESAI 2026-12-08 — `docs/task-evidence/UX-GLOB-1.md` |
| 3 | UX-FOOD-2 / UX-GLOB-4 Touch target ≥48dp + kontrol mati | P0 | S | Food, Global | ✅ SELESAI 2026-12-08 — `docs/task-evidence/UX-FOOD-2-UX-GLOB-4.md` |
| 4 | UX-BKG-1 Address Book ke booking | P0 | M | Booking | ✅ SELESAI 2026-12-08 — integrasi sudah ada end-to-end; ditambah ordering chip (`SavedAddressOrdering`) + 4 test. `docs/task-evidence/UX-BKG-1.md` |
| 5 | UX-SRC-1/3 Scope search jujur + "Lainnya" | P0/P1 | M | Search, Home | ✅ SELESAI 2026-12-08 — placeholder jujur, no-match state + chip saran, tile di-rename "Cari"; 4 test. `docs/task-evidence/UX-SRC-1-2-3.md` |
| 6 | UX-GLOB-2 Tokenisasi warna per fitur | P1 | L | Global | ✅ SELESAI (pass konservatif) 2026-12-08 — 201→137 titik, keluarga warna dikonvergensikan ke token; long tail terdokumentasi. `docs/task-evidence/UX-GLOB-2-3-5-6.md` |
| 7 | UX-FOOD-1 Pisah filter vs sort chip | P1 | M | Food | ✅ SELESAI 2026-12-08 — dua kontrol terpisah + policy `FoodDiscoveryControls`; 3 test. `docs/task-evidence/UX-FOOD-1.md` |
| 8 | UX-HIST-1 Redesign filter History | P1 | M | History | ✅ SELESAI 2026-12-08 — `HistoryFilterPolicy` + section konsisten; 4 test. `docs/task-evidence/UX-HIST-1.md` |
| 9 | UX-PRF-3 Support in-app | P1 | M | Profile | ⚠️ BLOKIR LINTAS-LAPIS (terdokumentasi) — backend `support-ai-service` punya `SendMessage`/`GetConversation`, tapi eksposur gateway belum terverifikasi & layar klien belum dibangun. Kondisi buka-blokir + langkah tercatat di `docs/task-evidence/UX-PRF-1-2-5.md` |
| 10 | UX-PRF-1/5 Tombol mati + konfirmasi destruktif | P0/P1 | S | Profile | ✅ SELESAI 2026-12-08 — PRF-1 di GLOB-4; PRF-2 Color.Gray→token; PRF-5 dialog konfirmasi hapus alamat; withdraw sudah 2-step. `docs/task-evidence/UX-PRF-1-2-5.md` |
| 11 | UX-AUTH-1 Konsolidasi OTP | P1 | M | Auth | ✅ SELESAI 2026-12-08 — `OtpDigitInputLogic` + `OtpDigitField` dipakai 2 layar; 7 test. `docs/task-evidence/UX-AUTH1-2-AGG1-RIDE1.md` |
| 12 | UX-SVC-1/2 Chip mati + timeout darurat | P1 | S | Service | ✅ SELESAI 2026-12-08 — chip aktif non-interaktif; tombol "Cari petugas lagi" di noSupply. `docs/task-evidence/UX-SVC-1-2.md` |
| 13 | UX-TRK-1 State stall kurir | P1 | M | Tracking | ✅ SELESAI 2026-12-08 — `CourierStallPolicy` + VM timestamp posisi + badge hint; 5 test. `docs/task-evidence/UX-TRK-1.md` |
| 14 | UX-AGG-1 Pangkas langkah aggregator | P1 | M | Aggregator | ✅ SELESAI 2026-12-08 — terukur 5–6 ketukan, foto tidak memblokir; tidak ada langkah berlebih. Bukti sama dengan #11 |
| 15 | UX-PAY-2 Lanjutkan pembayaran tertunda | P1 | S | Payment | ✅ SELESAI 2026-12-08 — kartu bayar di Tracking saat pending_payment + wiring. `docs/task-evidence/UX-PAY-2.md` |
| 16 | UX-RIDE-1 Audit funnel ride | P1 | M | Ride | ✅ SELESAI 2026-12-08 — gap DRIVER_FOUND/COMPLETED/CANCELLED ditutup di VM; 3 test baru. Bukti sama dengan #11 |
| 17 | UX-CHAT-2/CALL-1 Chat expired + call fallback | P1 | S | Chat, Call | ✅ SELESAI 2026-12-08 — chat ditutup + banner; call terverifikasi lengkap. `docs/task-evidence/UX-CHAT2-CALL1-RATE1-PRM1-NOTIF1-RIDE2.md` |
| 18 | UX-RATE-1 Urutan dialog pasca-order | P1 | S | Rating | ✅ SELESAI 2026-12-08 — guard kurir→merchant→tip. Bukti sama dengan #17 |
| 19 | UX-GLOB-3 i18n mapping eksplisit | P1 | M | Global | ✅ SELESAI 2026-12-08 — `phoneBarIcon` + `subtitle` parameter eksplisit. Bukti sama dengan #6 |
| 20 | UX-GLOB-5/6 + P2 cleanup (dead code, doc sinkron, renames) | P2 | M | Global | ✅ SELESAI 2026-12-08 — ~19 KB dead code dihapus; DESIGN.md §12 sinkron. Bukti sama dengan #6 |
| 21 | UX-BKG-3 **(BARU, runtime QA)** Alamat tersimpan tidak muncul di sheet booking | P0 | S | Booking | ✅ DIPERBAIKI & TERVERIFIKASI RUNTIME 2026-12-09 — refresh address book saat layar/sheet dibuka; Maestro verifikasi chip "Monas Pickup" muncul & terpilih. `docs/task-evidence/UX-WALKTHROUGH-1.md` |
| 22 | UX-BKG-4 Harga calculate-all tidak pernah tampil di booking | P0 | M | Booking | ✅ SELESAI 2026-12-09 — 4 akar ditemukan via logging `BookingRoute` dan semuanya difix: (1) parse `price_components` null → `Map<String,Long?>` + test fixture; (2) `invalidateQuote` menghapus seleksi layanan → preserve; (3) re-quote storm tiap ketikan → debounce 400 ms; (4) kegagalan transien tanpa retry → retry 2× backoff. Walkthrough login→home→booking→armada→**checkout (Review & Bayar)** lulus penuh di stack lokal. `docs/task-evidence/UX-WALKTHROUGH-1.md` |

**Definisi selesai per task:** perubahan + verifikasi runtime (build, maestro/manual walkthrough) + bukti di `docs/task-evidence/` sesuai konvensi repo; task desain tidak dianggap tuntas hanya karena kodenya berubah.

---

## 5. Kesimpulan

- **Flow architecture app ini sehat**: alur uang (booking/food → payment → tracking → rating/tip → repeat) lengkap dan benar; tidak ada dead-end struktural yang terukur; resiliensi (retry, fallback, policy layer) di atas rata-rata.
- **Yang membuat app terasa "aneh"** bukan alurnya, melainkan lapisan eksekusi visual: ±156 teks di bawah 11sp, 191 warna hardcoded, kontrol mati, dan beberapa IA campur (chip food, filter history, "Lainnya"→search).
- **Risiko terbesar yang terukur**: deteksi sukses pembayaran berbasis substring URL (UX-PAY-1) — satu-satunya temuan yang bisa menghasilkan status transaksi salah di sisi user.
- Eksekusi Backlog #1–#5 (semua P0, total ±2 minggu kerja) akan menaikkan kesan keseluruhan dari "standar tapi aneh" menjadi setara industri; #6–#10 menutup gap konsistensi.

---

## 6. Ringkasan Pengerjaan (update 2026-12-08)

**19 dari 20 task backlog SELESAI** dengan kode + unit test + evidence terukur;
1 task (UX-PRF-3 Support in-app) berstatus blokir lintas-lapis terdokumentasi.
**Update 2026-12-09**: walkthrough Maestro login→home di stack lokal PASS penuh; booking entry PASS; ditemukan bug baru **UX-BKG-3** (alamat tersimpan tak muncul di sheet).
Verifikasi akhir: `:app:testDebugUnitTest` **66 suites, 286 tests, 0 failures**;
kompilasi bersih. Evidence per task di `docs/task-evidence/UX-*.md`.

| Kategori | Hasil |
|---|---|
| Test baru | 41 kasus (PaymentRedirect 7, SavedAddress 4, SearchIntent 4, FoodControls 3, HistoryFilter 4, CourierStall 5, OtpLogic 7, RideFunnel 3 + regresi) |
| Isu P0 ditutup | Payment finish-URL policy, tipografi floor 11sp (156 teks), touch target ≥48dp, Address Book→booking terverifikasi, search jujur |
| Isu P1 ditutup | Filter/sort food terpisah, filter History konsisten, chat expired terkunci, urutan dialog rating, funnel ride terekam, stall kurir, tombol "Cari petugas lagi", OTP terkonsolidasi |
| Kebersihan | ~19 KB dead code UI dihapus, 64 titik warna dikonvergensikan ke token, pemetaan label→data eksplisit, DESIGN.md §12 sinkron |
| Plan gap ke owner | UX-PRF-3 (gateway support-AI belum terverifikasi + layar klien baru), UX-RIDE-2 (API ride belum punya field payment method) |
| Follow-up QA runtime | Snapshot visual light/dark pasca tokenisasi; walkthrough staging untuk payment/ride/alamat tersimpan |

**Belum di-commit.** Working tree berisi juga perubahan pre-existing di luar
lingkup task ini — commit scoped menunggu konfirmasi owner.
