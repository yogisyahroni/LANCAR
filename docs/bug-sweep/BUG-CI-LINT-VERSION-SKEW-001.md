# BUG-CI-LINT-VERSION-SKEW-001 — CI memakai golangci-lint v1, lokal v2.16.0

**Status:** FIXED (2026-12-23)
**Wilayah:** `.github/workflows/staging.yml`, `.github/workflows/production.yml`, `scripts/ci/`
**Ditemukan saat:** goal "Tutup empat sisa hardening zona waktu", butir 1
**Terkait:** `BUG-DEFER-ROWS-AGREEMENT-001`

## Gejala

Langkah lint di CI hijau **tanpa keluaran apa pun**, sedangkan di mesin pengembang
`golangci-lint run ./...` melaporkan puluhan temuan pada layanan yang sama.
Laporan `BUG-DEFER-ROWS-AGREEMENT-001` menyebut tiga temuan `defer rows.Close()`
di `agreement_repo.go`; temuan itu tidak pernah muncul di CI, sehingga tidak
pernah jelas apakah sudah diperbaiki atau hanya tidak diperiksa.

Job `Auth Service Test` (`157976072755`, run `51152295290`) membuktikan langkah
itu memang berjalan dan selesai cepat:

```
##[group]Run go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
golangci-lint run ./... --timeout=5m
...
2026-12-22T19:45:04  langkah mulai
2026-12-22T19:46:01  langkah berikutnya (go test) mulai
```

Tidak ada keluaran temuan, tidak ada galat, dan tidak ada `##[error]`.

## Akar masalah

Workflow menginstal **jalur modul v1**, bukan v2:

```
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

go list -m -versions github.com/golangci/golangci-lint/v2   -> v2.16.0 (terakhir)
go list -m -versions github.com/golangci/golangci-lint      -> v1.64.8 (terakhir)
golangci-lint --version (lokal)                             -> 2.16.0
```

`@latest` pada jalur v1 hanya pernah menjadi v1.64.8. Binari v1 dan v2 memakai
set linter bawaan yang berbeda, jadi gate CI dan gate lokal memeriksa dua hal
yang tidak sama. `@latest` juga berarti perilaku CI dapat berubah tanpa satu pun
commit — kegagalan yang tidak bisa di-bisect.

Bukti tambahan bahwa v1 bukan binari yang tepat untuk repo ini: v1.64.8 yang
dibangun dengan go1.24 menolak berjalan pada modul ber-`go 1.26.10`:

```
Error: can't load config: the Go language version (go1.24) used to build
golangci-lint is lower than the targeted Go version (1.26.10)
```

## Perbaikan

1. Enam instalasi dipaku ke
   `github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0`
   (`staging.yml` 350/423/451, `production.yml` 277/325/352).
2. `scripts/ci/golangci-pin-guard.mjs` menjaga pin itu sebagai data:
   menangkap `@latest`, jalur modul v1 walau versinya tag eksplisit, dan versi
   v2 yang berbeda dari pin. Test-nya (8 kasus, dua arah) didaftarkan di job
   `core-part-a-runner-contract` lewat langkah `Validate golangci-lint pin`.

## Bukti dua arah

```
# sebelum patch
node --test scripts/ci/golangci-pin-guard.test.mjs
# tests 8 / # pass 7 / # fail 1                     red_exit=1
  staging.yml: golangci-lint diinstal dengan "latest" — versi harus di-pin ke v2.16.0
  (pesan sama untuk tiga lokasi `@latest` di staging.yml)

# sesudah patch
node --test scripts/ci/golangci-pin-guard.test.mjs
# tests 8 / # pass 8 / # fail 0                     green_exit=0
node scripts/ci/golangci-pin-guard.mjs              guard_exit=0
```

## Dampak lanjutan yang ikut diselesaikan

Dengan versi yang benar, gate v2 menemukan 28 temuan lama yang selama ini tidak
diperiksa (`auth-service` 26, `developer-platform-service` 2). Semuanya
diperbaiki, bukan diputihkan; rincian dan tabel ratchet errcheck ada di
`docs/task-evidence/DX-2026-005.md` bagian "Butir 1".

Temuan yang tersembunyi batas bawaan juga ikut terungkap: dengan
`--max-same-issues=0`, `auth-service` melaporkan 23 `errcheck`, bukan 17. Enam
temuan itu diperbaiki pada ronde yang sama.

## Pencegahan agar tidak berulang

- Pin versi dijaga test, bukan ingatan: guard gagal bila salah satu dari enam
  instalasi kembali ke `@latest` atau ke jalur modul v1.
- Gate lokal (`scripts/check-lint.sh`) sudah menjalankan errcheck dengan
  `--max-same-issues=0`; angka itu yang dipakai saat menilai, bukan keluaran
  bawaan linter.
