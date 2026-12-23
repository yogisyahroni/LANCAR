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

## B.3 — Bukti integrasi DB via CI — BELUM

## B.4 — errcheck jalur uang/keselamatan/identitas — BELUM

## B.5 — `scripts/check-lint.sh` diverifikasi di CI Linux — BELUM

## B.6 — Konsistensi lockfile es-toolkit/axios + npm audit — BELUM

## B.7 — Selaraskan angka DX-2026-005 dan progress hardening — BELUM
