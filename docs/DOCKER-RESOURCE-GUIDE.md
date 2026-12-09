# Panduan Sumber Daya Docker — Laptop (Staging/Dev) vs Production

Dokumen ini menjawab satu pertanyaan: **bagaimana menjalankan Docker supaya tidak boros, tapi semua tetap jalan**.

Ditulis berdasarkan pengukuran nyata di mesin pengembangan LANCAR (2026-12-09):

| Metrik | Angka terukur | Catatan |
|---|---|---|
| Disk C: | 58,8 GB bebas / 930 GB (6%) | kritis |
| Disk E: | 654 GB bebas / 976 GB (67%) | sehat |
| `docker_data.vhdx` | **112 GB** | membengkak, tidak menyusut sendiri |
| Build cache | **58,1 GB** (712 entri) | 21,5 GB bisa dibuang kapan saja |
| Image | 10,3 GB (60 image, 30 aktif) | 3,4 GB reclaimable |
| Volume | 2,5 GB (17,5 GB... 1,7 GB reclaimable) | data, hati-hati |
| Android SDK | 75 GB (`system-images` 33 GB) | di luar Docker |
| RAM | 13,9 GB, **0 bebas** | penyebab crash build |

---

## 1. Model mental: 3 lapisan yang berbeda

Memahami ini menyelesaikan 90% kebingungan "kenapa Docker makan banyak disk".

| Lapisan | Apa isinya | Tumbuh karena | Aman dibuang? |
|---|---|---|---|
| **Build cache** | layer antara hasil `docker build` | setiap rebuild | ✅ ya, hanya memperlambat build berikutnya |
| **Image** | hasil akhir build / hasil `pull` | setiap build/tag baru | ✅ ya (yang tidak dipakai container) |
| **Runtime** (container, volume, log) | data yang hidup | container jalan, log menumpuk | ⚠️ volume = DATA, jangan asal |

**Penting**: file `docker_data.vhdx` (Windows/WSL) **tidak pernah menyusut otomatis**. Setelah prune, ruang tidak kembali ke C: sampai disk dipadatkan (compaction) atau datanya dipindah.

---

## 2. Laptop (dev + staging lokal)

### Target sehat

| Item | Batas | Cara mencapainya |
|---|---|---|
| Build cache | **maks 20 GB** | `docker builder prune --keep-storage 20GB` |
| Image | maks 2 generasi terakhir | `docker image prune -a --filter "until=168h"` |
| Volume | hanya milik compose aktif | `docker volume ls -f dangling=true` (tinjau manual) |
| Container berhenti | 0 | `docker container prune` |
| Data Docker | di **E:**, bukan C: | Docker Desktop → Settings → Resources → Disk image location |
| Log container | 10 MB × 3 file | override `docker-compose.ops.yml` (lihat §4) |

### Rutinitas yang disarankan

| Kapan | Perintah | Hasil |
|---|---|---|
| Harian (otomatis) | `scripts/docker-hygiene.sh` (dry-run) | laporan, tidak menghapus |
| Mingguan | `scripts/docker-hygiene.sh --apply` | cache ≤20 GB, image lama hilang |
| Setelah sprint besar | `--apply --cache-cap 10g --image-days 3` | agresif |
| Saat C: < 15 GB | compaction vhdx (lihat §6) | ruang kembali ke Windows |

### Sumber daya saat build Android

Build Gradle + emulator + 29 container berjalan bersamaan di 14 GB RAM = crash JVM (pernah terjadi, `hs_err_pid*.log`). Aturannya:

1. **Sebelum build**: `docker compose stop` service yang tidak dibutuhkan, matikan emulator kalau tidak dipakai.
2. **Plafon Gradle** di `android-app-customer/gradle.properties`:

```properties
org.gradle.jvmargs=-Xmx3g -XX:MaxMetaspaceSize=768m -XX:+UseParallelGC
org.gradle.workers.max=4
org.gradle.parallel=false
```

3. **Jangan** jalankan build paralel di dua terminal (daemon bentrok).
4. Emulator: satu AVD aktif saja. `system-images` 33 GB — sisakan hanya API yang dipakai.

---

## 3. Production — kondisi terverifikasi di repo

Saya audit `docker-compose.prod.yml` + `.github/workflows/production.yml`. Hasilnya: **arsitektur deploy sudah benar**, bukan build-di-server seperti dugaan awal.

| Aspek | Kondisi nyata | Status |
|---|---|---|
| Tag image | 11 service punya `image: ${VAR_IMAGE:-tembus/<svc>:production}` | ✅ overridable |
| Registry | CI push `ghcr.io/<repo>/<svc>:<git-sha>` | ✅ immutable tag |
| Deploy | CI export `*_IMAGE` lalu `docker-compose up -d` (tanpa `--build`) | ✅ pull-based |
| Rolling update | scale 2 → healthcheck 30 s → auto-rollback kalau unhealthy | ✅ |
| Build cache CI | `cache-from/cache-to: type=gha, mode=max` | ✅ |
| Log rotation | anchor `x-logging` 10m × 5 untuk semua service | ✅ |

### Celah yang masih ada (2 item, bukan 11)

1. ~~`developer-platform-service` dan `landing-page` tidak ada di matriks CI~~ — **SUDAH DIPERBAIKI (2026-12-09)**: keduanya kini punya step *Build and Push* (dengan `cache-from/to: type=gha`), masuk matriks SBOM `container-security` (12 entri), dan masuk loop rolling update + env `DEVELOPER_PLATFORM_IMAGE`/`LANDING_PAGE_IMAGE` di deploy.
2. **Deploy memakai `docker-compose` (v1)** sementara mesin lokal sudah v2. v1 sudah deprecated dan tidak menerima perbaikan; cepat atau lambat akan patah. Migrasi: ganti `docker-compose` → `docker compose` di script deploy (perilaku hampir identik, `--scale` masih didukung).

### Prinsip yang perlu dipegang (sudah dijalankan repo ini)

```
CI build + push  →  server pull + rolling update  →  tidak ada build di server
```

Yang menjaga server tetap kecil: hanya image final (±4–8 GB), tanpa build cache, log dibatasi, dan image lama dibuang setelah deploy sukses:

```bash
docker image prune -a --filter "until=72h"   # setelah deploy sukses
```

## 4. Log rotation (sudah beres) dan resource limit (opsional)

**Log rotation sudah terpasang di repo ini** — tidak perlu diubah:

| File | Anchor | Konfigurasi |
|---|---|---|
| `docker-compose.yml` | `x-logging: &default-logging` | `json-file`, `max-size: 10m`, `max-file: 3` |
| `docker-compose.prod.yml` | `x-logging: &default-logging` + `x-app-security` | `json-file`, `max-size: 10m`, `max-file: 5` |

Yang perlu dipastikan: setiap service **memakai** anchor itu (`logging: *default-logging`). Kalau menambah service baru, jangan lupa baris tersebut.

**Resource limit bersifat opsional** — jangan dipasang buta tanpa profiling, karena limit terlalu ketat = container di-OOM-kill dan bug yang membingungkan. Kalau nanti perlu (misal ada service bocor RAM), tambahkan per service:

```yaml
deploy:
  resources:
    limits:
      memory: 512M
      cpus: "0.50"
    reservations:
      memory: 128M
```

Compose v2 menghormati `deploy.resources.limits` pada `docker compose up`. Nilai awal yang wajar untuk stack ini: gateway `512M`, service Go `384M`, web/Next `512M`, `db` `2G` (atau tanpa limit), `redis` `512M`, `prometheus` `1G`.

---

## 5. Script hygiene

```bash
scripts/docker-hygiene.sh                  # laporan saja (default, tidak menghapus)
scripts/docker-hygiene.sh --apply          # cache cap 20GB, image >7 hari, container mati
scripts/docker-hygiene.sh --apply --cache-cap 10g --image-days 3
```

Script **tidak** pernah menghapus volume tanpa flag `--volumes` (dan itu pun hanya yang dangling).

---

## 6. Compaction vhdx (Windows/WSL)

Setelah prune, C: belum tentu bertambah lega karena vhdx hanya tumbuh:

```powershell
# 1. Hentikan Docker + WSL
wsl --shutdown

# 2. Padatkan (PowerShell sebagai Administrator)
Optimize-VHD -Path "$env:LOCALAPPDATA\Docker\wsl\disk\docker_data.vhdx" -Mode Full
#    atau, kalau Optimize-VHD tidak tersedia (Hyper-V tidak aktif):
diskpart
#   select vdisk file="C:\Users\<user>\AppData\Local\Docker\wsl\disk\docker_data.vhdx"
#   compact vdisk
#   exit

# 3. Jalankan Docker Desktop lagi
```

Cara termudah: **Docker Desktop → Settings → Resources → Advanced → "Compact disk image"** (jika tersedia di versi kamu).

Alternatif permanen: pindahkan disk image ke **E:** (§2) sehingga C: tidak pernah menjadi korban lagi.

---

## 7. Checklist cepat

### Laptop
- [ ] Data Docker di drive dengan ruang ≥ 100 GB (E:)
- [ ] Build cache dipantau, cap 20 GB
- [ ] `docker system df` < 40 GB total
- [ ] Log container dibatasi 10 MB × 3
- [ ] `gradle.properties` punya plafon heap
- [ ] Maksimal 1 AVD aktif, `system-images` hanya API yang dipakai
- [ ] Script hygiene dijalankan mingguan

### Production
- [x] Semua service punya `image:` dari registry (sudah, overridable via env)
- [x] CI mem-push image bertag SHA untuk semua service (2026-12-09)
- [x] Deploy = `up -d` dengan env `*_IMAGE` (sudah; pertimbangkan migrasi `docker-compose` v1 → `docker compose` v2)
- [x] Log rotation aktif (anchor `x-logging`)
- [ ] Resource limit (opsional) + healthcheck (sudah ada di prod)
- [ ] Retensi image (72 jam) dijalankan setelah deploy sukses
- [ ] Monitoring disk dengan alarm (mis. ke Telegram)
- [ ] Volume database punya backup terjadwal

---

## 8. Perintah rujukan

```bash
# diagnosa
docker system df                     # ringkasan per kategori
docker system df --verbose           # detail per image/volume/cache
docker ps -a --size                  # container + ukuran writable layer
docker images --format '{{.Repository}}:{{.Tag}}\t{{.Size}}' | sort -k2 -h

# bersih-bersih aman
docker container prune                                    # container berhenti
docker builder prune --keep-storage 20GB                  # cache di atas 20 GB
docker image prune -a --filter "until=168h"               # image tak terpakai >7 hari
docker builder prune --all                                # nuke cache (build berikutnya lambat)

# cek volume (manual!)
docker volume ls -f dangling=true
docker volume inspect <nama>
```

> Aturan emas: **buang cache sesering yang kamu mau, jangan pernah buang volume tanpa tahu isinya**.

---

## 9. Catatan audit 2026-12-09 (staging)

Saat audit ditemukan: `staging.yml` **push** image ke GHCR (`:staging`, `:staging-<sha>`) untuk 12 service, tetapi deploy staging memakai `docker-compose.yml` (dev) yang **hanya punya `build:`** dan tidak punya `image:` — kecuali `merchant-web` yang di-export lewat `MERCHANT_WEB_IMAGE`. Artinya staging **masih build di server** dan image hasil CI sebagian tidak terpakai.

Rekomendasi (belum dikerjakan, perlu uji di host staging): tambahkan `image:` + env override ke service di `docker-compose.yml` (pola sama dengan `docker-compose.prod.yml`), lalu export `*_IMAGE` di `staging.yml` untuk semua service, sehingga deploy staging = pull.

Catatan: `landing-page` juga belum ada di `staging.yml` (0 kemunculan) — tambahkan bila service itu dijalankan di staging.
