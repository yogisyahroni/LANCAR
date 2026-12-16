#!/usr/bin/env bash
# Enumerasi pendaftaran rute per service Go beserta jaminan aksesnya.
#
# Kenapa skrip ini ada: deteksi ad-hoc sebelumnya TIGA KALI salah —
#   - mencocokkan guard pada baris yang sama, padahal pembungkusnya multi-baris;
#   - hanya mengenal `RequireRoles`, padahal auth-service memakai `PermissionChain`
#     dan payment-service memakai `RequireInternalAPIKey` di dalam handler;
#   - melaporkan "tanpa gate" untuk rute yang guard-nya terpasang satu atau dua
#     baris di bawah, di helper.
# Setiap kesalahan itu menghasilkan temuan palsu yang, bila ditulis ke laporan,
# membuat audit ini menyesatkan. Skrip ini memakai jendela konteks yang lebar dan
# kosakata guard yang lengkap, lalu MENYATAKAN bahwa hasilnya heuristik: rute
# berisiko tetap harus diverifikasi tangan (lihat catatan di AUTHZ-SWEEP.md).
#
# Keluar 0 selalu; ini alat pelaporan, bukan gerbang. Untuk gerbang regresi,
# lihat test per service.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 2

if ! command -v grep >/dev/null 2>&1; then
  echo "GAGAL: grep tidak tersedia" >&2
  exit 2
fi

# Kosakata guard yang benar-benar dipakai repo ini.
GUARD_RE='AuthMiddleware|authMiddleware|RequireRoles|RoleCheck|PermissionChain|Permission2FAChain|RequireInternalAPIKey|requireInternal|InternalOnly|InternalAuth|AdminOnly|requireAuth|requireInternalKey|adminOnly|InternalKeyMiddleware|rideAdminRead|rideAdminWrite|createInternalApiKeyGate|Use\(|Group\(|\.Use\('

# Titik masuk registrasi rute per service (bukan berkas handler).
declare -A ENTRY=(
  [auth-service]=backend/auth-service/cmd/api/main.go
  [ads-service]=backend/ads-service/cmd/api/main.go
  [search-service]=backend/search-service/cmd/api/main.go
  [merchant-service]=backend/merchant-service/cmd/api/main.go
  [payment-service]=backend/payment-service/cmd/api/main.go
  [notification-service]=backend/notification-service/internal/api/handler.go
  [integration-gateway]=backend/integration-gateway/cmd/api/main.go
  [developer-platform-service]=backend/developer-platform-service/cmd/api/main.go
  [support-ai-service]=backend/support-ai-service/cmd/api/main.go
  [routing-service]=backend/routing-service/main.go
  [order-service]=backend/order-service/cmd/api/phase_routes.go
)

printf '%-30s %8s %8s\n' SERVICE ROUTES GATED
for svc in "${!ENTRY[@]}"; do
  f="${ENTRY[$svc]}"
  [ -f "$f" ] || { printf '%-30s %8s %8s\n' "$svc" "-" "-"; continue; }

  total=0
  gated=0
  # Ambil setiap baris yang mendaftarkan rute, lalu periksa jendela 12 baris
  # setelahnya untuk mencari jaminan akses.
  while IFS= read -r lineno; do
    total=$((total + 1))
    window=$(sed -n "${lineno},$((lineno + 12))p" "$f")
    if printf '%s' "$window" | grep -Eq "$GUARD_RE"; then
      gated=$((gated + 1))
    fi
  done < <(grep -n -E 'HandleFunc\("|\.Handle\("|\.GET\("|\.POST\("|\.PUT\("|\.DELETE\("|\.PATCH\("' "$f" | cut -d: -f1)

  printf '%-30s %8d %8d\n' "$svc" "$total" "$gated"
done | sort
