# LAPORAN AKHIR — GOAL AUDIT CELAH ARSITEKTUR + SISA HARDENING

**Branch:** `staging`
**Sifat:** laporan penutup. Setiap angka di sini berasal dari pengukuran yang dijalankan
pada sesi ini (PowerShell di mesin agent, dan log GitHub Actions Linux bila disebut run).
Yang tidak dijalankan ditulis `NOT_RUN`, bukan diasumsikan.

---

## 1. Inventaris 8 celah arsitektur (bagian A)

Dokumen lengkap: `docs/ARCHITECTURE-GAP-INVENTORY.md` (349 baris, commit `35ee349c`).
Audit ini **read-only**: tidak ada kode, skema, tabel, atau kolom yang diubah untuknya.

| # | Butir | Status | Ukuran | Prioritas |
|---|---|---|---|---|
| 1 | Circuit breaker pada panggilan keluar | SEBAGIAN | M | **P2** |
| 2 | Rate limit lima permukaan | SEBAGIAN | S | **P1** |
| 3 | Jarak POD + tolak mock location | BELUM | M | **P3** |
| 4 | Fraud di luar ride | BELUM | M | — |
| 5 | Soft delete + konflik PDP | ADA | M | — |
| 6 | `market_code` | SEBAGIAN | L | — |
| 7 | Validasi unggahan + pindai virus | SEBAGIAN | M | **P2** |
| 8 | Versioning API | SEBAGIAN | M | — |

Temuan yang paling menentukan arah pekerjaan berikutnya:

1. **Breaker hanya menutup sebagian kecil panggilan keluar.** Ada di JNE/JNT/Zenziva dan di
   jalur Midtrans `order-service`. TomTom, FCM, dan S3 tidak punya breaker — hanya timeout.
2. **Rate limit OTP adalah literal**, bukan konfigurasi — melanggar AGENTS.md §6.1, dan satu-satunya
   permukaan yang langsung membakar biaya nyata (SMS berbayar).
3. **Bukti serah-terima tidak memeriksa jarak sama sekali**, dan tidak menolak mock GPS.
4. **`CheckPromoAbuse` dan `CheckMultiAccountDevice` adalah dead code** — aturan fraud-nya ada di
   kode tetapi tidak pernah dipanggil.
5. **`orders` dan `users` tidak membawa `market_code`**; ia diperoleh dari relasi, sehingga filter
   market hanya bisa ditegakkan di tempat yang ingat melakukannya.

### Usulan 3 prioritas (perubahan minimal, tanpa tabel/kolom baru)

| Prioritas | Perubahan | Ukuran | Risiko |
|---|---|---|---|
| **P1** | Tiga literal di `auth-service/internal/middleware/rate_limiter.go:46,52,59` dibaca dari `system_configs` yang sudah ada, default dipertahankan sebagai fallback | S | Rendah — bentuk API limiter tidak berubah |
| **P2** | `MenuPhotoScanner` dipindah ke paket bersama dan dipanggil di `upload_security.go`, menutup enam jalur sekaligus | M | Sedang — menyentuh jalur KTP |
| **P3** | Radius POD memakai `haversineKM` yang sudah ada (`order_service_geo.go:36`) + `RiskLevel` dari mesin anti-fake-GPS; ambang disimpan sebagai config | M | Sedang — ambang terlalu ketat menolak kurir sah |

---

## 2. Empat galat jalur uang yang ditutup (bagian B)

| Butir | Commit | Bukti |
|---|---|---|
| B.1 zona default platform | `ffd203e2` | `platform_timezone.go` + env `PLATFORM_DEFAULT_TIMEZONE`; test merah-dulu (`foodMerchantTimezone("") = "Asia/Jakarta", ingin Asia/Jayapura`) → hijau 4/4; 15 paket `exit 0` |
| B.2 label zona broadcast | `fc9d3f2a` | `BroadcastComposer.tsx:40,66` memakai `Intl`; "WIB" hanya tinggal komentar `:34`; guard `broadcast-timezone.test.mjs` 5/5, mutasi `(WIB)` → `exit=1`; `npm test` masuk job CI `admin-dashboard-a11y` |
| B.3 bukti integrasi DB | run `51311608211`, job `158512359595` | `Migration Test` success; log memuat `connected to database "tembus_ci"` + 3× `CREATE EXTENSION`; 39 job, 0 gagal |
| B.6 dependensi | `9da30386` | `axios` 1.23.0 seragam di 4 lockfile, `es-toolkit` 1.54.0; `package.json` **nol** perubahan; `npm audit` bersih; test regresi `orderTransaction.test.ts` (10 test, mutasi `ECONNABORTED` → `exit=1`) |

---

## 3. Galat errcheck jalur uang/keselamatan/identitas (B.4)

**30 temuan ditutup** dengan ratchet **turun**: 376 → 346.

| Layanan | Sebelum | Sesudah | Ditutup | Commit |
|---|---|---|---|---|
| `order-service` | 259 | 239 | 20 | `96e067c2` |
| `integration-gateway` | 45 | 37 | 8 | `c3f79446` |
| `merchant-service` | 72 | 70 | 2 | `ea74bf43` |
| **Total** | **376** | **346** | **30** | |

Riwayat ratchet di repo ini: **467 → 429 → 376 → 356 → 348 → 346**.

Yang ditutup, per kelas:

- **Rollback yang gagal tanpa jejak** (order-service): transaksi yang `tx.Rollback()` gagal akan
  meninggalkan koneksi/lock tanpa bukti apa pun di log. Dua puluh titik.
- **Encode respons yang gagal tanpa jejak** (integration-gateway): `json.NewEncoder(w).Encode()`
  yang gagal berarti klien menerima respons kosong sementara server tidak tahu. Delapan titik.
- **Pembersihan multipart dan akses staf** (merchant-service): dua titik.

Setiap perbaikan punya guard teks yang **terbukti merah dulu** sebelum hijau:
`TestNoBareDeferredRollback`, `TestNoBareJSONEncodeToResponseWriter`, `TestNoBareDeferredCleanup`.

Satu batasan yang perlu ditegaskan: guard teks adalah pelengkap, **bukan** pengganti `go build`.
`_ = w.Write(...)` pernah lolos guard teks tetapi ditolak compiler (`assignment mismatch`) karena
`w.Write` mengembalikan `(int, error)`; perbaikannya `_, _ = w.Write(...)`.

### Sisa 346 temuan

Seluruhnya penutupan sumber daya dan satu `Decode`. Rincian yang terukur ada di
`docs/bug-sweep/ERRCHECK-DEBT.md`, dan harus dibaca per layanan — bukan sebagai satu tabel
agregat:

| Layanan | Temuan | Produksi | Test |
|---|---|---|---|
| `integration-gateway` | 37 | 26 | 11 |
| `merchant-service` | 70 | 58 | 12 |
| `order-service` | 239 | 161 | 78 |

Rincian fungsi hanya dipetakan penuh untuk `order-service`, layanan terbesar: `rows.Close` 91,
`db.Close` 75, `resp.Body.Close` 19, `reader.Close` 8, `stmt.Close` 7, lalu turunan `rows.Close`
lain dan penutupan koneksi/berkas yang masing-masing ≤4. Satu-satunya temuan non-`Close` di
sisa itu adalah `(*encoding/json.Decoder).Decode` di `integration-gateway`, yang **belum**
dinyatakan aman — berkasnya sendiri menulis "perlu diperiksa per kasus".

Satu angka di `merchant-service` perlu diingat saat membaca berkas: `file.Close` (2) ditandai
**"tidak sepenuhnya aman"** di tabel klasifikasi, karena pada berkas tulis galat close bisa
berarti flush gagal. Itu satu-satunya kategori sisa yang tidak otomatis boleh diabaikan.

Goal meminta sisa ini **diklasifikasi**, bukan dihabiskan. Klasifikasinya ada di
`docs/bug-sweep/ERRCHECK-DEBT.md` per fungsi, dengan alasan aman/tidak per kelompok.
**Tidak ada plafon yang dinaikkan** di ronde mana pun, dan tidak ada temuan yang dihapus dari
pandangan tanpa diklasifikasi.

---

## 4. `check-lint.sh` akhirnya ditegakkan CI (B.5)

Sebelum ronde ini, job `Repository Gates` hanya menjalankan `check-lint-target-coverage.sh`,
`check-money-path-swallow.sh`, dan gitleaks — **bukan** `check-lint.sh`. Itu sebabnya ratchet
errcheck tidak pernah ditegakkan dan baseline bisa terus naik tanpa satu pun CI merah.

Sekarang ada job **`Errcheck Ratchet (Linux)`** (7 langkah, commit `e7ba184f`). Angka dari Linux
cocok persis dengan pengukuran PowerShell:

```
run 51324220015, job 158554842002   completed/success
  ✅ integration-gateway (37 = utang tercatat, tidak bertambah)
  ✅ merchant-service   (70 = utang tercatat, tidak bertambah)
  ✅ order-service     (239 = utang tercatat, tidak bertambah)
  ✅ sembilan layanan lain bernilai 0
  ℹ utang errcheck tercatat: 346 temuan
  ✅ check-lint bersih
```

Tidak ada satu pun baris "melebihi utang tercatat".

Catatan proses yang perlu diingat: log GitHub hanya tersedia setelah **seluruh run** selesai,
bukan setelah job selesai. Run `51324220015` kemudian berakhir `cancelled` karena concurrency
group membatalkan run lama saat commit berikutnya masuk — job ratchet sendiri sudah `success`
sebelum pembatalan, dan log tetap terbaca.

Temuan kecil yang diperbaiki di ronde terakhir: gate mencetak `346 temuan di 11 layanan` padahal
loop memeriksa **12**. Angka itu ditulis tangan dan tertinggal; sekarang memakai
`$services_checked` dari penghitungan. Gate yang salah menghitung melemahkan kepercayaan pada
angkanya sendiri.

---

## 5. Yang harus dilakukan pemilik

1. **P1, P2, P3 belum diimplementasikan.** Bagian A goal ini secara eksplisit *audit read-only*,
   jadi usulan itu belum menyentuh kode. Ketiganya tidak butuh tabel atau kolom baru.
2. **Tiga job CI berstatus `skipped`, bukan hijau:** `API Regression (k6)`,
   `Authenticated Core Part A Contract`, dan `E2E Browser Validation`. Ketiadaan kegagalan di
   situ berarti "tidak dijalankan", bukan "lulus". Siapa pun yang membaca status hijau perlu tahu
   perbedaan ini.
3. **Query laporan lintas zona tetap `NOT_RUN`.** Test yang ada memverifikasi pembentukan label
   dan fallback zona, bukan kebenaran agregasi laporan ketika order berasal dari dua zona berbeda.
   Itu pekerjaan terpisah dengan data nyata.
4. **Sisa 346 temuan errcheck sengaja dibiarkan** dan terklasifikasi. Bila ingin dihabiskan,
   itu perlu goal tersendiri; menaikkan plafon untuk "menutup angka" justru dibalik arahnya.
5. **`check-lint.sh` masih dipanggil job terpisah**, bukan bagian `make lint`. Menyambungkannya ke
   `make lint` akan membuat ratchet terjaga juga di mesin developer, bukan hanya di CI.

---

## 6. Keadaan berkas bukti

| Berkas | Isi |
|---|---|
| `docs/ARCHITECTURE-GAP-INVENTORY.md` | Inventaris A lengkap, 8 butir + 3 prioritas + bagian "Yang tidak diperiksa (jujur)" |
| `docs/goals/GOAL-ARCHITECTURE-GAPS-PROGRESS.md` | Keadaan tiap butir A dan B beserta bukti commit/run |
| `docs/goals/GOAL-POST-TASK-HARDENING-PROGRESS.md` | Tabel Gate dengan baris CI terbaru |
| `docs/task-evidence/DX-2026-005.md` | Ratchet 376 → 346, tiga utang zona TERTUTUP, bukti integrasi DB SEBAGIAN |
| `docs/bug-sweep/ERRCHECK-DEBT.md` | Klasifikasi sisa temuan per fungsi |
| `docs/goals/GOAL-ARCHITECTURE-GAPS-FINAL-REPORT.md` | Dokumen ini |
