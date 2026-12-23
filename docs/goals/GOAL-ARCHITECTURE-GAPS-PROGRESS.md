# GOAL-ARCHITECTURE-GAPS — progress

**Branch:** `staging`
**Mulai:** 2026-12-23
**Status:** PARTIAL (A selesai; B.1 selesai; B.2–B.7 belum)

## Aturan yang dipegang sepanjang goal

- Commit per butir, **push per round** (keputusan owner 2026-12-17, AGENTS.md §5).
  Penyimpangan dari kadens "push per butir" dicatat di sini sebagai keputusan owner,
  bukan kelalaian.
- Tidak menurunkan floor coverage, tidak menaikkan `maxSkips`, tidak menaikkan ratchet.
- Bagian A **tidak mengubah kode atau skema**: tidak ada tabel atau kolom baru, dan
  `ledger_entries` tidak disentuh.
- Setiap perbaikan didahului test yang **gagal dulu**.

---

## A — Audit 8 celah arsitektur — DONE

Keluaran: `docs/ARCHITECTURE-GAP-INVENTORY.md` (8 butir, status ADA/SEBAGIAN/BELUM,
bukti path:baris, risiko, ukuran kerja, dan 3 usulan prioritas).

Recon awal sesi: `git status` bersih, `HEAD=0c0fabf1`, `git log -20` dibaca,
`GOAL-POST-TASK-HARDENING-PROGRESS.md` dibaca.

### Catatan proses yang jujur

Empat subagent pembantu audit dijalankan untuk memetakan A1–A8, lalu **ketiganya mati
kena HTTP 429 (RATE_LIMIT)** sebelum menulis berkas apa pun; satu (`audit-ab`) sempat
melapor sebelum mati. Karena itu seluruh bukti di inventaris dikumpulkan ulang sendiri
dengan grep/read langsung.

Satu klaim subagent yang sudah mati **terbantahkan** dan tidak dipakai: klaim bahwa dua
`circuitbreaker.go` identik byte-per-byte. SHA256 berkas berbeda dan ukurannya berbeda
(5427 vs 5454 byte); yang benar adalah kode identik setelah komentar dibuang.

Tiga klaim lain yang masih bertanda "(penelusuran)" sudah diverifikasi ulang langsung
sebelum dokumen di-commit:

- `auth_handler.go:1047` `HandleAdminSetCourierProfilePhoto` memang tidak memanggil
  `ValidateSecureUpload` dan hanya membaca header `Content-Type`.
- `product_catalog_handler.go:290` memang `_ = r.ParseMultipartForm(10 << 20)` — error
  dibuang.
- `developer-platform/internal/handler.go:66` memang memakai prefiks ganda
  `/api/v1/developer/v1/`.

### Temuan yang mengubah asumsi awal

1. **A4:** komentar di `domain/ride_incentive_fraud.go:10` menyatakan vertikal delivery
   sudah menjaga penyalahgunaan promo. Itu **terbantahkan**: `CheckPromoAbuse` dan
   `CheckMultiAccountDevice` (`auth_abuse_protection.go:322,341`) hanya ada di berkas
   definisinya dan **tidak dipanggil di mana pun**.
2. **A3:** `ScanRequest` menerima `latitude`/`longitude` mentah
   (`order_handler.go:344-348`) tetapi `order_consolidation.go` tidak memuat
   `haversine`, `distance`, `radius`, maupun `geofence` — nol hasil.
3. **A2:** hanya `developer-platform` yang limitnya bisa diubah tanpa restart
   (`handler.go:77-88`). Sisanya env-saat-start (order-service) atau literal
   (auth-service: 3 req/300 s OTP, 5 req/600 s verifikasi).

---

## B.1 — `jakartaLoc` jadi zona default platform — DONE

Commit `ffd203e2`. Fallback untuk merchant kosong dan zona merchant tidak valid sekarang
memakai `platformDefaultLocation()` dengan konstanta bernama
`platformDefaultTimezoneName` dan env `PLATFORM_DEFAULT_TIMEZONE`; zona merchant valid
tetap selalu menang. `jakartaLoc` disisakan sebagai zona WIB eksplisit untuk fixture test.

```
sebelum patch   TestFoodMerchantTimezoneEmptyUsesPlatformDefault
                MERAH: foodMerchantTimezone("") = "Asia/Jakarta", ingin Asia/Jayapura   merah_exit=1
sesudah patch   4/4 PASS                                                             hijau_exit=0
go build/vet/test ./...  exit 0 (15 paket)     gofmt kelima berkas bersih
```

Dua celah pada percobaan pertama, dicatat sebagai kesalahan proses bukan hasil:
penandaan `gofmt` massal ternyata artefak pipeline PowerShell (dibuktikan: `gofmt -d`
kosong dan `CR_count=0`), dan `PLATFORM_DEFAULT_TIMEZONE` sempat tidak tercantum di
`.env.example` sebelum diperbaiki (AGENTS.md §11).

---

## B.2 — `BroadcastComposer.tsx` label zona — DONE

Recon mengonfirmasi klaim goal: `admin-dashboard/src/pages/broadcasts/BroadcastComposer.tsx`
sudah menurunkan label dari zona peramban admin — `Intl.DateTimeFormat().resolvedOptions().timeZone`
(`:38-44`), label pendek `:46-55`, dan `formatScheduleWallClock` memakai
`timeZone: browserZoneName` (`:60-69`). Satu-satunya `WIB` tersisa memang komentar di `:34`,
dan komentar itu menjelaskan justru mengapa label tidak boleh dipaku WIB.

Yang belum ada adalah **guard**, dan `admin-dashboard` tidak punya runner unit test sama
sekali (hanya `test:e2e:a11y`/`test:e2e:visual` Playwright). Ditambahkan meniru preseden
`merchant-web/scripts/timezone-label.test.mjs`: `admin-dashboard/scripts/broadcast-timezone.test.mjs`
dengan `node --test`, tanpa dependensi baru, plus skrip `npm test` di `package.json`.

**Temuan tambahan di luar butir:** percobaan pertama guard menandai
`admin-dashboard/src/components/ActiveOrdersTable.tsx` sebagai pelanggaran. Setelah
diperiksa, berkas itu **contoh yang benar**: ia punya tabel `LABEL_ZONA`
(`Asia/Jakarta`→`WIB`, `Asia/Makassar`→`WITA`, `Asia/Jayapura`→`WIT`, `:41-43`) dan
menurunkan label dari `operating_timezone` order (`:46-47`, `:66`), dengan fallback jujur
ke nama zona apa adanya. Jadi yang salah cakupan guard, bukan kodenya; guard diperbaiki
agar mengecualikan berkas yang **mendefinisikan pemetaan IANA→label** (dideteksi dari
bentuk kode, bukan nama berkas).

```
baseline npm test          5 pass / 0 fail            baseline_exit=0
mutasi: `(WIB)` hardcode   not ok 4 (asersi)          mutasi_exit=1
setelah dipulihkan         5 pass / 0 fail            pulih_exit=0
git status berkas mutasi   kosong (pulih sempurna)
```

Guard juga disambungkan ke CI: step `Run admin-dashboard unit guard` (`npm test`) masuk job
`admin-dashboard-a11y` di `.github/workflows/staging.yml`, sebelum Playwright dipasang.

Catatan proses: percobaan mutasi pertama gagal **parse-time** di PowerShell (backtick di
dalam string berkutip-ganda). Karena gagal saat parse, tidak ada baris yang dieksekusi dan
berkas tidak tersentuh — diulang dengan string berkutip-tunggal. Dua percobaan `npm test`
yang tidak membaca exit code dengan benar juga dibuang, bukan dicatat sebagai hasil.

Nomor baris lama (`BroadcastComposer.tsx:794`) sudah tidak berlaku dan dikoreksi di
`docs/bug-sweep/BUG-TIMEZONE-PARTITION-MULTIZONE-001.md`.

## B.3 — Bukti integrasi DB via CI — DONE

Butir ini meminta bukti integrasi DB dijalankan lewat workflow CI, bukan lewat mesin agent.
Buktinya ada pada run CI yang sudah selesai:

```
run            51311608211  (CI/CD Staging, SHA c3f79446)
job            Migration Test  158512359595  success
log memuat     You are now connected to database "tembus_ci" as user "tembus_ci".
               CREATE EXTENSION  (tiga kali)
               PostgreSQL init process complete; ready for start up.
run total      39 job, 0 gagal
```

**Batas yang tetap dipegang:** yang terbukti adalah **migrasi nyata di Postgres berisi**.
Query laporan/ads lintas zona (WITA/WIT) pada DB berisi **belum** dijalankan, jadi baris itu
tetap `NOT_RUN` di `DX-2026-005.md` dan tidak diklaim tertutup.

## B.5 — `check-lint.sh` di CI Linux — DONE

Recon membalik premis butir ini. Masalahnya bukan "skrip tidak bisa jalan di mesin agent",
melainkan **skrip itu tidak pernah dipanggil workflow mana pun**:

```
.github/workflows/staging.yml:53   bash scripts/check-lint-target-coverage.sh
                                   ^ memeriksa CAKUPAN target Makefile, bukan jumlah temuan
Makefile:159                       lint: check-line-budget check-test-coverage check-lint-coverage
                                   ^ tidak memuat target `check-lint`
Makefile:210-211                   check-lint: @bash scripts/check-lint.sh   (ada, tapi tak terjadwal)
```

Jadi angka `scripts/errcheck-baseline.json` selama ini hanya diukur dari mesin agent — persis
kesenjangan yang butir ini minta ditutup.

Disambungkan lewat job baru `errcheck-ratchet` (Errcheck Ratchet (Linux)): setup-go 1.26.12,
setup-node 22, `golangci-lint@v2.16.0`, `npm ci` di `admin-dashboard` dan
`backend/admin-service` (skrip menjalankan `npx --no-install tsc --noEmit` pada keduanya),
lalu `bash scripts/check-lint.sh`.

```
run e7ba184f   51324220015
job            158554842002  Errcheck Ratchet (Linux)
               status=completed conclusion=success   11:45:50Z -> 11:48:07Z
```

**Angka dari Linux akhirnya terbaca dan cocok persis dengan pengukuran PowerShell:**

```
Errcheck Ratchet (Linux)    run 51324220015, job 158554842002   completed/success
  ✅ integration-gateway (37 = utang tercatat, tidak bertambah)
  ✅ merchant-service   (70 = utang tercatat, tidak bertambah)
  ✅ order-service     (239 = utang tercatat, tidak bertambah)
  ✅ sembilan layanan lain bernilai 0
  ℹ utang errcheck tercatat: 346 temuan
  ✅ Migration version dupes: OK
  ✅ tsc (admin-dashboard): OK
  ✅ tsc (backend/admin-service): OK
  ✅ check-lint bersih
```

Tidak ada satu pun baris "melebihi utang tercatat", jadi ratchet tidak dilanggar di Linux.
Perbedaan yang sempat saya takutkan (angka PowerShell vs Linux) **tidak terjadi**.

**Temuan kecil yang diperbaiki:** keluaran gate mencetak `346 temuan di 11 layanan` padahal
loop memeriksa **12** layanan — angka itu ditulis tangan dan tertinggal. Sekarang memakai
`$services_checked` dari penghitungan. Gate yang salah menghitung melemahkan kepercayaan pada
angkanya sendiri, jadi ini bukan kosmetik.

Satu catatan proses: pembacaan log sempat gagal dua kali dengan
`run 51324220015 is still in progress` walaupun job sudah `completed/success` — GitHub baru
menyajikan log setelah **seluruh run** selesai, bukan setelah job-nya selesai. Run itu kemudian
berakhir `cancelled` karena concurrency group membatalkan run lama saat commit berikutnya
masuk; job ratchet sendiri sudah `success` sebelum pembatalan, dan log tetap terbaca.

**Kesalahan proses yang tertangkap sebelum commit:** percobaan pertama menyisipkan blok job
baru **di dalam** `core-part-a-runner-contract`, sehingga tiga langkah validasi job itu
(`setup-node`, `Validate authenticated staging gate runner`, `Validate golangci-lint pin`)
berpindah ke job baru. YAML tetap sah secara sintaksis sehingga validator tidak menangkapnya;
ketahuan saat memeriksa langkah per job. Diperbaiki, lalu divalidasi ulang: `yaml_ok jobs=29`,
`core-part-a-runner-contract` 4 langkah, `errcheck-ratchet` 7 langkah, `struktur_ok`.

## B.4 — errcheck jalur uang/keselamatan/identitas — DONE

Ketiga layanan yang disebut goal sudah dikerjakan, dan setiap syarat butir ini terpenuhi:

| Syarat goal | Keadaan |
|---|---|
| Triase hanya kode non-test | Setiap pengukuran dipisah `produksi` vs `test`; temuan yang diperbaiki semuanya non-test (2 temuan di berkas test order-service sengaja ditinggalkan) |
| Perbaiki dulu jalur uang/keselamatan/identitas | 30 temuan: payment, settlement, penagihan roadside, klaim towing, respons pembayaran/OTP/webhook tracking |
| Masing-masing dengan test | Tiga guard baru (`TestNoBareDeferredRollback`, `TestNoBareJSONEncodeToResponseWriter`, `TestNoBareDeferredCleanup`), semuanya terbukti merah-dulu lalu hijau |
| Turunkan baseline ratchet | 376 → 346 di `scripts/errcheck-baseline.json` |
| Sisanya diklasifikasi di `ERRCHECK-DEBT.md` | Ada, per fungsi, dengan alasan aman/tidak per kelompok |

Angka: `order-service` 259 → 239, `integration-gateway` 45 → 37, `merchant-service` 72 → 70.
Tidak ada plafon yang dinaikkan di ronde mana pun.

**Sisa yang tidak dibayar, dan alasannya:** 346 temuan yang tersisa adalah penutupan sumber
daya plus satu `Decode`, di luar jalur uang/keselamatan/identitas. Rinciannya per layanan
(bukan agregat): `integration-gateway` 37 (26 produksi / 11 test), `merchant-service` 70
(58/12), `order-service` 239 (161/78) — lihat `docs/bug-sweep/ERRCHECK-DEBT.md`. Goal meminta
sisanya **diklasifikasi**, bukan dihabiskan — jadi pekerjaan butir ini selesai, dan sisa itu tetap
terlihat sebagai utang yang tercatat, bukan dihapus dari pandangan.

Dua pengecualian yang **tidak** otomatis aman dan sengaja tidak saya klaim bersih: `file.Close`
di `merchant-service` (galat close pada berkas tulis bisa berarti flush gagal) dan satu
`(*encoding/json.Decoder).Decode` di `integration-gateway` yang berkas klasifikasinya sendiri
menulis "perlu diperiksa per kasus sebelum diklaim aman".

### order-service — 20 rollback transaksi — DONE (commit `96e067c2`)

Penyaringan memakai daftar kata goal menghasilkan **2 temuan, keduanya di berkas test** yang
justru dikecualikan goal. Celah nyatanya ada di `defer tx.Rollback()` — tidak ada di daftar
kata, tetapi langsung menentukan integritas transaksi.

```
sebelum patch  20 pelanggaran, merah_exit=1
sesudah patch  hijau_exit=0
errcheck       259 -> 239 (turun tepat 20)     baseline 376 -> 356
go build/vet   exit 0        go test ./...  exit 0 (15 paket)      make lint exit 0
```

### integration-gateway — 8 encode respons — DONE

Penyaringan kata kunci goal lagi-lagi menghasilkan **0 dari 34** temuan produksi, padahal
tujuh `json.NewEncoder(w).Encode(...)` telanjang berada di jalur uang
(`payment_handler.go:41,66`), identitas (`otp_handler.go:100`), dan keselamatan
(`tracking_webhook_handler.go:137`, `logistics_handler.go:225`), plus `w.Write` di health
probe (`cmd/api/main.go:172`).

Kedelapan lokasi sudah mengirim header sebelum menulis body, jadi galatnya tidak bisa menjadi
HTTP 500. Diseragamkan ke bentuk eksplisit yang sudah dipakai service ini
(`maps_handler.go:105`, `payment_handler.go:92`, `pos_handler.go:422`).

Guard: `TestNoBareJSONEncodeToResponseWriter`.

```
sebelum patch  8 pelanggaran, merah_exit=1
sesudah patch  hijau_exit=0
errcheck       45 -> 37 (produksi 34 -> 26; sisa Encode/Write = 0)
               baseline 356 -> 348
go build/vet   exit 0        go test ./... exit 0 (5 paket)        make lint exit 0
gofmt          bersih (7 berkas)
```

**Dua kesalahan proses yang tertangkap dan diperbaiki, dicatat apa adanya:**

1. `_ = w.Write(...)` adalah `assignment mismatch` karena `http.ResponseWriter.Write`
   mengembalikan `(int, error)`. `go build` yang menangkapnya (`build_exit=1`) **setelah**
   guard teks melaporkan hijau. Guard berbasis teks adalah pelengkap `go build`, bukan
   penggantinya. Diperbaiki menjadi `_, _ = w.Write(...)` dan guard diperluas mengenalinya.
2. `gofmt -l` menandai `cmd/api/main.go` karena empat baris di closure `/health` kehilangan
   satu tab (akibat penggantian regex saya). `gofmt -d` dipakai dulu untuk memastikan
   diff-nya hanya itu, baru `gofmt -w` — sehingga tidak ada bagian lain yang ikut berubah.

### merchant-service — 2 temuan — DONE

Dari 60 temuan produksi, 57 hanyalah penutupan sumber daya (`Close`), tetapi **dua bukan** dan
keduanya masuk kategori yang dicari goal:

| Berkas:baris | Jalur | Kenapa penting |
|---|---|---|
| `postgres_merchant_access_repository.go:145` | identitas/akses — `ReplaceStaffBranches` | rollback gagal = hak akses staf merchant tertinggal setengah berubah |
| `merchant_menu_handler.go:58` | unggah menu — `r.MultipartForm.RemoveAll` | pembersihan gagal = berkas temp menumpuk sampai partisi penuh |

Guard: `TestNoBareDeferredCleanup` (menolak `defer tx.Rollback()` dan
`defer r.MultipartForm.RemoveAll()` tanpa closure).

```
sebelum patch  merah_exit=1 (2 pelanggaran: handler:58, repository:145)
sesudah patch  guard_exit=0
errcheck       72 -> 70 (produksi 60 -> 58; sisa non-Close = 0)
               baseline 348 -> 346
go build/vet   exit 0   go test ./... exit 0 (8 paket)   make lint exit 0
gofmt          bersih (3 berkas)
```

## B.5 — `scripts/check-lint.sh` diverifikasi di CI Linux — BELUM

## B.6 — Konsistensi lockfile es-toolkit/axios + npm audit — DONE

### Versi terkunci sesudah penyelarasan

| Lockfile | `axios` | `es-toolkit` |
|---|---|---|
| `admin-dashboard/package-lock.json` | 1.23.0 | 1.54.0 |
| `backend/admin-service/package-lock.json` | 1.23.0 | — |
| `frontend/package-lock.json` | **1.23.0** (dari 1.21.1) | 1.54.0 |
| `merchant-web/package-lock.json` | 1.23.0 | — |

`frontend` adalah satu-satunya workspace yang tertinggal pada 1.21.1 padahal deklarasinya
`^1.21.1` mengizinkan 1.23.0, jadi itu inkonsistensi nyata, bukan kosmetik.

**`package.json` tidak berubah sama sekali** — `git diff --name-only -- '*package.json'`
kosong. Satu-satunya berkas yang berubah adalah `frontend/package-lock.json`.

Catatan proses yang jujur: `npm install axios@1.23.0 --package-lock-only` **juga** menulis
`"axios": "^1.23.0"` ke `frontend/package.json`. Deklarasi itu dipulihkan manual
(`git checkout -- frontend/package.json`) sehingga rentang tetap `^1.21.1` sementara
lockfile tetap mengunci 1.23.0 — masih sah karena berada di dalam rentang itu. Tanpa
pemulihan itu, syarat goal "tidak boleh ada perubahan `package.json`" akan dilanggar tanpa
saya sadari.

### Konsistensi dan audit

```
npm ci --dry-run (frontend)   exit 0, "change axios 1.21.1 => 1.23.0"
                             -> lockfile konsisten dengan package.json
npm audit, empat workspace    axios & es-toolkit: BERSIH di semua workspace
```

Sisa `npm audit` seluruhnya transitif dan tidak menyangkut kedua paket:

| Workspace | Sisa |
|---|---|
| `admin-dashboard` | minimatch (low), semver (moderate) |
| `frontend` | minimatch (low), parse5 (**high**), semver (moderate) |
| `merchant-web` | minimatch (low), semver (moderate) |
| `backend/admin-service` | protobufjs (moderate), semver (moderate) |

`parse5` belum ditutup pada ronde ini dan dicatat sebagai temuan terbuka, bukan disembunyikan.

### Catatan rilis yang relevan (dibaca dari sumber resmi)

**axios 1.23.0** (rilis 2026-12-21) — yang penting bagi repo ini:
- Timeout yang terjadi **setelah header tiba tetapi sebelum body selesai** kini ditolak dengan
  `ECONNABORTED` (atau `ETIMEDOUT` dengan `clarifyTimeoutError`), bukan lagi
  `ERR_BAD_RESPONSE`/`ECONNRESET`, **dan galat itu tidak membawa `error.response`**.
- `axios(url, config)` tidak lagi menulis `url` ke objek config pemanggil.
- `mergeConfig`/`utils.merge` lebih cepat ~10–15% per request untuk instance `axios.create()`.

**es-toolkit 1.54.0** (rilis 2026-12-11) — ada perubahan hasil, bukan hanya perbaikan:
- `throttle` kini berjalan sekali di akhir tiap jendela saat pemanggilan berkelanjutan;
  `flush` membuka jendela baru. `compat/debounce`/`compat/throttle` disamakan dengan Lodash.
- `round(1.005, 2)` kini `1.01` (sebelumnya `1`).
- `compat/capitalize`, `compat/truncate`, `compat/invoke`, `compat/matchesProperty` berubah.

**Pemeriksaan dampak:** kode sumber `frontend/` dan `admin-dashboard/` **tidak mengimpor
`es-toolkit` sama sekali** (grep `from 'es-toolkit` = 0 hasil), sehingga perubahan
`throttle`/`round`/`compat` tidak menyentuh kode kita — paket itu murni transitif.

Untuk axios, jalur "hasil tidak diketahui" di `frontend/src/lib/orderTransaction.ts:111-119`
sudah memuat `ECONNABORTED` dan `ETIMEDOUT`. Ditambahkan test regresi yang menyebut versi
axios secara eksplisit dan mengunci tiga semantik: (1) kode timeout tanpa `response` =
transport/unknown, (2) kode sama dengan `response` bukan unknown, (3) keduanya memicu
retry aman.

Bukti dua arah (pengukuran ulang dengan exit code yang dibaca langsung dari vitest):

```
baseline (9 test)                 9 passed                      baseline_exit=0
sesudah test regresi (10 test)   10 passed                      hijau_exit=0
mutasi: ECONNABORTED dicabut      1 failed | 9 passed            MUTASI exit=1
setelah dipulihkan               10 passed                      PULIH  exit=0
git status sumber orderTransaction.ts   kosong (pulih sempurna)
```

Catatan proses: percobaan pertama mencatat `mutasi_exit=0` karena exit code tertangkap dari
`Select-String` di ujung pipeline, bukan dari vitest. Pengukuran itu dibuang dan diulang
dengan keluaran dialihkan ke berkas; angka yang dipakai adalah `exit=1` di atas.

## B.7 — Selaraskan angka DX-2026-005 dan progress hardening — DONE

Diperbarui dengan angka terukur (bukan ingatan):

| Dokumen | Yang dikoreksi |
|---|---|
| `docs/task-evidence/DX-2026-005.md` | tabel ratchet `45/72/259 → 37/70/239`, total `397 → 376 → 346`; tiga utang zona (`:414`, `:84`, `BroadcastComposer`) ditandai **TERTUTUP** dengan commit `ffd203e2`/`fc9d3f2a`; baris bukti integrasi DB dari `NOT_RUN` menjadi **SEBAGIAN** dengan run `51311608211` job `Migration Test`; catatan `check-lint.sh` NOT_RUN diganti temuan bahwa skrip itu memang tidak pernah dipanggil CI |
| `docs/goals/GOAL-POST-TASK-HARDENING-PROGRESS.md` | tabel Gate ditambah baris CI `c3f79446` (39 job, 0 gagal, 3 `skipped`), bukti integrasi DB, ratchet `376 → 346` dengan tiga commit pembayar, dan status job `errcheck-ratchet` |

Angka di `GOAL-POST-TASK-HARDENING-PROGRESS.md` ternyata **tidak** mengandung nilai ratchet
usang (hanya dua sebutan tentang klasifikasi `rows.Err()`), jadi yang ditambahkan adalah baris
keadaan terbaru, bukan koreksi angka yang salah.
