# Staging Setup (WP-40)

Dokumen ini menjelaskan cara menjalankan staging lokal dengan satu perintah dan cara
menyiapkan staging nyata di VPS. Semua nilai secret tidak boleh ditulis di dokumen,
commit, log, atau evidence.

## 1. Staging lokal (tanpa server)

Prasyarat: Docker + Docker Compose, `bash`, `curl`, dan `openssl`. `k6` dan dependency
Playwright (`frontend/node_modules`) dipakai bila tersedia; kekurangannya dilaporkan
sebagai SKIP, bukan klaim lulus.

```bash
make staging-local
```

Skrip `scripts/staging-local.sh` menjalankan:

1. menyalin `.env.example` ke `.env` bila `.env` belum ada, lalu mengisi
   `REDIS_PASSWORD`/`INTERNAL_API_KEY` lokal acak bila kosong;
2. `docker compose up -d --build` tanpa menghapus volume atau data lokal;
3. menunggu container `db` berstatus healthy;
4. `docker compose --profile migrate run --rm migrate` (goose, termasuk `-allow-missing`);
5. `make seed` yang menjalankan `database/seed/seed.sql` secara idempoten;
6. smoke HTTP: `/health` gateway dan `/login` frontend, memakai port hasil
   `docker compose port` sehingga cocok dengan `.env` kustom;
7. k6 smoke `scripts/ci/k6/smoke-test.js` (health-only bila kredensial tidak diset);
8. Playwright `frontend/e2e/navigation.spec.ts` proyek chromium terhadap frontend lokal.

Perintah lain yang relevan: `make seed`, `make migrate-docker`, `make ps`, `make logs`.

## 2. Staging nyata: opsi topologi

### Opsi A: lokal

Cukup jalankan `make staging-local`. Tidak perlu `STAGING_SSH_*` dan tidak butuh secret
provider. CI staging tetap gagal sampai server staging nyata tersedia (lihat bagian 4).

### Opsi B: Tailscale (VPS tanpa IP publik)

1. Pasang Tailscale di VPS dan di mesin yang menjalankan runner/operator.
2. Jalankan Docker Compose staging di VPS, ekspos port API dan web hanya lewat
   reverse proxy di VPS atau alamat Tailscale.
3. GitHub Actions runner standar tidak berada di tailnet; untuk deploy SSH lewat
   Tailscale, jalankan self-hosted runner di tailnet atau pakai GitHub-hosted runner
   dengan `tailscale/github-action` yang memakai auth key sendiri (secret terpisah).
4. Isi `STAGING_SSH_HOST` dengan IP/hostname Tailscale VPS.

### Opsi C: VPS dengan IP publik

1. Provision VPS (spesifikasi di bagian 3).
2. Pasang Docker + Docker Compose plugin, buat direktori `/opt/lancar-staging`
   (atau nilai `STAGING_APP_DIR`), salin `docker-compose.yml`, `docker-compose.prod.yml`
   yang dipakai, dan file secret staging di luar Git.
3. Siapkan reverse proxy TLS (Traefik/Nginx/Cloudflare) untuk API dan web.
4. Buat user SSH khusus deploy, tambahkan public key-nya ke VPS.
5. Isi secret dan variable GitHub environment `staging` (bagian 4).

## 3. Spesifikasi server minimum

- Ubuntu 22.04/24.04 LTS atau setara, 4 vCPU, 8 GB RAM, 80 GB SSD.
- Docker Engine + Docker Compose plugin.
- PostgreSQL 15 + PostGIS (container `db` compose atau instance terkelola).
- Redis 7.
- Port publik hanya 80/443 lewat reverse proxy; port database/Redis tidak diekspos publik.
- Backup harian off-host dan uji restore berkala (lihat `docs/backup-restore-2026.md`).

## 4. Secret dan variable GitHub environment `staging`

### Deploy SSH (wajib untuk push branch `staging`)

| Nama | Jenis | Keterangan |
|---|---|---|
| `STAGING_SSH_HOST` | secret | host/IP VPS staging |
| `STAGING_SSH_PRIVATE_KEY` | secret | private key user deploy |
| `STAGING_SSH_USER` | secret | opsional, default `root` |
| `STAGING_SSH_PORT` | secret | opsional, default `22` |
| `STAGING_APP_DIR` | secret | opsional, default `/opt/lancar-staging` |

Bila `STAGING_SSH_HOST` atau `STAGING_SSH_PRIVATE_KEY` kosong, job `deploy` gagal
dengan `exit 1` pada push ke branch `staging`. Tidak ada lagi status skipped atau
`release-validation-pending`.

### Validasi pasca-deploy

| Nama | Jenis | Keterangan |
|---|---|---|
| `TEST_USER_EMAIL` | secret | akun uji untuk k6 regression API |
| `TEST_USER_PASSWORD` | secret | password akun uji |
| `STAGING_URL` | variable | origin web staging untuk Playwright E2E |
| `STAGING_CORE_GATE_ACCESS_TOKEN` | secret | token untuk kontrak Core Part A (atau pakai email/password di bawah) |
| `STAGING_CORE_GATE_TEST_USER_EMAIL` | secret | akun uji Core Part A |
| `STAGING_CORE_GATE_TEST_USER_PASSWORD` | secret | password akun uji Core Part A |
| `STAGING_CORE_GATE_DATABASE_URL` | secret | DSN baca/tulis terbatas untuk verifikasi kontrak |
| `STAGING_GATE_ALLOW_MUTATIONS` | variable | harus `true` agar job kontrak boleh membuat order uji |
| `STAGING_GATE_CONFIRM` | variable | harus `I_UNDERSTAND_STAGING_TEST_ORDERS` |
| `STAGING_CORE_GATE_DEVICE_ID` | variable | opsional |
| `STAGING_CORE_GATE_SERVICE_CODE` | variable | opsional, default `tembus_instant` |
| `STAGING_CORE_GATE_ALT_SERVICE_CODE` | variable | opsional, default `tembus_hemat` |
| `STAGING_CORE_GATE_CLEANUP` | variable | opsional, default `true` |

### Secret aplikasi di VPS

Variabel runtime yang wajib diisi mengikuti `.env.example` dan `docs/CONFIG-VARIABLES.md`,
termasuk `POSTGRES_PASSWORD`, `REDIS_PASSWORD`, `INTERNAL_API_KEY`, `JWT_SECRET`,
`JWT_REFRESH_SECRET`, `OTP_HASH_PEPPER`, `RABBITMQ_DEFAULT_PASS`, kredensial provider
(SMS/OTP, FCM, Maps, payment, KYC), dan `MIDTRANS_ENV=production`/kunci production bila
memakai Midtrans. Jangan menyimpan nilai di repo atau dokumen.

## 5. Langkah pemilik

1. Pilih topologi (lokal, Tailscale, atau VPS).
2. Untuk VPS/Tailscale: provision server sesuai bagian 3, pasang Docker Compose, siapkan
   direktori aplikasi dan reverse proxy TLS.
3. Buat environment `staging` di GitHub dan isi secret/variable pada bagian 4.
4. Buat akun uji staging untuk `TEST_USER_EMAIL`/`TEST_USER_PASSWORD` dan Core Part A.
5. Pastikan database staging sudah dimigrasi (`docker-compose --profile migrate run --rm migrate`)
   dan backup sudah berjalan.
6. Jalankan `workflow_dispatch` pada workflow `CI/CD Staging` atau push ke `staging`.
7. Verifikasi seluruh job (deploy, API Regression, E2E Browser Validation, Authenticated
   Core Part A Contract, Notification) selesai success.

## 6. Verifikasi hasil

- Job `Deploy to Staging` sukses dan output `deployed=true`.
- Job `API Regression (k6)` menjalankan `scripts/ci/k6/smoke-test.js` dengan kredensial uji.
- Job `E2E Browser Validation` menjalankan Playwright terhadap `STAGING_URL`, termasuk
  matriks aksesibilitas tema.
- Job `Authenticated Core Part A Contract` menjalankan `scripts/ci/staging/core-part-a-contract.mjs`
  dan gagal bila konfigurasi gate tidak lengkap.
- Tanpa secret deploy, workflow gagal pada `Require staging deploy secrets` dan job
  `notify` melaporkan FAILED.
