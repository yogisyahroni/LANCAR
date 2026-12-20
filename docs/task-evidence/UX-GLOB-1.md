---
task_id: UX-GLOB-1
status: COMPLETE

# frontmatter_added_retroactively: 2026-12-20 — status disalin dari badan dokumen, bukan diverifikasi ulang.

reality_2026_003: PARTIAL
reality_2026_011: PARTIAL
implementation_ref: NONE
tests: PARTIAL
integration: PARTIAL
e2e: PARTIAL
migration: N/A
migration_na_reason: "Tidak ada perubahan skema yang diklaim berkas ini."
observability: PARTIAL
security_privacy: PARTIAL
rollback_recovery: NOT_RUN
task_scope_external_proof_required: false
external_runtime_validation: PARTIAL
unproven_requirements: "Lihat bagian bukti di badan dokumen; berkas ini tidak memisahkan secara eksplisit mana yang terbukti dan mana yang belum."
known_blockers: "Tidak dicatat sebagai blocker terpisah di berkas ini."
locally_actionable_remaining: "Lihat badan dokumen; sisa pekerjaan disebut dalam narasi, bukan sebagai daftar terpisah."
unblock_condition: "Tidak dinyatakan."
dependency_chain_blocked: false
next_eligible_task: NONE
updated_at: 2026-12-20
---
# UX-GLOB-1 — Ramp tipografi: floor 11sp seluruh UI customer

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §3.1, backlog #2.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (terukur)

Distribusi `fontSize` sebelum perubahan (seluruh `ui/`):

| sp | Jumlah |
|----|--------|
| 7  | 3 |
| 8  | 15 |
| 9  | 47 |
| 10 | 91 |
| 11 | 131 |
| 12 | 249 |
| 13 | 144 |
| 14 | 118 |
| … | … |

±156 teks di bawah floor Material 3 (caption 11–12sp), dipakai untuk informasi
inti (saldo, status order, rating, badge).

## Perubahan

Sweep mekanis terpandu di `android-app-customer/app/src/main/java/com/tembus/customer/ui/`:

- `fontSize = 7.sp | 8.sp | 9.sp` → `fontSize = 11.sp`
- `fontSize = 10.sp` → `fontSize = 12.sp`
- `lineHeight = 8.sp` → `lineHeight = 14.sp` (1 kasus, badge Home — cegah clipping)

Ramp hasil: floor caption 11sp, meta 12sp, body 14sp, title 15–20sp (nilai ≥11 tidak diubah).

## Verifikasi (terukur)

```
grep -rE "fontSize = [789]\.sp|fontSize = 10\.sp" ui/  → 0 hasil
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 5m 7s
```

## Cakupan & follow-up

- Verifikasi visual runtime (tampilan pill/badge yang lebih besar) dicatat sebagai
  QA visual follow-up — task ini adalah task tipografi, acceptance-nya floor + kompilasi.
- Konten yang semula 7sp kini 11sp dapat memicu wrap di tile sempit; `maxLines=1`
  + ellipsis sudah dipasang di tile (terverifikasi di `TembusHomeServiceTile`).
