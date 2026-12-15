# RH-018 — Memo keputusan: privasi, aksesibilitas, kepatuhan

Status: **memo keputusan**, bukan kode. Tidak ada perubahan produk di berkas ini sampai legal dan
pemilik produk menyetujui butir yang relevan.

Aturan penulisan memo ini: setiap fakta yang bisa saya periksa di repo, saya periksa dan sebut
lokasinya. Setiap fakta hukum yang **tidak bisa** saya verifikasi (tidak ada akses web, tidak ada
penasihat hukum) ditandai **UNVERIFIED** — bukan dikarang, bukan diasumsikan.

---

## 1. Rekaman audio perjalanan opsional

**Usulan:** rekaman audio perjalanan sebagai bukti sengketa, mati secara default, dinyalakan
penumpang per perjalanan.

**Rekomendasi: JANGAN dibangun pada beta.** Tiga alasan yang bisa saya pertanggungjawabkan:

1. **Saat ini tidak ada infrastrukturnya.** Tidak ada tabel, kolom, maupun bucket untuk rekaman
   audio perjalanan di repo; yang ada hanya `safety_evidence` untuk foto/berkas insiden.
   Membangunnya berarti jalur penyimpanan baru, bukan menumpang yang sudah ada.
2. **Kewajiban consent dua pihak tidak bisa saya pastikan.** Recording di Indonesia tunduk pada
   UU PDP dan aturan perekaman; apakah consent harus dari kedua pihak, bagaimana bentuknya, dan
   berapa lama boleh disimpan — **UNVERIFIED**. Tanpa itu, fitur ini berisiko melanggar, bukan
   melindungi.
3. **Alternatif yang lebih murah sudah ada.** Toolit keselamatan ride (SOS, kontak darurat, share
   trip) dan chat in-app sudah mencatat kejadian. Untuk sengketa, chat in-app memberi bukti tertulis
   tanpa merekam suara orang yang tidak menyetujuinya.

**Risiko bila tetap dibangun:** penyimpanan data pribadi paling sensitif (suara) tanpa dasar retensi
yang pasti; beban biaya penyimpanan; kewajiban penghapusan atas permintaan.

**Penanggung jawab:** Pemilik produk (keputusan fitur) + Legal (dasar consent, retensi). Tim
engineering tidak memulai sampai keduanya memberi arah.

---

## 2. Preferensi gender driver

**Fakta dari repo:** gender **customer** ada; gender **driver** tidak ditemukan pada profil kurir.
Tidak ada UI preferensi gender di aplikasi customer maupun driver.

**Rekomendasi: JANGAN dibangun sebelum ada penilaian legal tertulis.**

**Risiko utama:** menyaring driver berdasarkan gender menyentuh dua hal sekaligus — data sensitif
dan potensi diskriminasi kerja. Menyediakannya hanya untuk satu arah (mis. penumpang perempuan
memilih driver perempuan) menciptakan kewajiban timbal balik dan pembatasan penghidupan bagi driver
yang tidak terpilih. Apakah model itu sah di Indonesia (dan dalam kerangka hubungan mitra, bukan
hubungan kerja) — **UNVERIFIED**.

**Risiko teknis:** bila dibangun, ia menuntut data gender driver yang saat ini tidak ada, aturan
siapa boleh menyaring siapa, serta penanganan ketika preferensi tidak bisa dipenuhi (driver
perempuan tidak tersedia di area itu) — dan penolakan itu harus dibedakan dari "tidak ada driver",
karena artinya berbeda bagi penumpang.

**Penanggung jawab:** Legal (diskriminasi, data sensitif) + Pemilik produk. Engineering tidak
memulai desain sebelum ada memo hukum.

---

## 3. Aksesibilitas layar ride baru

**Fakta dari repo:** standar aksesibilitas repo ada (`PARITY-2026-011`), dan beberapa layar ride
sudah memakai penanda aksesibilitas — mis. `Modifier.criticalAction(...)` pada tombol aksi kritis di
aplikasi customer, `contentDescription` pada ikon aksi. Audit menyeluruh terhadap **seluruh** layar
ride baru belum dilakukan.

**Rekomendasi: jalankan audit, jangan menunggu.** Ini satu-satunya butir di memo ini yang bisa
dikerjakan tanpa keputusan legal, dan butir ini punya kriteria penerimaan eksplisit di task
(`Layar ride baru lolos audit aksesibilitas yang sama dengan standar repo`).

**Risiko bila dilewati:** tombol tanpa label terbaca, kontras rendah pada tema gelap, target sentuh
di bawah 48 dp — semuanya menghalangi penumpang yang paling membutuhkan layanan ini.

**Penanggung jawab:** Tim engineering (pekerjaan lokal). Karena audit ini pekerjaan nyata dan bisa
dilakukan sekarang, saya mencatatnya sebagai **sisa pekerjaan lokal RH-018**, bukan sebagai
penunggu keputusan.

---

## 4. Fitur kendaraan (kursi anak, akses kursi roda)

**Fakta dari repo:** tidak ditemukan di repo — tidak ada tipe kendaraan, atribut, maupun filter
untuk kursi anak atau akses kursi roda.

**Rekomendasi: putuskan untuk beta, jangan diamkan.** Dua pilihan yang sama-sama jujur:

- **Masuk beta:** butuh tipe kendaraan baru, verifikasi driver (apakah benar punya kursi anak/wheelchair),
  dan alur pemesanan terpisah. Bukan pekerjaan kecil, dan menuntut komitmen operasional.
- **Tidak masuk beta:** harus dinyatakan di materi pemasaran bahwa fitur ini belum tersedia, supaya
  penumpang tidak memesan dengan asumsi yang salah. Diam-diam tidak menyediakannya lebih buruk
  daripada menyatakan belum ada.

**Risiko bila setengah-setengah:** tipe kendaraan tanpa verifikasi berarti penumpang yang
membutuhkan kursi roda bisa mendapat kendaraan biasa — kegagalan yang baru ketahuan di jalan.

**Penanggung jawab:** Pemilik produk (keputusan lingkup beta) + Operasional (kemampuan verifikasi).

---

## Ringkasan status

| Butir | Rekomendasi | Bisa dikerjakan sekarang? | Penanggung jawab |
|---|---|---|---|
| 1. Rekaman audio | Jangan pada beta | Tidak — menunggu Legal | Pemilik produk + Legal |
| 2. Preferensi gender | Jangan sebelum memo legal | Tidak — menunggu Legal | Legal + Pemilik produk |
| 3. Aksesibilitas layar ride | Jalankan audit | **Ya — pekerjaan lokal** | Engineering |
| 4. Fitur kendaraan | Putuskan masuk/tidak untuk beta | Tidak — keputusan lingkup | Pemilik produk + Operasional |

## UNVERIFIED (tidak bisa dicek tanpa akses web/penasihat hukum)

1. Dasar dan bentuk consent perekaman audio dua pihak di Indonesia.
2. Batas retensi rekaman audio yang sah.
3. Keabsahan penyaringan driver berdasarkan gender dalam kerangka hubungan mitra.
4. Apakah fitur kendaraan khusus termasuk kewajiban layanan pada tahap beta.

## Konsekuensi yang perlu dicatat

Aturan “driver terluka tidak ditanggung” (keputusan pemilik 2026-12-15, lihat
`backend/order-service/internal/domain/incident_liability.go`) **tidak boleh ditampilkan ke driver**
sebelum L8 (jaminan sosial driver) selesai. Memo ini tidak mengubah aturan itu; ia hanya menegaskan
bahwa urutan itu tetap berlaku.
