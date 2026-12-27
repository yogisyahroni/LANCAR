# BUG-FINANCE-AUTHZ-SCOPE-001 — aksi pencairan uang terbuka ke peran layanan

**Status:** DIPERBAIKI 2026-12-27 (`staging`) · **Prioritas:** P0 (uang + authz)
**Permukaan:** `backend/admin-service/src/routes/admin.routes.ts`
**Label bukti:** VERIFIED (dibaca dan dijalankan pada commit yang sama)

---

## Temuan

`admin.routes.ts:20` memasang satu gate selebar prefix:

```ts
adminRoutes.use('/admin', requireAuth, requireRole([
  'super_admin', 'ops_security', 'ops_admin', 'finance_admin',
  'finance', 'cs_agent', 'zone_manager',
]));
```

Tujuh peran itu adalah gate **kasar**: ia menjawab "apakah ini staf admin", bukan "apakah orang ini
boleh memindahkan uang". Rute uang seharusnya memperketatnya sendiri. Empat rute tidak melakukannya —
ketiganya hanya menambah `requireTotp`, dan satu bahkan tanpa itu:

| Metode + path | Baris | Masalah |
|---|---|---|
| `POST /admin/finance/payout-requests/:id/review-action` | 279 | approve/reject pencairan kurir, tanpa `requireRole` |
| `PATCH /admin/finance/payout-requests/:id` | 280 | ubah status permintaan pencairan, tanpa `requireRole` |
| `PATCH /admin/finance/payouts/:id` | 288 | ubah status pencairan jadi `completed`/`failed`, tanpa `requireRole` |
| `PUT /admin/finance/merchant-settlements/configs` | 301 | ubah konfigurasi settlement merchant, tanpa `requireRole` |

Akibatnya `cs_agent` (agen layanan pelanggan) dan `zone_manager` (pengelola zona) dapat menyetujui
pencairan, menandai pencairan sebagai selesai, dan mengubah konfigurasi settlement — sepanjang mereka
lolos TOTP.

## Kenapa controller tidak menyelamatkan

Diperiksa dan **tidak** ada pemeriksaan peran di dalam handler:

- `reviewCourierPayoutRequestAction` — `controllers/financePayouts.controller.ts:784`. Memvalidasi
  `action` dan panjang `reason`, lalu langsung `BEGIN` dan menulis.
- `updatePayoutStatus` — `controllers/financePayouts.controller.ts:966`. Memvalidasi daftar status,
  lalu `UPDATE payout_records`.

`req.user` di berkas itu dipakai untuk **audit** (`actorId`, `actorRole`), bukan untuk otorisasi
(`financePayouts.controller.ts:50,1018,1315`). Jadi menyebut "controller sudah menjaga" akan salah.

## Perbaikan

Keempat rute diberi `requireRole(['super_admin', 'finance_admin'])` **sebelum** `requireTotp`, sehingga
permintaan yang ditolak peran tidak lebih dulu meminta TOTP:

`review-action`, `PATCH payout-requests/:id`, `PATCH payouts/:id`,
`PUT merchant-settlements/configs`.

`requireTotp` dan `requireIdempotencyKey` yang sudah ada dipertahankan — perbaikan authz tidak boleh
melepas pertahanan lain.

## Bukti yang dijalankan

Test baru: `backend/admin-service/src/financeRouteAuthz.test.ts` (9 kasus).

1. **Merah lebih dulu.** Sebelum perbaikan, 5 kasus gagal dan galatnya menyebut baris aslinya, mis.
   `adminRoutes.patch('/admin/finance/payouts/:id', requireTotp, requireIdempotencyKey('admin.payout.status'), ...)`
   tidak memuat `requireRole`.
2. **Bug di test saya sendiri, ditemukan dan diperbaiki sebelum lanjut.** Versi pertama mencocokkan
   path saja, sehingga `PUT` (mutasi) tertukar dengan `GET` baca-saja pada
   `merchant-settlements/configs`. Test seperti itu akan meloloskan mutasi uang yang justru menjadi
   sasarannya. Helper sekarang mencocokkan metode **dan** path.
3. **Hijau sesudah perbaikan:** `Tests: 9 passed, 9 total`.
4. `npx tsc --noEmit` → exit 0.
5. Kontrak rute tetangga tidak regresi: `platformHardeningContract`, `merchantOnboardingLifecycleContract`,
   `merchantCatalogModerationContract` → `24 passed`.

## Sapuan menyeluruh (DIPERBARUI 2026-12-27)

Sapuan awal membaca rute yang memuat `finance|payout|settlement|refund|reconcil`, dan itu **tidak**
menjamin kelengkapan. Sapuan kedua memeriksa **setiap** rute mutasi (`post|patch|put|delete`) di bawah
permukaan uang `finance|payout|payouts|settlement|refund|reconcil|wallet|ledger|aggregator-finance|economics`,
bukan sampel nama:

| Ukuran | Jumlah |
|---|---|
| rute mutasi uang dengan `requireRole` sendiri | **31** |
| rute mutasi uang HANYA bergantung pada gate prefix | **4** (sebelum diperbaiki) |
| total rute mutasi uang diperiksa | 35 |

Empat yang tersisa dari sapuan kedua — dan itu berarti temuan di atas belum lengkap:

| Metode + path | Kenapa berbahaya |
|---|---|
| `PATCH /admin/finance/payout-accounts/:id` | mengubah status akun pencairan kurir |
| `POST /admin/finance/payouts/dispatch-approved` | menjalankan pengiriman pencairan yang sudah disetujui |
| `POST /admin/finance/payouts/reconcile` | menjalankan rekonsiliasi pencairan |
| `PATCH /admin/finance/merchant-settlements/merchants/:merchantId/verify-bank` | memverifikasi rekening bank merchant |

Keempatnya kini juga ber-`requireRole(['super_admin','finance_admin'])`. Total **8 rute** uang
diperketat pada commit ini, bukan 4.

Agar tidak terulang, sapuan itu dipindahkan menjadi **penjaga permanen** di test
(`tidak ada rute mutasi uang yang hanya bergantung pada gate prefix /admin`), sehingga rute uang baru
yang ditambahkan tanpa `requireRole` langsung menggagalkan CI.

## Sapuan ketiga: uang yang dinamai lain (2026-12-27)

Sapuan kedua masih memakai nama path sebagai penanda. Itu melewatkan uang yang tidak disebut
`finance`/`payout`/`settlement` — insentif, denda, dan voucher semuanya memindahkan uang sungguhan.

Sapuan ketiga memperluas kosakatanya ke `promo|voucher|coupon|tarif|fare|commission|tip|pricing|credit|
wallet|balance|bonus|incentive|subsidy|penalt|denda|billing|invoice|charge|refund|ledger|disburse|
settle|payout|payment|dispute|chargeback` dan memeriksa hasilnya satu per satu:

| Ukuran | Jumlah |
|---|---|
| rute mutasi permukaan uang (kosakata luas) | **62** |
| sudah ber-`requireRole` sendiri | **53** |
| tanpa `requireRole` sendiri | **9** |
| di antaranya: rute uang yang ditutup | **5** |
| di antaranya: meja sengketa (keputusan, bukan kelalaian) | **4** |

Lima yang ditutup:

| Metode + path | Kenapa berbahaya |
|---|---|
| `PATCH /admin/courier-incentive-campaigns/:id` | insentif yang dibayarkan ke kurir |
| `PATCH /admin/driver-penalties/:penaltyId/appeal` | keputusan banding denda |
| `POST /admin/vouchers` | voucher = diskon yang dibayar platform |
| `PATCH /admin/vouchers/:id` | mengubah nilai voucher |
| `DELETE /admin/vouchers/:id` | menghapus voucher |

Empat yang **sengaja tidak** dikunci: `PATCH /admin/disputes/:id/status`, `POST .../assign`,
`POST .../chats`, `POST .../upload`. Itu kerja meja layanan pelanggan; menguncinya ke peran kas akan
mematahkan alur penanganan keluhan. Keputusan ini ditulis dan **dijaga test**, sehingga bila kelak
seseorang menguncinya, test memaksa peran `cs_agent` tetap ada.

Batas yang sama juga dikunci: `PATCH /admin/disputes/:id/resolve` — yang menentukan hasil uang sengketa
— sudah ber-`requireRole(['super_admin','ops_admin'])` + `requireTotp`, dan itu dipertahankan.

## Yang belum dibuktikan

- Perilaku runtime terhadap database nyata (403 yang sebenarnya dikembalikan `requireRole`) tidak
  dijalankan di sini; test ini mengunci bentuk registrasi rute. Test perilaku per-peran menyusul saat
  skenario multi-pihak P0 dijalankan.
- Dua sapuan memakai nama path sebagai penanda. Rute yang menyentuh uang tanpa satu pun kata di kedua
  kosakata itu masih mungkin lolos: **UNKNOWN**, bukan nol. Sapuan berbasis perilaku (menandai handler
  yang menulis ke tabel uang) belum dibuat.

## Catatan review

Perubahan ini menyentuh **uang** dan **authz**, jadi wajib masuk antrean review (§14.10) dan tidak boleh
mencapai produksi sebelum OWNER membersihkannya.
