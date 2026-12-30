# Backup and restore readiness audit

**Status:** Source audit on 2026-12-30. No production backup, credentials, or destructive restore was executed.

## Backup wiring
- `scripts/backup-db.ps1:1-7` accepts DB and backup destinations; `:15-27` runs compressed custom-format `pg_dump`, encrypts with OpenSSL using `BACKUP_PASSPHRASE`, removes plaintext, uploads to S3, and checks exit codes.
- Local cleanup retains encrypted files for 3 days (`scripts/backup-db.ps1:29-30`). This is VERIFIED static wiring, not proof of an operational retention policy.
- `docs/backup-restore-2026.md:3-8` describes daily dump/WAL, S3 cross-region replication, retention and encryption targets. Runtime schedule and S3 policy are UNKNOWN.

## Restore and migration-on-empty
- `scripts/chaos/restore-drill.ps1:39-76` removes a restore container, enumerates source tables/counts, creates a fresh PostGIS container, and waits for readiness.
- `scripts/chaos/restore-drill.ps1:78-110` creates a target DB, runs `pg_restore --no-owner --no-acl --exit-on-error`, compares row counts/object counts/extensions/PostGIS.
- `scripts/chaos/restore-drill.ps1:112-140` records measured `rto_s`, restore duration, failures and verdict to an evidence JSON, then removes the restore container unless `-Keep` is supplied.
- Migration-on-empty is NOT_RUN in this audit: the restore drill restores the dump but does not invoke the repository migration command against the fresh database.
- Restore drill execution is NOT_RUN in this audit. Historical `docs/backup-restore-2026.md:75-81` and `docs/security/backup-restore-probe-2026-09-15.md:1-30` are prior evidence records, not rerun proof for this round.

## CI/schedule and smoke
- `.github/workflows/testing-ops.yml:4-11` has a weekly scheduled CI trigger, but inspected workflow references do not establish that it runs backup/restore.
- Production workflow contains a temporary backup path (`.github/workflows/production.yml:1043-1046`), but production execution is out of scope and was not run.
- Smoke query execution and a current automated backup schedule are UNKNOWN/NOT_RUN.

## RTO/RPO and 3-2-1-1-0
- Existing document states targets RTO <30 minutes and RPO <24 hours or <5 minutes with WAL/PITR (`docs/backup-restore-2026.md:56-62`). These are documented targets, not measurements from this audit.
- No measured RTO/RPO is asserted here. 3-2-1-1-0 compliance is UNKNOWN: repository docs mention S3/cross-region and encryption, but no current evidence proves three copies, two media, one offsite, one offline/immutable, and zero restore errors.

## Claims table
| Claim | Label | Source |
|---|---|---|
| Backup script encrypts and uploads dump, then removes plaintext | VERIFIED static | `scripts/backup-db.ps1:15-27` |
| Restore drill performs fresh-container restore and row/object checks | VERIFIED static | `scripts/chaos/restore-drill.ps1:58-110` |
| Restore succeeded in this round | NOT_RUN | No restore command executed |
| RTO/RPO values measured in this round | UNKNOWN | Prior documents were not rerun |
| 3-2-1-1-0 target is proven | UNKNOWN | No current multi-copy/immutability evidence |

party_matrix: N/A — backup/restore infrastructure audit, no product state transition.
claims_table: PRESENT
updated_at: 2026-12-30
