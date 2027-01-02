# Backup & Restore — TEMBUS (REL-2026-005)

## Strategi
- Backup harian: pg_dump (custom format) + WAL archiving untuk point-in-time recovery.
- Storage: S3 (cross-region replication ke Singapore).
- Retention: 7 harian, 4 mingguan, 12 bulanan.
- Enkripsi: AES-256 (pg_dump + openssl atau S3 SSE).

## Backup Script (PowerShell)

Lokasi: `scripts/backup-db.ps1`

```powershell
# scripts/backup-db.ps1
param(
  [string]$DbHost = "localhost",
  [int]$DbPort = 5432,
  [string]$DbName = "tembus",
  [string]$DbUser = "postgres",
  [string]$BackupDir = "E:\backups\tembus",
  [string]$S3Bucket = "s3://tembus-backups"
)

$ErrorActionPreference = "Stop"
$timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
$backupFile = Join-Path $BackupDir "tembus_$timestamp.dump"
New-Item -ItemType Directory -Force -Path $BackupDir | Out-Null

$env:PGPASSWORD = $env:POSTGRES_PASSWORD
& pg_dump -h $DbHost -p $DbPort -U $DbUser -Fc -Z 9 -f $backupFile $DbName

# Enkripsi
$encFile = "$backupFile.enc"
openssl enc -aes-256-cbc -salt -in $backupFile -out $encFile -pass env:BACKUP_PASSPHRASE
Remove-Item $backupFile

# Upload ke S3
aws s3 cp $encFile "$S3Bucket/$timestamp/tembus.dump.enc"

# Cleanup lokal (simpan 3 hari)
Get-ChildItem $BackupDir -Filter "*.enc" | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-3) } | Remove-Item

Write-Host "Backup selesai: $encFile"
```

## Restore Drill Procedure

1. Provision DB baru (tembus_restore_check).
2. Download backup terakhir dari S3.
3. Dekripsi: `openssl enc -d -aes-256-cbc -in tembus.dump.enc -out tembus.dump -pass env:BACKUP_PASSPHRASE`
4. Restore: `pg_restore -h localhost -p 5432 -U postgres -d tembus_restore_check -Fc tembus.dump`
5. Verifikasi: row count tabel kritis (orders, courier_locations, ledger) vs produksi.
6. Catat RTO (waktu dari start sampai DB ready).
7. Drop DB restore_check.

## Target RTO/RPO
- RTO: < 30 menit (restore + verify).
- RPO: < 24 jam (daily backup) atau < 5 menit (dengan WAL archiving + PITR).

## Target 3-2-1-1-0

- **3** salinan: produksi + dua backup terpisah (mis. S3 cross-region + salinan offline).
- **2** media penyimpanan berbeda: disk VPS/SSD dan object storage.
- **1** salinan di luar lokasi (offsite, region lain).
- **1** salinan immutable/offline (object lock atau media WORM) agar ransomware tidak menghapus semua.
- **0** error saat restore drill diverifikasi (checksum/row count cocok).

## Restore Drill Linux (WP-42)

Skrip: `scripts/chaos/restore-drill.sh`.

```bash
BACKUP_FILE=/path/tembus.dump \
PGHOST=localhost PGPORT=5432 PGUSER=postgres PGPASSWORD=... \
bash scripts/chaos/restore-drill.sh
```

Langkah skrip:

1. Membuat database sementara dan memulihkan `pg_restore` custom-format.
2. Menjalankan migrasi goose (`-allow-missing`) pada database hasil restore.
3. Smoke query: memastikan tabel inti ada (`orders`, `users`, `payments`,
   `ledger_entries`, `order_events`, `courier_locations`, `goose_db_version`) dan
   menghitung barisnya.
4. Menjalankan migrasi goose pada database kosong dengan `TZ`/`PGTZ` `Asia/Jakarta`
   (sesi non-UTC).
5. Mencetak `RTO_SECONDS` dan `RPO_SECONDS` lalu menghapus database sementara.
6. Gagal bila RTO > `RTO_MAX_SECONDS` (default 1800) atau RPO > `RPO_MAX_SECONDS`
   (default 86400).

Job CI terjadwal: `restore-drill` di `.github/workflows/testing-ops.yml` (mingguan
Senin 19:00 UTC + `workflow_dispatch`), mandiri tanpa tunnel staging dan tanpa secret.
Job membuat backup contoh sintetis, lalu menjalankan skrip di atas pada service
PostgreSQL 15 + PostGIS.

## Point-in-Time Recovery (PITR)
- Aktifkan WAL archiving: `archive_mode = on`, `archive_command = 'aws s3 cp %p s3://tembus-wal/%f'`.
- Restore ke titik waktu tertentu via `recovery_target_time`.

## Checklist
- [ ] Backup script terpasang di cron/Task Scheduler (harian 02:00).
- [ ] S3 bucket dengan versioning + lifecycle policy.
- [ ] Restore drill dilakukan dan RTO dicatat (target < 30 min).
- [ ] Alert jika backup gagal (monitoring).
- [ ] Dokumen restore runbook di `docs/`.

## Catatan Keamanan
- Passphrase backup di secret manager, bukan di script.
- Jangan commit passphrase.
- Test restore secara berkala (bulanan).
## Drill Result (2026-11-23)

- pg_dump: exit 0, 1.09s, 2.17 MB (custom format, -Z 9).
- pg_restore ke tembus_restore_check: exit 0, 4.87s.
- Row count verification (prod vs restore): orders 230/230, users 126/126, payments 147/147, ledger_entries 54/54, order_events 208/208, courier_locations 0/0. MATCH.
- Total RTO: ~6s (dump + restore). Target < 30 min: PASS.
- Cleanup: restore DB dropped, temp dump removed.
