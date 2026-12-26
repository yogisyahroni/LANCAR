# DRIFT FRONT-END ↔ BACKEND ↔ API — FASE 1

Status berkas ini: **pengukuran pertama**, bukan audit tuntas. Kategori yang sudah diukur
dinyatakan dengan angka; kategori yang belum diperiksa ditulis `NOT_CHECKED` dan tidak diberi
kesan aman.

**Tanggal:** 2026-12-26 · **Branch:** `staging` · **Dasar:** `scripts/authz-route-inventory.sh`,
ekstraksi pendaftaran rute, dan ekstraksi panggilan klien.

---

## Metode (dibaca sebelum memakai angka)

| Langkah | Alat | Hasil |
|---|---|---|
| Rute Go | literal `HandleFunc("…")` / `.Handle("…")`, `_test.go` dibuang, `{param}` → `{}` | **343** path bersih |
| Rute `admin-service` | `.get/.post/…('…')` di `src/routes/*.ts` | **569** path terdaftar |
| Rute `api-gateway` | sama | **3** (`/health`, `/metrics`, `/docs/*`) — gateway proxy, bukan pendaftar rute bisnis |
| Panggilan klien web | `api.(get\|post\|put\|patch\|delete)('…')` di `frontend/`, `admin-dashboard/`, `merchant-web/` | **514** panggilan (admin-web 364, customer-web 110, merchant-web 40) |
| Endpoint Android | anotasi Retrofit `@GET/@POST/…` | **300** (kurir 88, customer 135, merchant 77) |

**Tiga jebakan yang sudah menggigit saya dan harus diingat pemakai angka ini:**

1. Pola `fetch(|axios.get(` melewatkan instance axios terpusat (`merchant-web/src/lib/api.ts:13`) —
   angka 2 untuk merchant-web sepenuhnya salah; yang benar 40.
2. `Get-Content` gagal pada folder ber-`[id]`/`[token]` (PowerShell memperlakukannya wildcard),
   sehingga 11 berkas P0 — detail pesanan, pembayaran, tracking — tidak terhitung sampai
   `-LiteralPath` dipakai. customer-web naik dari 98 ke 110 hanya karena itu.
3. Mencocokkan path literal tanpa normalisasi prefiks menghasilkan 18 "temuan" palsu
   (`/admin/support/cases/:id/actions` dan `/ride/abuse/appeals/{id}/review` keduanya **ada** di
   backend). 30 kandidat awal menyusut ke 12 setelah verifikasi tangan.

---

## (a) Panggilan front-end ke rute yang TIDAK ADA di backend — **terbukti**

Kesembilan kelompok di bawah diperiksa satu per satu: path dicari di seluruh `backend/` (Go dan
TypeScript, berkas test dibuang) dan tidak ditemukan dalam bentuk mana pun.

| # | Pemanggil | Metode + path | Bukti pemanggil | Prioritas |
|---|---|---|---|---|
| ~~A1~~ | customer-web | `POST /auth/web/send-otp` | ~~`forgot-pin/page.tsx:42`~~ **DITUTUP** — lihat di bawah | **P0** |
| ~~A2~~ | customer-web | `POST /auth/web/verify-otp` | ~~`forgot-pin/page.tsx:61`~~ **DITUTUP** | **P0** |
| ~~A3~~ | customer-web | `POST /auth/web/reset-pin` | ~~`forgot-pin/page.tsx:83`~~ **DITUTUP** | **P0** |
| A4 | customer-web | `POST /auth/web/orders/resi/bulk/generate` | `frontend/src/app/(portal)/resi/page.tsx:156` | P1 |
| A5 | customer-web | `GET /auth/web/orders/resi/bulk/download` | `frontend/src/app/(portal)/resi/page.tsx:204` | P1 |
| A6 | admin-web | `GET/POST /admin/incidents`, `PATCH /admin/incidents/{}/state` | `admin-dashboard/src/pages/settings/IncidentList.tsx:126,135`, `IncidentReportForm.tsx:64` | P1 — yang ADA adalah `/admin/safety/incidents` (`admin.routes.ts:33-39`) |
| A7 | admin-web | `PUT /admin/couriers/{}/tier` | `admin-dashboard/src/pages/CourierPerformance.tsx:28` | P1 — `/admin/couriers` ada, sub-rute `/tier` tidak |
| A8 | admin-web | `GET /admin/support/cases` (+`/{}`) | `admin-dashboard/src/pages/Cases.tsx:65,72` | P1 — backend mendaftarkan `/api/v1/support/cases` (`support.routes.ts:12,17`), bukan `/admin/...` |
| A9 | merchant-web + admin-web | `GET /support/cases/{}/attachments/{}` | `merchant-web/src/pages/Support.tsx:148`, `admin-dashboard/src/pages/Cases.tsx:124` | P1 |

**Penyebab A1–A3 (terbukti, bukan dugaan):** gateway me-rewrite `/api/v1/auth/web/*` →
`/auth/web/*` ke **admin-service** (`backend/api-gateway/src/index.ts:883-896`), dan admin-service
hanya mendaftarkan `/auth/web/login` (`backend/admin-service/src/routes/auth.routes.ts:15`). Tidak
ada service mana pun yang mendaftarkan ketiga path itu. Gateway sendiri meneruskan seluruh
`/api/v1/auth` ke auth-service (`index.ts:947`), jadi prefix-nya bukan penyebabnya.

### A1–A3 DITUTUP (2026-12-26) — penyelarasan pemanggil, bukan penambahan rute

Keputusan: **memakai primitif yang sudah terdaftar**, bukan menambah endpoint baru. Menambah
`/auth/web/reset-pin` akan menjadi fitur baru (dilarang di luar FASE 4) dan menduplikasi alur yang
sudah ada di `auth-service`.

Yang dipakai (semua sudah terdaftar sebelum perubahan ini):

| Kebutuhan | Endpoint | Bukti registrasi |
|---|---|---|
| Kirim OTP | `/api/v1/auth/customer/otp/send` | `backend/auth-service/cmd/api/main.go:422` |
| Verifikasi OTP | `/api/v1/auth/customer/otp/verify` | `backend/auth-service/cmd/api/main.go:425` |
| Tukar sesi web | `/auth/web/session/exchange` | `frontend/src/lib/customerSession.ts:35` |
| Tulis PIN baru | `/api/v1/auth/pin/set` | `backend/auth-service/cmd/api/main.go:448` (dijaga `middleware.AuthChain`) |

Berkas berubah:

- **baru** `frontend/src/lib/customerPinRecovery.ts` — `sendPinRecoveryOtp`,
  `verifyPinRecoveryOtp` (verifikasi OTP lalu tukar sesi), `setPinAfterRecovery`, dan
  `describePinRecoveryError` (401/409/429 dipetakan ke pesan aman).
- `frontend/src/app/(auth)/forgot-pin/page.tsx` — tiga panggilan mati diganti modul di atas;
  `challenge_id` dari langkah kirim OTP kini disimpan dan wajib ada sebelum verifikasi.

Test (dijalankan, bukan diasumsikan):

```
npx vitest run src/lib/customerPinRecovery.test.ts src/lib/customerPinRecovery.guard.test.ts
  Test Files  2 passed (2)
       Tests  8 passed (8)
npx vitest run        (seluruh frontend)
  Test Files  32 passed (32)
       Tests  113 passed (113)
npx tsc --noEmit     exit 0
```

Guard `customerPinRecovery.guard.test.ts` menolak kembalinya ketiga path mati di halaman dan
memastikan modul menargetkan endpoint terdaftar. Guard itu **gagal lebih dulu** sebelum perbaikan
(`Tests 3 failed`) — merahnya karena path mati masih dipanggil dan modul belum ada, bukan galat build.

**Yang TIDAK saya klaim:** perilaku runtime terhadap provider OTP sungguhan (Zenziva). Itu
`NOT_RUN` — butuh kredensial provider dan server.

---

## (b) Metode atau bentuk body tidak cocok — `NOT_CHECKED`

Belum diukur. Butuh pencocokan skema request antar sisi, bukan sekadar path. Rencana: hasilkan
lebih dulu kontrak per service (bagian d), lalu bandingkan tipe body klien dengan skema itu.

---

## (c) Rute berisiko tanpa pemakai — **sebagian**

Angka di bawah dari perbandingan himpunan, belum diverifikasi tangan per rute seperti kategori (a).

| Kelompok | Rute terdaftar | Terpanggil klien | Catatan |
|---|---|---|---|
| `/api/internal/*` (payment, integration-gateway, order) | banyak | 0 (memang) | internal antar-service, bukan untuk klien — **jangan dihapus** |
| `/admin/*` di `admin-service` | 569 | 364 pemanggilan | 205 rute tidak punya pemanggil terdeteksi; kandidat pemangkasan **setelah** diverifikasi satu per satu |

**Prioritas:** kategori ini paling mudah menghasilkan kerusakan. Menghapus rute "tanpa pemakai"
berdasarkan grep akan membunuh rute yang dipanggil Android lewat URL yang dirakit dari konstanta.
Jangan pangkas apa pun sebelum inventaris Android ikut dicocokkan per rute.

---

## (d) Rute yang dipakai tanpa kontrak OpenAPI — **terukur**

| Service | Kontrak | Dipakai klien? |
|---|---|---|
| auth-service | `internal/handler/docs/swagger.yaml` (dibangkitkan) | ya |
| order-service | `internal/handler/docs/swagger.yaml` (dibangkitkan) | ya |
| developer-platform-service | `docs/developer/openapi.yaml` | ya |
| ride | `docs/ride-hailing/openapi.yaml` | ya |
| **admin-service** | **tidak ada** | **ya — 364 panggilan** |
| **payment-service** | **tidak ada** | ya |
| **merchant-service** | **tidak ada** | ya |
| **integration-gateway** | **tidak ada** | ya |
| routing, notification, search, ads, support-ai, datalake | **tidak ada** | sebagian |
| **api-gateway** (permukaan yang dilihat klien) | **tidak ada** | ya, semua |

`admin-service` adalah celah terbesar: 569 rute, 364 pemanggilan klien, nol kontrak. Nol juga
gerbang CI yang membandingkan handler dengan kontrak untuk service mana pun.

---

## Langkah berikut (urutan yang saya ambil)

1. **P0:** selesaikan A1–A3 (alur lupa-PIN) — tentukan arah kontrak lalu selaraskan, dengan test.
2. Kontrak `payment-service` dan `admin-service` lebih dulu (permukaan uang dan permukaan terbesar),
   dibangkitkan dari kode, lalu gerbang CI yang gagal bila handler dan kontrak menyimpang.
3. Kategori (b) baru bisa diukur setelah kontrak ada.
4. Kategori (c) **ditunda** sampai inventaris Android dicocokkan per rute, agar tidak ada rute
   hidup yang dipangkas karena grep.
