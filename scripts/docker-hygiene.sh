#!/usr/bin/env bash
# docker-hygiene.sh — perawatan disk Docker untuk mesin dev/staging LANCAR.
#
# Default = LAPORAN SAJA (tidak menghapus apa pun).
# Untuk benar-benar membersihkan, tambahkan --apply.
#
# Contoh:
#   scripts/docker-hygiene.sh
#   scripts/docker-hygiene.sh --apply
#   scripts/docker-hygiene.sh --apply --cache-cap 10g --image-days 3
#   scripts/docker-hygiene.sh --apply --volumes   # HANYA volume dangling
#
# Yang TIDAK pernah dilakukan script ini tanpa flag -v/--volumes:
#   menghapus volume. Volume adalah data.

set -uo pipefail

CACHE_CAP="20g"
IMAGE_DAYS="7"
APPLY=0
DO_VOLUMES=0
KEEP_CONTAINERS=0

while [ $# -gt 0 ]; do
  case "$1" in
    --apply)       APPLY=1 ;;
    --cache-cap)   CACHE_CAP="${2:?butuh nilai, mis. 20g}"; shift ;;
    --image-days)  IMAGE_DAYS="${2:?butuh nilai, mis. 7}"; shift ;;
    --volumes|-v)  DO_VOLUMES=1 ;;
    --keep-containers) KEEP_CONTAINERS=1 ;;
    -h|--help)     sed -n '2,20p' "$0"; exit 0 ;;
    *) echo "argumen tidak dikenal: $1 (pakai --help)"; exit 2 ;;
  esac
  shift
done

if ! command -v docker >/dev/null 2>&1; then
  echo "ERROR: docker tidak ditemukan di PATH."; exit 1
fi
if ! docker info >/dev/null 2>&1; then
  echo "ERROR: Docker daemon tidak jalan. Start Docker Desktop dulu."; exit 1
fi

line() { printf '%s\n' "------------------------------------------------------------"; }
mode_label() { [ "$APPLY" -eq 1 ] && echo "APPLY (menghapus)" || echo "DRY-RUN (tidak menghapus)"; }

echo "Docker hygiene — mode: $(mode_label)"
echo "Batas: cache ${CACHE_CAP}, image tak terpakai > ${IMAGE_DAYS} hari, container berhenti: $([ "$KEEP_CONTAINERS" -eq 1 ] && echo "dipertahankan" || echo "dibersihkan"), volume: $([ "$DO_VOLUMES" -eq 1 ] && echo "dibersihkan (dangling)" || echo "dilewati")"
line

echo "== SEBELUM =="
docker system df
if command -v df >/dev/null 2>&1; then
  echo
  df -h 2>/dev/null | awk 'NR==1 || /^[A-Z]:/ || $1 ~ /^\/[a-z]$/'
fi
line

# Daftar kandidat image lama (untuk ditampilkan sebelum dihapus)
STALE_IMAGES=$(docker image ls --filter "dangling=false" --format '{{.ID}}\t{{.Repository}}:{{.Tag}}\t{{.CreatedSince}}' \
  | awk -v d="${IMAGE_DAYS}" '
      # heuristik: "x days/weeks/months ago" -> bandingkan kasar
      {
        age=$3" "$4" "$5
        if (age ~ /weeks|months|years/) print
        else if (age ~ /days/) { split($3,a," "); if (a[1]+0 > d) print }
      }' 2>/dev/null || true)

echo "== KANDIDAT PEMBERSIHAN =="
if [ -n "${STALE_IMAGES}" ]; then
  echo "Image lebih tua dari ${IMAGE_DAYS} hari:"
  echo "${STALE_IMAGES}" | sed 's/\t/  /g' | head -20
else
  echo "Image lama: tidak ada yang memenuhi kriteria."
fi

STOPPED=$(docker ps -a --filter status=exited --filter status=created -q | wc -l | tr -d ' ')
echo "Container berhenti: ${STOPPED}"

DANGLING_VOL=$(docker volume ls -qf dangling=true 2>/dev/null | wc -l | tr -d ' ')
echo "Volume dangling: ${DANGLING_VOL}"
line

if [ "$APPLY" -ne 1 ]; then
  echo "Selanjutnya (dry-run):"
  [ "$KEEP_CONTAINERS" -eq 1 ] && echo "  (container berhenti dipertahankan)" || echo "  docker container prune -f"
  echo "  docker builder prune -f --keep-storage ${CACHE_CAP}"
  echo "  docker image prune -a -f --filter \"until=${IMAGE_DAYS}*24h\""
  [ "$DO_VOLUMES" -eq 1 ] && echo "  docker volume prune -f"
  echo
  echo "Jalankan ulang dengan --apply untuk mengeksekusi."
  exit 0
fi

echo "== EKSEKUSI =="
if [ "$KEEP_CONTAINERS" -eq 1 ]; then
  echo "-- container berhenti: DIPERTAHANKAN (--keep-containers)"
else
  docker container prune -f || echo "  (container prune gagal, dilewati)"
fi

echo "-- build cache (sisakan ${CACHE_CAP})"
docker builder prune -f --keep-storage "${CACHE_CAP}" || echo "  (builder prune gagal, dilewati)"

echo "-- image tak terpakai > ${IMAGE_DAYS} hari"
docker image prune -a -f --filter "until=$((IMAGE_DAYS * 24))h" || echo "  (image prune gagal, dilewati)"

if [ "$DO_VOLUMES" -eq 1 ]; then
  echo "-- volume dangling (DATA: hanya yang tidak dipakai container mana pun)"
  docker volume prune -f || echo "  (volume prune gagal, dilewati)"
fi

line
echo "== SESUDAH =="
docker system df
if command -v df >/dev/null 2>&1; then
  echo
  df -h 2>/dev/null | awk 'NR==1 || /^[A-Z]:/ || $1 ~ /^\/[a-z]$/'
fi
line
echo "Catatan: di Windows, C: baru bertambah lega setelah vhdx dipadatkan"
echo "         (Docker Desktop > Settings > Resources > Compact disk image,"
echo "          atau Optimize-VHD setelah 'wsl --shutdown')."
echo "Panduan lengkap: docs/DOCKER-RESOURCE-GUIDE.md"
