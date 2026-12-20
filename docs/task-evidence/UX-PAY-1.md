---
task_id: UX-PAY-1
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
# UX-PAY-1 — Deteksi sukses pembayaran via status server

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` §2.7 (Payment), backlog #1.
**Status:** COMPLETE (task-local verification)
**Tanggal:** 2026-12-08

## Masalah (dari audit)

`PaymentWebView.shouldOverrideUrlLoading` memicu "sukses" dengan substring mentah:
`loadedUrl.contains("/success") || loadedUrl.contains("/finish")`. Substring di
query (`?redirect=/success`) atau path mirip (`/checkout/successfully`) ikut
memicu verifikasi; gateway yang tidak me-redirect ke path tersebut membuat user
terjebak di WebView tanpa jalur cek status.

## Prinsip yang dipertahankan

- Server tetap satu-satunya sumber kebenaran lunas. Sebelum perubahan ini pun
  `onPaymentSuccess` hanya memanggil `viewModel.verifyPayment(orderId)` yang
  menanyakan `confirmCustomerPayment` dan menurunkan `Paid` lewat
  `PackageOrderFlowPolicy.paymentOutcome` — tidak ada jalur "lunas dari URL".
- Perubahan memperketat **pemicu** dan menambah **jalur pemulihan manual**.

## Perubahan

1. **Baru** `ui/screens/payment/PaymentRedirectPolicy.kt`:
   - Hanya `https` atau skema deep-link app `tembus` yang dipertimbangkan.
   - Marker selesai = **segmen path terakhir** ∈ {success, finish, complete, done}
     (fallback authority untuk `tembus://order/success`).
   - Murni `java.net.URI` (tanpa dependensi Android) agar unit-testable tanpa Robolectric.
2. **`PaymentScreen.kt`**:
   - WebView memakai `PaymentRedirectPolicy.isPaymentFinishUrl` (substring mentah dihapus).
   - State `Ready` dirender `PaymentSessionView`: WebView + bar bawah dengan tombol
     **"Cek status pembayaran"** (`payment_manual_verify_button`, `criticalAction`,
     tinggi 48dp) → `viewModel.verifyPayment(orderId)`. Gateway dengan path
     selesai non-standar tidak lagi membuat user terjebak.

## Unit test

`app/src/test/java/com/tembus/customer/ui/screens/payment/PaymentRedirectPolicyTest.kt` — 7 kasus:

| Kasus | Hasil |
|---|---|
| path berakhir `/success` (https) | finish ✔ |
| marker finish/complete/done | finish ✔ |
| substring di query/fragment (`?redirect=/success`) | ditolak ✔ |
| path mirip (`/checkout/successfully`, `/unsuccessful`) | ditolak ✔ |
| http / javascript / ftp | ditolak ✔ |
| deep link `tembus://order/success`, `TEMBUS://payment/finish` | finish ✔ |
| null/blank/malformed/root path | ditolak ✔ |

## Verifikasi (terukur)

```
./gradlew :app:testDebugUnitTest --tests "com.tembus.customer.ui.screens.payment.*"
BUILD SUCCESSFUL in 7m 54s
PaymentRedirectPolicyTest  tests=7 failures=0 errors=0
PaymentResumePolicyTest    tests=2 failures=0 errors=0 (regression — tetap hijau)
```

Hasil XML: `app/build/test-results/testDebugUnitTest/TEST-com.tembus.customer.ui.screens.payment.*.xml`
(tanggal run 2026-12-08T16:06Z).

## Cakupan & follow-up

- Runtime end-to-end dengan gateway asli memerlukan kredensial provider
  (owner-only) — dicatat sebagai release follow-up, bukan syarat task (kontrak
  global §10). Verifikasi task-local: policy + jalur manual + unit test.
- UX-PAY-2 (lanjutkan pembayaran tertunda) dikerjakan terpisah.
