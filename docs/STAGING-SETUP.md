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

### Opsi D: Cloudflare Tunnel SSH + DB (staging di laptop/PC owner)

Opsi ini dipakai saat stack staging berjalan di mesin owner di belakang NAT dan
HTTP/HTTPS sudah diekspos lewat Cloudflare Tunnel. Runner GitHub menjalankan deploy
lewat tunnel SSH dan membaca database verifikasi lewat tunnel TCP. Hanya lakukan
langkah ini di mesin owner; jangan menaruh kredensial atau private key di repo.

1. Buat keypair deploy khusus dan host key sshd, daftarkan public key di
   `~/.ssh/lancar_staging_authorized_keys`. Jalankan sshd yang hanya listen di
   `127.0.0.1:2222`, key-only, tanpa password.
2. Tambahkan ingress di `~/.cloudflared/config.yml`:
   `ssh.bawain.my.id` ke `ssh://127.0.0.1:2222` dan `db.bawain.my.id` ke
   `tcp://127.0.0.1:15432` (port proxy TCP ke PostgreSQL Docker; di mesin ini port
   5432 dipegang PostgreSQL Windows yang databasenya basi), lalu buat CNAME lewat
   `cloudflared tunnel route dns bawain-api ssh.bawain.my.id` dan
   `cloudflared tunnel route dns bawain-api db.bawain.my.id`, kemudian restart tunnel.
3. Buat role PostgreSQL read-only (`lancar_staging_gate`) dengan password acak,
   `default_transaction_read_only = on`, dan grant SELECT hanya untuk `orders`,
   `payments`, `api_idempotency_keys`. Jangan memakai role superuser.
4. Pastikan direktori aplikasi berisi `docker-compose.yml` dan
   `docker-compose.staging.yml` (override image GHCR untuk 12 service yang dideploy).
5. Isi environment `staging` dengan `STAGING_SSH_HOST=ssh.bawain.my.id`,
   `STAGING_SSH_USER`, `STAGING_SSH_PRIVATE_KEY`, `STAGING_APP_DIR` (path yang valid di
   shell remote), `STAGING_SSH_PROXY_COMMAND=cloudflared access ssh --hostname %h`,
   `STAGING_DB_TUNNEL_HOST=db.bawain.my.id`, dan
   `STAGING_CORE_GATE_DATABASE_URL=postgres://lancar_staging_gate:<password>@127.0.0.1:15432/tembus?sslmode=disable`.
6. Job deploy menjalankan `cloudflared access ssh --hostname %h` sebagai ProxyCommand,
   login GHCR, `docker-compose -f docker-compose.yml -f docker-compose.staging.yml`
   untuk pull, migrasi, dan restart bergiliran dengan health check port dinamis.
   Job Core Part A menjalankan `cloudflared access tcp --hostname db.bawain.my.id
   --url 127.0.0.1:15432` sebelum kontrak. K6 menormalkan `K6_BASE_URL` ke origin
   sehingga `/api/v1` tidak dobel.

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
| `STAGING_SSH_HOST` | secret | host/IP VPS staging atau hostname tunnel SSH |
| `STAGING_SSH_PRIVATE_KEY` | secret | private key user deploy |
| `STAGING_SSH_USER` | secret | opsional, default `root` |
| `STAGING_SSH_PORT` | secret | opsional, default `22` |
| `STAGING_APP_DIR` | secret | opsional, default `/opt/lancar-staging` |
| `STAGING_SSH_PROXY_COMMAND` | variable | opsional, mis. `cloudflared access ssh --hostname %h` untuk Opsi D |
| `STAGING_DB_TUNNEL_HOST` | variable | opsional, mis. `db.bawain.my.id` agar job Core Part A membuka port-forward 15432 |

Bila `STAGING_SSH_HOST` atau `STAGING_SSH_PRIVATE_KEY` kosong, job `deploy` gagal
dengan `exit 1` pada push ke branch `staging`. Tidak ada lagi status skipped atau
`release-validation-pending`.

### Validasi pasca-deploy

| Nama | Jenis | Keterangan |
|---|---|---|
| `TEST_USER_EMAIL` | secret repo-level | akun uji untuk k6 regression API dan E2E (job ini tidak memakai environment `staging`) |
| `TEST_USER_PASSWORD` | secret repo-level | password akun uji untuk k6 regression API dan E2E |
| `STAGING_URL` | variable | origin web staging untuk Playwright E2E |
| `STAGING_CORE_GATE_ACCESS_TOKEN` | secret | token untuk kontrak Core Part A (atau pakai email/password di bawah) |
| `STAGING_CORE_GATE_TEST_USER_EMAIL` | secret | akun uji Core Part A |
| `STAGING_CORE_GATE_TEST_USER_PASSWORD` | secret | password akun uji Core Part A |
| `STAGING_CORE_GATE_DATABASE_URL` | secret | DSN read-only untuk verifikasi kontrak (mis. via tunnel `127.0.0.1:15432`) |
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

1. Pilih topologi (lokal, Tailscale, VPS, atau Cloudflare Tunnel SSH + DB).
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
