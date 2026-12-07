# DPA Processor Checklist — Verihubs (dan processor eksternal lain)

**Status:** Template + checklist siap pakai — pemilik tinggal menandatangani/mengisi
**Dasar:** UU PDP No. 27/2022 (pengendali–prosesor), GDPR Art. 28 (processor obligations),
praktik industri global (SOC 2 / ISO 27001 vendor due diligence)
**Lingkup:** Verihubs (OCR KTP + Dukcapil match + face match) dan setiap processor data
pribadi berikutnya (SMS/OTP, push, storage, dsb.)

## 1. Checklist pra-kontrak (due diligence vendor)

- [ ] Sertifikasi keamanan vendor saat ini (ISO 27001 / SOC 2 Type II) — minta salinan laporan.
- [ ] Lokasi penyimpanan data (region cloud) — catat untuk registri transfer lintas batas.
- [ ] Periode retensi vendor atas gambar KTP/selfie yang kita kirim — minta konfirmasi tertulis.
- [ ] Kebijakan sub-processor vendor (siapa saja, di mana, apa).
- [ ] Status kepatuhan vendor terhadap UU PDP (bila beroperasi di Indonesia).

## 2. Klausul wajib dalam DPA (urutkan sesuai kontrak)

1. **Peran & lingkup** — Verihubs bertindak sebagai *processor*; hanya memproses data
   (NIK, citra KTP, citra wajah) atas instruksi terdokumentasi dari TEMBUS, untuk
   tujuan verifikasi identitas/liveness saja.
2. **Kerahasiaan** — personel terikat kerahasiaan; akses berbasis need-to-know.
3. **Keamanan** — enkripsi in-transit (TLS 1.2+) dan at-rest; kontrol akses; logging
   akses; uji penetrasi berkala.
4. **Sub-processor** — otorisasi umum tertulis + pemberitahuan sebelum perubahan;
   TEMBUS berhak menolak; sub-processor terikat kewajiban setara.
5. **Retensi & penghapusan** — vendor menghapus citra yang dikirim dalam
   **≤ 30 hari** setelah pemrosesan (atau sesuai jadwal yang disepakati); penghapusan
   akhir dalam **≤ 30 hari** setelah pengakhiran kontrak, dengan sertifikat/surat
   konfirmasi penghapusan.
6. **Transfer internasional** — setiap transfer keluar Indonesia memenuhi Bab transfer
   internasional UU PDP (safeguard + pemetaan); dicatat dalam registri transfer.
7. **Notifikasi pelanggaran data** — pemberitahuan ke TEMBUS **tanpa penundaan tidak
   lebih dari 24 jam** sejak vendor menyadari insiden (lebih ketat dari 72 jam GDPR
   karena kita yang menanggung kewajiban notifikasi regulator).
8. **Bantuan hak subjek** — vendor membantu menjawab permintaan akses/hapus subjek
   dalam timeframe yang membuat TEMBUS mampu memenuhi kewajiban hukumnya.
9. **Audit** — hak audit/inspeksi (atau laporan audit pihak ketiga tahunan) atas
   kepatuhan DPA.
10. **DPIA & dampak** — vendor menyediakan informasi yang dibutuhkan untuk DPIA
    pemrosesan biometrik.
11. **Pengembalian/penghapusan** — saat pengakhiran: hapus atau kembalikan semua data
    pribadi, pilihan di tangan TEMBUS.
12. **Tanggung jawab** — indemnity atas kegagalan memenuhi DPA; batasan sesuai kontrak
    utama.

## 3. Registri pemrosesan (isi dan simpan)

| Field | Nilai |
| --- | --- |
| Processor | Verihubs (atau vendor lain) |
| Data yang dikirim | NIK, citra KTP, citra selfie |
| Tujuan | Verifikasi identitas driver (OCR, Dukcapil match, liveness/face match) |
| Basis pemrosesan | Persetujuan eksplisit (biometrik) + kewajiban kontrak (verifikasi identitas driver) |
| Lokasi pemrosesan | _isi dari due diligence_ |
| Retensi di sisi vendor | _isi — target ≤ 30 hari_ |
| Sub-processor | _isi dari due diligence_ |
| Transfer lintas batas | _ya/tidak + dasar_ |
| DPA ditandatangani | _tanggal + penanda tangan_ |
| Tinjauan ulang tahunan | _tanggal review berikutnya_ |

## 4. Template klausul retensi (siap tempel)

> "Processor shall retain Personal Data (including images submitted by the Controller)
> only for as long as necessary to perform the Processing Services, and shall delete
> or anonymize all such Personal Data within thirty (30) days after completion of the
> Processing Services, and in any event within thirty (30) days after termination of
 this Agreement, unless retention is required by applicable law, in which case
> Processor shall notify Controller of the legal requirement and the scope of retained
> data before retaining it."

## 5. Setelah kontrak

1. Simpan DPA yang ditandatangani di repositori private / folder hukum perusahaan
   (jangan di repo publik).
2. Isi registri §3 dan tambahkan tanggal tinjauan tahunan.
3. Aktifkan jalur face match production (`VERIHUBS_FACE_MATCH_URL`) hanya setelah
   endpoint dikonfirmasi (lihat `RH-010.md` §UNVERIFIED).
