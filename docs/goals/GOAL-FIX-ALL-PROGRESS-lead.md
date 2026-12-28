# Progres — lead

- goal: GOAL FIX-ALL READINESS
- agent: lead (LEAD)
- mulai: 2026-12-28 (Asia/Jakarta)
- ronde terakhir: 4

## Status paket kerja

| WP | Status | Ringkas |
|---|---|---|
| WP-00 | IN_PROGRESS | perkakas proses dan matriks terbangun; sisa: salinan objektif + evidence |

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

## Berikutnya

1. Salin objektif goal ke `docs/goals/GOAL-FIX-ALL-READINESS.md` dan tulis evidence `WP-00`.
2. WP-01 (P0): buktikan di stack lokal apakah rute identitas kurir terjangkau lewat gateway.
3. WP-02 (P0): skrip keterjangkauan rute klien + gerbang CI.

