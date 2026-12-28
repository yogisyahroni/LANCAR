# Claims — format berkas

Setiap TASK-ID yang sedang dikerjakan punya satu berkas di sini, dan satu TASK-ID hanya boleh
punya satu claimant (`AGENTS.md` §14.4). Klaim tanpa commit dalam satu ronde menjadi batal.

Nama berkas: `<TASK-ID>.md` (mis. `LB-012.md`, `WP-00.md`).

## Format

```markdown
# Claim — <TASK-ID>

- task: <judul singkat + berkas/lingkupnya>
- owner: <nama agent yang tercatat di tim>
- area: <A|B|C|D|E|F|LEAD>          # peta area §14.3
- opened: <YYYY-MM-DD (zona waktu agent)>
- source_lines: <jumlah baris berkas sumber, bila pemecahan>
- tags: [REVIEW:money|authz|pii|migration]   # hanya bila menyentuh salah satunya

## Kenapa area ini dan kenapa owner ini

Alasan pemilihan area dan claimant, termasuk benturan berkas bersama.

## Rencana pembagian

Tabel berkas hasil beserta rentang baris sumber, bila task memecah berkas.

## Pembaca atau pemakai yang terdampak

Test, skrip, atau layanan lain yang membaca berkas ini dan harus ikut disesuaikan.
```

## Aturan

- Jangan menandai task `COMPLETE` di sini; status task ada di evidence (`docs/task-evidence/`).
  Builder hanya boleh meninggalkan status `PARTIAL` dengan `unproven_requirements` (§17.4).
- Berkas ini mencatat **niat dan lingkup**, bukan hasil. Hasil dan bukti ada di evidence.
- Perubahan berkas yang menyentuh uang, authz, PII, atau migrasi wajib bertag `[REVIEW:...]` dan
  berkas antreannya ditulis di `docs/agent/review-queue/` (§14.10).

