# Branch Cleanup — TEMBUS (HYGIENE-2026-004)

## Audit Script

```powershell
# List branches already merged into staging
git branch -r --merged origin/staging | Where-Object { $_ -notmatch 'staging|main|HEAD' }
```

## Action Items
- [ ] Audit branch merged (feat/*, agent/*).
- [ ] Hapus branch yang sudah merged ke staging (manual approval).
- [ ] Dokumen branch strategy (feature/<TASK-ID>, fix/<issue>, chore/<task>).
- [ ] Evidence: branch list before/after.

## Catatan
- Jangan hapus branch tanpa verifikasi merge. Gunakan script audit dulu.