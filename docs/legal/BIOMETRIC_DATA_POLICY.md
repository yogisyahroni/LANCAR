# Kebijakan Data Biometrik (Wajah) — Standar Industri Global

**Status:** Ditetapkan pemilik 2026-12-07 — mengikuti standar industri global (GDPR-style
minimisasi + UU PDP No. 27/2022 Indonesia)
**Berlaku untuk:** verifikasi wajah driver (liveness + face match Verihubs), face enrollment,
dan setiap fitur biometrik lain yang akan datang
**Referensi hukum:** UU PDP 27/2022 (data spesifik — wajah), GDPR Art. 9 (special category,
explicit consent), GDPR Art. 5 (minimisasi, storage limitation), ISO/IEC 24745 (biometric
information protection)

## 1. Prinsip (tidak bisa dinegosiasi)

1. **Purpose limitation** — data wajah hanya untuk: (a) memastikan satu orang satu akun
   driver, (b) verifikasi liveness/face match saat onboarding, (c) face check periodik
   anti-akun-pinanjang. Tidak untuk iklan, tidak untuk profil perilaku, tidak untuk
   melatih model apa pun.
2. **Minimisasi** — simpan **hasil keputusan** (score, pass/fail, timestamp, provider
   reference ID), bukan citranya, kapan pun bisa. Citra hanya disimpan selama wajib
   untuk audit.
3. **Explicit consent** — persetujuan eksplisit, terpisah dari persetujuan layanan
   umum, sebelum capture pertama. Menolak = tidak boleh memblokir penggunaan layanan
   non-driver.
4. **Vendor adalah processor** — Verihubs memproses atas perintah kita; tidak boleh
   menyimpan lebih lama dari ketentuan DPA (lihat `DPA_PROCESSOR_CHECKLIST.md`).

## 2. Jadwal retensi (keputusan angka)

| Data | Retensi | Dasar | Eksekusi |
| --- | --- | --- | --- |
| Selfie untuk face match (transaksional) | **Tidak disimpan** — hanya dikirim ke vendor, tidak di-persist di TEMBUS | GDPR Art. 5(1)(e); minimisasi | Pastikan kode tidak menulis selfie ke storage (audit di bawah) |
| Citra face enrollment driver | Selama akun driver **aktif**; dihapus **≤ 90 hari** setelah nonaktif/dihapus | Storage limitation | `courier_face_enrollments` + worker compliance (pola `courier-document-compliance-worker`) |
| KTP & dokumen identitas | 5 tahun sejak upload (sudah: `retention_until = CURRENT_DATE + 1825`) **atau ≤ 90 hari** setelah akun ditutup, mana yang lebih dulu; diperpanjang hanya bila hukum mewajibkan | UU PDP (hapus setelah tujuan tercapai); praktik KYC global | Sudah dieksekusi oleh `courier-document-compliance-worker.ts` (status `retention_expired` + unlink file) |
| Hasil verifikasi (score, status, timestamp, vendor ref) | 5 tahun (audit) | Audit trail verifikasi identitas | Baris metadata; sudah aman (tanpa citra) |
| Cache `identity_verification_cache` | Ikut profil; dikosongkan saat profil ditutup | Minimisasi | `identity_verification_cache` memuat score+timestamp tanpa citra/NIK (sudah sesuai compliance.md §5) |

**Keputusan angka resmi:** retensi dokumen identitas = **5 tahun sejak upload** (sudah
terimplementasi), dan **≤ 90 hari setelah penutupan akun** mana pun yang lebih dulu.
Angka 90 hari = standar pasar global untuk post-closure cleanup; ubah hanya dengan
keputusan pemilik tertulis.

## 3. Klausul persetujuan (siap dipakai di aplikasi & Terms)

Teks wajib ditampilkan **sebelum** capture wajah pertama, dengan checkbox terpisah
(bukan digabung dengan ToS umum):

> **Persetujuan Verifikasi Wajah.** Saya memberikan persetujuan eksplisit untuk
> pengambilan dan pemrosesan gambar wajah saya oleh TEMBUS dan penyedia layanan
> verifikasi (Verihubs) untuk tujuan: (a) memverifikasi bahwa akun ini adalah saya,
> (b) mencegah penyalahgunaan akun dan akun ganda. Gambar wajah tidak digunakan untuk
> iklan, tidak dijual, dan tidak dipakai melatih model. Hasil verifikasi disimpan untuk
> audit; gambar wajah verifikasi tidak disimpan lebih lama dari yang diperlukan untuk
> verifikasi. Saya dapat menarik persetujuan ini kapan pun dengan menghubungi dukungan;
> penarikan tidak mempengaruhi pemrosesan yang sudah sah terjadi. Dasar: UU PDP No.
> 27/2022 dan standar perlindungan data global.

Persyaratan UI: checkbox **tidak di-centang sebelumnya**, teks dapat dibuka penuh
(tautan ke dokumen ini), dan penolakan mengarah ke jalur alternatif verifikasi
(non-biometrik) bila tersedia.

## 4. Hak subjek data (global standard)

- **Akses** — subjek dapat meminta salinan hasil verifikasinya (metadata, bukan citra).
- **Koreksi** — kegagalan face match yang keliru dapat diajukan ulang; jalur appeals
  admin-service.
- **Penghapusan** — penutupan akun memicu jadwal retensi §2 (≤ 90 hari). Eksekusi
  mengikuti worker compliance yang sudah ada.
- **Portabilitas** — tidak berlaku untuk biometrik (data tidak boleh diekspor keluar
  sistem); sengaja tidak menyediakan ekspor citra wajah.

## 5. Audit implementasi yang harus diperiksa sebelum production

1. Verifikasi jalur face match **tidak menulis** citra selfie ke storage/DB (hanya
   buffer in-memory + pengiriman ke vendor). — *wiring ada di auth-service (file WIP
   pemilik); pemilik memverifikasi saat mengintegrasikan.*
2. `courier_face_enrollments.image_url` hanya untuk enrollment aktif; pastikan worker
   compliance juga membersihkan tabel ini pada nonaktif +90 hari (tambahkan ke worker
   bila belum).
3. Vendor endpoint face-compare masih UNVERIFIED (lihat `RH-010.md`) — jangan aktifkan
   di production sebelum Verihubs mengonfirmasi kontrak endpoint + retensi vendor.
4. Log tidak boleh memuat citra, NIK, atau score mentah vendor (redaksi sudah lewat
   `logRedaction`; periksa jalur baru).

## 6. Yang tetap keputusan operasional (bukan kode)

1. **Penandatanganan DPA** dengan Verihubs — checklist di `DPA_PROCESSOR_CHECKLIST.md`.
2. Konfirmasi tertulis retensi vendor atas citra yang dikirim.
3. Pencatatan transfer lintas batas (bila vendor menyimpan di luar Indonesia) sesuai
   UU PDP.
