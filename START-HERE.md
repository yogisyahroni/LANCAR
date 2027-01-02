# START HERE (WP-46)

Panduan singkat untuk agent baru agar tidak memenuhi jendela konteks sebelum bekerja.
Aturan lengkap ada di `AGENTS.md` (terutama bagian 14 sampai 18) dan
`docs/agent/CORE-CONTRACT.md` bila ada.

## 1. Baca yang perlu saja

1. `AGENTS.md` bagian 0, 14, 15, 16, 17, 18.
2. Blok `STATE` paling atas di `docs/goals/GOAL-FIX-ALL-PROGRESS-lead.md` (atau berkas
   progres agent yang sedang aktif). Riwayat lama ada di `docs/goals/archive/`.
3. Klaim aktif di `docs/agent/claims/` dan work package di `docs/agent/packs/` bila ada.
4. Isi dokumen besar hanya per bagian (`grep`/offset), bukan seluruhnya.

## 2. Ukur diet konteks

`scripts/context-budget.py` memperkirakan token (sekitar 4 karakter per token) tanpa
mencetak isi file:

```bash
python scripts/context-budget.py AGENTS.md docs/agent/CORE-CONTRACT.md \
  docs/goals/GOAL-FIX-ALL-PROGRESS-lead.md --max-tokens 25000
```

- Exit 0: dalam anggaran.
- Exit 1: "budget exceeded", pecah bacaan atau minta ringkasan STATE.
- Exit 2: path tidak ditemukan.

Aturan anggaran: mulai kerja dengan beban baca sekitar 25k token atau kurang; simpan
keputusan di berkas (STATE, evidence, handoff), bukan di percakapan. Setelah kompaksi,
muat ulang hanya STATE, klaim, dan ringkasan `AGENTS.md`.

## 3. Urutan kerja minimum

1. Cek `git status --short` dan klaim TASK-ID di `docs/agent/claims/`.
2. Tulis test gagal dulu, perbaikan, test regresi.
3. Jalankan `make test`, `make lint`, `python scripts/tasks/validate_task_evidence.py`.
4. Perbarui evidence dan STATE, lalu commit per item dan push ke `staging`.
5. Closing graphify/vault dan laporan ronde mengikuti `AGENTS.md` bagian 17.
