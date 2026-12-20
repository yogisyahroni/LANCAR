---
task_id: UX-PRF-1-2-5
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
# UX-PRF-1/2/5 — Tombol mati, Color.Gray mentah, konfirmasi destruktif

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.16, backlog #10.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Hasil per sub-task

### UX-PRF-1 — Tombol mati "Riwayat" (PaymentMethods)
✅ Selesai di `docs/task-evidence/UX-FOOD-2-UX-GLOB-4.md`: tombol `onClick = {}`,
`enabled = false` dihapus karena tidak ada layar ledger wallet yang bisa dituju
(jangan menampilkan fitur yang tidak ada).

### UX-PRF-2 — `Color.Gray` mentah (BusinessScreen)
5 pemakaian diganti token: label section ("FOTO BARANG", "DETAIL BARANG",
"PENGIRIMAN"), ikon placeholder, dan teks "Ketuk untuk mengambil foto" →
`MaterialTheme.colorScheme.onSurfaceVariant`. Verifikasi: `grep -c "Color.Gray"
BusinessScreen.kt` = 0.

### UX-PRF-5 — Konfirmasi aksi destruktif
- **Hapus alamat** (`profile/AddressBookScreen.kt`): sebelumnya
  `onDelete = { viewModel.deleteAddress(address.id) }` langsung tanpa konfirmasi.
  Kini `pendingDeleteAddress` → `AlertDialog` "Hapus alamat?" dengan echo label
  alamat, tombol **Hapus** (error color) dan **Batal**.
- **Withdraw**: sudah ada 2-step confirmation bawaan (`WithdrawDialog.kt`
  komentar desain baris 90: "2-Step Confirmation", state `showConfirm`) —
  diverifikasi, tidak perlu perubahan. Verifikasi PIN/biometrik global
  (`LocalDeviceSecurityManager`) adalah hardening lintas-aksi terpisah dan
  dicatat sebagai follow-up opsional, bukan bagian task ini.

## Verifikasi (terukur)

```
grep -c "Color.Gray" ui/screens/business/BusinessScreen.kt → 0
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 3m 9s
```

## Cakupan & follow-up

- Konfirmasi hapus memerlukan verifikasi runtime manual dengan data alamat —
  UI dialog statis, jalur ViewModel tidak berubah (regresi rendah).
