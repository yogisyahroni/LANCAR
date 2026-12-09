# Spesifikasi UX Ride-Hailing

Dokumen ini adalah sumber kebenaran alur dan state ride-hailing untuk RH-021 sampai RH-028. Setiap layar dan state yang akan diimplementasikan wajib punya baris di sini. Tidak boleh ada layar yang hanya muncul di kode.

Status: revisi 2026-12-07 mengikuti arahan pemilik (alur standar global Gojek/Grab, parameter tarif dan insentif dinamis via admin, biaya asuransi driver dinamis via admin, SOS customer dengan kontak darurat WhatsApp). Disetujui pemilik proyek pada 2026-12-09 untuk AC RH-020 poin 3, dengan catatan: semua parameter ekonomi wajib dapat diatur di admin tanpa nilai fixed, dan kontrak API mengikuti best practice standar industri global. Keputusan 2.20 sampai 2.23 masih `UNVERIFIED` dan dicatat di bagian 12.

## 1. Lingkup dan prinsip

- Platform: Android customer (`android-app-customer/`), Android driver (`android-app/`), admin dashboard (`admin-dashboard/`). iOS di luar lingkup (2.20). Customer web hanya dipastikan tidak rusak (RH-031).
- Alur mengikuti pola standar global ride-hailing (Gojek/Grab): pilih tujuan, pilih layanan dan lihat tarif, konfirmasi dan bayar, cari driver, driver ditemukan dengan PIN dan detail kendaraan, jemput, perjalanan, selesai, rating dan tip. Urutan layar customer C1 sampai C11 adalah urutan alur ini.
- Semua parameter ekonomi (tarif, komisi, floor, tarif jemput, insentif, biaya asuransi driver) adalah konfigurasi admin yang dinamis. Tidak ada nominal yang di-hardcode di klien atau di kontrak.
- SOS tersedia untuk customer dan driver. Customer juga dapat menyimpan kontak darurat yang bisa dihubungi lewat WhatsApp saat SOS.
- Visual memakai token `DESIGN.md`: dark forest green sebagai fondasi, orange hanya untuk aksi dan status berprioritas, kartu putih, map sebagai bagian alur, bottom sheet untuk informasi kontekstual.
- Server adalah otoritas tunggal untuk tarif, jarak, komisi, insentif, dan status. Klien tidak menghitung nominal dan tidak mengarang status.
- Semua nominal dalam integer minor unit (Rupiah tanpa desimal). Klien hanya memformat tampilan.
- Semua state transisi ride lewat `TransitionOrder`. Klien tidak boleh mengirim transisi yang tidak ada di tabel bagian 3.
- Teks baru tidak memakai em dash.

## 2. Peta status ride (server)

Sumber: `backend/order-service/internal/domain/order_state_machine_ride.go`.

| Status | Arti | Aktor yang boleh masuk |
|---|---|---|
| `pending_payment` | order dibuat, menunggu pembayaran | sistem |
| `searching` | mencari driver | sistem |
| `accepted` | driver menerima tawaran | driver |
| `driver_arrived` | driver tiba di titik jemput | driver |
| `on_trip` | perjalanan berjalan | driver |
| `completed` | perjalanan selesai | driver |
| `cancelled_by_customer` | dibatalkan penumpang | customer |
| `cancelled_by_driver` | dibatalkan driver | driver |
| `cancelled_no_driver` | tidak ada driver | sistem |

Klien menampilkan status apa adanya dari server. Status yang tidak dikenal ditampilkan sebagai `Status tidak dikenal` dan tidak memicu aksi tulis.

## 3. Layar customer

Kolom "Kosong/Memuat/Gagal" wajib diisi untuk setiap layar.

| ID | Layar atau state | Tujuan | Data dari server | Aksi | Kosong / Memuat / Gagal | Teks ID + EN | Aksesibilitas |
|---|---|---|---|---|---|---|---|
| C1 | Pilih lokasi jemput | Menetapkan titik jemput | `GET /api/v1/orders/detail` (riwayat titik), reverse geocode dari gateway | Geser pin, cari alamat, pakai lokasi saat ini | Kosong: peta tanpa pin, petunjuk `Geser pin ke titik jemput` / `Drag the pin to your pickup point`. Memuat: skeleton peta. Gagal: `Lokasi tidak tersedia` / `Location unavailable` + tombol coba lagi | `Pilih titik jemput` / `Choose pickup point` | Pin bisa digeser dengan TalkBack (aksi geser), tombol lokasi saat ini minimal 48dp, kontras label di atas peta minimal 4.5:1 |
| C2 | Pilih tujuan | Menetapkan titik tujuan | Saran alamat dari gateway, riwayat tujuan | Cari, pilih, simpan | Kosong: `Belum ada tujuan tersimpan` / `No saved destinations`. Memuat: daftar skeleton. Gagal: `Pencarian alamat gagal` / `Address search failed` | `Mau ke mana?` / `Where to?` | Kolom cari punya label aksesibel, hasil pencarian diumumkan sebagai daftar |
| C3 | Pilih kelas dan tarif | Memilih layanan dan melihat harga sebelum komit | `POST /api/v1/pricing/estimate` (`service_class`, jarak, tarif, ETA) | Pilih kelas (motor, mobil, dsb), lihat rincian tarif | Kosong: `Tidak ada layanan untuk rute ini` / `No service for this route`. Memuat: kartu harga skeleton. Gagal: `Tarif tidak dapat dihitung` / `Fare unavailable`, tombol coba lagi | `Pilih layanan` / `Choose a ride` | Setiap kartu kelas minimal 48dp, harga dibacakan lengkap (`Rp 18.000, motor, 12 menit`), state terpilih diumumkan |
| C4 | Konfirmasi dan pembayaran | Meninjau rute, harga, metode bayar | Estimasi terakhir, metode bayar tersimpan, saldo | Ubah metode bayar, terapkan promo, pesan | Kosong: tidak ada metode bayar, arahkan `Tambah metode bayar` / `Add payment method`. Memuat: tombol pesan disabled dengan spinner. Gagal: `Pembayaran gagal disiapkan` / `Could not prepare payment` | `Pesan sekarang` / `Book now` | Ringkasan harga dibacakan berurutan, tombol utama punya label aksi jelas, dialog promo fokus terperangkap |
| C5 | Mencari driver | Menunggu tawaran diterima | Status order `searching`, jumlah driver di sekitar bila tersedia | Batalkan pencarian | Kosong: tidak berlaku (state ini selalu punya isi). Memuat: animasi pencarian + `Mencari driver terdekat` / `Looking for a nearby driver`. Gagal: pindah ke C13 | `Mencari driver` / `Finding a driver` | Animasi menghormati reduce motion, status diumumkan sekali lewat live region, tombol batal tetap terlihat |
| C6 | Driver ditemukan, cek kendaraan dan PIN | Memastikan penumpang naik ke kendaraan yang benar | `accepted`: nama driver, foto, plat, model, warna, PIN perjalanan | Lihat detail kendaraan, hubungi driver, bagikan perjalanan | Kosong: tidak berlaku. Memuat: skeleton kartu driver. Gagal: `Data driver gagal dimuat` / `Driver details failed to load`, tombol muat ulang | `Driver menuju lokasi` / `Driver on the way` | Foto driver punya `contentDescription` (nama), plat dibacakan per karakter, PIN ditampilkan besar dengan kontras tinggi |
| C7 | Menunggu driver tiba | Melacak posisi driver dan ETA | Posisi driver (realtime), ETA, status `accepted` | Hubungi, chat, bagikan perjalanan, batalkan | Kosong: peta tanpa marker driver, teks `Menunggu lokasi driver` / `Waiting for driver location`. Memuat: marker skeleton. Gagal: `Lokasi driver tidak tersedia` / `Driver location unavailable`, tetap tampilkan ETA terakhir | `Driver tiba dalam 4 menit` / `Driver arrives in 4 minutes` | ETA diumumkan saat berubah lebih dari 1 menit, tidak setiap detik; tombol aksi sekunder minimal 44dp |
| C8 | Perjalanan berlangsung | Menemani perjalanan | Status `on_trip`, posisi driver, rute, ETA tujuan | Chat, telepon, bagikan perjalanan, buka safety center, kirim SOS | Kosong: tidak berlaku. Memuat: peta dan kartu status. Gagal: `Koneksi terputus` / `Connection lost`, tampilkan posisi terakhir | `Dalam perjalanan` / `On the trip` | Perubahan status diumumkan, peta punya deskripsi teks alternatif, tombol darurat selalu terjangkau |
| C9 | Selesai, struk | Menutup perjalanan dan menampilkan rincian biaya | `completed`: tarif akhir, promo, total, metode bayar, `order_id` | Lihat rincian, lanjut ke rating | Kosong: tidak berlaku. Memuat: skeleton struk. Gagal: `Struk gagal dimuat` / `Receipt failed to load`, sediakan muat ulang | `Perjalanan selesai` / `Trip completed` | Struk dibacakan sebagai tabel (label dan nilai), nominal memakai format `Rp` yang konsisten |
| C10 | Rating driver | Mengumpulkan penilaian | Data driver, riwayat rating order ini | Pilih bintang 1 sampai 5, tulis komentar, kirim | Kosong: form bintang tanpa pilihan. Memuat: tombol kirim disabled. Gagal: `Rating gagal dikirim` / `Rating could not be sent`, pertahankan pilihan | `Bagaimana perjalananmu?` / `How was your trip?` | Bintang punya label aksesibel per nilai, komentar opsional dengan penghitung karakter, tombol lewati tersedia |
| C11 | Tip | Memberi tip setelah selesai | `GET /api/v1/orders/{id}/tip`, daftar nominal cepat | Pilih nominal, kirim | Kosong: `Tip tidak tersedia untuk perjalanan ini` / `Tip not available for this trip`. Memuat: tombol disabled. Gagal: `Tip gagal dikirim` / `Tip could not be sent` | `Beri tip untuk driver` / `Tip your driver` | Nominal dibacakan utuh, tombol lewati fokus default, konfirmasi tip diumumkan |
| C12 | Pembatalan | Membatalkan dengan alasan | Kebijakan biaya batal, status order terkini | Pilih alasan, konfirmasi batal | Kosong: daftar alasan selalu ada. Memuat: tombol konfirmasi disabled. Gagal: `Pembatalan gagal` / `Cancellation failed`, tampilkan status order terakhir | `Batalkan perjalanan?` / `Cancel this trip?` | Dialog mengumumkan konsekuensi biaya, fokus awal di tombol kembali, Escape menutup dialog |
| C13 | Tidak ada driver | Memberi jalan keluar | `cancelled_no_driver` | Coba lagi, ubah titik jemput, ganti kelas | Kosong: tidak berlaku. Memuat: tidak berlaku. Gagal: tidak berlaku | `Belum ada driver di sekitar` / `No drivers nearby` | Pesan dibacakan sebagai alert, tombol coba lagi fokus default |
| C14 | Kegagalan bayar | Memulihkan pembayaran | Status pembayaran, alasan penolakan yang aman ditampilkan | Ganti metode, coba lagi, batalkan order | Kosong: tidak ada metode bayar. Memuat: verifikasi berjalan. Gagal: `Pembayaran ditolak` / `Payment declined` tanpa detail internal | `Pembayaran gagal` / `Payment failed` | Alasan penolakan tidak menyebut detail internal, tombol alternatif jelas |
| C15 | Offline | Menjaga pengguna tetap paham | Cache status order terakhir | Coba sambung ulang | Kosong: tidak berlaku. Memuat: indikator menyambung. Gagal: `Kamu sedang offline` / `You are offline` + status terakhir dengan waktu | `Tidak ada koneksi` / `No connection` | Banner punya peran alert, tidak menutupi tombol darurat |
| C16 | Aplikasi dimatikan sistem saat ride aktif | Memulihkan sesi setelah proses dibunuh | Status order aktif dari server | Lanjutkan ke layar status yang sesuai | Kosong: tidak ada order aktif, buka beranda. Memuat: splash dengan status memuat. Gagal: `Gagal memulihkan perjalanan` / `Could not restore your trip` | `Melanjutkan perjalanan` / `Resuming your trip` | Splash mengumumkan pemulihan, tidak ada aksi destruktif otomatis |
| C17 | Bagikan perjalanan | Memberi tautan pelacakan ke kontak | `POST /api/v1/courier/trip-share` (admin-service), respons `{url, expires_at}` | Salin tautan, bagikan lewat aplikasi lain | Kosong: `Tautan tidak tersedia` / `Link unavailable`. Memuat: tombol disabled. Gagal: `Gagal membuat tautan` / `Could not create link` | `Bagikan perjalanan` / `Share trip` | Tombol salin mengumumkan hasil, masa berlaku tautan ditampilkan dalam teks |
| C18 | Chat dan telepon dengan driver | Komunikasi tanpa membuka nomor asli | `GET/POST /api/v1/orders/{id}/chats`, `conversation`, `conversation/read`, `CallSessionPayload` | Kirim pesan, tandai dibaca, lapor, telepon | Kosong: `Belum ada pesan` / `No messages yet`. Memuat: riwayat skeleton. Gagal: `Pesan gagal dikirim` / `Message failed to send`, antrekan untuk kirim ulang | `Chat dengan driver` / `Chat with your driver` | Pesan baru diumumkan, tombol kirim punya label, lampiran foto punya alternatif teks |
| C19 | Safety center dan SOS | Meminta bantuan darurat saat perjalanan | `GET /api/v1/customer/orders/{orderId}/safety-center`, kebijakan `sos.status`, kontak darurat aktif | Kirim SOS, buka chat WhatsApp kontak darurat, lihat riwayat insiden | Kosong: `Belum ada kontak darurat` / `No emergency contact yet` dengan tautan ke C20. Memuat: tombol SOS disabled dengan spinner. Gagal: `SOS gagal terkirim` / `SOS failed to send`, tampilkan nomor darurat 112 dan kontak darurat yang tersimpan | `Pusat keselamatan` / `Safety center` | Tombol SOS butuh tekan tahan 3 detik, status pengiriman diumumkan sekali, nomor darurat terbaca sebagai tautan telepon |
| C20 | Kontak darurat WhatsApp | Menyimpan kontak yang dihubungi saat SOS | `GET/POST/DELETE /api/v1/customer/safety/emergency-contacts` (`display_name`, `channel`, `contact_hint`) | Tambah kontak (nama dan nomor WhatsApp), hapus kontak, buka chat WhatsApp | Kosong: `Belum ada kontak darurat` / `No emergency contacts`. Memuat: daftar skeleton. Gagal: `Kontak darurat gagal disimpan` / `Could not save emergency contact`, pertahankan isian | `Kontak darurat` / `Emergency contacts` | Kolom nomor memakai keyboard telepon, nomor lengkap tidak pernah ditampilkan ulang (hanya samaran), tombol hapus punya konfirmasi |

Catatan C18: mode komunikasi mengikuti `CONTACT_ACCESS_POLICY` (`chatMode: masked`, `callMode: masked_call_preferred`). Nomor asli tidak pernah dikirim ke klien.

Catatan C20: server menyimpan nomor kontak darurat sebagai ciphertext dan hanya mengembalikan `contact_hint` yang disamarkan. Tautan `https://wa.me/<nomor>` dibentuk klien dari nomor yang baru diisi pada sesi itu dan disimpan di penyimpanan lokal terenkripsi. Bila salinan lokal tidak ada (pasang ulang atau ganti perangkat), layar menampilkan `contact_hint` dan meminta nomor diisi ulang sebelum membuka WhatsApp. Sumber tautan WhatsApp masih `UNVERIFIED` (2.23).

## 4. Layar driver

| ID | Layar atau state | Tujuan | Data dari server | Aksi | Kosong / Memuat / Gagal | Teks ID + EN | Aksesibilitas |
|---|---|---|---|---|---|---|---|
| D1 | Online dan offline | Mengatur kesiapan menerima order | Status online, mode dispatch, kuota harian bila ada | Aktifkan atau nonaktifkan | Kosong: `Kamu sedang offline` / `You are offline`. Memuat: toggle disabled. Gagal: `Status gagal diubah` / `Could not change status`, kembalikan toggle | `Ambil order` / `Go online` | Toggle punya label status, perubahan diumumkan |
| D2 | Tawaran masuk | Menampilkan order yang bisa diambil | `RideOfferSnapshot`: jarak jemput, tarif, komisi, insentif, sisa waktu reservasi, area tujuan (2.22) | Terima atau lewati | Kosong: tidak berlaku. Memuat: kartu skeleton. Gagal: `Tawaran gagal dimuat` / `Offer failed to load`, tombol lewati tetap aktif | `Order baru` / `New order` | Hitung mundur diumumkan tiap 10 detik, bukan tiap detik, tombol terima minimal 56dp |
| D3 | Tawaran kedaluwarsa atau terlewat | Memberi tahu tanpa menyalahkan | `status: expired` pada snapshot | Tutup, kembali ke D1 | Kosong: tidak berlaku. Memuat: tidak berlaku. Gagal: tidak berlaku | `Tawaran sudah berakhir` / `Offer expired` | Diumumkan sebagai info, tidak memakai warna error |
| D4 | Menerima order, menuju jemput | Navigasi ke titik jemput | `accepted`, alamat lengkap (setelah accept), rute, ETA | Navigasi, telepon, chat, batalkan | Kosong: tidak berlaku. Memuat: rute menghitung. Gagal: `Rute gagal dimuat` / `Route unavailable`, tampilkan koordinat | `Menuju titik jemput` / `Heading to pickup` | ETA diumumkan saat berubah lebih dari 1 menit, tombol navigasi jelas |
| D5 | Tiba di titik jemput | Menandai kedatangan | Status `accepted` | Tekan `Saya sudah tiba` | Kosong: tidak berlaku. Memuat: tombol disabled sesaat. Gagal: `Gagal menandai tiba` / `Could not mark arrival` | `Saya sudah tiba` / `I have arrived` | Tombol utama besar, konfirmasi tiba diumumkan |
| D6 | Input PIN penumpang | Memverifikasi penumpang sebelum mulai | Token verifikasi, sisa percobaan | Masukkan PIN 6 digit | Kosong: kolom PIN kosong. Memuat: verifikasi berjalan. Gagal: `PIN salah` / `Wrong PIN`, tampilkan sisa percobaan | `Masukkan PIN penumpang` / `Enter passenger PIN` | Kolom PIN memakai keyboard numerik, setiap digit diumumkan, error dibacakan sebagai alert |
| D7 | Perjalanan | Navigasi ke tujuan | `on_trip`, rute, ETA, posisi | Navigasi, telepon, chat, SOS | Kosong: tidak berlaku. Memuat: peta. Gagal: `Koneksi terputus` / `Connection lost`, posisi terakhir ditampilkan | `Dalam perjalanan` / `On the trip` | Tombol SOS selalu terlihat dan minimal 48dp |
| D8 | Tiba di tujuan | Menandai akhir perjalanan | Status `on_trip` | Tekan `Selesai` | Kosong: tidak berlaku. Memuat: tombol disabled sesaat. Gagal: `Gagal menyelesaikan` / `Could not complete trip` | `Selesaikan perjalanan` / `Complete trip` | Konfirmasi penyelesaian diumumkan |
| D9 | Selesai dan rincian pendapatan | Menampilkan hasil bersih | `completed`, tarif, komisi, insentif, biaya asuransi, tip, `driver_net_payout_idr` | Lihat rincian, kembali ke D1 | Kosong: tidak berlaku. Memuat: skeleton rincian. Gagal: `Rincian gagal dimuat` / `Earnings failed to load` | `Perjalanan selesai` / `Trip completed` | Rincian dibacakan sebagai tabel, nominal konsisten, baris biaya asuransi hanya muncul bila nilainya lebih dari nol |
| D10 | Order berikutnya direservasi (chained) | Menyiapkan order lanjutan | Reservasi `CHAINED`, sisa waktu | Lihat, terima, atau lepaskan | Kosong: `Belum ada order lanjutan` / `No next order reserved`. Memuat: kartu skeleton. Gagal: `Reservasi gagal dimuat` / `Reservation failed to load` | `Order berikutnya` / `Next order` | Hitung mundur diumumkan tiap 30 detik, tombol lepas jelas |
| D11 | Peringatan batas jam | Mengingatkan sebelum driver tidak bisa menerima order | Sisa jam aktif, ambang batas | Lihat, tutup | Kosong: tidak berlaku. Memuat: tidak berlaku. Gagal: tidak berlaku | `Sisa 30 menit lagi` / `30 minutes left` | Diumumkan sebagai alert, tidak memblokir navigasi |
| D12 | SOS | Memanggil bantuan darurat | `POST /api/v1/couriers/sos/trigger`, status insiden, daftar helper | Kirim SOS, lihat helper, unggah bukti, lapor | Kosong: tidak ada insiden aktif. Memuat: mengirim. Gagal: `SOS gagal terkirim` / `SOS failed to send`, tampilkan nomor darurat alternatif | `SOS` / `SOS` | Tombol SOS butuh tekan tahan 3 detik agar tidak tidak sengaja, status insiden diumumkan terus |
| D13 | Koneksi hilang saat perjalanan | Menjaga data dan status | Status terakhir yang di-cache, antrean aksi lokal | Coba sambung ulang | Kosong: tidak berlaku. Memuat: indikator menyambung. Gagal: `Koneksi terputus` / `Connection lost` | `Menyambung ulang` / `Reconnecting` | Banner alert, aksi tulis ditahan sampai tersambung |
| D14 | Verifikasi kendaraan ditolak atau ditangguhkan | Menjelaskan kenapa tidak bisa menerima order | `RideVehicleClassification.verification_status`, alasan | Ajukan ulang, hubungi dukungan | Kosong: tidak berlaku. Memuat: status memuat. Gagal: `Status verifikasi gagal dimuat` / `Verification status failed to load` | `Kendaraan belum terverifikasi` / `Vehicle not verified` | Alasan dibacakan, tombol dukungan terjangkau |

## 5. Layar admin

| ID | Layar atau state | Tujuan | Data dari server | Aksi | Kosong / Memuat / Gagal | Teks ID + EN | Aksesibilitas |
|---|---|---|---|---|---|---|---|
| A1 | Tarif dan zona | Mengatur tarif per zona dan kelas, termasuk tarif jemput | `GET/PUT /api/v1/admin/ride/tariffs`, daftar zona | Ubah tarif, simpan versi baru | Kosong: `Belum ada tarif` / `No tariff yet`. Memuat: tabel skeleton. Gagal: `Tarif gagal dimuat` / `Tariff failed to load` | `Tarif dan zona` / `Tariffs and zones` | Tabel punya header semantik, form bisa dioperasikan keyboard |
| A2 | Feature flag dan kill switch ride | Mengaktifkan atau mematikan ride | Flag `ride_hailing`, status kill switch | Nyalakan, matikan, jadwalkan | Kosong: tidak berlaku. Memuat: toggle disabled. Gagal: `Flag gagal diubah` / `Could not change flag` | `Ride-hailing` / `Ride-hailing` | Perubahan flag butuh konfirmasi, status diumumkan |
| A3 | Verifikasi kendaraan | Menyetujui atau menolak kendaraan driver | `RideVehicleClassification`, `RideCatalogModel` | Setujui, tolak, tangguhkan, override kelas | Kosong: `Tidak ada pengajuan` / `No pending submissions`. Memuat: daftar skeleton. Gagal: `Antrean gagal dimuat` / `Queue failed to load` | `Verifikasi kendaraan` / `Vehicle verification` | Aksi per baris punya label yang menyebut nama driver |
| A4 | Safety dan insiden SOS | Memantau insiden | `SosIncident`, helper, status | Lihat, hubungi, tandai selesai | Kosong: `Tidak ada insiden aktif` / `No active incidents`. Memuat: peta skeleton. Gagal: `Insiden gagal dimuat` / `Incidents failed to load` | `Safety` / `Safety` | Peta punya daftar alternatif, alert insiden baru tidak hanya warna |
| A5 | Komisi, floor, dan insentif | Mengatur komisi, floor komisi, tarif jemput, dan insentif jemput secara dinamis | `/api/v1/admin/ride/*` (RH-021) | Ubah persentase dan nominal, simpan versi baru, lihat riwayat versi | Kosong: `Belum ada kebijakan tarif` / `No pricing policy yet`. Memuat: form skeleton. Gagal: `Kebijakan gagal disimpan` / `Could not save policy`, pertahankan nilai lama | `Komisi dan insentif` / `Commission and incentives` | Persentase ditampilkan dengan satuan jelas (mis. 8%, bukan 0.08), perubahan butuh konfirmasi dan masuk audit log |
| A6 | Biaya asuransi driver | Mengatur biaya asuransi per perjalanan yang dipotong dari pendapatan driver | `/api/v1/admin/ride/*` (RH-021) | Isi nominal asuransi per kelas atau zona, aktifkan atau nonaktifkan | Kosong: `Biaya asuransi belum diatur` / `Insurance fee not set`. Memuat: form skeleton. Gagal: `Biaya asuransi gagal disimpan` / `Could not save insurance fee` | `Biaya asuransi driver` / `Driver insurance fee` | Nominal dalam Rupiah penuh, nilai `0` berarti tidak dipotong dan ditulis eksplisit |

## 6. State lintas layar

| State | Perilaku | Bukti yang harus terlihat |
|---|---|---|
| Realtime terputus | Klien menyambung ulang dengan backoff, memakai cache status terakhir | Banner `Menyambung ulang` dan waktu data terakhir |
| Event duplikat atau tidak berurutan | `RealtimeEventVersionStore` menolak versi lama per `order_id` | Status tidak mundur |
| Aplikasi dibunuh sistem | Saat dibuka, klien membaca order aktif dari server dan membuka layar yang sesuai | C16 dan D7 |
| Feature flag mati | Semua entry ride disembunyikan, tidak ada panggilan API ride | Beranda tanpa kartu ride |
| Versi aplikasi di bawah minimum | Endpoint ride tidak muncul di respons lama, entry disembunyikan | RH-032 |

## 7. Skema event realtime

Transport: Socket.IO di gateway pada root path `/socket.io` (bukan di bawah `/api/v1`), memakai query Engine.IO `EIO=4` dan Bearer token. Kontrak handshake ada di `docs/ride-hailing/openapi.yaml` path `/socket.io/`.

Envelope yang dikirim server (sumber: `normalizeRealtimeEvent`, `push_service.go`):

```json
{
  "event_id": "c0ffee00-0000-4000-8000-000000000000",
  "event_version": "1788343200000000123",
  "event_type": "ride.offer",
  "created_at": "2026-12-07T10:00:00.123456789Z",
  "order_id": "ord_123",
  "user_id": "usr_456",
  "payload": {}
}
```

Aturan:

- `event_id` UUID, unik per pengiriman.
- `event_version` string numerik, naik monoton per `order_id`. Klien menolak versi yang lebih kecil atau sama dengan yang sudah diterima untuk `order_id` yang sama.
- `event_type` string, bukan enum tertutup. Klien mengabaikan tipe yang tidak dikenal.
- `created_at` RFC3339Nano.
- `order_id` dan `user_id` wajib. Payload tanpa keduanya ditolak (lihat `websocket_contract_test.go`).

| `event_type` | Pemicu | Penerima | Payload minimum |
|---|---|---|---|
| `ride.offer` | Tawaran baru untuk driver | driver | `offer_id`, `offer_seq`, `pickup_distance_m`, `fare_amount_idr`, `driver_net_payout_idr`, `reservation_expires_at` |
| `ride.offer.expired` | Reservasi habis | driver | `offer_id`, `release_reason` |
| `ride.offer.finalized` | Driver menerima | customer, driver | `offer_id`, `driver` (nama, plat, model) |
| `ride.driver.location` | Posisi driver berkala | customer | `lat`, `lng`, `heading`, `recorded_at` |
| `ride.reservation` | Order chained direservasi | driver | `order_id`, `expires_at`, `pickup_distance_m` |
| `order.updates` | Perubahan status order | customer, driver | `status` |
| `sos.incident` | Insiden SOS dibuat atau berubah | driver sekitar, admin | `incident_id`, `status`, `latitude`, `longitude` |

`ride.driver.location` adalah event bervolume tinggi dan tidak boleh dipakai untuk mengubah status order.

## 8. Komunikasi

- Chat dan panggilan memakai kebijakan masked (`CONTACT_ACCESS_POLICY`). Nomor asli tidak dikirim ke klien.
- Payload panggilan mengikuti `CallSessionPayload` di `backend/admin-service/src/services/orderCommunication.ts`.
- Laporan chat memakai `POST /api/v1/orders/{id}/chats/report`.

## 9. Aksesibilitas (ringkas)

- Target sentuh minimal 44dp, tombol utama 56dp.
- Kontras teks minimal 4.5:1, teks besar minimal 3:1.
- Setiap perubahan status penting diumumkan lewat live region sekali, bukan berulang.
- Hitung mundur diumumkan tiap 10 detik (tawaran) atau 30 detik (reservasi chained), tidak tiap detik.
- Animasi menghormati pengaturan reduce motion.
- Semua gambar dan ikon aksi punya `contentDescription` yang bermakna.
- Peta selalu punya alternatif teks (alamat dan jarak).
- Dialog menangkap fokus dan bisa ditutup dengan tombol kembali.

## 10. Daftar teks

Teks Indonesia adalah acuan. Teks Inggris hanya untuk rujukan terjemahan dan tidak wajib dirilis pada MVP.

| Kunci | ID | EN |
|---|---|---|
| pickup.title | Pilih titik jemput | Choose pickup point |
| destination.title | Mau ke mana? | Where to? |
| class.title | Pilih layanan | Choose a ride |
| confirm.cta | Pesan sekarang | Book now |
| search.title | Mencari driver | Finding a driver |
| driver.found | Driver menuju lokasi | Driver on the way |
| trip.active | Dalam perjalanan | On the trip |
| trip.done | Perjalanan selesai | Trip completed |
| rating.title | Bagaimana perjalananmu? | How was your trip? |
| tip.title | Beri tip untuk driver | Tip your driver |
| cancel.title | Batalkan perjalanan? | Cancel this trip? |
| no_driver | Belum ada driver di sekitar | No drivers nearby |
| payment.failed | Pembayaran gagal | Payment failed |
| offline | Tidak ada koneksi | No connection |
| share_trip | Bagikan perjalanan | Share trip |
| driver.online | Ambil order | Go online |
| offer.new | Order baru | New order |
| offer.expired | Tawaran sudah berakhir | Offer expired |
| driver.to_pickup | Menuju titik jemput | Heading to pickup |
| driver.arrived | Saya sudah tiba | I have arrived |
| driver.pin | Masukkan PIN penumpang | Enter passenger PIN |
| driver.complete | Selesaikan perjalanan | Complete trip |
| driver.next_order | Order berikutnya | Next order |
| sos | SOS | SOS |
| safety.center | Pusat keselamatan | Safety center |
| sos.customer | Kirim SOS | Send SOS |
| emergency.contacts | Kontak darurat | Emergency contacts |
| emergency.add | Tambah kontak darurat | Add emergency contact |
| emergency.whatsapp | Hubungi lewat WhatsApp | Contact via WhatsApp |
| emergency.empty | Belum ada kontak darurat | No emergency contacts |
| driver.insurance | Biaya asuransi | Insurance fee |
| vehicle.unverified | Kendaraan belum terverifikasi | Vehicle not verified |

## 11. Pemetaan layar ke endpoint

| Layar | Endpoint |
|---|---|
| C3 | `POST /api/v1/pricing/estimate` |
| C4, C5, C12, C13 | `POST /api/v1/orders`, `POST /api/v1/orders/status` |
| C6, C7, C8, C9 | `GET /api/v1/orders/detail`, realtime `order.updates` |
| C10 | `POST /api/v1/customer/orders/{id}/rating` |
| C11 | `GET/POST /api/v1/orders/{id}/tip` |
| C17 | `POST /api/v1/courier/trip-share` (admin-service) |
| C18 | `/api/v1/orders/{id}/chats`, `/conversation`, `/conversation/read`, `/chats/report` |
| C19 | `GET /api/v1/customer/orders/{orderId}/safety-center`, `POST /api/v1/customer/orders/{orderId}/sos`, `POST /api/v1/customer/orders/{orderId}/safety-incidents`, `POST /api/v1/customer/orders/{orderId}/safety-share` |
| C20 | `GET/POST /api/v1/customer/safety/emergency-contacts`, `DELETE /api/v1/customer/safety/emergency-contacts/{id}` |
| D2, D4 | `POST /api/v1/couriers/orders/accept` |
| D5, D6, D7, D8 | `POST /api/v1/orders/status`, `POST /api/v1/orders/{id}/proof/token`, `POST /api/v1/orders/{id}/proof/verify`, `POST /api/v1/orders/handoff/tokens` |
| D9 | `GET /api/v1/couriers/me/earnings`, `GET /api/v1/courier/earnings-ledger` |
| D12 | `POST /api/v1/couriers/sos/trigger|accept|arrive|report|tamper` |
| D14 | endpoint verifikasi kendaraan ride (RH-021) |
| A1 sampai A6 | `/api/v1/admin/ride/*` |

## 12. Status keputusan

| # | Pertanyaan | Keputusan | Status |
|---|---|---|---|
| 2.19 | Sumber desain UX ride-hailing | Dokumen ini menjadi acuan, dengan alur mengikuti pola standar global Gojek/Grab | CONFIRMED 2026-12-07 |
| 2.20 | Cakupan platform | Android customer, Android driver, admin dashboard. iOS di luar lingkup | UNVERIFIED |
| 2.21 | Versi minimum dan rilis bertahap | Ditetapkan setelah RH-032, mulai dari internal testing | UNVERIFIED |
| 2.22 | Tujuan perjalanan sebelum accept | Tampilkan jarak dan area saja, alamat lengkap setelah accept | UNVERIFIED |
| 2.23 | Sumber tautan WhatsApp kontak darurat | Klien membentuk `https://wa.me/<nomor>` dari nomor yang baru diisi dan disimpan lokal terenkripsi; server hanya menyimpan ciphertext dan `contact_hint` samaran | UNVERIFIED |

## 13. Keputusan pemilik 2026-12-07

1. Alur ride mengikuti standar global Gojek/Grab. Urutan layar customer C1 sampai C11 adalah urutan alur tersebut.
2. Komisi, floor komisi, tarif jemput, dan insentif jemput bersifat dinamis dan diubah lewat admin (A5). Nilai awal dari PAKET 03 tetap `UNVERIFIED` sampai pemilik menetapkan angka.
3. Biaya asuransi driver bersifat dinamis dan diinput lewat admin (A6), bukan placeholder `0`. Baris biaya asuransi muncul di rincian pendapatan driver (D9) hanya bila nilainya lebih dari nol.
4. SOS tersedia untuk customer (C19) dan driver (D12). Customer dapat menyimpan kontak darurat (C20) yang dihubungi lewat WhatsApp saat SOS.
5. Kontrak repo memakai direct push ke `staging`, sehingga baris 11 dokumen paket yang menyebut "satu branch, satu PR" tidak diikuti. Isi commit tetap harus jelas dan sesuai TASK-ID.

Pertanyaan yang masih terbuka untuk pemilik: angka awal komisi, floor, tarif jemput, insentif, dan biaya asuransi (2.20 sampai 2.23 di atas).
