# Jadwal Retensi Data — Standar Industri Global

**Status:** Ditetapkan pemilik 2026-12-07 — keputusan angka mengikuti standar industri
global, dipetakan ke implementasi yang sudah ada
**Dasar:** UU PDP No. 27/2022 (hapus setelah tujuan tercapai), GDPR Art. 5(1)(e)
(storage limitation), praktik industri ride-hailing global
**Kebijakan terkait:** `BIOMETRIC_DATA_POLICY.md`, `DPA_PROCESSOR_CHECKLIST.md`

## Prinsip angka tunggal (mudah diaudit)

- **Tujuan tercapai + periode audit** — data disimpan selama tujuannya hidup, ditambah
  periode audit minimal, lalu dihapus otomatis.
- **Akun ditutup → ≤ 90 hari** semua data profil dihapus/Anonimkan, kecuali yang hukum
  mewajibkan lebih lama.
- **Semua retensi dieksekusi mesin** (worker/SQL), bukan disiplin manusia.

## Tabel retensi

| # | Kelas data | Retensi | Basis | Eksekusi saat ini |
|---|-----------|---------|-------|--------------------|
| 1 | Citra KTP & dokumen driver | 5 thn sejak upload **atau ≤ 90 hari** pasca penutupan akun (mana lebih dulu) | Verifikasi identitas + audit | ✅ `courier-document-compliance-worker.ts`: `retention_until` → `retention_expired` + unlink file |
| 2 | Citra face enrollment | Selama akun aktif; ≤ 90 hari pasca nonaktif | Verifikasi wajah berkala | ⚠️ tabel ada; tambahkan pembersihan ke worker compliance (lihat §Tindakan) |
| 3 | Selfie face match transaksional | Tidak disimpan | Minimisasi biometrik | ⚠️ audit kode auth-service (file WIP pemilik) — pastikan tidak ada persist |
| 4 | Hasil verifikasi (score/status/timestamp/vendor ref) | 5 thn | Audit identitas | ✅ metadata saja, tanpa citra |
| 5 | `identity_verification_cache` | Ikut profil; kosongkan saat akun ditutup | Minimisasi | ✅ tanpa citra/NIK |
| 6 | GPS log kurir (`courier_gps_logs`) | **180 hari** | Operasional + dispute perjalanan | ⚠️ butuh worker pembersihan (lihat §Tindakan) |
| 7 | Alert keselamatan (`ride_safety_alerts`) | **1 tahun** | Investigasi keselamatan | ⚠️ butuh worker pembersihan |
| 8 | Insiden keselamatan & SOS | **5 tahun** | Audit keselamatan + potensi sengketa hukum | ⚠️ retensi panjang memang disengaja; review berkala |
| 9 | `order_call_reports` (laporan penyalahgunaan panggilan) | **1 tahun** | Moderasi + anti-abuse | ⚠️ butuh worker pembersihan |
| 10 | Sesi panggilan (`order_call_sessions`) | **90 hari** setelah selesai | Debug kualitas panggilan | ⚠️ butuh worker pembersihan |
| 11 | Sinyal PIN (`ride_boarding_pin_events`) | **180 hari** | Antifraud + dispute naik | ⚠️ butuh worker pembersihan |
| 12 | Sesi online driver (`driver_online_sessions`) | **1 tahun** | Kepatuhan jam kerja + audit | ⚠️ butuh worker pembersihan |
| 13 | Pesan chat percakapan order | **180 hari** | Layanan + dispute | ⚠️ cek tabel percakapan; butuh worker |
| 14 | Token share trip (`safety_share_tokens`) | TTL saat create (sudah) + auto-expire saat trip selesai (sudah); baris dibersihkan **30 hari** setelah expired | Minimisasi | ⚠️ baris expired butuh sweep |
| 15 | Log audit (`audit_logs`) | **2 tahun** | Keamanan + forensik | ⚠️ butuh worker pembersihan |
| 16 | Data notifikasi (notification-service) | **90 hari** setelah terkirim | Operasional | pilot R2 — jadwalkan sejak awal |

## Tindakan implementasi (urutan)

1. **Worker retensi tunggal** — satu worker harian di admin-service (pola yang sama
   dengan `courier-document-compliance-worker.ts`) yang menjalankan pembersihan baris
   #2, #6–#16 sesuai tabel. Satu tempat, satu log, mudah diaudit.
2. Semua pembersihan **hard-delete**, kecuali #1 (sudah soft-delete + unlink file —
   pola yang benar untuk dokumen dengan jejak audit).
3. Setiap eksekusi dicatat (jumlah baris per tabel) untuk bukti kepatuhan UU PDP.
4. Retensi **dikonfigurasi via env** dengan default tabel di atas, agar angka bisa
   diubah tanpa deploy kode baru.

## Yang tetap di luar dokumen ini

- Retensi spesifik yang diwajibkan hukum sektor tertentu (pajak, perizinan angkutan)
  dapat memperpanjang baris terkait — catat dasarnya di kolom komentar saat diketahui.
- Data agregat/anonim (analitik) tidak terbatas retensi selama benar-benar tidak
  bisa dipautkan ke individu.
