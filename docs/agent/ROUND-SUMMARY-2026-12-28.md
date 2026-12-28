# Round summary — 2026-12-28 · Gelombang 2 line budget (LB-006…LB-008)

## 1. Apa yang selesai

| Task | Berkas sumber | Hasil | Commit |
|---|---|---|---|
| LB-006 | `merchant_order_service.go` 379 | 4 berkas · 180/78/93/64 | `8a8abad2` |
| LB-007 | `merchant_access_service.go` 388 | 5 berkas · 112/120/61/79/55 | `26af2871` |
| LB-008 | `merchant_menu_service.go` 1179 | 6 berkas · 264/112/190/211/190/272 | `d10a909f` |

Baseline line budget: **522 → 519 entri**. Ketiga berkas sumber sudah tidak ada di baseline karena
hasil pemecahannya ≤300 baris (ratchet turun, bukan dilonggarkan).

## 2. Bukti yang dijalankan

- **Kesetaraan simbol** untuk ketiga task: LB-006 15 = 15, LB-007 17 = 17, LB-008 39 = 39 deklarasi
  top-level; nol hilang, nol tambahan (pemindaian `^(func|type|const|var)` atas `git show HEAD` vs
  berkas hasil).
- **LB-008 dikerjakan mekanis**, bukan ditulis ulang: skrip memverifikasi setiap baris 1..1179 masuk
  tepat satu berkas sebelum menulis — "baris tanpa pemilik: (tidak ada)", 0 bentrok.
- `go build ./...`, `go vet ./...`, `go test ./...` di `merchant-service`: hijau sebelum dan sesudah
  ketiga pemecahan (8 paket ok, 0 FAIL).
- `bash scripts/check-line-budget.sh` (+ `--update`): lulus, 3168 berkas, 519 baselined.
- CI `d10a909f` (run 52219246106): `Merchant Service Test (race)`, `Repository Gates`, `Coverage Gate`,
  `Security Scan`, `Task Evidence Gate` **success**.

## 3. Yang tidak dijalankan, dan alasannya

- **`docker build` merchant-service: NOT_RUN.** Daemon Docker mati di sesi ini —
  `failed to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine`. Perintah untuk
  pemilik ada di `docs/task-evidence/LB-008.md`.
- **Verifikasi independen (VERIFIER)**: belum ada. Ketiga evidence berstatus `PARTIAL` dengan
  `unproven_requirements` yang menyebutnya.

## 4. Yang saya sengaja tidak sentuh

- `AGENTS.md` — milik agent lain, belum ter-commit (§14.5).
- `backend/order-service/cmd/api/internal_route_auth_guard_test.go` — test penjaga dari goal kesiapan
  produksi yang masih merah; tuduhannya sebagian terbukti palsu karena rute internal `order-service`
  sudah dijaga `createInternalApiKeyGate()` di gateway. Perlu keputusan, bukan ditempel.
- Komentar mati di ekor `merchant_menu_service.go` (soal `AcceptOrder`) — aturan task melarang
  merapikan sekalian.

## 5. Langkah berikutnya

1. Kembali ke goal kesiapan produksi: tuntaskan `internal_route_auth_guard_test.go` (perbaiki agar
   mengenali gerbang gateway, bukan menuduh) dan temuan `?is_admin=true` pada `HandleListSettlements`.
2. Pemilik: jalankan `docker build` setelah Docker hidup; VERIFIER menandatangani LB-006…LB-008.
3. Gelombang 3 (bila owner mau) menunggu pembacaan isi berkas besar berikutnya dan usulan terpisah —
   bukan dilanjutkan otomatis.

## 6. Penutupan goal line budget — LB-000…LB-008 COMPLETE (ronde 5)

Bagian 1–5 di atas ditulis saat Gelombang 2 baru selesai. Keadaan berubah pada ronde berikutnya, dan
bagian ini menggantikannya sebagai status akhir.

| Task | Sumber | Hasil | Status |
|---|---|---|---|
| LB-000 | gate lama (order-service, 650) | `scripts/check-line-budget.sh` + `ci/line-budget-baseline.json`, cakupan 7 ekstensi | COMPLETE |
| LB-001 | `merchant-web/src/lib/types.ts` 742 | folder `types/` 10 berkas, maksimum 201 baris | COMPLETE |
| LB-002 | `backend/api-gateway/src/index.ts` 2271 | 19 modul, maksimum 286 baris, `index.ts` 140 baris | COMPLETE |
| LB-003 | `backend/auth-service/.../auth_service.go` 1845 | 10 berkas, maksimum 286 baris | COMPLETE |
| LB-004 | `backend/merchant-service/.../merchant_service.go` 1028 | 8 berkas, maksimum 272 baris | COMPLETE |
| LB-005 | `backend/payment-service/.../wallet_service.go` 1585 | 9 berkas, maksimum 269 baris | COMPLETE |
| LB-006…LB-008 | tiga service merchant | 15 berkas, maksimum 272 baris | COMPLETE |

Baseline: **527 → 519 entri**. Tidak satu pun dari delapan path sumber asli masih tercatat di baseline.

**Verifikasi independen** — kesembilan task punya `docs/agent/verification/<TASK-ID>.md` ber-verdict PASS.
Yang direproduksi verifier, bukan dikutip dari builder: deklarasi top-level kolom-0 identik (LB-003
57=57, LB-004 36=36, LB-005 31=31, LB-001 58=58, LB-006 15=15, LB-007 17=17, LB-008 39=39; hilang 0,
tambahan 0); `go build`/`vet`/`test` exit 0 untuk keempat service Go; `docker build` exit 0 untuk
merchant, auth, payment, dan api-gateway; `merchant-web` build/test(16/16)/lint exit 0.

**Gate terbukti bisa gagal**, bukan hanya hijau: berkas baru 305 baris → `NEW 305 > 300`, rc 1; berkas
baseline +1 baris → `GREW 599 > 598`, rc 1; pohon bersih → `OK: 3173 tracked code files (519
baselined)`, rc 0. Wiring: `Makefile:150` (dipanggil `lint:` di 159) dan `staging.yml:65`.

**CI pada SHA terakhir `ae37b39c`**: `Task Evidence Gate` success, `Coverage Gate` success, `CI/CD
Staging` success. Validator evidence lulus lokal.

**Dua koreksi kejujuran yang dicatat, bukan disembunyikan:**
1. LB-002 bukan pemindahan baris murni. Bentuk `registerX(app, deps)` memang yang diperintahkan goal,
   tetapi ringkasan evidence semula menyebut "moved verbatim"/"pure file split" — sudah diperbaiki, dan
   `docs/agent/verification/LB-002.md` memuat temuannya. Route (201 literal), urutan 45 registrasi, dan
   permukaan HTTP tetap sama; `JWT_SECRET` pindah ke `app/security.ts:16` dan tidak hilang.
2. `docker build` yang semula `NOT_RUN` (daemon mati, lalu timeout 300s) sudah dijalankan ulang dan
   exit 0. Bukti lama diperbarui, bukan dibiarkan berdiri.

  **Masih terbuka, di luar goal ini:** `AGENTS.md` milik agent lain, dan
  `backend/order-service/cmd/api/internal_route_auth_guard_test.go` (test penjaga yang sudah hijau 4/4
  tetapi belum di-commit) beserta temuan `?is_admin=true` pada `HandleListSettlements` — keduanya
  menunggu keputusan pemilik, bukan bagian dari line budget.

## 7. Ronde 6 — Gelombang 2 lanjutan (LB-009, LB-011, LB-012) + dua cacat gate

### Apa yang selesai

| Task | Berkas sumber | Hasil | Baseline | Commit |
|---|---|---|---|---|
| LB-009 | `merchant_handler.go` 547 | 5 berkas · 130/131/107/179/35 | 519 → 518 | di ronde sebelumnya; verifikasi `8c90493e` |
| LB-011 | `admin.routes.ts` 476 | barrel 25 + 5 modul · 103/122/112/124/35 | 518 → 517 | `eb84a24e` |
| LB-012 | `phase_routes.go` 585 | 83 + 6 modul · 111/126/102/84/54/101 | 516 → 515 | `d750cb75` |

Baseline akhir: **515 baselined**, `OK: 3196 tracked code files within budget`. Tiga path sumber asli
(`merchant_handler.go`, `admin.routes.ts`, `phase_routes.go`) tidak lagi tercatat di baseline.
`phase_handlers.go` (302) **belum** disentuh dan tetap tercatat — itu LB-013, belum dimulai.

### Bukti yang dijalankan

- **LB-011**: 451 baris registrasi identik & berurutan terhadap `git show HEAD:` (skrip membandingkan
  setiap baris dan berhenti pada perbedaan pertama); `tsc --noEmit` exit 0 nol galat; `npm test`
  904 lulus / 3 dilewati / 168 suite.
- **LB-012**: 503 baris route identik & berurutan; deklarasi paket 4 → 4 (hilang 0, tambah 0);
  `go build`/`go vet` exit 0; `go test -timeout 5m ./...` (perintah resmi `Makefile:121`) exit 0 dengan
  16 paket ok / 0 gagal; `gofmt -l` kosong.
- **LB-009**: verifier menulis `docs/agent/verification/LB-009.md` verdict PASS dan mereproduksi sendiri
  deklarasi 23=23, badan identik, build/vet/test, gate, plus satu mutasi nyata.
- **CI**: `fb42e245` dan `12012728` keduanya `CI/CD Staging` success dengan `Repository Gates` success,
  nol job gagal. `Repo` bersih sesudah setiap push.

### Dua cacat gate yang ditemukan, bukan ditutupi

1. `scripts/openapi_route_drift.mjs` menyimpan daftar berkas rute secara hardcoded per layanan. Setelah
   LB-011 dan LB-012 memindahkan rute, gate melaporkan `434` lalu `8` rute "kontrak tanpa handler" —
   padahal handler-nya hanya berpindah berkas. Diperbaiki di `fb42e245` (admin) dan `12012728` (Go).
2. Lebih dalam: cabang Go di gate memakai `extractGoRoutes(presentEntries[0])`, sehingga daftar `entries`
   layanan Go **diabaikan diam-diam** — cacat yang membuat 26 rute `phase_routes_admin.go` tak pernah
   terukur sejak berkas itu dipisah. Kini keduanya membaca seluruh berkas terdaftar.

### Debt yang diakui bernama, bukan lewat angka

26 rute `phase_routes_admin.go` (25 unik) masuk
`scripts/openapi-route-drift-quarantine.json`. Baseline **tidak dinaikkan** (173 tetap 173) karena
`AGENTS.md` §14.7 melarang debt baseline naik. Tiga aturan karantina diuji: hanya entri beralasan yang
mengizinkan, entri basi memerahkan gate, dan rute di luar karantina tetap dihitung.
**Mutasi:** membuang satu entri → `174 > 173` GAGAL exit 1; dipulihkan → OK exit 0.

### Kesalahan saya sendiri di ronde ini

- Skrip pemecah LB-012 membuang blok variabel peran (baris 21-42) sehingga `phase_routes_admin.go`
  menunjuk simbol tak ada — ditangkap `go build`, bukan asumsi.
- Detektor import memakai pencocokan substring (`"os" in body`), bukan batas kata; tiga berkas hasil
  salah menandai import terpakai/tidak.
- Empat test penjaga membaca `phase_routes.go` sebagai satu berkas dan kehilangan route setelah
  pemindahan; dua di antaranya sudah memakai pola glob yang benar di repo ini, jadi disamakan.
- Tambalan pertama membuat `internal_route_auth_guard_test.go` 336 baris dan gate menolaknya
  (`NEW 336 > 300`); helper dipisah, gate **tidak** dilonggarkan.
- Berkas review-queue LB-011 tertinggal meski commit-nya sudah bertag `[REVIEW:authz]`; ditulis di ronde
  ini.

### Yang tidak dijalankan, dan alasannya

- **Verifikasi independen LB-011 dan LB-012: NOT_RUN.** Keduanya masih `PARTIAL` dengan
  `unproven_requirements` yang menyebutnya; §17.4 melarang builder menetapkan COMPLETE.
- **`docker build` untuk kedua SHA: NOT_RUN** (bukan prasyarat pemecahan; diminta ke verifier di evidence).

### Menunggu pemilik

Review queue kini memuat 25 entri, sembilan di antaranya dari Gelombang 2 ini: `LB-002`…`LB-009` dan
`LB-012`, plus `LB-011` yang baru ditulis. Menurut §14.10 agent tidak berwenang mencabutnya; yang bisa
saya siapkan adalah lembar keputusan berisi ringkasan tiap entri agar pemilik dapat memutuskan sekali
duduk.
