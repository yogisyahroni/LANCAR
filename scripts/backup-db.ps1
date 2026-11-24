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
if ($LASTEXITCODE -ne 0) { throw "pg_dump failed" }

$encFile = "$backupFile.enc"
openssl enc -aes-256-cbc -salt -in $backupFile -out $encFile -pass env:BACKUP_PASSPHRASE
if ($LASTEXITCODE -ne 0) { throw "encryption failed" }
Remove-Item $backupFile

if ($S3Bucket) {
  aws s3 cp $encFile "$S3Bucket/$timestamp/tembus.dump.enc"
  if ($LASTEXITCODE -ne 0) { throw "s3 upload failed" }
}

# Cleanup lokal: simpan 3 hari
Get-ChildItem $BackupDir -Filter "*.enc" | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-3) } | Remove-Item -Force

Write-Host "Backup selesai: $encFile"