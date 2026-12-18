# BUG-AUTHZ-order-service — rute internal aggregator-finance tanpa gerbang

Status: **FIXED** untuk sembilan rute aggregator-finance. Satu temuan sengaja
**belum ditutup** dengan alasan tertulis di §Temuan 2.

Ditemukan saat menutup butir 4 `AUTHZ-SWEEP.md` ("`internal/*` pada order-service belum
dipetakan ulang setelah 20 rute admin ditutup").

## Metode, dan kenapa pemetaan ulang ini perlu

Pencarian pertama saya salah: pola `/internal/` juga cocok dengan nama paket Go
(`tembus/order-service/internal/...`), sehingga hasilnya 250 baris yang sebagian besar
bukan rute. Pemetaan yang benar memakai prefiks URL lengkap `"/api/v1/internal` pada
berkas pendaftaran rute saja — hasilnya **27 rute**.

Dari 27 rute itu, mayoritas handler-nya memang memanggil `RequireInternalAPIKey` sendiri
(`refund`, `settlement`, `chargeback`, `reservasi`, `notifikasi`, `komunikasi`,
`food-substitution`, `merchant-cancel`, `tracking-poll-targets`, `carrier-handoff`).
Yang **tidak** memanggilnya: sembilan handler aggregator-finance, dan dua handler matching
internal.

Saya juga memastikan tidak ada gerbang global yang menyelamatkan temuan ini. Satu-satunya
pembungkus di level mux adalah:

```go
a.handler = a.transactionLoadShedder.Wrap(a.mux)   // phase_serve.go:24
```

Itu pembatasan beban, bukan otorisasi.

## Temuan 1 — sembilan handler aggregator-finance tanpa gerbang (DITUTUP)

**Tingkat: tinggi.** `AggregatorFinanceHandler` tidak punya field kunci internal sama
sekali — struct-nya hanya `svc` dan `repo` — sehingga tidak mungkin memeriksa apa pun.
Yang terbuka bukan endpoint baca-saja:

| Handler | Dampak uang |
|---|---|
| `ApproveInvoice` | menyetujui invoice penagihan provider |
| `ReconcileInvoice` | merekonsiliasi invoice terhadap order |
| `ResolveClaim` | memutuskan klaim kompensasi |
| `ImportInvoice` / `SubmitClaim` | membuat tagihan/klaim baru |
| `UpdatePolicy` | mengubah kebijakan pengecualian penagihan |
| `ListInvoices` / `ListClaims` / `ListPolicies` | membaca data keuangan provider |

`ApproveInvoice` bahkan menerima `approver_id` dari **body permintaan** dan memakainya
sebagai identitas penyetuju, sehingga pemanggil tanpa kredensial dapat menyetujui invoice
atas nama siapa pun yang UUID-nya ia tulis.

**Bukti test menangkapnya lebih dulu** (`aggregator_finance_authz_test.go`), dijalankan
sebelum perbaikan:

```text
--- FAIL: .../ImportInvoice/tanpa-kunci   status = 201, want 401
--- FAIL: .../ImportInvoice/kunci-salah    status = 201, want 401
--- FAIL: .../ApproveInvoice/tanpa-kunci   status = 200, want 401
--- FAIL: .../ResolveClaim/tanpa-kunci     status = 200, want 401
--- FAIL: .../UpdatePolicy/tanpa-kunci     status = 200, want 401
(18 subtest gagal; kunci salah juga diterima di seluruh handler)
```

**Perbaikan.** Memakai mekanisme yang **sudah ada**, bukan mekanisme baru:
`middleware.RequireInternalAPIKey` — fungsi yang sama yang dipakai refund, settlement,
reservasi, dan lima handler internal lain di service ini. Handler mendapat field
`internalAPIKey` dari `os.Getenv("INTERNAL_API_KEY")` di konstruktor (pola identik dengan
`ReservationHandler` dan `CarrierHandoffHandler`), lalu satu helper:

```go
func (h *AggregatorFinanceHandler) requireInternal(w, r, action) bool {
    if !middleware.RequireInternalAPIKey(r, h.internalAPIKey, r.Header.Get("X-Internal-Api-Key"), action) {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return false
    }
    return true
}
```

Gagal-tertutup, dan itu sudah diuji: `IsInternalAPIKeyValid` menolak kunci kosong, jadi
`INTERNAL_API_KEY` yang lupa diisi membuat rute ini menolak semua permintaan — bukan
membukanya.

**Bukti sesudah perbaikan:**

```text
ok  tembus/order-service/internal/handler  0.299s
ok  tembus/order-service/internal/handler  0.566s   (seluruh paket)
```

**Penjagaan dua lapis, dan kenapa lapis kedua perlu.** Lapis pertama menguji perilaku
(401 tanpa kunci, 401 kunci salah, bukan-401 dengan kunci benar). Lapis kedua membaca
sumber `aggregator_finance_handler.go` dan menuntut **setiap** metode
`AggregatorFinanceHandler` memakai `h.requireInternal`. Tanpa lapis kedua, menambah handler
baru tanpa gerbang akan lolos diam-diam.

Test lapis kedua sempat gagal karena bug di test itu sendiri: parser saya menghitung
helper `requireInternal` sebagai handler. Diperbaiki dengan mengecualikannya secara
eksplisit — bukan dengan melonggarkan pemeriksaan.

**Konsumen yang terpengaruh: tidak ada.** Pencarian seluruh repo (`backend/**/*.go`,
`backend/**/*.ts`, `admin-dashboard/src`) tidak menemukan pemanggil lain prefiks
`aggregator-finance` di luar pendaftaran rutenya sendiri. Menutup rute ini tidak memutus
layanan mana pun yang ada sekarang.

## Temuan 2 — rute matching internal tanpa gerbang (BELUM DITUTUP, beralasan)

**Tingkat: menengah.** `/api/v1/internal/orders/matching` dan `/retry-matching`
memanggil `StartMatching`/`RetryMatching` — menentukan kurir mana yang ditawari order —
tanpa kredensial apa pun.

Saya **tidak** menutupnya pada ronde ini, dan alasannya bukan kelalaian:

Pemanggil nyatanya adalah merchant-service:

```go
// backend/merchant-service/internal/service/merchant_order_service.go:173-174
url := orderServiceURL + "/api/v1/internal/orders/matching?id=" + orderID
resp, err := http.Post(url, "application/json", nil)   // tanpa header apa pun
```

Menambahkan gerbang di order-service tanpa mengubah pemanggil akan **memutus** alur
"merchant menerima pesanan → worker segera mencari kurir". Perbaikan harus menyentuh dua
service sekaligus, dan pada ronde ini berkas merchant-service sedang diubah oleh pekerjaan
lain (enam berkas termodifikasi di pohon kerja). Mengubahnya sekarang berisiko konflik
yang tidak bisa saya selesaikan dengan aman.

**Rencana penutupan (untuk ronde berikut, setelah pohon merchant bersih):**

1. merchant-service mengirim `X-Internal-Api-Key` dari `os.Getenv("INTERNAL_API_KEY")`
   lewat `http.NewRequestWithContext`, bukan `http.Post`.
2. order-service menambah `requireInternal` pada kedua handler.
3. Test regresi di kedua sisi: merchant harus menyertakan header, order-service harus
   menolak 401 tanpa header.

**Risiko yang tetap berlaku sampai itu selesai, dinyatakan apa adanya:** siapa pun yang
dapat menjangkau order-service dapat memicu ulang pencarian kurir untuk order yang
ID-nya diketahui. Dampaknya adalah beban kerja dan penawaran ganda ke kurir, bukan
perpindahan uang atau kebocoran data pribadi.

## Sisa pekerjaan sapuan setelah ronde ini

Tiga butir lain di `AUTHZ-SWEEP.md` juga ditutup ronde ini:

- **Butir 3** — alasan tertulis mengapa `/api/v1/routing/model` publik: ditulis di
  `AUTHZ-SWEEP.md`, dengan batasnya (komputasi rute, tanpa PII/uang).
- **Butir 2** — topologi jaringan: diperiksa dari `docker-compose.yml`, bukan diklaim.
- **Butir 4** — pemetaan `internal/*`: berkas ini.

Yang masih terbuka dan tidak saya klaim aman: **verifikasi runtime** bahwa order-service
tidak terjangkau langsung dari luar jaringan internal. Itu bergantung pada konfigurasi
deploy sebenarnya, bukan pada compose di repo — **UNVERIFIED**.
