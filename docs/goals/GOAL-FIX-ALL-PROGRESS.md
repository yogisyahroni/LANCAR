# Indeks progres — GOAL FIX-ALL READINESS

Tujuan: menutup celah kesiapan produksi yang terukur di repo, di luar uji perangkat fisik dan
tindakan pemilik. Objektif lengkap (paket kerja WP-00 … WP-60) disampaikan oleh runtime goal dan
diringkas di tabel di bawah.

Berkas progres per agent ada di `docs/goals/GOAL-FIX-ALL-PROGRESS-<agent>.md`. Berkas ini adalah
**indeks**, bukan catatan kerja: ia menaut ke sana dan merangkum status yang bisa diperiksa ulang.

## Berkas progres per agent

| Agent | Berkas | Status |
|---|---|---|
| lead | `docs/goals/GOAL-FIX-ALL-PROGRESS-lead.md` | WP-00 |

## Gelombang dan status paket kerja

| WP | Judul | Prioritas | Status | Bukti |
|---|---|---|---|---|
| WP-00 | Baseline dan proses | P0 | PARTIAL (menunggu VERIFIER) | `docs/task-evidence/WP-00.md`, `f4494b05` |
| WP-01 | Routing gateway rute identitas kurir | P0 | PARTIAL (menunggu VERIFIER) | `docs/task-evidence/WP-01.md`, `b1bce902` |
| WP-02 | Keterjangkauan semua rute klien | P0 | PARTIAL (34 rute, 204 UNKNOWN) | `docs/task-evidence/WP-02.md` |
| WP-03 | Keputusan resi massal | P1 | PARTIAL (flag off, menunggu pemilik) | `docs/task-evidence/WP-03.md`, `docs/decisions/RESI-BULK.md` |
| WP-10 | Penegakan metode HTTP di semua rute | P0 | PARTIAL (auth sisa, gerbang baseline belum) | `docs/task-evidence/WP-10.md` |
| WP-11 … WP-16 | Keamanan dan integritas backend | P0 | TODO | — |
| WP-20 … WP-26 | Kontrak, front-end, Android | P1 | TODO | — |
| WP-30 … WP-33 | Pengujian dan performa | P1 | TODO | — |
| WP-40 … WP-46 | Operasional dan rilis | P1 | TODO | — |
| WP-50, WP-51 | Fitur terencana | P2 | TODO | — |
| WP-60 | Penutupan | P0 | TODO | — |

Legenda status (sama dengan `AGENTS.md` dan goal): `TODO`, `CLAIMED`, `IN_PROGRESS`,
`PARTIAL` (masih ada kerja lokal), `VERIFIED` (tanda tangan VERIFIER), `BLOCKED` (alasan dan
pemilik dicatat).

## Perkaket yang dibangkitkan skrip

| Berkas | Dibangkitkan oleh | Cara memeriksa |
|---|---|---|
| `docs/PRODUCTION-READINESS-MATRIX.md` | `scripts/readiness-matrix.py` | `--check` exit 0 |
| `docs/agent/REVIEW-DIGEST.md` | `scripts/review_digest.py` | `--check` exit 0 |

Bagian tangan matriks disimpan di `docs/readiness-matrix-preserved.md` dan **tidak** dapat
dibangkitkan; skrip berhenti bila penanda wajibnya hilang, supaya temuan manual tidak terhapus.

## Entri review yang bertambah dari W0

| Task | Tag | Ringkas |
|---|---|---|
| WP-01 | `[REVIEW:authz]` | tiga rute identitas kurir dipindahkan ke auth-service di dua lapis gateway |

Pemilik membersihkannya lewat `docs/agent/REVIEW-DIGEST.md` setelah VERIFIER menandatangani.

## Tindakan pemilik (di luar tugas agent)

1. Server staging dan secret `STAGING_SSH_*`, atau `make staging-local`.
2. Sesi uji perangkat (RH-012, RH-024, RH-026/027/028, RH-033).
3. Membersihkan antrean review lewat `docs/agent/REVIEW-DIGEST.md`, uang lebih dulu.
4. Putuskan resi massal (WP-03).
5. Tinjauan hukum: perjanjian kemitraan, batas 8%, BPJS/asuransi, izin dompet, DPIA/PDP, KBLI/PSE.
6. Kunci provider dan formulir toko aplikasi.
7. Persetujuan aktivasi refund otomatis dan kalibrasi ambang.
