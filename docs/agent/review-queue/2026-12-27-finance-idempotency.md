# Review queue — idempotency jalur uang `admin-service`

Tanggal: 2026-12-27
Area: D (`admin-service`, `admin-dashboard`)
Tag: `[REVIEW:money]` `[REVIEW:authz]`
Status: menunggu pemilik. **Belum boleh ke produksi** sebelum VERIFIER menandatangani.

## Temuan

`requireIdempotencyKey` sudah dipakai 32 rute uang, tetapi 23 operasi yang **memindahkan uang** belum
memakainya. Yang paling berbahaya:

| Metode + path | Akibat bila terkirim dua kali |
|---|---|
| `POST /admin/finance/payout-requests/:id/review-action` | pencairan disetujui dua kali |
| `POST /admin/finance/payouts/batch-release` | dana keluar untuk gelombang yang sama dua kali |
| `POST /admin/finance/payouts/dispatch-approved` | instruksi kirim ke provider terkirim ulang |
| `POST /admin/finance/payouts/reconcile` | rekonsiliasi ganda |
| `POST /admin/finance/emergency-fund/top-up` | dana darurat ditambah dua kali |
| `POST /admin/finance/customer-fee-credits` | kredit biaya pelanggan ganda |
| `PATCH /admin/disputes/:id/resolve` | hasil uang sengketa diputuskan dua kali |
| `POST /admin/promos/:id/approve` | anggaran promo disetujui dua kali |
| `POST /admin/aggregator-finance/invoices/:id/reconcile` | saldo mitra dikreditkan dua kali |

Ini bukan soal `http.ServeMux` menerima metode apa pun (itu sudah dijaga). Ini soal permintaan yang
**sama** dikirim dua kali: browser retry, klik ganda, atau resend setelah timeout.

Penjaga status terminal di handler menutup sebagian kasus (mis. 409 untuk payout yang sudah `paid`),
tetapi tidak semuanya: pengiriman ke provider eksternal bukan konflik status di database.

## Perbaikan

`requireIdempotencyKey('<scope>')` dipasang pada 23 rute, satu scope unik per rute. Middleware itu
sudah ada dan sudah menyimpan request/response hash di `api_idempotency_keys`
(`middleware/idempotencyRequirement.ts`).

## Yang sengaja TIDAK dikerjakan

Tidak semua 42 rute permukaan uang butuh key. Config CRUD (chart-of-accounts, tax-rules,
disbursement-channels, policies) diganti utuh per identitas sumber daya, dan endpoint simulasi
(`preview/simulate`, `audience-preview`) hanya membaca. Memaksakan key di sana akan mengajari orang
mematikan gerbang ini. Pengecualiannya ditulis bernama di test.

Rute meja sengketa (status/assign/chats/upload) juga dikecualikan: operasional layanan pelanggan, bukan
pemindahan dana. `resolve` yang menentukan uang tetap wajib.

## Test

`src/financeMoneyIdempotency.test.ts` — 5 test, semua gagal sebelum perbaikan:
1. tiap rute pemindah-uang wajib `requireIdempotencyKey` (23 rute, gagal dengan nama rute);
2. pengecualian hanya untuk rute yang benar-benar ada (anti entri basi);
3. tidak ada rute uang mutasi yang belum diputuskan — gagal bila ada yang tidak ber-gate DAN tidak
   beralasan;
4. scope unik per rute (salah salin scope = perlindungan replay tertukar antar-rute);
5. kontrol positif (daftar wajib tidak kosong, barisnya nyata).

## Bukti yang dijalankan

```
npx jest src/financeMoneyIdempotency.test.ts src/financeRouteAuthz.test.ts   Tests: 52 passed
npx tsc --noEmit                                                              exit 0
npx jest --forceExit                            Tests: 904 passed, 3 skipped, 168/169 suites
npx jest src/apiContract.test.ts                                             Tests: 4 passed
```

Regresi ditemukan dan ditutup dalam ronde ini: `apiContract.test.ts` gagal karena 23 operasi mendapat
parameter header baru. Terbukti regresi saya (lulus 4/4 saat `admin.routes.ts` dikembalikan ke HEAD),
lalu diperbaiki dengan `npm run openapi:generate` — bukan dengan melonggarkan test. Kontrak kini
582 path, 693 operasi.

## Risiko yang harus diputuskan pemilik

Middleware itu **fail-open**: tanpa header ia hanya `next()` kecuali `REQUIRE_IDEMPOTENCY_KEYS === 'true'`
(`middleware/idempotencyRequirement.ts:246-261`). Akibatnya:

- Hari ini: aman untuk klien yang ada, tetapi replay **tidak** dicegah sampai klien mengirim header.
- Bila `REQUIRE_IDEMPOTENCY_KEYS=true` dinyalakan: rute yang kliennya belum mengirim `X-Idempotency-Key`
  akan gagal 428.

`admin-dashboard` **belum** mengirim header itu pada halaman pencairan (`FinanceContent.tsx` hanya
`GET /admin/finance/payouts/export`; halaman payout tidak ditemukan mengirim header). Jadi menyalakan
env itu sebelum klien diperbaiki akan memutus alur pencairan. Urutan yang aman: lengkapi klien dulu,
baru nyalakan env.

## Yang belum dibuktikan

- Uji perilaku replay nyata terhadap database (dua permintaan identik → satu efek) — `NOT_RUN`, butuh
  Postgres.
- Test konkurensi sesuai AGENTS.md §15.4 (replay idempoten tidak mengubah apa pun) — `NOT_RUN`.
- Kepatuhan klien `admin-dashboard` pada halaman payout — `UNKNOWN`, halaman payout tidak ditemukan
  mengirim header.
