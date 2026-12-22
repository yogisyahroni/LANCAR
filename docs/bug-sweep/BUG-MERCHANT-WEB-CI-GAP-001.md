# BUG-MERCHANT-WEB-CI-GAP-001 — guard unit `merchant-web` tidak pernah dieksekusi CI

**Status:** DONE — job `Merchant Web Unit Test` ditambahkan ke `.github/workflows/staging.yml`
**Tanggal:** 2026-12-23
**Branch:** `staging`

## 1. Gejala

Guard yang saya tulis untuk label zona laporan merchant
(`merchant-web/scripts/timezone-label.test.mjs`) hijau di mesin lokal, tetapi
tidak pernah dijalankan di pipeline. Artinya selama guard itu belum masuk CI,
regresi label zona bisa lolos ke `staging` tanpa ada yang gagal — persis kelas
kesalahan yang guard-nya seharusnya cegah.

## 2. Reconnaissance

Perintah yang dipakai:

```powershell
Get-ChildItem .github/workflows -Filter '*.yml' |
  ForEach-Object { Select-String -Path $_.FullName -Pattern 'merchant-web|npm test|npm run test|working-directory: merchant-web' }
Get-ChildItem .github/workflows/staging.yml | Select-String -Pattern '^  [a-z0-9-]+:$'
Get-Content merchant-web/Dockerfile | Select-String -Pattern 'RUN|npm'
Get-Content merchant-web/package.json | Select-String -Pattern '"test"|"lint"|"build"'
```

Temuan:

| Lokasi | Isi | Milik paket |
|---|---|---|
| `staging.yml:143-145` | `working-directory: ./frontend` lalu `run: npm run test` | `frontend` |
| `staging.yml:266-268` | `working-directory: ./backend/admin-service` lalu `run: npm test` | `backend/admin-service` |
| `staging.yml:798` | `merchant-web` hanya masuk matrix `container-security` | image, bukan unit test |
| `merchant-web/Dockerfile` | `RUN npm ci` lalu `RUN npm run build` | tidak ada langkah test |
| `merchant-web/package.json` | `"test": "node --experimental-strip-types --test scripts/validate-build-config.test.mjs scripts/theme-tokens.test.mjs scripts/timezone-label.test.mjs"` | seluruh guard |

Kesimpulan recon: **tidak ada satu pun job yang menjalankan `npm test` di
`merchant-web`**. Klaim lama di progress file ("matrix CI hanya menjalankan
`npm run build`") benar untuk jalur unit test, meski job matrix
`container-security` sebenarnya juga menjalankan docker smoke test dan
accessibility smoke test terhadap image hasil build.

## 3. Hipotesis dan pembuktian

Hipotesis: guard `timezone-label.test.mjs` tidak dieksekusi CI, sehingga
"lulus" hanya berlaku lokal.

Pembuktian: daftar job `staging.yml` sebelum patch (27 job) tidak memuat job apa
pun dengan `working-directory: ./merchant-web`, dan pencarian `npm test` di
seluruh workflow hanya menemukan `frontend`, `admin-service`, `production.yml`,
serta `pr-quality.yml` (yang berjalan pada PR, bukan push ke `staging`).

Status: **TERBUKTI**.

## 4. Patch

`.github/workflows/staging.yml`, job baru tepat sebelum `admin-dashboard-a11y`:

```yaml
  merchant-web:
    name: Merchant Web Unit Test
    runs-on: ubuntu-latest
    timeout-minutes: 10
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with:
          node-version: '22'
          cache: 'npm'
          cache-dependency-path: merchant-web/package-lock.json
      - name: Install dependencies
        working-directory: ./merchant-web
        run: npm ci
      - name: Run unit and guard tests
        working-directory: ./merchant-web
        run: npm test
```

Tidak ada perubahan kode aplikasi, tidak ada penurunan floor coverage, tidak ada
`maxSkips` yang dinaikkan, dan tidak ada sqlx named query baru.

## 5. Test

Baseline lokal sebelum patch:

```
merchant-web$ npm test
# tests 16
# pass 16
# fail 0
baseline_test_exit=0
```

Validasi YAML sesudah patch (parser Python, bukan asumsi):

```
yamllint_parse=OK
job_count=28
has_merchant_web_job=True
name=Merchant Web Unit Test
run=npm test
wd=./merchant-web
```

Gate lokal:

```
validate_task_evidence.py -> TASK EVIDENCE GATE PASSED (validator_exit=0)
```

Status CI: **PENDING** pada saat file ini ditulis; hasil run diverifikasi lewat
`gh api` setelah push dan dicatat di `docs/task-evidence/DX-2026-005.md`.

## 6. Frontend validation

Guard yang dijalankan job ini justru validasi frontend itu sendiri: ia memastikan
`merchant-web` tidak pernah mengembalikan label `WIB` hardcode dan tidak membaca
timezone peramban sebagai sumber kebenaran. Render browser sungguhan tetap
`NOT_RUN` — job ini menaikkan guard dari "hanya lokal" menjadi "dijalankan CI",
bukan mengubahnya menjadi uji visual.
