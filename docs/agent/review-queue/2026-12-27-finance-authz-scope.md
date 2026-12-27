# [REVIEW:money][REVIEW:authz] Aksi pencairan uang dibatasi ke peran pemegang kas

- **Tanggal:** 2026-12-27 (UTC)
- **Area:** D (admin-service)
- **Klasifikasi review:** money, authz
- **Berkas yang berubah:**
  - `backend/admin-service/src/routes/admin.routes.ts`
  - `backend/admin-service/src/financeRouteAuthz.test.ts` (baru)
  - `docs/bug-sweep/BUG-FINANCE-AUTHZ-SCOPE-001.md` (baru)
  - `docs/PRODUCTION-READINESS-MATRIX.md`

## Apa yang berubah

`admin.routes.ts:20` memasang satu gate selebar prefix `/admin` dengan tujuh peran, termasuk
`cs_agent` dan `zone_manager`. Gate itu menjawab "apakah ini staf admin", bukan "apakah orang ini boleh
memindahkan uang". Empat rute mutasi pencairan tidak memperketatnya sendiri — tiga hanya menambah
`requireTotp`, dan `PUT merchant-settlements/configs` bahkan bergantung pada `requireTotp` saja:

| Metode + path | Sekarang |
|---|---|
| `POST /admin/finance/payout-requests/:id/review-action` | `requireRole(['super_admin','finance_admin'])` |
| `PATCH /admin/finance/payout-requests/:id` | idem |
| `PATCH /admin/finance/payouts/:id` | idem |
| `PUT /admin/finance/merchant-settlements/configs` | idem |
| `PATCH /admin/finance/payout-accounts/:id` | idem (temuan sapuan kedua) |
| `POST /admin/finance/payouts/dispatch-approved` | idem (temuan sapuan kedua) |
| `POST /admin/finance/payouts/reconcile` | idem (temuan sapuan kedua) |
| `PATCH /admin/finance/merchant-settlements/merchants/:merchantId/verify-bank` | idem (temuan sapuan kedua) |
| `PATCH /admin/courier-incentive-campaigns/:id` | idem (temuan sapuan ketiga) |
| `PATCH /admin/driver-penalties/:penaltyId/appeal` | `requireRole(['super_admin','ops_admin','finance_admin'])` |
| `POST /admin/vouchers` | `requireRole(['super_admin','finance_admin'])` |
| `PATCH /admin/vouchers/:id` | idem |
| `DELETE /admin/vouchers/:id` | idem |

Tiga belas rute, bukan empat. Tiga sapuan berturut-turut masing-masing menemukan sisa: sapuan pertama
membaca nama `finance|payout|settlement` (4 rute), sapuan kedua memeriksa **setiap** rute mutasi di
permukaan itu (4 lagi), sapuan ketiga memperluas kosakata ke insentif/denda/voucher (5 lagi).

Empat rute sengketa **sengaja tidak** dikunci: status, assign, chats, upload adalah kerja meja layanan
pelanggan. `PATCH /admin/disputes/:id/resolve` — yang menentukan hasil uang sengketa — tetap
ber-`requireRole(['super_admin','ops_admin'])` + `requireTotp`. Kedua sisi itu dijaga test.

`requireTotp` dan `requireIdempotencyKey` yang sudah ada dipertahankan — perbaikan authz tidak boleh
melepas pertahanan lain. Urutannya `requireRole` sebelum `requireTotp`, supaya permintaan yang ditolak
peran tidak lebih dulu meminta TOTP.

## Mengapa controller tidak dihitung sebagai penjaga

`reviewCourierPayoutRequestAction` (`financePayouts.controller.ts:784`) dan `updatePayoutStatus`
(`:966`) hanya memvalidasi bentuk input lalu menulis. `req.user` di berkas itu dipakai untuk **audit**
(`actorId`, `actorRole` di `:50,1018,1315`), bukan otorisasi. Jadi klaim "handler sudah menjaga" salah.

## Bukti yang dijalankan

1. **Merah lebih dulu** — `npx jest src/financeRouteAuthz.test.ts`:

```
● membatasi /admin/finance/payouts/:id ke peran pemegang uang
  Expected substring: "requireRole"
  Received string: "adminRoutes.patch('/admin/finance/payouts/:id', requireTotp,
  requireIdempotencyKey('admin.payout.status'), (req, res) => controllers.updatePayoutStatus(req, res));"
```

2. **Bug di test saya sendiri, ditemukan sebelum dipercaya.** Versi pertama mencocokkan path saja,
   sehingga `PUT` (mutasi) tertukar dengan `GET` baca-saja pada `merchant-settlements/configs` —
   test yang akan meloloskan mutasi uang yang justru menjadi sasarannya. Helper kini mencocokkan
   metode **dan** path; merah yang tersisa tepat pada empat rute mutasi.

3. **Hijau sesudah perbaikan:**

```
npx jest src/financeRouteAuthz.test.ts   Tests: 25 passed, 25 total
npx tsc --noEmit                          exit 0
npx jest src/platformHardeningContract.test.ts \
         src/merchantOnboardingLifecycleContract.test.ts \
         src/merchantCatalogModerationContract.test.ts \
         src/merchantEnforcementContract.test.ts          Tests: 27 passed
```

## Yang tidak diklaim

- **Sapuan menyeluruh `admin.routes.ts` belum dijalankan** (`NOT_RUN`). Empat rute di atas ditemukan
  dengan membaca rute yang memuat `finance|payout|settlement|refund|reconcil`, bukan dengan alat yang
  menjamin kelengkapan. Rute uang lain dengan pola sama bisa saja belum tertangkap.
- Perilaku runtime terhadap database nyata tidak dijalankan; test ini mengunci bentuk registrasi rute.
- Skenario multi-pihak level 2/3 untuk pencairan tetap `NOT_RUN`.
