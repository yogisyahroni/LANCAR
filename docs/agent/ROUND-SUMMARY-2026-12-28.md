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
