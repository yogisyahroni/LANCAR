# Progres — lead

- goal: GOAL FIX-ALL READINESS
- agent: lead (LEAD)
- mulai: 2026-12-28 (Asia/Jakarta)
- ronde terakhir: 9

## Status paket kerja

| WP | Status | Ringkas |
|---|---|---|
| WP-00 | PARTIAL | matriks + digest + README + indeks terbangun; `f4494b05`; CI hijau; menunggu VERIFIER |
| WP-01 | PARTIAL | tiga rute identitas kurir ke auth-service (dua lapis); `b1bce902`; CI hijau; menunggu VERIFIER |
| WP-02 | PARTIAL | gate CI ratchet + koreksi tujuan proxy gateway; `edcca314`; 777 unik → 569 TERJANGKAU / 4 TIDAK_TERJANGKAU / 204 UNKNOWN; sisa 4: tiga resi/bulk tanpa backend (WP-03) + satu conversation/read merchant; menunggu VERIFIER |
| WP-03 | PARTIAL | flag `resi_bulk_zip` default mati + `docs/decisions/RESI-BULK.md`; menunggu keputusan pemilik |
| WP-10 | PARTIAL | 10 service build+test PASS; auth 10 rute batch 3, order 14, merchant 9, notification, devplat, support-ai, payment, ads/search/gateway; [REVIEW:authz]; menunggu VERIFIER |

## Yang sudah berjalan dan buktinya

- `scripts/openapi_route_drift.mjs --json` — sumber angka rute untuk matriks. Mode default tidak
  berubah (`OK: tidak ada drift kontrak baru.` exit 0) dan test skrip gate 19/19 lulus.
- `scripts/readiness-matrix.py` — membangkitkan `docs/PRODUCTION-READINESS-MATRIX.md` dari gate
  `--json`, glob spec, dan antrean review. Bagian tangan dibaca dari
  `docs/readiness-matrix-preserved.md` dengan penanda wajib; hilangnya penanda menghentikan skrip.
- `scripts/review_digest.py` — membangkitkan `docs/agent/REVIEW-DIGEST.md`; parser menangani dua
  format antrean (entri lama `**Tag:**` dan penanda `- task:`).
- Idempotensi: `--check` exit 0 untuk kedua skrip; digest menyatakan 26 entri, sama dengan 26 berkas
  di `docs/agent/review-queue/`.
- Empat `README.md` direktori agent (`claims`, `handoff`, `review-queue`, `verification`) memuat
  format berkas yang dibaca dari berkas nyata, bukan dikarang.

## Kesalahan sendiri di ronde ini (dicatat, bukan disembunyikan)

- `git mv` dipakai untuk berkas yang belum terlacak, sehingga gagal (exit 128).
- Generator digest pertama kali dinamai `review-digest.py` (tanda hubung), sehingga
  `readiness-matrix.py` tidak bisa mengimpornya (`ModuleNotFoundError`). Diperbaiki dengan nama
  ber-garis bawah.
- Verifikasi field JSON lewat `python -c "..."` ditolak PowerShell; diganti dengan berkas skrip.
- Grep sempit melaporkan **nol** pemanggil `verify-ktp` di Android; kontrol positif membuktikan
  polanya yang salah (484 kemunculan "couriers" ada di `android-app`). Angka nol nyaris dipakai
  untuk membenarkan premis goal.
- Test penjaga WP-01 versi pertama **hampa** untuk lapis proxy — tetap hijau saat rute dihapus dari
  sana, karena potongan sumbernya masih memuat teks lapis policy. Ditemukan oleh mutasi, bukan oleh
  membaca ulang kode. Setelah pemotongan per lapis, dua mutasi terpisah sama-sama memerah.
- Pencarian test gateway sempat tercemar `node_modules` sehingga menyimpulkan "tidak ada test";
  harness sebenarnya di `scripts/*.test.js`.

## Berikutnya

1. WP-02 (P0): skrip keterjangkauan seluruh panggilan klien (gateway + nginx + registrasi rute
   service) beserta gerbang CI yang hanya boleh turun — ini yang menutup kelas bugnya permanen,
   bukan satu perbaikan.
2. WP-03 (P1): keputusan resi massal (`docs/decisions/RESI-BULK.md`).
3. VERIFIER: tanda tangan `WP-00`, `WP-01`.
