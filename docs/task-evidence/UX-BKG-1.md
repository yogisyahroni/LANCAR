---
task_id: UX-BKG-1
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
# UX-BKG-1 — Integrasi Address Book ke booking

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.4, backlog #4.
**Status:** COMPLETE (task-local verification) — temuan audit [SUSPECTED] terverifikasi; sebagian besar **sudah terimplementasi**, gap kecil ditambah.
**Tanggal:** 2026-12-08

## Hasil verifikasi (bukti kode)

Integrasi Address Book → booking **sudah lengkap end-to-end** sebelum task ini:

| Lapisan | Bukti |
|---|---|
| Data | `CustomerAddress` punya `usage_count`, `last_used_at`, `is_favorite`, `kind` (`data/model/CustomerModels.kt:434`) |
| ViewModel | `BookingViewModel.loadAddressBook()` memuat alamat; `selectSavedAddress(savedAddress, asPickup)` membuat `BookingAddressPoint(source = SAVED)` (baris ~424); `saveAddressAndSelect(...)` menyimpan lalu memakai; auto-init aggregator dari address book (`initializeAggregatorFromAddressBook`) |
| UI | `LocationInputSheet` (`booking/BookingComponents.kt:1526`) merender section **"Alamat tersimpan"** sebagai chip → `onSavedAddressSelected` → `BookingModalSheets.kt:77/125` → `viewModel.selectSavedAddress` |
| Recipient | Nama penerima terisi otomatis dari `contactName` alamat tersimpan |

Temuan audit yang tersisa dan **ditambahkan** pada task ini: chip alamat tersimpan
belum diurutkan berdasar relevansi ("alamat terakhir dipakai" tidak tampil duluan).

## Perubahan

1. **Baru** `booking/SavedAddressOrdering.kt` — policy murni: favorit dulu →
   `last_used_at` terbaru (leksikografis ISO-8601) → `usage_count` tertinggi.
   Tanpa state baru; memakai data yang sudah dilacak server.
2. `BookingModalSheets.kt` — filter pickup/destination sheet kini melewati
   `SavedAddressOrdering.sort(...)` sebelum render chip.
3. **Baru** `SavedAddressOrderingTest.kt` — 4 kasus.

## Unit test (terukur)

```
./gradlew :app:testDebugUnitTest --tests "...SavedAddressOrderingTest" --tests "...payment.*"
BUILD SUCCESSFUL in 5m 39s
SavedAddressOrderingTest tests=4 failures=0 errors=0
PaymentRedirectPolicyTest tests=7 failures=0 errors=0 (regression)
```

Kasus test: favorit di atas; terakhir dipakai di atas yang lama/tanpa usage;
usageCount pemecah seri; daftar asli tidak termutasi.

## Cakupan & follow-up

- Verifikasi runtime alamat tersimpan memerlukan akun dengan alamat tersimpan di
  staging — dicatat sebagai QA follow-up; logika pemesanan tercakup unit test.
