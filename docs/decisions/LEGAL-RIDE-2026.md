# LEGAL-RIDE-2026 — Verifikasi teks hukum untuk vertikal ride-hailing

**Tanggal cek:** 2026-12-12
**Dokumen sumber:** Peraturan Presiden Nomor 27 Tahun 2026 tentang Pelindungan
Ekosistem Transportasi Berbasis Platform Digital
**URL:** https://regulation-db.justisio.com/peraturan-presiden/pemerintah-pusat/2026/27/PERPRES-27-2026.pdf
**Cara verifikasi:** PDF diunduh langsung (1.835.314 byte, 16 halaman, magic bytes
`25 50 44 46`), lalu teksnya diekstrak dengan `pypdf` dari runtime Python
terpasang. Kutipan di bawah adalah hasil ekstraksi apa adanya, termasuk kesalahan
OCR sumber (mis. "Pengernudi", "Bia ya"); kesalahan itu sengaja tidak diperbaiki
agar kutipan tetap dapat dicocokkan ke dokumen aslinya.

**Yang TIDAK dapat diverifikasi sesi ini.** Pencarian web gagal dengan
`HTTP 402 Insufficient Balance` pada endpoint pencarian, sehingga aturan turunan
berikut belum dapat dicek keberadaannya dan seluruhnya berstatus `UNVERIFIED`:
Permen Komdigi tentang tarif pengantaran barang dan makanan, aturan tarif baru
Kemenhub/Kepmenhub yang memuat batas 8%, dan Permen Kementerian UMKM tentang
perjanjian kemitraan. Ketiadaan bukti terbit **bukan** bukti belum terbit.

---

## 1. Pasal 11 — dasar pengenaan biaya layanan aplikasi

> Pasal 11
> (1) Perusahaan Aplikasi wajib menerapkan prinsip keadilan, transparansi, dan
> kepatuhan dalam penetapan Biaya Jasa Layanan Transportasi dan Biaya Layanan
> Aplikasi Platform Digital.
> (2) Biaya Jasa Layanan Transportasi sebagaimana dimaksud pada ayat (1) harus
> disampaikan secara jelas kepada Pengemudi dan konsumen.
> (3) Penetapan Biaya Jasa Layanan Transportasi orang dilakukan sesuai dengan
> pedoman dan tata cara perhitungan yang ditetapkan oleh menteri yang
> menyelenggarakan urusan pemerintahan di bidang transportasi.
> (4) Penetapan Biaya Jasa Layanan Transportasi pengantaran barang dan makanan
> dilakukan sesuai dengan pedoman yang ditetapkan oleh menteri yang
> menyelenggarakan urusan pemerintahan di bidang komunikasi dan informasi.

**Membuktikan:** tarif transportasi orang dan tarif pengantaran barang/makanan
diatur menteri yang berbeda (Kemenhub vs. Komdigi), dan keduanya menunggu pedoman
turunan.

## 2. Pasal 12 — batas 8%

> Pasal 12
> Biaya Layanan Aplikasi Platform Digital sebagaimana dimaksud dalam Pasal 11
> ayat (1) dikenakan oleh Perusahaan Aplikasi paling banyak sebesar 8% (delapan
> persen) dari Biaya Jasa Layanan Transportasi untuk layanan transportasi orang
> dan/atau pengantaran barang dan makanan.

**Membuktikan dua hal yang sebelumnya diasumsikan:**

1. Batas 8% berlaku untuk **transportasi orang DAN pengantaran barang dan
   makanan**. Pertanyaan laporan akhir "apakah batas 8% menyentuh vertikal paket
   dan makanan" kini terjawab dari teks: **ya, tersentuh**. Ini bertentangan
   dengan asumsi lazim bahwa aturan tarif hanya menyangkut ojek penumpang.
2. Penyebutnya adalah **Biaya Jasa Layanan Transportasi**, bukan tarif dasar saja
   (lihat §3).

## 3. Pasal 1 angka 7 — definisi penyebut 8%

> 7. Biaya Jasa Layanan Transportasi adalah seluruh nilai pembayaran yang
> dikenakan kepada konsumen atas layanan transportasi orang dan/atau pengantaran
> barang dan makanan melalui aplikasi Transportasi Berbasis Platform Digital,
> yang terdiri atas biaya jasa penggunaan transportasi dan biaya layanan aplikasi
> platform digital.

**Membuktikan bahwa penyebut 8% MEMUAT biaya layanan aplikasi itu sendiri.**
Ini bukan detail administratif, melainkan mengubah aritmetikanya:

- Jika `S` = biaya jasa penggunaan transportasi dan `F` = 8% × (S + F), maka
  `F/S = 8/92 = 8,6957%`. Artinya plafon "8%" setara **8,6957% dari tarif
  dasar**, bukan 8% dari tarif dasar.
- Implementasi yang menghitung `F = 8% × S` menghasilkan `F/(S+F) = 7,41%`,
  yaitu hanya memakai 92,6% dari ruang yang diizinkan — konservatif, jadi tidak
  melanggar, tetapi menyisakan pendapatan yang sah di atas meja.
- Implementasi yang menghitung `F = 8% × S` **lalu mengklaimnya sebagai "8%"**
  akan salah label terhadap konsumen, karena Pasal 11 ayat (2) mewajibkan biaya
  disampaikan jelas.

Interpretasi ini berstatus **UNVERIFIED** sampai pedoman Kemenhub/Komdigi terbit,
karena menteri diberi kewenangan menetapkan tata cara perhitungan (Pasal 11
ayat 3-4).

## 4. Pasal 13 — pemisahan pencatatan

> Pasal 13
> (1) Perusahaan Aplikasi yang menyelenggarakan lebih dari 1 (satu) jenis layanan
> dalam 1 (satu) aplikasi Transportasi Berbasis Platform Digital wajib melakukan
> pemisahan pencatatan layanan transportasi orang serta layanan pengantaran
> barang dan makanan.
> (2) Pemisahan sebagaimana dimaksud pada ayat (1) bertujuan agar kebijakan yang
> berlaku terhadap layanan transportasi tidak menimbulkan dampak yang tidak
> proporsional terhadap layanan lain yang memiliki karakteristik berbeda.
> (3) Perusahaan Aplikasi wajib menyampaikan hasil pemisahan pencatatan
> sebagaimana dimaksud pada ayat (1) kepada kementerian/lembaga sesuai dengan
> kewenangannya dalam rangka pembinaan dan pengawasan.

**Membuktikan:** LANCAR menyelenggarakan lebih dari satu jenis layanan dalam satu
aplikasi, sehingga kewajiban Pasal 13(1) berlaku, dan Pasal 13(3) menuntut hasil
pemisahan diserahkan ke kementerian — bukan sekadar dipisahkan secara internal.
Konsekuensinya laporan ekspor harus dapat diserahkan, bukan hanya query internal.

### 4.1 L4 — pemisahan pencatatan: apa yang dibangun

**Dibangun sesi ini:**

| Bagian | Lokasi | Isi |
|---|---|---|
| Aturan | `internal/domain/ride_ledger_separation.go` | `ClassifyRideLedgerService`, `ClassifyRideLedgerJournal`, `RideLedgerSeparationReport` |
| Agregasi | `internal/repository/postgres_ride_ledger_separation_repository.go` | Mengelompokkan entri jurnal ke empat bucket Pasal 13 |
| Endpoint | `GET /api/v1/admin/ride/ledger-separation?month=YYYY-MM` | Ekspor bulanan, di belakang peran baca admin |

**Temuan teknis yang membentuk desainnya:** `ledger_journals` **tidak punya kolom
kategori layanan**, dan `metadata` tidak pernah memuatnya. Jadi pemisahan tidak bisa
dilakukan dengan filter kolom. Atribusi diambil dari dua sinyal:

1. **Jenis jurnal**, untuk jurnal yang hanya ditulis satu jalur. `ride_settled`
   hanya ditulis jalur ride, sehingga selalu transportasi orang.
2. **Kategori order yang tertaut**, untuk jurnal yang mereferensikan order
   (`order_delivered`, `order_refund`).

Data nyata mengonfirmasi bahwa join ini bekerja: `ride_settled` → 32 jurnal
`ride_hailing`; `order_delivered`/`order_refund` → `package_on_demand` dan `food`;
`roadside_settlement` → 59 jurnal `tambal_ban`; dan **7 jurnal mereferensikan
bukan-order** (BNPL, merchant settlement).

**Empat bucket, bukan dua.** Pasal 13 hanya menamai dua layanan yang harus
dipisahkan. Membagi seluruh ledger menjadi dua akan mencampur layanan lain ke salah
satunya dan salah menyatakan keduanya. Karena itu ada empat bucket:
transportasi orang, pengantaran barang dan makanan, **di luar lingkup Perpres**
(tambal ban, towing, pembiayaan), dan **tidak teratribusi**.

**Kenapa "tidak teratribusi" berdiri sendiri.** Jurnal yang tidak dapat ditautkan
ke order tidak dapat dibuktikan termasuk salah satu layanan yang diatur.
Memasukkannya ke "lain-lain" akan membuat ekspor tampak lengkap sambil diam-diam
menghilangkan pendapatan yang harus terlihat teratribusi. Data nyata punya baris
seperti ini, jadi ini bukan cabang hipotetis.

**Jendela waktu diterapkan ke tanggal entri, bukan tanggal jurnal.** Jurnal yang
entrinya melewati batas periode harus masuk ke periode saat uangnya bergerak.
Mengelompokkan berdasarkan tanggal jurnal akan menghasilkan laporan yang bucket-nya
tidak seimbang terhadap entri, dan laporan yang tidak dapat direkonsiliasi tidak
dapat diserahkan.

**Bukti dijalankan:**

```text
backend/order-service$ go test ./internal/domain -run 'RideLedgerSeparation|ClassifyRideLedger' -count=1
ok  	tembus/order-service/internal/domain

backend/order-service$ go test ./internal/repository -run TestRideLedgerSeparationReport -count=1 -v
--- PASS: TestRideLedgerSeparationReportCoversEveryBucket
--- PASS: TestRideLedgerSeparationReportPutsRideInPassengerTransport
--- PASS: TestRideLedgerSeparationReportHandlesEmptyWindow
--- PASS: TestRideLedgerSeparationReportRejectsInvertedWindow
ok  	tembus/order-service/internal/repository
```

**Yang masih terbuka:**

1. **Format serahan belum disepakati.** Pasal 13(3) menuntut hasil pemisahan
   diserahkan ke kementerian, tetapi format yang diterima kementerian belum
   terverifikasi. Endpoint mengembalikan JSON; ekspor CSV/XLSX resmi menunggu
   format itu.
2. **Belum ada halaman admin web** yang menampilkan laporan ini. Endpoint siap
   dipanggil; permukaan UI belum dibangun.
3. **Akun jurnal belum dipisah secara fisik.** Pemisahan saat ini bersifat
   pelaporan (satu ledger, dua tampilan), bukan dua ledger terpisah. Pasal 13
   menyebut "pemisahan pencatatan", yang dipenuhi laporan ini, tetapi auditor
   mungkin menuntut pemisahan akun yang lebih tegas — `UNVERIFIED`.

### 4.2 L3 — tarif motor: baseline, banner, dan alert kedaluwarsa

**Yang tidak dapat saya verifikasi.** Koridor tarif KP 667/2022 (diubah KP 1001/2022)
berasal dari instruksi kerja, **bukan** dari teks resmi: pencarian web tidak tersedia
dan tidak ada sumber resmi yang berhasil diunduh pada sesi ini. Karena itu nilainya
dicatat sebagai baseline **`UNVERIFIED`**, dan `is_fixture` pada baris database
**sengaja tidak diubah menjadi false**.

Itu keputusan yang disengaja: membalik `is_fixture` akan menyatakan koridor sudah
dicocokkan ke teks resmi, dan gate `Usable()` akan mengizinkannya menarif perjalanan
nyata di produksi. Sumber yang menyebut "UNVERIFIED" sementara bendera fixture tetap
`true` adalah jujur; baris yang ditandai terverifikasi adalah klaim palsu.

**Yang dibangun:**

| Bagian | Lokasi | Isi |
|---|---|---|
| Baseline | `internal/domain/ride_tariff_reference.go` | `RideTariffReferenceKP667()` — koridor Zona I/II/III, `Verified: false` |
| Aturan | `EvaluateRideTariffFreshness` | Banner + `Stale` + jumlah band fixture + tanggal efektif tertua |
| Cakupan | `ValidateRideTariffCorridorCoverage` | Setiap zona referensi wajib punya band MOTOR |
| Konsol | `GET /api/v1/admin/ride/pricing` | Field `tariff_freshness` pada snapshot |
| Data | `database/migrations/20261212000004_ride_tariff_source_ref.sql` | Zona I/II/III diberi `source_ref` baseline |

**Pemisahan yang dijaga.** "Tidak ada band yang kedaluwarsa" dan "referensi sudah
terverifikasi secara hukum" adalah **dua pertanyaan berbeda**. Banner tetap muncul
selama referensi belum terverifikasi, walaupun tidak ada band yang stale — dan ada
test khusus untuk itu. Menggabungkan keduanya adalah cara angka yang belum
terverifikasi memperoleh wibawa hukum.

**Bukti dijalankan:**

```text
backend/order-service$ go test ./internal/domain -run RideTariff -count=1 -v
--- PASS: TestRideTariffReferenceKP667IsMarkedUnverified
--- PASS: TestRideTariffReferenceKP667CorridorValues
--- PASS: TestRideTariffFreshnessBannersWhenReferenceUnverifiedEvenWithoutStaleBands
--- PASS: TestRideTariffFreshnessDetectsStaleBands
--- PASS: TestRideTariffFreshnessOnlyQuietWhenVerifiedAndFresh
--- PASS: TestRideTariffFreshnessCountsFixtureBands
--- PASS: TestRideTariffFreshnessReportsOldestEffectiveFrom
--- PASS: TestRideTariffFreshnessWarnsWithNoBands
--- PASS: TestValidateRideTariffCorridorCoverage
--- PASS: TestValidateRideTariffCorridorCoverageIgnoresCarBands
(+ 3 test band yang sudah ada) PASS=13 FAIL=0

backend/order-service$ go test ./internal/handler -run TestRidePricingAdminGetConfig -count=1 -v
--- PASS: TestRidePricingAdminGetConfigCarriesTariffBanner
--- PASS: TestRidePricingAdminGetConfigFlagsStaleTariffBands
--- PASS: TestRidePricingAdminGetConfigBannerPresentInProduction
(+ 2 test yang sudah ada) PASS=5 FAIL=0
```

Test handler merender respons HTTP sungguhan: aturan yang hasilnya tidak pernah
keluar dari paket tidak memperingatkan siapa pun.

**Migrasi diverifikasi ke database:** `UPDATE 3` (psql exit 0), lalu dibaca ulang —
ketiga zona kini memuat `source_ref` baseline dengan `is_fixture = true` tetap utuh.
`goose up` global tetap gagal karena riwayat migrasi lokal yang sudah menyimpang
sebelum sesi ini, jadi blok `Up` dijalankan langsung dengan `ON_ERROR_STOP=1`.

**Yang masih terbuka:** koridor **belum dicocokkan ke teks resmi** sehingga belum
boleh menarif perjalanan produksi (gate fixture menahan), dan halaman admin web yang
menampilkan banner ini secara visual belum dibangun — nilainya sudah ada di payload
`GET /api/v1/admin/ride/pricing`, tetapi belum ada komponen UI yang merendernya.

## 5. Pasal 14 — jaminan sosial

> Pasal 14
> (1) Pengemudi berhak memperoleh pelindungan Jaminan Sosial sesuai dengan
> ketentuan peraturan perundang-undangan.
> (2) Pelindungan Jaminan Sosial sebagaimana dimaksud pada ayat (2) paling sedikit
> meliputi:
> a. jaminan kesehatan;
> b. jaminan kecelakaan kerja; dan
> c. jaminan kematian.

**Membuktikan:** tiga jenis jaminan (kesehatan, JKK, JKM) sesuai L8, dan
merujuk PP 50/2025 sebagaimana disebut eksplisit di Pasal 26 huruf a.

## 6. Pasal 3 dan 4 — kemitraan non-eksklusif dan isi perjanjian

> Pasal 3
> (1) Pengemudi dapat melakukan Hubungan Kemitraan Platform dengan 1 (satu) atau
> lebih Perusahaan Aplikasi.
> (2) Pengemudi dalam melakukan Hubungan Kemitraan Platform sebagaimana dimaksud
> pada ayat (1) harus memperhatikan keselamatan, keamanan, kualitas layanan, dan
> kepatuhan terhadap standar teknis transportasi.

> Pasal 4
> (1) Hubungan hukum antara Pengemudi dengan Perusahaan Aplikasi didasarkan pada
> Perjanjian Kemitraan Platform.
> (2) Perjanjian Kemitraan Platform sebagaimana dimaksud pada ayat (1) paling
> sedikit memuat:
> a. identitas para pihak;
> b. ruang lingkup layanan;
> c. hak dan kewajiban para pihak;
> d. struktur Biaya Jasa Layanan Transportasi;
> e. Biaya Layanan Aplikasi Platform Digital;
> f. komponen biaya operasional;
> g. mekanisme insentif;
> h. pelindungan Jaminan Sosial;
> i. akses terhadap data transaksi;
> j. penggunaan Sistem Otomatis Berbasis Algoritma;
> k. mekanisme …

**Membuktikan:** Pasal 3(1) menegaskan kemitraan **non-eksklusif** secara
eksplisit ("1 (satu) atau lebih Perusahaan Aplikasi"), sehingga L5 bukan tafsiran
melainkan kutipan langsung.

**Status daftar butir, diperbarui 2026-12-15.** Ekstraksi teks yang saya baca
terpotong pada `k. mekanisme …`, sehingga awalnya hanya a–j yang terverifikasi dan
klaim "14 butir" tidak dapat dibuktikan. Pemilik proyek kemudian memberikan keempat
belas butirnya secara eksplisit (a–n), dan daftar itu kini dipakai:

- **a–j** — terbaca dari teks Perpres (kutipan di atas).
- **k–n** — diberikan pemilik lewat instruksi kerja 2026-12-15: pengaduan,
  perubahan syarat, pembatasan akun, berakhirnya perjanjian.

**Yang tetap UNVERIFIED:** kebenaran huruf k–n terhadap teks resmi, karena agent ini
tidak membaca Perpres itu sendiri. Karena itu perjanjian kemitraan **belum boleh**
diklaim "sesuai Pasal 4(2)" secara hukum; yang dapat dikatakan adalah: naskah memuat
empat belas ketentuan a–n sesuai daftar pemilik, dan penandaan itu tercetak di dalam
naskah yang dibaca pengemudi (lihat `PartnershipProvisionProvenance()` dan
pemberitahuan di templat perjanjian).

### 6.1 L5 — mekanisme perjanjian kemitraan

**Yang dibangun sesi ini adalah MEKANISME, bukan naskah hukumnya.** Tidak ada kode
yang dapat membuat sebuah kontrak menjadi sah; naskahnya tetap `UNVERIFIED` sampai
ditinjau legal.

| Bagian | Lokasi | Isi |
|---|---|---|
| Aturan | `backend/auth-service/internal/domain/partnership_agreement.go` | Validasi versi, cakupan Pasal 4(2), penjaga non-eksklusivitas, evaluasi persetujuan per versi |
| Versi | `PartnershipAgreementVersion` | `Version` (integer monoton), `EffectiveFrom`, `RevisionSummary`, `Provisions`, `Body` |
| Persetujuan | `PartnershipConsent`, `EvaluatePartnershipConsent` | Tercatat per versi; driver yang menerima v3 wajib menyetujui lagi saat v4 terbit |

**Mekanisme yang ditegakkan:**

1. **Setiap butir terverifikasi bersifat wajib.** Menghilangkan satu saja dari a–j
   memblokir penerbitan (`ErrPartnershipMissingProvision`), karena Pasal 4(2)
   berbunyi "paling sedikit memuat". Ada test yang menghapus tiap butir satu per
   satu, sehingga daftar wajib itu tidak bisa menjadi kosong tanpa ada yang gagal.
2. **Perubahan wajib membawa ringkasan.** Versi 2 ke atas tanpa
   `RevisionSummary` ditolak (`ErrPartnershipRevisionSummaryRequired`) — driver
   diminta menyetujui ulang, dan ia berhak tahu apa yang berubah.
3. **Klausul eksklusivitas ditolak** (`ErrPartnershipExclusivity`), sesuai Pasal
   3(1). Pemeriksaan tidak peka huruf besar/kecil dan mencakup bentuk halus seperti
   "bersifat eksklusif", "hanya boleh bermitra", "wajib menghentikan kemitraan
   dengan platform lain".
4. **Persetujuan per versi, bukan per driver.** Versi lama tidak pernah dianggap
   mencakup versi baru.

**Batas kejujuran yang dikodekan.** `VerifiedPartnershipProvisions()` hanya berisi
10 butir (a–j) yang benar-benar terbaca dari Perpres. Ada test khusus yang gagal
bila daftar itu berubah menjadi 14, karena 14 adalah angka yang belum pernah
terbukti — kode tidak boleh mengklaim kelengkapan yang tidak dimilikinya.

**Bukti dijalankan:**

```text
backend/auth-service$ go test ./internal/domain -run Partnership -count=1 -v
--- PASS: TestPartnershipVersionAcceptsCompleteV1
--- PASS: TestPartnershipVersionRequiresEachVerifiedProvision
--- PASS: TestVerifiedPartnershipProvisionsAreExactlyTheReadLetters
--- PASS: TestPartnershipVersionRequiresRevisionSummaryAboveV1
--- PASS: TestPartnershipVersionRejectsEmptyOrInvalidInput
--- PASS: TestPartnershipVersionRefusesExclusivityLanguage
--- PASS: TestPartnershipNonExclusiveTextIsAccepted
--- PASS: TestPartnershipExclusivityCheckIsCaseInsensitive
--- PASS: TestEvaluatePartnershipConsentRequiresConsentForNewerVersion
--- PASS: TestEvaluatePartnershipConsentSatisfiedAtCurrentVersion
--- PASS: TestEvaluatePartnershipConsentRequiresConsentWhenNone
--- PASS: TestEvaluatePartnershipConsentToleratesHigherAcceptedVersion
--- PASS: TestPartnershipProvisionValuesAreStable
PASS=13 FAIL=0

backend/auth-service$ go build ./...   -> exit 0
backend/auth-service$ go vet ./internal/domain/ -> exit 0
backend/auth-service$ go test ./internal/domain -count=1 -> ok
```

**Yang belum, dan tidak diklaim:**

1. **Naskah hukumnya `UNVERIFIED`.** Belum ditinjau konselor hukum.
2. **Daftar Pasal 4(2) belum lengkap** — butir setelah `k` belum terbaca, jadi
   kelengkapan terhadap Perpres belum dapat dibuktikan.
3. **Naskah sudah dihubungkan ke jalur penerbitan, tetapi belum ditinjau legal.**
   `mitraAgreementTemplate` kini memuat 10 butir Pasal 4(2) a–j sebagai Pasal 1–10,
   ditambah klausul non-eksklusivitas (Pasal 3 ayat (1)) dan penyelesaian sengketa.
   `CreateCourierAgreement` memvalidasi versi sebelum menerbitkan (menolak versi yang
   kehilangan butir atau memuat klausul eksklusivitas), menolak HTML hasil render bila
   memuat klausul eksklusivitas, dan mencatat `agreement_version`,
   `revision_summary`, serta `covered_provisions` pada baris perjanjian. Naskah juga
   memuat pemberitahuan `UNVERIFIED` yang terlihat oleh driver. Yang **belum**:
   tinjauan penasihat hukum, dan butir Pasal 4(2) setelah `k` belum terbaca sehingga
   kelengkapan belum dapat dinyatakan.
4. **Belum ada permukaan aplikasi** untuk membuka salinan perjanjian yang
   disetujui (Pasal 4(4)). Endpoint pembacaan perjanjian sudah ada di auth-service
   (`GET /api/v1/auth/agreements/mine`, kini mengembalikan versi dan butir yang
   disetujui), tetapi aplikasi Android belum memanggilnya.

## 7. Pasal 6 — hak pengemudi

> Pasal 6
> Pengemudi berhak:
> a. menjalankan usaha Transportasi Berbasis Platform Digital secara mandiri dan
> fleksibel;
> b. memperoleh informasi yang transparan paling sedikit mengenai struktur Biaya
> Jasa Layanan Transportasi dan Biaya Layanan Aplikasi Platform Digital;
> c. memperoleh pelindungan data pribadi;
> d. memperoleh penghasilan atas penggunaan jasa penggunaan transportasi;
> e. memperoleh penjelasan atas penggunaan Sistem Otomatis Berbasis Algoritma
> yang berdampak terhadap pelaksanaan layanan;
> f. menyampaikan pengaduan dan memperoleh penyelesaian permasalahan secara adil;
> g. mendapatkan pelindungan sesuai dengan jenis dan derajat disabilitas bagi
> penyandang disabilitas; dan
> h. memperoleh pelatihan dan peningkatan kapasitas usaha.

**Membuktikan basis L7** (huruf e: penjelasan algoritma; huruf f: pengaduan dan
penyelesaian adil) **dan basis L14** (huruf g: pelindungan penyandang
disabilitas). Huruf b adalah basis L6 (informasi struktur biaya transparan).

## 7b. L6 — struk terperinci dan ringkasan penghasilan

**Dasar:** Pasal 11 ayat (2) mewajibkan Biaya Jasa Layanan Transportasi
disampaikan jelas kepada pengemudi dan konsumen; Pasal 26 huruf c mewajibkan
sistem informasi biaya, laporan penghasilan, dan tanda terima transaksi
disesuaikan paling lambat 31 Desember 2026; Pasal 6 huruf b memberi pengemudi hak
atas informasi struktur biaya; Pasal 18 menuntut ringkasan penghasilan bulanan.

**Dibangun sesi ini:**

| Bagian | Lokasi | Isi |
|---|---|---|
| Aturan | `internal/domain/ride_receipt.go` | `BuildRideReceipt` memecah total menjadi biaya jasa penggunaan transportasi dan biaya layanan aplikasi, untuk sisi penumpang dan sisi pengemudi |
| Pembaca | `internal/repository/postgres_ride_receipt_repository.go` | Membaca snapshot final; **tidak menghitung ulang** dari kebijakan tarif hari ini |
| Endpoint | `GET /api/v1/ride/orders/{id}/receipt` | Di belakang auth dan rate limit seperti pembacaan ride lain |
| Ringkasan bulanan | `GET /api/v1/couriers/me/earnings` | Sudah ada sebelumnya (`payoutService.GetCourierEarnings`, periode `today`/`this_week`/`this_month`) |

Aritmetika struk mengikuti jurnal settlement apa adanya:
`total = (total − komisi) + komisi`, sehingga komponen yang dilihat penumpang
sama dengan angka yang dibukukan.

**Keputusan yang diambil dan alasannya:**

- **Struk dibaca dari snapshot, bukan dihitung ulang.** Struk yang dihitung dari
  kebijakan tarif saat ini akan berbeda dari jurnal begitu tarif berubah setelah
  perjalanan. Dokumen yang tidak dapat dicocokkan ke buku lebih buruk daripada
  tidak ada dokumen.
- **Insentif promo ditampilkan sebagai baris sendiri, bukan bagian tarif.** Ia
  dibiayai dari akun `pickup_incentive_expense`, bukan dari pembayaran penumpang.
  Identitas yang benar: `biaya layanan aplikasi + bagian tarif pengemudi = total
  yang dibayar`, dan terpisah `bagian tarif pengemudi + insentif = yang
  dikreditkan`. Percobaan pertama saya menjumlahkan insentif ke identitas
  pertama dan gagal tepat sebesar subsidi pada setiap perjalanan berpromo — test
  yang menangkapnya, bukan review.
- **Perjalanan yang belum settle menjawab 409, bukan 404.** Order-nya ada;
  yang belum ada adalah uang yang disepakati untuk dirinci. 404 akan menyesatkan
  pemanggil menjadi "id salah".
- **Insentif yang ditahan RH-016 tidak muncul sebagai dibayar.** Snapshot sudah
  menulis nol untuk kasus itu, dan struk mengikuti snapshot.

**Yang masih terbuka dan bukan diklaim selesai:**

1. **Minimum pencairan sudah ada, halaman adminnya belum.** Pasal 26 huruf c
   menuntut jumlah minimum yang dapat diubah admin. Parameter
   `ride_payout_min_withdrawal_idr` kini ter-seed lewat migrasi (default 50000,
   lantai 10000, batas atas 500000) dan benar-benar menggerbang
   `TriggerBatchPayout`: saldo di bawah minimum tetap pending untuk batch
   berikutnya, tidak dipotong dan tidak dibuang. Yang belum: belum ada halaman
   admin web khusus untuk parameter ini, jadi perubahan nilainya masih lewat
   konfigurasi umum, bukan lewat konsol RH-030.
2. **Permukaan pengemudi belum menampilkan struk ini.** Endpoint dan aturannya
   siap; aplikasi Android belum memanggilnya, dan itu pekerjaan klien yang
   menuntut build perangkat.
3. **Ringkasan penghasilan bulanan belum memecah komponen.** `CourierEarningsSummary`
   yang ada mengagregasi payout, belum memisahkan biaya jasa penggunaan
   transportasi dari biaya layanan aplikasi sebagaimana dituntut Pasal 6 huruf b.
4. **Naskah struk belum ditinjau legal** untuk kepatuhan penuh Pasal 26 huruf c.

### 7.1 L7 — algoritma, kode alasan, dan SLA pengaduan (Pasal 16 dan 19)

**Dasar:** Pasal 16 memberi pengemudi hak atas penjelasan penggunaan sistem otomatis
berbasis algoritma yang berdampak terhadap layanan; Pasal 19 memberi hak menyampaikan
pengaduan dan memperoleh penyelesaian secara adil. L7 menerjemahkannya menjadi tiga
kewajiban konkret.

| Bagian | Lokasi | Isi |
|---|---|---|
| SLA pengaduan | `internal/domain/ride_driver_disclosure.go` | `EvaluateRideComplaintSLA` — target 72 jam, batas keras 7 hari, alert di 80% batas keras |
| Kode alasan | `NewRideRestrictionNotice` | 7 kode dengan teks Indonesia wajib dan jalur keberatan |
| Target per kategori | `EffectiveRideComplaintTargetHours` | Keselamatan 24 jam, insentif/tarif 48 jam, lainnya 72 jam |
| Timer pada banding | `RideAbuseAppeal.SLA(now)` | Diturunkan dari `submitted_at`/`reviewed_at` yang sudah tersimpan |

**Keputusan yang diambil dan alasannya:**

- **Timer dihitung di kode, bukan hanya diwarnai di UI.** SLA yang hanya berupa warna
  dasbor bukan kewajiban. Satu perhitungan yang sama menghasilkan alert, tampilan
  admin, dan laporan, sehingga ketiganya tidak dapat berbeda pendapat soal apakah
  sebuah pengaduan sudah terlambat.
- **Timer diturunkan dari kolom yang sudah ada, tanpa migrasi.** `submitted_at` dan
  `reviewed_at` sudah tersimpan dan sudah dibaca repo. Menambah kolom `sla_due_at`
  akan menciptakan sumber kebenaran kedua yang bisa melenceng dari `submitted_at`
  begitu ada backfill.
- **Kategori hanya boleh MENGENCANGKAN batas internal, tidak pernah melonggarkan.**
  Batas keras 7 hari sama untuk semua kategori. Keselamatan mendapat 24 jam karena
  penanganan yang lambat berarti pengemudi tetap terpapar risiko; insentif dan tarif
  48 jam karena itu uang pengemudi.
- **Kode alasan tanpa teks ditolak, bukan diberi pesan generik.** Pesan generik
  ("terjadi pembatasan") tampak memenuhi syarat sambil tidak memberi tahu apa pun, dan
  menyembunyikan fakta bahwa ada jalur kode yang lupa mengirim alasan.
- **Blokir yang driver selesaikan sendiri tidak ditandai "dapat diajukan keberatan".**
  SIM/STNK kedaluwarsa, KYC belum lengkap, dan batas jam kerja bukan keputusan yang
  bisa dibanding — menawarkan banding di sana hanya menyesatkan.

**Kesalahan yang ditangkap test saya sendiri.** Versi pertama memakai `now.After(hardDue)`,
sehingga pengaduan yang tepat berumur 168 jam dilaporkan `warning`, bukan `breached`.
Batas keras berubah menjadi "batas + satu detik". Perbaikannya `!now.Before(hardDue)`,
dan ada test batas khusus yang mengunci perilaku itu.

**Bukti dijalankan:**

```text
backend/order-service$ go test ./internal/domain -run 'RideComplaint|RideRestriction|NewRideRestrictionNotice|TestAppealSLA' -count=1 -v
--- PASS: TestRideComplaintSLAOnTrackWithinTarget
--- PASS: TestRideComplaintSLATargetMissedPast72Hours
--- PASS: TestRideComplaintSLAWarningBoundary
--- PASS: TestRideComplaintSLABreachedPastHardLimit
--- PASS: TestRideComplaintSLAExactlyAtHardLimitIsBreached
--- PASS: TestRideComplaintSLAResolvedLateIsStillFlagged
--- PASS: TestRideComplaintSLAResolvedOnTime
--- PASS: TestRideComplaintSLAExposesBothDeadlines
--- PASS: TestRideRestrictionNoticeForPunitiveCodesIsAppealable
--- PASS: TestRideRestrictionNoticeForFixableBlocksIsNotAppealable
--- PASS: TestNewRideRestrictionNoticeRejectsEmptyAndUnknown
--- PASS: TestRideComplaintCategoryTargetOnlyTightens
--- PASS: TestRideComplaintHardLimitIsNotConfigurablePerCategory
--- PASS: TestAppealSLAUsesSubmittedAtAsTheAnchor
--- PASS: TestAppealSLAReachesWarningForLongOpenAppeal
--- PASS: TestAppealSLAStopsAtReview
--- PASS: TestAppealSLAFlagsLateReview
PASS=17 FAIL=0
```

**Yang belum, dan tidak diklaim:**

1. ~~**Halaman penjelasan algoritma untuk pengemudi belum dibangun.**~~ **Selesai
   2026-12-17.** Katalog penjelasan, endpoint `GET /api/v1/ride/driver/
   algorithm-explanations`, dan layar pengemudi ("Bagaimana Keputusan Otomatis
   Bekerja") sudah ada. Kompilasi lulus; uji perangkat belum dilakukan. Bukti:
   `docs/task-evidence/L11.md`.
2. **Timer belum tampil di admin web.** `RideAbuseAppeal.SLA(now)` tersedia dan
   teruji, tetapi belum ada endpoint atau komponen UI yang merendernya.
3. **Alert ke operator belum dikirim ke kanal mana pun.** Status alert dihitung dan
   benar, tetapi belum ada pengiriman notifikasi — sehingga "alert" saat ini berarti
   "dapat diketahui", bukan "telah diberitahukan".

### 7.2 L8–L17 — daftar kepatuhan lanjutan

Bagian ini melengkapi L1–L7 di atas. Sumber setiap butir dinyatakan; yang tidak dapat
saya verifikasi tanpa akses ke teks resmi atau penasihat hukum ditandai **UNVERIFIED**
dan tidak diberi angka yang dikarang.

| Kode | Kewajiban | Dasar | Status |
|---|---|---|---|
| **L8** | Jaminan sosial pengemudi: kesehatan, kecelakaan kerja, kematian; iuran JKK/JKM mengikuti PP 50/2025 | Pasal 14; Pasal 26 huruf a | **Sebagian terbukti.** Tiga jenis jaminan ada di naskah perjanjian (Pasal 8) dan di `courier_insurance` / `InsuranceService.EnrollBPJSTK`. Angka iuran dan cakupan aktual **UNVERIFIED** — menunggu teks PP 50/2025. |
| **L9** | Penyelesaian pengaduan dalam batas waktu, dengan kode alasan dan jalur keberatan | Pasal 16, Pasal 19 | **Terbukti.** L7 sudah membangun SLA, kode alasan, dan jalur banding (`RideAbuseAppeal`, `RideComplaint`, 17 test). |
| **L10** | Akses pengemudi terhadap data transaksi miliknya | Pasal 4(2) huruf i | **Terbukti.** Ringkasan penghasilan (`GetCourierEarnings`) dan struk terperinci (L6). |
| **L11** | Penjelasan sistem otomatis berbasis algoritma yang berdampak pada layanan | Pasal 4(2) huruf j | **Terpenuhi di kode.** Katalog penjelasan (`RideRestrictionExplanations`) + endpoint `GET /api/v1/ride/driver/algorithm-explanations` + layar pengemudi. Uji perangkat belum; lihat `docs/task-evidence/L11.md`. |
| **L12** | Perubahan perjanjian wajib disertai ringkasan dan persetujuan ulang | Pasal 4(2) huruf l | **Terbukti di mekanisme.** `PartnershipAgreementVersion` menolak versi >1 tanpa `RevisionSummary`; persetujuan dicatat per versi. Naskah hukumnya **UNVERIFIED**. |
| **L13** | Pembatasan akun wajib disertai alasan tertulis, kode alasan, dan jalur keberatan | Pasal 4(2) huruf m | **Terpenuhi.** Tujuh kode alasan tertutup (`RideRestrictionReasonCode`) dengan teks Indonesia, penanda dapat-diajukan-keberatan, dan jalur banding (L9). Kode tanpa teks ditolak, bukan diganti pesan umum. Lihat `docs/task-evidence/L13.md`. |
| **L14** | Pelindungan penyandang disabilitas pada layanan | Pasal 6 huruf g | **UNVERIFIED.** Kewajiban disebut di Pasal 6, tetapi bentuk pemenuhannya (atribut kendaraan, pelatihan) tidak diatur di teks yang saya baca. |
| **L15** | Keselamatan dan keamanan penyelenggaraan | Pasal 3 ayat (2) | **Terbukti.** Toolkit keselamatan ride (SOS, kontak darurat, share trip, alert deviasi rute) beserta test-nya. |
| **L16** | Larangan penyalahgunaan data pribadi konsumen oleh pengemudi | UU PDP; Pasal 4(2) huruf c | **Terbukti sebagian.** Nomor telepon konsumen tidak lagi sampai ke perangkat pengemudi (dihapus dari state ride dan lima layar roadside), kontak hanya in-app, dan purge terjadwal 30 hari. Kewajiban hukum lain di luar lingkup ride. |
| **L17** | Kesiapan transisi: penyesuaian perjanjian dan sistem informasi paling lambat 31 Desember 2026 | Pasal 26 huruf b dan c | **Sebagian.** Struk, laporan penghasilan, dan pemisahan pencatatan sudah ada; perjanjian versi 14 butir sudah terbit di mekanisme, tetapi **belum ditinjau legal** dan butir k–n **UNVERIFIED**. |

**Batas yang harus dihormati (dari keputusan pemilik 2026-12-15):** aturan
"pengemudi terluka tidak ditanggung" **tidak boleh ditampilkan kepada pengemudi**
sebelum **L8** selesai. Saat ini aturan itu hanya hidup di backend
(`domain/incident_liability.go`) dan tidak memiliki permukaan aplikasi pengemudi —
diverifikasi: nol kecocokan `incident_liability`/`IncidentLiability` di `android-app`.
Urutan itu karena alasan yang jelas: memberi tahu pengemudi bahwa ia tidak ditanggung,
sebelum jaminan sosialnya benar-benar berjalan, berarti memindahkan risiko kepadanya
tanpa jaring yang dijanjikan Pasal 14.

**UNVERIFIED yang tidak bisa saya tutup di sini:** teks lengkap PP 50/2025 (angka
iuran), rincian kewajiban penyandang disabilitas, dan seluruh naskah perjanjian
kemitraan sampai ditinjau konselor hukum. Agent ini tidak punya akses web; menuliskan
angka atau kutipan yang tidak terbaca akan menjadi karangan.

## 8. Pasal 26 — tenggat 31 Desember 2026
> Pasal 26
> Pada saat Peraturan Presiden ini mulai berlaku:
> a. Pengemudi sebagaimana diatur dalam Peraturan Presiden ini tetap mendapatkan
> penyesuaian iuran jaminan kecelakaan kerja dan jaminan kematian sebagaimana
> diatur dalam Peraturan Pemerintah Nomor 50 Tahun 2025 tentang Penyesuaian Iuran
> Jaminan Kecelakaan Kerja dan Jaminan Kematian Bagi Peserta Bukan Penerima Upah;
> b. Perusahaan Aplikasi dan Pengemudi wajib menyesuaikan Perjanjian Kemitraan
> Platform paling lambat tanggal 31 Desember 2026;
> c. Perusahaan Aplikasi wajib menyesuaikan sistem informasi Biaya Jasa Layanan
> Transportasi, Biaya Layanan Aplikasi Platform Digital, laporan penghasilan, dan
> tanda terima transaksi paling lambat tanggal 31 Desember 2026; dan
> d. Perusahaan Aplikasi yang menyelenggarakan lebih dari 1 (satu) jenis layanan
> dalam 1 (satu) aplikasi Transportasi Berbasis Platform Digital wajib melakukan
> pemisahan pencatatan komponen layanan paling lambat tanggal 31 Desember 2026.

**Membuktikan tenggat yang mendasari prioritas kerja:**

| Huruf | Kewajiban | Tenggat | Keputusan |
|---|---|---|---|
| b | Perjanjian Kemitraan Platform disesuaikan | 31-12-2026 | L5 |
| c | Sistem informasi biaya, laporan penghasilan, tanda terima | 31-12-2026 | L6 |
| d | Pemisahan pencatatan komponen layanan | 31-12-2026 | L4 |
| a | Iuran JKK/JKM mengikuti PP 50/2025 | berlaku saat ini | L8 |

Huruf a juga mengonfirmasi bahwa PP 50/2025 memang mengatur iuran JKK dan JKM
bagi peserta bukan penerima upah, konsisten dengan L8.

---

## Ringkasan status verifikasi

| Butir | Status | Dasar |
|---|---|---|
| Batas 8% biaya layanan aplikasi | **VERIFIED** dari teks Pasal 12 | Perpres 27/2026 |
| 8% berlaku juga untuk barang dan makanan | **VERIFIED** dari teks Pasal 12 | Perpres 27/2026 |
| Penyebut 8% memuat biaya layanan aplikasi | **VERIFIED** dari teks Pasal 1 angka 7 | Perpres 27/2026 |
| Tafsiran teknis penyebut (8/92) | **UNVERIFIED** sampai pedoman menteri | Pasal 11 ayat (3)-(4) |
| Kewajiban pemisahan pencatatan | **VERIFIED** Pasal 13 | Perpres 27/2026 |
| Kemitraan non-eksklusif | **VERIFIED** Pasal 3 ayat (1) | Perpres 27/2026 |
| Isi perjanjian Pasal 4(2) | **PARTIAL** — butir a–j terbaca, daftar terpotong | Perpres 27/2026 |
| Jaminan sosial kesehatan/JKK/JKM | **VERIFIED** Pasal 14 | Perpres 27/2026 |
| Tenggat 31 Desember 2026 | **VERIFIED** Pasal 26 huruf b–d | Perpres 27/2026 |
| Permen Komdigi tarif barang/makanan | **UNVERIFIED** — pencarian tidak tersedia | — |
| Aturan tarif baru Kemenhub / Kepmenhub 8% | **UNVERIFIED** — pencarian tidak tersedia | — |
| Permen UMKM perjanjian kemitraan | **UNVERIFIED** — pencarian tidak tersedia | — |
| PP 33/2026 pelindungan data pribadi | **UNVERIFIED** — tidak diunduh sesi ini | — |

## Pertanyaan terbuka untuk pemilik (hukum)

1. Apakah pedoman perhitungan Kemenhub (Pasal 11 ayat 3) sudah terbit? Bila
   sudah, denominator 8% harus dikunci mengikuti pedoman itu, bukan interpretasi
   di §3.
2. Apakah Permen Komdigi untuk pengantaran barang dan makanan sudah terbit?
   Bila sudah, batas tarif barang/makanan mengikuti aturan itu, dan Pasal 12
   tetap menjadi plafon biaya layanan aplikasi.
3. Konfirmasi legal atas daftar lengkap Pasal 4(2): berapa butir sebenarnya, dan
   apakah naskah kemitraan yang ada sudah memuat semuanya.
