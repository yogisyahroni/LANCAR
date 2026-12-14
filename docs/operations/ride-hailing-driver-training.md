# Pelatihan driver ride-hailing

Materi ini adalah konten pelatihan wajib sebelum driver mengambil order
`ride_hailing`. Penyelesaian dicatat lewat mekanisme pelatihan yang sudah ada,
bukan lewat layar baru.

## 1. Cara pencatatan

- Kunci pelatihan: `on_demand_safety_v1`.
- Judul bawaan: `On-Demand Safety and Service Standard`.
- Driver menekan tombol **Selesaikan Training Operasional** di tab Profil
  aplikasi kurir. Aplikasi memanggil `POST /api/v1/courier/training/complete`
  dengan `training_key` default di atas.
- Server menulis baris `courier_training_completions` (upsert per
  `courier_profile_id` + `training_key`) dan mengisi `completed_at`. Menekan
  ulang memperbarui waktu, bukan membuat baris ganda.
- Tidak ada layar kuis atau progres di aplikasi. Materi ini yang dibaca driver,
  lalu tombol di atas menandai selesai. Materi wajib diberikan pada onboarding
  dan saat pembaruan versi.

## 2. Keselamatan penumpang

1. Konfirmasi identitas penumpang dengan PIN boarding 4 digit. Penumpang
   menyebutkan PIN, driver memasukkannya. Jangan memulai perjalanan tanpa PIN
   yang benar, dan jangan menebak berulang: server membatasi 5 percobaan lalu
   mengunci 15 menit.
2. Ikuti rute yang ditampilkan. Perubahan rute tanpa alasan jelas (kemacetan,
   permintaan penumpang) tercatat sebagai penyimpangan dan bisa memicu
   pemeriksaan operasi.
3. Berhenti di lokasi yang aman. Jangan berhenti di bahu jalan tol atau tikungan
   tanpa penerangan untuk menjemput atau menurunkan penumpang.
4. Jangan mengunci pintu penumpang, jangan meminta penumpang pindah ke kendaraan
   lain, dan jangan membawa lebih dari satu penumpang pada satu order.
5. Bila penumpang meminta berhenti lebih awal, selesaikan order di aplikasi dan
   catat lokasinya. Jangan menyelesaikan order sebelum penumpang turun.

## 3. Tombol SOS

- Driver menerima notifikasi **PANGGILAN DARURAT (SOS)** saat penumpang menekan
  SOS atau saat sistem mendeteksi kondisi darurat. Notifikasi berisi order dan
  instruksi dari tim safety.
- Saat SOS aktif, jangan menutup aplikasi dan jangan mematikan GPS. Tim safety
  dan operasi memantau lokasi dan menghubungi driver.
- Bila aman, hubungi tim operasi lewat kanal resmi dan ikuti instruksi. Bila
  penumpang atau driver dalam bahaya langsung, hubungi 112 atau aparat terdekat
  lebih dulu.
- Jangan mengakhiri perjalanan paksa, jangan menurunkan penumpang di lokasi
  berbahaya, dan jangan mematikan perangkat saat SOS aktif.

## 4. Etika dan layanan

1. Salam singkat, konfirmasi tujuan, dan tanyakan preferensi (suhu, musik, rute)
   sebelum berangkat.
2. Jangan meminta nomor telepon pribadi penumpang. Semua komunikasi lewat
   panggilan tersamarkan dan chat di aplikasi.
3. Jangan menawarkan transaksi di luar aplikasi (tarif tunai, order langsung).
   Tarif dihitung server dan transaksi di luar aplikasi tidak dilindungi.
4. Jangan membahas data pribadi penumpang di luar keperluan order.
5. Barang tertinggal: laporkan ke operasi, jangan membuka atau menyimpan barang.
   Pengembalian diatur operasi, bukan kesepakatan pribadi dengan penumpang.

## 5. Integritas operasional

- Jangan memalsukan lokasi. Aplikasi mengirim sinyal GPS dan sistem menandai
  perangkat yang terindikasi manipulasi lokasi. Sanksi bisa berupa suspend
  sementara sampai review manual.
- Jangan menggunakan order fiktif untuk mengejar insentif. Insentif yang
  terindikasi tidak wajar ditahan untuk review, tidak langsung masuk saldo.
- Jangan menerima order saat tidak mampu menyelesaikan perjalanan (lelah,
  kendaraan bermasalah, kuota jam kerja habis). Sistem juga memblokir driver
  yang melewati batas jam.
- Jangan membagikan akun ke orang lain. Akun terikat perangkat dan verifikasi
  identitas.

## 6. Pembatalan dan penalti

- Batal hanya bila memang perlu, lewat aplikasi, dengan alasan yang benar.
- Penalti pembatalan tidak menonaktifkan akun secara otomatis. Setiap penalti
  melewati review sebelum ada tindakan akun.
- Bila penumpang tidak hadir setelah waktu tunggu, selesaikan lewat alur
  no-show di aplikasi, jangan membatalkan sepihak tanpa catatan.

## 7. Hal yang harus dilaporkan ke operasi

- Kecelakaan, kekerasan, ancaman, atau pelecehan (langsung ke safety).
- Penumpang membawa barang berbahaya atau meminta tindakan melanggar hukum.
- Perangkat hilang, aplikasi tidak bisa menerima order, atau GPS tidak akurat.
- Penumpang meminta transaksi di luar aplikasi atau menawar tarif.

## 8. Materi pendukung

- Playbook CS: `docs/operations/ride-hailing-cs-playbook.md`.
- Runbook operasi dan alert: `docs/runbooks/ride-hailing.md`.
- Kebijakan PIN: `android-app/app/src/main/java/com/tembus/courier/domain/RideBoardingPinPolicy.kt`.

## 9. Status peninjauan

Materi ini ditinjau atas delegasi pemilik 2026-12-14, klaim operasionalnya
diverifikasi ke kode (SLA safety, TTL safety share 6 jam, PIN 5 percobaan, biaya
batal 0) dan dinyatakan layak sebagai materi onboarding. Tarif resmi tetap
`UNVERIFIED` dan tidak diajarkan sebagai angka pasti; driver diarahkan membaca
tarif di aplikasi.
