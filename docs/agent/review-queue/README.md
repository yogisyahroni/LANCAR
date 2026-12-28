# Review queue — format berkas

Antrean ini berisi perubahan yang **sudah boleh berada di `staging` tetapi belum boleh ke
produksi** sampai pemilik membersihkannya (`AGENTS.md` §14.10). Agent tidak berwenang mencabut
entri; yang boleh adalah pemilik, setelah VERIFIER menandatangani
`docs/agent/verification/<TASK-ID>.md`.

Ringkasan seluruh antrean untuk satu sesi tinjauan dibangkitkan skrip:

```bash
python scripts/review_digest.py          # menulis docs/agent/REVIEW-DIGEST.md
python scripts/review_digest.py --check  # gagal bila digest tidak sesuai antrean
```

## Dua format yang dibaca parser

Antrean ini tumbuh dalam dua masa, dan **keduanya sah**. `scripts/review_digest.py` membaca
keduanya; jangan menyatukan format lama hanya demi kerapian, karena riwayatnya menempel pada
berkasnya.

### Format 1 — entri lama (2026-12-26 dan 2026-12-27)

```markdown
# REVIEW — <judul kejadian>

**Tag:** `[REVIEW:authz]`
**Tanggal:** <YYYY-MM-DD>
**Pemicu:** <mengapa perubahan ini masuk antrean>

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `path/berkas.go` | <apa yang berubah, sebutkan penegaknya> |
```

### Format 2 — entri bertanda TASK-ID (penanda LB-*, WP-*)

```markdown
# Review queue — <TASK-ID>

- task: <TASK-ID> <judul>
- tags: [REVIEW:authz]
- reason: <apa yang berubah dan apa yang harus dipastikan verifier — bukan sekadar "masih ada">
- evidence: docs/task-evidence/<TASK-ID>.md
```

## Aturan

- Nama berkas: `<TASK-ID>.md` atau `<YYYY-MM-DD>-<topik>.md`.
- `reason` wajib menyebut **penegak** yang harus diperiksa ulang (daftar peran, pemeriksaan
  kepemilikan, kunci idempotency), bukan hanya "berkas dipindah".
- Entri tanpa `reason`/ringkasan dianggap belum siap ditinjau; skrip digest akan menandainya.
- Entri yang buktinya tidak ada harus dilengkapi atau dihapus penulisnya, bukan dibiarkan.

