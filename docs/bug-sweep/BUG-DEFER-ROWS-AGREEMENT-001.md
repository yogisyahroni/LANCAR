# BUG-DEFER-ROWS-AGREEMENT-001 — galat iterasi `rows` dilaporkan sebagai sukses

**Status:** DONE
**Tanggal:** 2026-12-22
**Area:** `backend/auth-service/internal/repository/agreement_repo.go`
**Klasifikasi:** **Real bug** (bukan false positive, bukan version drift murni)

---

## 1. Laporan awal dan koreksi lokasi

Laporan menyebut tiga kasus di `backend/order-service/internal/repository/agreement_repo.go`.
Berkas itu **tidak ada**. Pencarian lokasi sebenarnya:

```bash
$ glob **/agreement*.go
backend/auth-service/internal/repository/agreement_repo.go      <- lokasi sebenarnya
backend/auth-service/internal/domain/agreement.go
backend/auth-service/internal/service/agreement_service.go
```

Lokasi yang benar: **auth-service**, bukan order-service. Kesalahan lokasi ini tidak mengubah
sifat temuannya, tetapi membuat setiap `rg` pada order-service mengembalikan nol hasil.

---

## 2. Tiga kasus yang dilaporkan

| # | Fungsi | Baris `defer rows.Close()` | `rows.Err()` setelah iterasi |
|---|---|---|---|
| 1 | `GetAdminUserIDs` | 35 | **tidak ada** |
| 2 | `GetByUserID` | 145 | **tidak ada** |
| 3 | `List` | 206 | **tidak ada** |

`rg -n "rows.Err"` pada berkas itu: **0 hasil** sebelum patch.

Pola ketiganya identik:

```go
rows, err := r.readDB.QueryContext(ctx, query, ...)
if err != nil { return nil, err }
defer rows.Close()

for rows.Next() {
    ...
}
return agreements, nil          // <- galat iterasi hilang di sini
```

`rows.Next()` mengembalikan `false` **baik** ketika data habis **maupun** ketika iterasi gagal
(koneksi putus, statement timeout, backend mati di tengah hasil). Tanpa `rows.Err()`, kedua
keadaan itu tidak bisa dibedakan, sehingga repository melaporkan **sukses dengan data parsial**.

Untuk endpoint agreement — dokumen legal yang dipakai sebagai bukti persetujuan dan dasar
notifikasi admin — daftar yang terpotong namun dilaporkan sukses lebih berbahaya daripada
galat yang jujur: pemanggil tidak punya alasan untuk mengulang atau memberi tahu operator.

Tidak ada `rows.Close()` manual lain di berkas itu, jadi tidak ada risiko double-close.
Masalahnya murni `rows.Err()` yang tidak dibaca.

---

## 3. Dua temuan linter yang BERBEDA dan tidak boleh dicampur

`golangci-lint` lokal (2.16.0) menandai baris yang sama, tetapi dengan aturan berbeda:

```
$ golangci-lint run ./internal/repository/
internal/repository/agreement_repo.go:35:18:  Error return value of `rows.Close` is not checked (errcheck)
internal/repository/agreement_repo.go:145:18: Error return value of `rows.Close` is not checked (errcheck)
internal/repository/agreement_repo.go:206:18: Error return value of `rows.Close` is not checked (errcheck)
lint_exit=1
```

Jadi ada **dua** isu:

1. `errcheck` pada `defer rows.Close()` — pola Go konvensional; galat `Close` pada `defer`
   praktis tidak bisa ditindak lanjuti di jalur ini. Ini bukan bug perilaku.
2. `rows.Err()` tidak dibaca — **ini** bug perilaku yang nyata.

Memperbaiki (2) sekaligus membuat (1) hilang, karena `defer func() { _ = rows.Close() }()`
menyatakan pengabaian secara eksplisit dan `errcheck` menerima bentuk itu.

### Versi linter lokal vs CI

| Lingkungan | Versi |
|---|---|
| Lokal | `golangci-lint 2.16.0` (go1.26.12) |
| CI | `go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest` — **tidak dipin** |
| Berkas konfigurasi `.golangci.*` | **tidak ada** di repo |

CI memakai `@latest` (`.github/workflows/staging.yml:325`, `production.yml:277,325,352`),
sehingga versi linter CI bergeser setiap kali upstream merilis. Itu menjelaskan kenapa log CI
tidak menampilkan warning yang sama: build CI yang berjalan memakai versi berbeda dari 2.16.0.

**Klasifikasi final:**

- `rows.Err()` hilang → **real bug**, diperbaiki.
- `errcheck` pada `rows.Close` → **true positive tetapi bukan bug perilaku**; diselesaikan
  dengan pengabaian eksplisit, bukan dengan menangani galat yang tidak bisa ditindak.
- Versi linter CI yang tidak dipin → **drift nyata**, dicatat sebagai temuan terpisah
  (belum dikerjakan; melihat aturan "jangan mencampur patch kode dan upgrade linter").

---

## 4. Bukti sebelum patch (MERAH)

Test regresi baru `agreement_repo_rows_err_test.go` memakai `database/sql/driver` palsu yang
mengembalikan galat saat iterasi dimulai — tanpa butuh Postgres. Dengan patch dicabut
(`git checkout HEAD -- agreement_repo.go`):

```
=== RUN   TestGetAdminUserIDsMelaporkanGalatIterasi
    GetAdminUserIDs mengembalikan 0 id tanpa galat; galat iterasi hilang
--- FAIL: TestGetAdminUserIDsMelaporkanGalatIterasi
=== RUN   TestGetByUserIDMelaporkanGalatIterasi
    GetByUserID mengembalikan 0 agreement tanpa galat; galat iterasi hilang
--- FAIL: TestGetByUserIDMelaporkanGalatIterasi
=== RUN   TestListMelaporkanGalatIterasi
    List mengembalikan 0 agreement (total 0) tanpa galat; galat iterasi hilang
--- FAIL: TestListMelaporkanGalatIterasi
FAIL
merah_exit=1
```

Ketiga fungsi terbukti, bukan hanya sebagian.

Catatan proses yang penting: versi pertama driver palsu selalu menggagalkan `Next()` sehingga
`List()` berhenti di query `COUNT(*)` — bukan di loop data — dan test-nya **lolos** padahal
belum membuktikan apa pun. Driver diperbaiki agar `COUNT(*)` mengembalikan satu angka, dan
baru setelah itu ketiga fungsi benar-benar merah. Bukti yang hijau karena alasan yang salah
tidak dipakai.

## 5. Patch

```go
defer func() { _ = rows.Close() }()
...
for rows.Next() { ... }
if err := rows.Err(); err != nil {
    return nil, err        // List(): return nil, 0, err
}
return agreements, nil
```

Satu jalur `Close` (defer), satu tempat membaca `rows.Err()`, dan urutan galat yang benar:
galat `Scan` di dalam loop tetap menang atas galat iterasi karena ia lebih spesifik.

## 6. Bukti sesudah patch (HIJAU)

```
=== RUN   TestGetAdminUserIDsMelaporkanGalatIterasi
--- PASS: TestGetAdminUserIDsMelaporkanGalatIterasi
=== RUN   TestGetByUserIDMelaporkanGalatIterasi
--- PASS: TestGetByUserIDMelaporkanGalatIterasi
=== RUN   TestListMelaporkanGalatIterasi
--- PASS: TestListMelaporkanGalatIterasi
ok  tembus/auth-service/internal/repository    0.892s
hijau_exit=0
```

Dan `errcheck` untuk berkas ini hilang:

```
# sesudah patch, paket repository:
internal/repository/google_auth_repository.go:54:18:   (errcheck)
internal/repository/google_auth_repository.go:348:18:  (errcheck)
internal/repository/postgres_repository.go:196:18:     (errcheck)
# agreement_repo.go: TIDAK ADA LAGI

# sebelum patch (stash), ketiga baris agreement_repo.go muncul kembali:
internal/repository/agreement_repo.go:35:18:   (errcheck)
internal/repository/agreement_repo.go:145:18:  (errcheck)
internal/repository/agreement_repo.go:206:18:  (errcheck)
```

Tiga temuan `errcheck` yang tersisa berada di berkas lain dan **tidak** diperbaiki di sini:
memperbaikinya berarti memperluas cakupan butir ini ke berkas yang tidak dilaporkan.
Tercatat sebagai temuan terpisah.

---

## 7. Frontend / permukaan UI

`AgreementRepository` dipakai oleh `AgreementService` (`agreement_service.go:20`), yang
meneruskan ke `List()` dan `GetByUserID()`. Tidak ada pemakaian langsung di
`frontend/`, `admin-dashboard/`, atau aplikasi Android dalam cakupan pencarian:

```bash
rg -n "AgreementRepo|agreement" backend/admin-service backend/order-service \
   frontend admin-dashboard android-app android-app-customer
```

Hasil: tidak ada komponen frontend yang memanggil endpoint agreement secara langsung.
**Validasi pengganti:** bukti perilaku lewat test regresi di atas — sebelum patch, hasil parsial
dilaporkan sebagai `nil` error; sesudah patch, galat diteruskan sehingga pemanggil bisa gagal
dengan jujur, dan frontend mana pun yang memakainya akan menerima status galat (bukan daftar
kosong yang tampak sah). Verifikasi visual UI: `NOT_RUN` (tidak ada halaman agreement yang bisa
dibuka dari repo ini).

---

## 8. Rollback

Murni kode: `git revert` pada commit butir ini. Test regresi ikut kembali merah, yang memang
kondisi sebenarnya sebelum perbaikan.

---

## 9. Gate

| Gate | Hasil |
|---|---|
| Test merah tanpa patch | PASS (3/3 merah, `merah_exit=1`) |
| Test hijau dengan patch | PASS (3/3 hijau, `hijau_exit=0`) |
| `errcheck` pada berkas ini | PASS (0 temuan) |
| `make lint` | lihat `docs/task-evidence/DX-2026-005.md` |
| `make test` | lihat `docs/task-evidence/DX-2026-005.md` |
| `validate_task_evidence.py` | lihat `docs/task-evidence/DX-2026-005.md` |
| CI | lihat `docs/task-evidence/DX-2026-005.md` |
