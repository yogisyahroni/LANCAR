# Playbook CS ride-hailing

Dokumen ini dipakai tim CS dan operasi untuk menangani tiket ride-hailing
(`orders.service_category = 'ride_hailing'`). Isinya hanya jalur yang benar-benar
ada di sistem per 2026-12-13. Bila sebuah permintaan penumpang tidak punya jalur di
sini, jawabannya eskalasi, bukan janji lisan.

## 1. Batas dokumen

- Berlaku untuk ride-hailing saja. Tiket food delivery dan paket memakai alur
  dispute item yang berbeda (refund per item menu).
- Dokumen ini tidak memberi kewenangan baru. Kewenangan tetap ditentukan role di
  admin-service.
- Ride-hailing berjalan di belakang feature flag. Bila flag mati, keluhan
  "tidak bisa pesan" bukan bug, cek flag dulu di dashboard admin.

## 2. Peran dan kewenangan

| Tindakan | Endpoint | Role minimum | TOTP |
|---|---|---|---|
| Lihat antrean insiden safety | `GET /admin/safety/incidents` | `cs_agent` | tidak |
| Lihat detail insiden safety | `GET /admin/safety/incidents/:id` | `cs_agent` | tidak |
| Ubah state insiden safety | `PATCH /admin/safety/incidents/:id` | `ops_admin` | ya |
| Aksi pada order terkait insiden | `POST /admin/safety/incidents/:id/order-action` | `ops_admin` | ya |
| Ubah status dispute | `PATCH /admin/disputes/:id/status` | `cs_agent` | tidak |
| Selesaikan dispute dengan refund item | `PATCH /admin/disputes/:id/resolve` | `ops_admin` | ya |
| Kompensasi wallet | `POST /admin/finance/customer-fee-credits` | `finance_admin` / `ops_admin` | ya |
| Set anggaran promo | `PUT /api/v1/admin/ride/promo-budget` | `super_admin` / `ops_admin` / `finance_admin` | tidak |

`cs_agent` tidak boleh memakai endpoint yang butuh TOTP. Bila situasi menuntut,
eskalasi ke `ops_admin` yang sedang bertugas, jangan meminjam sesi orang lain.

## 3. Prinsip yang tidak boleh dilanggar

1. Jangan menjanjikan refund, voucher, atau potongan harga sebelum ada keputusan
   tercatat. Tidak ada refund tarif ride otomatis untuk order yang sudah selesai.
2. Jangan meminta PIN, OTP, nomor kartu, atau foto KTP penumpang. CS tidak pernah
   butuh itu.
3. Jangan mengubah `orders.total_price_idr` atau angka apa pun di database. Tarif
   dihitung server dan tersimpan sebagai snapshot saat order dibuat.
4. Jangan memindahkan uang di luar sistem (transfer pribadi, e-wallet pribadi).
5. Jangan menutup tiket safety sebagai "selesai" hanya karena penumpang berhenti
   membalas.

## 4. Makro balasan

Ganti bagian dalam kurung siku sebelum mengirim. Nada tenang, tanpa menyalahkan.

### 4.1 Konfirmasi tiket diterima

> Halo [nama], terima kasih sudah melapor. Tiket [nomor tiket] sudah kami terima
> dan sedang kami periksa untuk perjalanan [nomor order]. Kami akan menghubungi
> Anda lewat kanal ini paling lambat [jam] hari ini.

### 4.2 Minta bukti tambahan

> Halo [nama], untuk memeriksa laporan Anda kami butuh [foto barang / tangkapan
> layar rincian tarif / foto lokasi]. Anda bisa mengirim lewat lampiran di tiket
> ini. Setelah bukti masuk, kami lanjutkan pemeriksaan.

### 4.3 Sedang diinvestigasi

> Halo [nama], laporan Anda sedang diperiksa tim operasi. Kami sudah mencatat
> [ringkasan masalah] pada perjalanan [nomor order]. Update berikutnya kami kirim
> paling lambat [jam].

### 4.4 Sengketa tarif, penjelasan awal

> Halo [nama], tarif perjalanan Anda dihitung sistem saat pemesanan dan tidak
> berubah setelah pengemudi menerima order. Rincian yang kami lihat: tarif dasar
> [nominal], jarak [km], total [nominal]. Bila ada selisih dengan yang Anda lihat,
> mohon kirim tangkapan layar rincian tarif di aplikasi Anda agar kami bandingkan.

### 4.5 Barang tertinggal, bukti belum lengkap

> Halo [nama], kami sudah menghubungi pengemudi [nama pengemudi] untuk perjalanan
> [nomor order]. Untuk melanjutkan klaim barang tertinggal, mohon kirim foto
> barang atau bukti pembelian, dan sebutkan ciri barang serta posisi terakhir di
> kendaraan.

### 4.6 Hasil investigasi tanpa kompensasi

> Halo [nama], setelah memeriksa [bukti / rekaman perjalanan / catatan
> pengemudi], kami belum menemukan dasar untuk kompensasi pada perjalanan ini.
> Yang bisa kami bantu: [tindakan yang benar-benar tersedia, misalnya catatan
> untuk pengemudi atau pengawasan rute]. Bila Anda punya bukti tambahan, tiket
> ini masih bisa dibuka kembali.

### 4.7 Insiden keselamatan

> Halo [nama], kami mencatat laporan keselamatan Anda dan sudah meneruskannya ke
> tim safety. Tim kami akan menghubungi Anda. Bila Anda masih dalam bahaya,
> hubungi 112 atau aparat terdekat lebih dulu.

## 5. Panduan barang tertinggal

Barang tertinggal bukan insiden keselamatan, kecuali ada ancaman atau kekerasan.
Alurnya:

1. Pastikan order benar ride-hailing dan sudah `completed` atau `cancelled`.
2. Buka tiket dispute pelanggan. Kategori harus memuat kata "hilang" atau "lost"
   (contoh: `barang_hilang`).
3. Kategori itu mewajibkan `evidence_urls` berisi minimal satu tautan bukti. Tanpa
   bukti, `POST /api/v1/customer/disputes` ditolak sistem. Pandu penumpang
   mengunggah foto barang atau bukti pembelian lebih dulu.
4. Set status tiket ke `investigating` lewat `PATCH /admin/disputes/:id/status`
   dengan `{ "status": "investigating" }`. Ini kewenangan `cs_agent` dan tidak
   memicu efek finansial.
5. Hubungi pengemudi lewat kanal operasi. Jangan membagikan nomor penumpang ke
   pengemudi atau sebaliknya.
6. Bila pengemudi mengembalikan barang, catat hasilnya di `resolution_note` dan
   tutup tiket dengan `{ "status": "resolved" }`. Jangan memakai field `resolution`
   atau `refund_items` untuk kasus ini.
7. Bila barang tidak ditemukan dan penumpang menuntut ganti rugi, jangan
   menyelesaikan sendiri. Naikkan ke `ops_admin` dengan ringkasan bukti.

Larangan khusus:

- Jangan memakai `PATCH /admin/disputes/:id/resolve`. Endpoint itu memicu refund
  per item menu dan chargeback ke settlement merchant. Ride tidak punya merchant
  dan tidak punya item menu, sehingga efeknya bukan kompensasi yang diinginkan.
- Jangan memberi kompensasi lewat `customer-fee-credits` sebagai pengganti barang
  hilang. Endpoint itu hanya menerima fee pembatalan yang sudah diproses dan
  sudah direfund.

## 6. Panduan sengketa tarif

Fakta yang harus dipahami CS:

1. Tarif dihitung server saat order dibuat. Klien tidak mengirim nominal final.
   Snapshot tarif tersimpan di order dan di jurnal, bukan di aplikasi penumpang.
2. Untuk order ride yang sudah selesai, tidak ada jalur refund tarif otomatis.
   Refund per item hanya untuk food. Refund service menilai pembatalan, bukan
   sengketa tarif.
3. Satu-satunya jalur kompensasi finansial yang ada adalah
   `POST /admin/finance/customer-fee-credits`. Batasnya: hanya untuk
   `cancellation_fee_idr` yang sudah diproses dan sudah direfund, role
   `finance_admin` atau `ops_admin`, wajib TOTP dan idempotency key. Nominalnya
   tidak mengubah `orders.total_price_idr`.
4. Bila penumpang mempermasalahkan tarif perjalanan yang sudah selesai dan bukan
   fee pembatalan, belum ada jalur kompensasi di sistem. Ini celah yang diketahui,
   bukan sesuatu yang bisa diakali CS.

Langkah penanganan:

1. Minta tangkapan layar rincian tarif dari aplikasi penumpang dan catat nominal
   yang dilihatnya.
2. Bandingkan dengan snapshot order: tarif dasar, jarak, durasi, biaya tambahan,
   promo, total. Bila angkanya sama, jelaskan komponennya memakai makro 4.4.
3. Bila ada selisih nyata, buka tiket investigasi dan eskalasi ke `ops_admin`
   dengan data: nomor order, dua nominal, tangkapan layar, waktu.
4. Bila penumpang menuntut pengembalian dana, `ops_admin` memutuskan. CS tidak
   menjanjikan nominal.

Hal yang tidak boleh dilakukan:

- Menyebut "sistem salah hitung" sebelum ada perbandingan angka.
- Menjanjikan refund penuh dengan alasan apa pun.
- Memberi potongan lewat jalur di luar aplikasi.

## 7. Eskalasi ke insiden safety

Naikkan ke insiden safety bila ada: kekerasan, pelecehan, ancaman, kecelakaan,
pengemudi mengunci pintu atau membawa penumpang ke rute yang tidak wajar, atau
penumpang merasa tidak aman.

1. Penumpang bisa membuat tautan berbagi perjalanan lewat
   `POST /api/v1/customer/orders/:orderId/safety-share` (idempotency key
   `customer.safety_share.create`). Tautan berlaku 6 jam dan bisa dicabut lewat
   `DELETE /api/v1/customer/safety-share/:tokenId`.
2. CS membuka `GET /admin/safety/incidents` dan memeriksa insiden dengan
   `category = 'EMERGENCY_SOS'`.
3. SLA dari `safetyIncidentPolicy`: CRITICAL 1 menit, HIGH 5 menit, MEDIUM 30
   menit, LOW 240 menit. Insiden yang lewat SLA adalah temuan operasional, bukan
   tiket biasa.
4. CS tidak mengubah state insiden. Perubahan state
   (`ACKNOWLEDGED|ESCALATED|RESOLVED|REOPENED|DISMISSED`) dilakukan `ops_admin`
   dengan TOTP. Bila perlu menahan atau membatalkan order terkait, `ops_admin`
   memakai `POST /admin/safety/incidents/:id/order-action` dengan action
   `PAUSE|HOLD|REASSIGN|RELEASE` dan `reason` minimal 10 karakter.
5. Bila penumpang masih dalam bahaya, arahkan ke 112 atau aparat terdekat lebih
   dulu, baru lanjutkan pencatatan.

## 8. Hal yang sering ditanyakan

| Pertanyaan penumpang | Jawaban yang benar |
|---|---|
| "Kenapa tarif naik setelah saya pesan?" | Tarif dikunci saat order dibuat. Minta tangkapan layar, bandingkan snapshot, eskalasi bila beda. |
| "Saya mau refund karena salah rute" | Tidak ada refund tarif ride otomatis. Catat, eskalasi ke `ops_admin`. |
| "Driver minta tambahan tunai" | Catat nomor order dan waktu. Ini pelanggaran; teruskan ke operasi untuk tindakan pengemudi, bukan bayar di luar aplikasi. |
| "Barang saya ketinggalan" | Ikuti bagian 5, mulai dari tiket dispute dengan bukti. |
| "Driver tidak datang, tapi saya kena biaya" | Cek status order dan `cancellation_fee_idr`. Bila fee sudah diproses dan direfund, kompensasi hanya lewat `customer-fee-credits` oleh `ops_admin`. |

## 9. Pencatatan

Setiap tiket yang ditutup harus punya `resolution_note` yang menyebut: apa yang
diperiksa, bukti apa yang dipakai, dan keputusan siapa. Tanpa itu, tiket akan
dibuka kembali oleh shift berikutnya.

## 10. Batas yang diketahui

- Belum ada jalur refund tarif ride untuk perjalanan selesai. Keputusan produk dan
  legal masih terbuka (`UNVERIFIED`).
- Biaya pembatalan, tidak hadir, dan tunggu sudah diputuskan 0 rupiah dalam jendela
  gratis 2 menit; penalti hanya memicu review, bukan penagihan. Tarif resmi dan
  tarif acuan zona masih `UNVERIFIED` sampai teks Perpres 27/2026 dan Kepmenhub
  diperoleh.
- Panduan ini tidak mengatur food delivery dan paket.
