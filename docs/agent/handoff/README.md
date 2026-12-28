# Handoff — format berkas

Permintaan lintas area antar agent. Satu berkas per permintaan, **append-only**: jangan menyunting
atau menghapus berkas milik agent lain (`AGENTS.md` §14.8).

Nama berkas: `<YYYYMMDDTHHMMZ>-<dari>-to-<ke>.md`, contoh:
`20261228T0226Z-lead-to-owner-wave2-proposal.md`.

## Format

```markdown
# Handoff — <dari> → <ke>

- dari: <agent pengirim>
- ke: <agent/area penerima>
- dibuat: <YYYY-MM-DDTHH:MMZ>
- topik: <satu baris>
- menunggu: <tindakan konkret yang diminta>

## Konteks

Mengapa ini tidak bisa diselesaikan di area pengirim.

## Yang diminta

1. <langkah bernomor, dengan path berkas dan perintah bila ada>

## Bukti yang sudah ada

- `<perintah>` → exit <kode>, <ringkasan keluaran>
- evidence: `docs/task-evidence/<TASK-ID>.md`
```

## Aturan

- Handoff menulis **permintaan**, bukan langsung mengubah berkas area lain. Builder hanya menyunting
  areanya sendiri (§14.3).
- Perubahan API wajib memperbarui kontrak dan mengirim handoff ke setiap area pemakai pada ronde yang
  sama (§14.8).
- Handoff bukan pengganti bukti: yang diminta tetap harus diverifikasi penerimanya.

