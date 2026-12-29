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

**Empat jebakan yang sudah menggigit saya dan harus diingat pemakai angka ini:**

1. Pola `fetch(|axios.get(` melewatkan instance axios terpusat (`merchant-web/src/lib/api.ts:13`) —
   angka 2 untuk merchant-web sepenuhnya salah; yang benar 40.
2. `Get-Content` gagal pada folder ber-`[id]`/`[token]` (PowerShell memperlakukannya wildcard),
   sehingga 11 berkas P0 — detail pesanan, pembayaran, tracking — tidak terhitung sampai
   `-LiteralPath` dipakai. customer-web naik dari 98 ke 110 hanya karena itu.
3. Mencocokkan path literal tanpa normalisasi prefiks menghasilkan 18 "temuan" palsu
   (`/admin/support/cases/:id/actions` dan `/ride/abuse/appeals/{id}/review` keduanya **ada** di
   backend). 30 kandidat awal menyusut ke 12 setelah verifikasi tangan.
4. **Ekstraktor saya melewatkan registrasi multi-baris.** Rute yang ditulis sebagai
   `router.get(\n  '/path',\n  middleware,\n  handler)` tidak tertangkap karena pola saya menuntut
   variabel router dan literal path pada baris yang sama. Empat dari sembilan kelompok "drift"
   di bawah ternyata palsu karena ini (lihat koreksi A6–A9).

---

## (a) Panggilan front-end ke rute yang TIDAK ADA di backend — **terbukti**

Kesembilan kelompok di bawah diperiksa satu per satu: path dicari di seluruh `backend/` (Go dan
TypeScript, berkas test dibuang) dan tidak ditemukan dalam bentuk mana pun.

| # | Pemanggil | Metode + path | Bukti pemanggil | Prioritas |
|---|---|---|---|---|
| ~~A1~~ | customer-web | `POST /auth/web/send-otp` | ~~`forgot-pin/page.tsx:42`~~ **DITUTUP** — lihat di bawah | **P0** |
| ~~A2~~ | customer-web | `POST /auth/web/verify-otp` | ~~`forgot-pin/page.tsx:61`~~ **DITUTUP** | **P0** |
| ~~A3~~ | customer-web | `POST /auth/web/reset-pin` | ~~`forgot-pin/page.tsx:83`~~ **DITUTUP** | **P0** |
| A4 | customer-web | `POST /auth/web/orders/resi/bulk/generate` | `frontend/src/app/(portal)/resi/page.tsx:156` | P1 — **NYATA**, tidak ada padanan |
| A5 | customer-web | `GET /auth/web/orders/resi/bulk/download` | `frontend/src/app/(portal)/resi/page.tsx:204` | P1 — **NYATA**, tidak ada padanan |
| ~~A6~~ | admin-web | `GET/POST /admin/incidents`, `PATCH /admin/incidents/{}/state` | **PALSU** — rutenya ADA di `order-service` | — |
| ~~A7~~ | admin-web | `PUT /admin/couriers/{}/tier` | **PALSU** — rutenya ADA di `order-service` | — |
| ~~A8~~ | admin-web | `GET /admin/support/cases` (+`/{}`) | **PALSU** — rutenya ADA di `admin-service` | — |
| ~~A9~~ | merchant-web + admin-web | `GET /support/cases/{}/attachments/{}` | **PALSU** — rutenya ADA di `admin-service` | — |

### Koreksi A6–A9 — empat tuduhan palsu saya sendiri

Kesembilan kelompok di atas disusun dari ekstraktor yang menuntut variabel router dan literal path
pada **baris yang sama**. Registrasi multi-baris tidak tertangkap, lalu saya mencatat ketiadaannya
sebagai drift. Verifikasi tangan membatalkan empat di antaranya:

| Kelompok | Rute yang sebenarnya terdaftar | Bukti |
|---|---|---|
| A6 | `GET /api/v1/admin/incidents`, `POST /api/v1/admin/incidents`, `PATCH /api/v1/admin/incidents/{id}/state` | `backend/order-service/cmd/api/phase_routes.go:351,354,357` |
| A6 (lanjutan) | `/api/v1/admin/incidents/{id}/benefits`, `/benefits/{id}/disburse`, `/benefits/{id}/receive` | `phase_routes.go:344-346` |
| A7 | `PUT /api/v1/admin/couriers/{id}/tier` | `phase_routes.go:466` |
| A8 | `GET /admin/support/cases`, `/admin/support/cases/:id` | `backend/admin-service/src/routes/support.routes.ts:37,41` |
| A9 | `/admin/support/cases/:id/attachments/:attachmentId`, `/api/v1/support/cases/:id/attachments/:attachmentId` | `support.routes.ts:45,27` |

Semuanya dijaga `middleware.AuthMiddleware` + `RequireRoles` (order-service) atau
`requireMobileOrWebAuth`/RBAC (admin-service) — jadi selain tidak hilang, rute-rute itu juga
ber-otorisasi. Front-end di A6–A9 **benar**; tidak ada yang perlu diperbaiki di sana.

**Pelajaran yang lebih berguna daripada temuannya:** angka "tidak cocok" dari pencocokan teks hanya
berarti *pencocok saya tidak menemukan*, bukan *backend tidak punya*. Setiap kandidat wajib dicari
langsung dengan namanya sebelum ditulis sebagai bug.

### A4/A5 — diperiksa ulang dan **tetap nyata**

A4/A5 sudah dicari dengan pola yang sama yang membatalkan A6–A9, jadi keduanya bukan korban cacat
baris. Yang terdaftar di backend hanyalah:

| Rute yang ada | Bukti | Cakupan |
|---|---|---|
| `/api/resi/render/{awb}` | `backend/order-service/cmd/api/phase_routes.go:160` | render **satu** resi, dibatasi per IP |
| `/api/v1/resi` (proxy) | `backend/api-gateway/src/index.ts:1050` | meneruskan ke order-service |
| `/admin/resi-templates*` | `backend/admin-service/src/routes/admin.routes.ts:95-99` | mengelola **template**, bukan membuat resi massal |
| `/auth/web/orders/bulk/*` | `backend/admin-service/src/routes/order.routes.ts:89-95` | unggah order massal, **bukan** resi massal |

Jadi tidak ada endpoint yang membuat atau mengunduh resi secara massal. **Status: celah nyata,
`BLOCKED` pada keputusan pemilik** — menutupnya berarti menambah endpoint baru, dan goal melarang
fitur baru di luar FASE 4. Dua pilihan yang tersisa (dipilih pemilik, bukan saya):

1. Sembunyikan/disable tombol resi massal di customer-web sampai endpoint ada (perubahan UI kecil,
   tidak menambah fitur).
2. Implementasikan pembuatan resi massal memakai `/api/resi/render/{awb}` sebagai primitif, dengan
   batas jumlah dan idempotency — ini pekerjaan fitur, bukan perbaikan drift.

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
| `admin/users`, `admin/users/role` di `auth-service` | 2 | **0** | terdaftar tetapi **tidak terjangkau gateway** dan tanpa pemakai — lihat C1 di bawah |

### C1 — dua rute admin `auth-service` yang tidak terjangkau dan tidak dipakai (2026-12-27)

Ini bukan sekadar "tanpa pemakai": rute-nya **tidak bisa dicapai** lewat gateway, jadi statusnya
kode mati yang tidak berbahaya hari ini tetapi akan menipu orang yang mengira fitur manajemen user
admin sudah ada.

| # | Klaim | Label | Sumber |
|---|---|---|---|
| 1 | `auth-service` mendaftarkan `/api/v1/admin/users` dan `/api/v1/admin/users/role` | VERIFIED | `backend/auth-service/cmd/api/main.go:479-480` |
| 2 | Gateway mengarahkan seluruh `/api/v1/admin` ke `admin-service`, dengan penulisan ulang `^/api/v1/admin` → `/admin` | VERIFIED | `backend/api-gateway/src/index.ts:1955-1959` |
| 3 | `admin-service` memasang router-nya tanpa prefiks tambahan (`routes.use(adminRoutes)`), dan `admin.routes.ts` memakai jalur lengkap `/admin/...` | VERIFIED | `backend/admin-service/src/routes.ts:37`, `src/routes/admin.routes.ts:20` |
| 4 | `/admin/users` **tidak ada** di `admin-service` | VERIFIED | grep 0 hasil, kontrol positif `admin/audit-logs` = 2 pada pindai yang sama (`admin.routes.ts:129-130`) |
| 5 | Tidak ada klien web yang memanggil `/admin/users` | VERIFIED | 0 hasil di `admin-dashboard/`, `frontend/`, `merchant-web/`, `landing-page/`, kontrol positif `admin/couriers` = **17** pada pindai yang sama |
| 6 | Akibatnya rute itu 404 bila dipanggil lewat gateway | **INFERRED** | gabungan 1–5; belum dieksekusi sebagai permintaan HTTP |

**Keputusan yang saya ambil (reversibel, §16.11):** tidak menghapus dan tidak mengalihkan rute ini di
ronde itu. Menghapusnya menyentuh jalur authz admin, sedangkan mengalihkannya berarti menghidupkan
permukaan yang belum punya pemakai. Keduanya butuh keputusan pemilik; yang saya lakukan hanya
mencatatnya agar tidak lagi terlihat seperti fitur yang berfungsi. Bila pemilik memilih menghidupkan
manajemen user admin, jalur yang benar adalah menambah handler di `admin-service` (layanan yang
benar-benar menerima lalu lintas `/api/v1/admin`), bukan mengalihkan prefiks admin ke `auth-service`.

**Koreksi metode saya sendiri:** pindai pertama untuk klaim 5 mengembalikan 0 untuk **semua** pola,
termasuk `admin/audit-logs` dan `admin/couriers` yang jelas dipanggil. Penyebabnya saya menyalurkan
array path (string) ke `Select-String`, sehingga yang dicari adalah isi string path-nya, bukan isi
berkas. Angka dari pindai itu saya buang dan saya ulang dengan pembacaan berkas sungguhan. Tanpa
kontrol positif, "0 pemanggil" di sini akan menjadi tuduhan palsu.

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
| payment-service | **ADA** (baru, 2026-12-26) — `docs/api/payment-service.openapi.json`, 31 path, dijaga `internal/contract/openapi_contract_test.go` | ya |
| **merchant-service** | **tidak ada** | ya |
| **integration-gateway** | **tidak ada** | ya |
| routing, notification, search, ads, support-ai, datalake | **tidak ada** | sebagian |
| **api-gateway** (permukaan yang dilihat klien) | **tidak ada** | ya, semua |

**Koreksi 2026-12-26:** dua klaim di atas ternyata salah dan sudah diperbaiki.

1. **`admin-service` sudah punya kontrak.** `docs/api/admin-service.openapi.json` (447 KB) dibangun
   dari router nyata (`backend/admin-service/src/openapi/buildSpec.ts`, `introspect.ts`) dan dijaga
   `backend/admin-service/src/apiContract.test.ts`, yang membandingkan dokumen ter-commit dengan
   router yang benar-benar dipasang proses — dua arah. Regenerasi: `npm run openapi:generate`.
   Jadi klaim "569 rute, nol kontrak" tidak benar.
2. **`payment-service` kini punya kontrak dan gerbang.** Lihat di bawah.

Celah (d) yang masih nyata: `merchant-service` (keadaan terukur di bawah), `integration-gateway`,
`notification-service`, `search-service`, `ads-service`, `support-ai-service`, `routing-service`. Gateway
hanya menyajikan `/docs/auth` dan `/docs/orders` (`backend/api-gateway/src/index.ts:1984-1995`).

### merchant-service — dicoba dibangkitkan 2026-12-27, **belum layak dikunci**

Klaim lama di dokumen ini ("79 anotasi, tetapi `internal/handler/docs` hanya berisi `doc.go`") sudah tidak
tepat jumlahnya. Yang terukur pada 2026-12-27:

| Ukuran | Angka | Cara mengukur |
|---|---|---|
| Rute terdaftar di `cmd/api/main.go` | **85** | hitung `mux.HandleFunc` / `.Get` / `.Post` / dst. |
| Anotasi `@Router` di handler | **40** | `Select-String '^//\s*@Router'` |
| Path pada dokumen hasil bangkitan | **35** | `swag init`, baca `swagger.json` |
| Operasi pada dokumen hasil bangkitan | **40** | idem |
| Peringatan "route … is declared multiple times" | **40 rute unik** | keluaran `swag init` |

Pembangkitan **berhasil** (exit 0) memakai `go run github.com/swaggo/swag/cmd/swag` dengan versi yang
sudah tercantum di `go.mod` — tidak ada alat baru yang dipasang. Tetapi hasilnya **tidak dikomit**, karena
dokumen yang mencakup 35 dari 85 rute akan terbaca sebagai kontrak lengkap padahal bukan. Dua berkas hasil
bangkitan sudah dihapus; `internal/handler/docs` kembali hanya berisi `doc.go`.

Akar masalahnya, bukan tooling-nya — dan satu tuduhan saya sendiri perlu dikoreksi:

1. **Peringatan "declared multiple times" bukan anotasi ganda.** Saya sempat menulis di sini bahwa 40 rute
   dideklarasikan lebih dari sekali. Itu **salah**. Diuji dengan dua varian flag atas sumber yang sama:

   | Varian | Peringatan | Path |
   |---|---|---|
   | `swag init` tanpa `--parseDependency --parseInternal` | **0** | 35 |
   | `swag init` dengan kedua flag itu | **40** | 35 |

   Jumlah path-nya identik. Jadi peringatan itu artefak flag generator (paket diparse berulang), bukan
   cacat anotasi. Tidak ada satu pun handler dengan lebih dari satu `@Router` — diperiksa per fungsi di
   seluruh `internal/handler/*.go`.
2. **Anotasi memang tidak lengkap.** 85 rute terdaftar di `main.go`, tetapi hanya 40 operasi yang
   teranotasi dan hanya 35 path muncul di dokumen. `mux.HandleFunc` memungkinkan rute hidup tanpa
   anotasi, jadi gerbang path-dua-arah ala `payment-service` akan gagal sampai anotasinya ditambah.
   Inilah penyebab sebenarnya, dan ia berdiri terlepas dari pilihan flag.
3. **Prefix bercampur.** Sebagian anotasi memakai `/api/v1` (`internal/handler/merchant_menu_handler.go:38`
   → `/api/v1/merchant/upload`), sebagian tidak (`merchant_handler.go:202` → `/merchant/dashboard`),
   sementara `@BasePath` sudah `/api/v1`. Rute berprefix itu akan berbentuk `/api/v1/api/v1/...` di dokumen.

Langkah yang saya ambil berikutnya, berurutan: tambahkan anotasi untuk 50 rute yang belum punya, samakan
prefix `/api/v1`, **baru** bangkitkan dengan flag minimal (tanpa peringatan palsu) dan kunci dengan gerbang.
Melakukannya terbalik (mengunci dokumen 35/85) akan membuat gerbang CI merah permanen atau — lebih buruk —
mendorong orang melemahkan gerbangnya.

**Angka 45 di atas dikoreksi menjadi 50.** Hitungan pertama saya keliru: saya menormalkan prefix pada sisi
anotasi tetapi tidak pada sisi rute terdaftar, sehingga kedua himpunan tampak tidak pernah beririsan. Setelah
kedua sisi dinormalkan: **85 terdaftar, 35 beranotasi, 35 beririsan, 50 tanpa anotasi, 0 anotasi basi**.

### Gerbang anti-basi: yang bisa dibuktikan sekarang

Menambah 50 anotasi berarti mengarang skema request untuk endpoint yang belum saya baca satu per satu — itu
dilarang. Yang bisa dibuktikan hari ini adalah kebalikannya: **tidak ada anotasi yang menjanjikan rute yang
tidak ada**. `backend/merchant-service/internal/handler/swagger_route_gate_test.go` menegakkan itu — membaca
setiap `@Router`, membandingkannya dengan `mux.HandleFunc` di `cmd/api/main.go`, dan gagal bila ada anotasi
basi. Ia menolak lulus hampa (`t.Fatal` bila nol anotasi atau nol rute terekstrak).

```
swagger_route_gate_test.go:97: anotasi @Router: 35 unik, terdaftar: 85, tanpa anotasi: 50, basi: 0
--- PASS: TestSwaggerAnnotationsNotStale
```

Uji mutasi: satu anotasi diubah menjadi `/merchant/fake-drift-probe` —

```
--- FAIL: TestSwaggerAnnotationsNotStale
    swagger_route_gate_test.go:84: 1 anotasi @Router menunjuk rute yang TIDAK terdaftar
    di cmd/api/main.go: [/merchant/fake-drift-probe]
```

lalu hijau lagi setelah dipulihkan. Paket `merchant-service` seluruhnya hijau (8 paket `ok`, `go vet`
exit 0).

**Yang gerbang ini TIDAK tegakkan, dan tidak diklaim:** kelengkapan anotasi. 50 rute masih tanpa anotasi,
jadi dokumen hasil bangkitan tetap bukan kontrak lengkap — karena itu ia tetap tidak dikomit.

### payment-service — kontrak dibangkitkan dan gerbang diuji mutasi (2026-12-26)

payment-service adalah permukaan uang dan sebelumnya satu-satunya service inti tanpa dokumen kontrak
sama sekali (`internal/handler/docs` hanya berisi `doc.go`).

Yang dibangun:

| Bagian | Berkas | Catatan |
|---|---|---|
| Generator | `scripts/api/generate_payment_openapi.py` | membaca registrasi rute nyata dari `cmd/api/main.go`, bukan daftar tulis tangan |
| Dokumen | `docs/api/payment-service.openapi.json` | 31 path, OpenAPI 3.1.0 |
| Gerbang | `backend/payment-service/internal/contract/openapi_contract_test.go` | membandingkan himpunan path dua arah; menolak lulus hampa bila tak ada rute terekstrak |

**Cakupan yang diklaim, dan yang tidak.** Gerbang path mengunci **himpunan path**. Metode diturunkan
dari penjaga metode di badan handler dan ditandai per operasi lewat `x-method-source`.

Angka di bawah adalah keadaan **2026-12-27**; angka sebelumnya di bagian ini (8 `handler-guard`,
23 `unverified`) sudah kedaluwarsa dan dikoreksi di sini:

```
total operasi        : 31
handler-guard        : 28   (metode terbaca dari penjaga r.Method != / == / requireMethod(...))
unverified           :  3   (/health, /swagger/, /webhooks/{provider} — rute infrastruktur)
```

Tiga sisa `unverified` bukan operasi bisnis: `/health` memakai fungsi inline, `/swagger/` pembungkus
pustaka, dan `/webhooks/{provider}` menentukan metode di dalam handler webhook per provider. Tidak ada
klaim ketiganya terverifikasi.

**Perubahan cara memperbaikinya, dan alasannya.** Percobaan pertama saya menyunting angka di JSON hasil
bangkitan — itu salah, karena regenerasi berikutnya akan menghapusnya. Sumber kebenarannya ada di
handler: `GetLoan` ternyata **pembacaan** yang tercatat POST hanya karena ia tidak punya penjaga metode,
sehingga generator jatuh ke `post`/`unverified`. Tujuh handler BNPL dan delapan handler dompet diberi
penjaga, generator diajari mengenali pola `requireMethod(w, r, http.MethodX)`, lalu kontrak diregenerasi.

**Gerbang metode (baru).** `internal/contract/openapi_contract_test.go` hanya membandingkan path, jadi
`x-method-source` bisa berbohong tanpa memerahkan CI. `internal/contract/openapi_method_guard_test.go`
menutup itu: ia membaca setiap operasi berpenanda `handler-guard`, mengambil nama handler dari
`description`, lalu memastikan guard untuk metode tercatat benar-benar ada di badan handler. Uji mutasi
membalik satu metode kontrak dan gerbang gagal dengan
`spec records method "post" for /api/v1/bnpl/loans/{id} but GetLoan guards [helper:Get]`. Detail:
`docs/bug-sweep/BUG-OPENAPI-METHOD-GATE-PATH-ONLY.md`.

Pemeriksaan perilaku 405 di runtime dibuktikan test handler terpisah (`wallet_method_test.go`,
`bnpl_method_test.go`, `wallet_internal_method_test.go`), bukan oleh gerbang kontrak ini.

Perbaikan generator yang ditemukan gerbangnya sendiri, dicatat supaya tidak terulang:

1. `/health` hilang karena pola rute menuntut baris diakhiri `)`, padahal registrasinya diakhiri `{`.
2. Nol metode terverifikasi pada percobaan pertama karena pola referensi handler menuntut `(`
   setelah nama — pada `middleware.BaseChain(h.GetBalance)` nama handler diikuti `)`, sehingga
   seluruh rute ter-resolve ke `BaseChain`.

**Uji mutasi (bukti gerbang bekerja, bukan sekadar lulus):** menyisipkan
`mux.HandleFunc("/api/v1/wallet/fake-drift-probe", …)` ke `main.go` membuat gerbang gagal dan
menyebut path itu; setelah `main.go` dipulihkan, gerbang kembali hijau. Keluaran mentah ada di
commit message.

---

## WP-21 audit lanjutan kategori (b), (c), (d) — 2026-12-30

### (b) Metode/body — VERIFIED, belum ada hitungan drift P0/P1

Pencarian terkontrol pada tiga klien menemukan operasi mutasi berikut sebagai sampel audit,
tetapi tidak cukup untuk menyatakan kecocokan schema tanpa kontrak backend per service:

| Klien | Bukti metode/body | Status |
|---|---|---|
| admin-dashboard | `src/components/ActiveOrdersTable.tsx:819,833,851` mengirim POST dengan body berbeda per aksi | `NOT_CHECKED` terhadap schema backend |
| merchant-web | `src/pages/Orders.tsx:74,84,94,104,132,151` mengirim POST order; body reject/cancel/substitution terpisah | `NOT_CHECKED` terhadap schema backend |
| customer-web | `src/app/(portal)/resi/page.tsx:160` mengirim POST bulk-resi | `DRIFT P1` karena path tidak terdaftar (A4; bukan schema-only) |

Kontrol positif menunjukkan ekstraksi menangkap mutasi: 188 panggilan `api.post/put/patch/delete`
di `admin-dashboard/src`, 38 di `merchant-web/src`, dan 58 di `frontend/src` (hasil `grep` pada
2026-12-30). Tidak ada klaim persentase body cocok; kontrak admin yang ada hanya membuktikan
router/spec sinkron (`backend/admin-service/src/apiContract.test.ts:42-55`), bukan validasi payload
runtime. **P0 drift kategori (b): 0 terbukti; P1: 1 path drift A4, body drift NOT_CHECKED.**

### (c) Rute terdaftar tanpa pemakai — VERIFIED sebagai kandidat, bukan penghapusan

Angka sebelumnya tetap: `admin-service` memiliki 569 rute, dengan 364 panggilan admin-web dan
205 tanpa pemanggil terdeteksi (`FE-BE-API-DRIFT.md:160-164`). Dua rute auth admin tanpa pemakai
tetap C1 dan sudah diverifikasi dengan kontrol positif (`:174-179`). Karena inventaris Android
belum dicocokkan per rute, kandidat tidak boleh dihapus. **P0: 0; P1: 0 terbukti sebagai bug**;
205 adalah `UNKNOWN/candidate`, bukan drift.

### (d) Rute dipakai tanpa kontrak OpenAPI — VERIFIED

Kontrak sudah ada untuk admin-service dan payment-service (dokumen + gerbang dua arah), tetapi
belum ada kontrak ter-commit untuk merchant-service, integration-gateway, notification-service,
search-service, ads-service, support-ai-service, routing-service, serta permukaan api-gateway
yang dilihat klien (`FE-BE-API-DRIFT.md:200-226`). Merchant-service memiliki 85 rute, hanya 35
beranotasi dan 50 tanpa anotasi; anti-basi membuktikan 35 anotasi stale=0, namun tidak membuktikan
kelengkapan (`FE-BE-API-DRIFT.md:272-301`). **P0: 0; P1: kontrak hilang pada service-service di
atas, severity P1 untuk permukaan yang dipakai web; belum ada hitungan endpoint unik yang aman
tanpa generator kontrak.**

### Claims table

| Claim | Label | Source |
|---|---|---|
| Web mutasi terdeteksi pada tiga klien | VERIFIED | grep `api.(post|put|patch|delete)` 2026-12-30; citations above |
| A4 bulk-resi remains a P1 path drift | VERIFIED | `frontend/src/app/(portal)/resi/page.tsx:160`; section (a) |
| 205 admin routes are candidates, not proven dead | VERIFIED | this file `:160-196`; Android cross-check pending |
| Missing contracts remain for listed services | VERIFIED | this file `:200-226`, `:272-301` |

## Langkah berikut (urutan yang saya ambil)

Keadaan butir 1–4 per 2026-12-27, supaya daftar ini tidak menyuruh pekerjaan yang sudah selesai:

1. ~~**P0:** selesaikan A1–A3 (alur lupa-PIN)~~ — **selesai 2026-12-26**, penyelarasan pemanggil tanpa
   menambah rute (lihat "A1–A3 DITUTUP" di atas).
2. ~~Kontrak `payment-service` dan `admin-service`~~ — **selesai**: keduanya punya dokumen ter-commit
   dan gerbang dua arah; `payment-service` kini juga punya gerbang **metode** dengan uji mutasi.
   Yang belum: `merchant-service`, `integration-gateway`, `notification-service`, `search-service`,
   `ads-service`, `support-ai-service`, `routing-service`.
3. Kategori (b) — **belum bisa diukur untuk sebagian besar service**, karena butuh skema request
   ter-commit lebih dulu. Untuk `payment-service` dan `admin-service` kini mungkin, sebab kontraknya ada;
   belum saya kerjakan dan tidak diklaim.
4. Kategori (c) **tetap ditunda** sampai inventaris Android dicocokkan per rute, agar tidak ada rute
   hidup yang dipangkas karena grep.

Urutan yang saya ambil berikutnya: kontrak `merchant-service` (79 anotasi Swagger sudah ada di handler,
tetapi `internal/handler/docs` hanya berisi `doc.go` — belum pernah dibangkitkan), lalu gerbang CI-nya,
baru kategori (b) untuk service yang sudah punya kontrak.
