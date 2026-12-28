# Verification — format berkas

Satu berkas per TASK-ID, ditulis **VERIFIER**, bukan penulisnya (`AGENTS.md` §14.11). Verdict
`PASS` adalah satu-satunya cara sebuah task boleh menjadi `COMPLETE` (§17.4). Builder tidak pernah
menandatangani task-nya sendiri.

Nama berkas: `<TASK-ID>.md`.

## Field pembuka (dibaca mesin dan manusia)

```yaml
verifier: <nama agent/alat, sebutkan model bila subagent>
verified_at: <YYYY-MM-DD>
commit_under_test: <sha> `<subject commit>`
parent_commit: <sha>
verdict: PASS | FAIL
scope: <berkas dan rentang yang diperiksa>
read_only: yes — tidak ada berkas terlacak yang diubah, tidak ada commit/push
declarations: <n> = <n>, missing 0, extra 0 (set-diff tingkat nama, bukan sekadar jumlah sama)
line_counts: <asal> → <a>, <b>, <c> (semua ≤ 300)
body_lines: <n> = <n>, identik dan berurutan (md5 cocok)
gate: `<keluaran gate>` exit <kode> pada <sha>
mutation: <mutasi yang diterapkan, dan galat yang muncul>
```

## Isi wajib

- **Perintah yang dijalankan**, apa adanya, beserta exit code. Verifier menjalankan ulang perintah
  yang diklaim builder, bukan mengutip keluarannya (§16.2).
- **Satu mutasi** untuk setiap test jalur uang baru, dan satu mutasi per skenario baru pada work
  yang menyentuh lebih dari satu aktor (§14.11, §15.8). Mutasi yang tidak memerahkan apa pun berarti
  test-nya tidak mengukur apa-apa.
- **Sampel tabel Claims** yang diperiksa ulang, dengan hasilnya.
- **Party matrix** untuk task multi-aktor (§15.7).
- **Discrepancies**, bila ada: tulis apa adanya walaupun verdict akhirnya `PASS`. Perbedaan
  penyajian yang tidak mengubah identitas task tetap dicatat.

## Yang tidak boleh

- Menandatangani task yang belum dijalankan sendiri.
- Menyalin keluaran builder sebagai bukti.
- Verdict `PASS` untuk task yang test-nya tidak punya mutasi yang bisa menggagalkannya.

