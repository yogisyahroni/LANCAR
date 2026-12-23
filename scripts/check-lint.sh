#!/usr/bin/env bash
# Cepat: golangci-lint errcheck + duplikasi versi migrasi + tsc.
#
# Kenapa skrip ini ada, bukan satu baris resep Makefile:
#
# Target lama berbunyi
#
#   golangci-lint run ... | grep -v "^$" | grep -v "^\s" | head -20 || echo "  OK"
#
# dan itu **vacuous**. Diuji 2026-12-20: `false | grep ... | head || echo OK`
# keluar dengan exit 0, sehingga galat lint selalu tampak sukses. Yang lebih
# buruk, bila `golangci-lint` tidak terpasang, rantai itu juga berakhir "OK" —
# jadi target ini melaporkan hijau tanpa memeriksa apa pun. Gate yang hijau
# tanpa memeriksa lebih berbahaya daripada tidak ada gate: ia membuat orang
# berhenti memeriksa.
#
# Aturan skrip ini:
#   1. pipefail aktif, sehingga galat pada mata rantai mana pun menggagalkan baris.
#   2. Tool yang tidak terpasang berarti GAGAL (exit 2), bukan "OK". Pemasangan
#      adalah langkah setup, bukan alasan melewati pemeriksaan.
#   3. Batas keluaran hanya memotong tampilan; ia tidak pernah mengubah kode
#      keluar, jadi temuan ke-21 tetap menggagalkan gate.
#
# Usage:
#   scripts/check-lint.sh
#
# Override tool lookup (mis. binary di luar PATH):
#   GOLANGCI_LINT=/path/to/golangci-lint scripts/check-lint.sh

set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root" || exit 2

failures=0
missing_tools=()

say() { printf '%s\n' "$*"; }
fail() { failures=$((failures + 1)); say "  ❌ $*"; }

# ---------------------------------------------------------------------------
# 1. errcheck lewat golangci-lint — seluruh layanan Go, bukan hanya satu.
# ---------------------------------------------------------------------------
say "→ errcheck (seluruh layanan Go)..."

golangci="${GOLANGCI_LINT:-}"
if [ -z "$golangci" ]; then
  if command -v golangci-lint >/dev/null 2>&1; then
    golangci="$(command -v golangci-lint)"
  fi
fi

if [ -z "$golangci" ] || [ ! -x "$golangci" ]; then
  missing_tools+=("golangci-lint")
  say "  ⚠ golangci-lint tidak ditemukan di PATH."
  say "    Pasang: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"
else
  # golangci-lint v2 mengganti `--disable-all` dengan `--default=none`. Versi
  # dideteksi supaya skrip ini bekerja pada keduanya tanpa diam-diam melewati
  # pemeriksaan saat flag lama ditolak.
  gcl_version="$("$golangci" --version 2>/dev/null | head -1)"
  # --max-same-issues / --max-issues-per-linter dimatikan (0 = tanpa batas).
  # Bawaannya 3 dan 50, dan itu pernah menyembunyikan temuan: errcheck
  # melaporkan tiga `defer rows.Close()` identik lalu menyembunyikan yang
  # keempat, sehingga gate tampak bersih padahal masih ada satu. Gate yang
  # menyembunyikan temuan sama buruknya dengan gate yang tidak memeriksa.
  case "$gcl_version" in
    *"version 2."*) gcl_flags=(--default=none --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0) ;;
    *)              gcl_flags=(--disable-all --enable=errcheck --max-same-issues=0 --max-issues-per-linter=0) ;;
  esac
  say "  (menggunakan $gcl_version)"

  # `make check-lint-target-coverage` menjaga agar daftar ini tidak menyimpang
  # dari layanan yang benar-benar ada; skrip ini menjalankan daftar itu.
  #
  # `< /dev/null` pada setiap perintah di dalam loop BUKAN hiasan. Tanpa itu,
  # perintah pertama (golangci-lint) membaca stdin dari process substitution dan
  # menghabiskan sisa daftar, sehingga loop berhenti setelah layanan pertama —
  # gate melaporkan hijau sambil hanya memeriksa 1 dari 12 layanan. Ditemukan
  # 2026-12-20: gate tampak bersih padahal 11 layanan tidak pernah diperiksa.
  #
  # RATCHET, bukan pemutihan. Saat gate mulai benar-benar bekerja ia menemukan
  # 467 temuan lama di 11 layanan. Ratusan itu tidak bisa dibayar dalam satu
  # perubahan, dan mematikannya akan mengembalikan gate ke keadaan vacuous.
  # Jadi temuan lama dicatat sebagai UTANG di scripts/errcheck-baseline.json:
  # jumlah per layanan tidak boleh NAIK, dan utang yang tersisa ditampilkan
  # setiap kali gate berjalan supaya tidak terlupakan.
  baseline_file="scripts/errcheck-baseline.json"
  debt_total=0
  debt_summary=""
  services_checked=0
  while IFS= read -r dir; do
    [ -z "$dir" ] && continue
    name="$(basename "$dir")"
    services_checked=$((services_checked + 1))
    out_file="$(mktemp)"
    ( cd "$dir" && "$golangci" run "${gcl_flags[@]}" ./... ) >"$out_file" 2>&1 < /dev/null
    found="$(grep -c 'Error return value' "$out_file" || true)"
    found="${found:-0}"

    allowed="$(python3 - "$baseline_file" "$name" <<'PY' 2>/dev/null || echo ""
import json, sys
try:
    data = json.load(open(sys.argv[1], encoding="utf-8"))
    print(data.get("by_service", {}).get(sys.argv[2], 0))
except Exception:
    print("")
PY
)"

    if [ -z "$allowed" ]; then
      # Baseline tidak terbaca: jangan menebak. Perlakukan sebagai kegagalan,
      # karena tanpa baseline "hijau" hanya berarti "tidak diperiksa".
      fail "$name: baseline errcheck tidak terbaca ($baseline_file)"
      head -20 "$out_file" | sed 's/^/      /'
    elif [ "$found" -gt "$allowed" ]; then
      fail "$name: $found temuan errcheck, melebihi utang tercatat $allowed"
      head -20 "$out_file" | sed 's/^/      /'
    elif [ "$found" -lt "$allowed" ]; then
      say "  ✅ $name ($found; utang turun dari $allowed — perbarui baseline)"
      debt_total=$((debt_total + found))
    elif [ "$found" -gt 0 ]; then
      say "  ✅ $name ($found = utang tercatat, tidak bertambah)"
      debt_total=$((debt_total + found))
    else
      say "  ✅ $name"
    fi
    rm -f "$out_file"
  done < <(find backend -maxdepth 2 -name go.mod -printf '%h\n' 2>/dev/null | sort)

  # Penjaga terhadap loop yang diam-diam berhenti dini.
  expected="$(find backend -maxdepth 2 -name go.mod -printf '%h\n' 2>/dev/null | wc -l)"
  if [ "$services_checked" -ne "$expected" ]; then
    fail "hanya $services_checked dari $expected layanan Go yang diperiksa"
  fi

  if [ "$debt_total" -gt 0 ]; then
    # Jumlah layanan diambil dari penghitungan, bukan ditulis tangan. Angka
    # "11 layanan" pernah tertinggal di sini padahal loop sudah memeriksa 12,
    # dan keluaran gate yang salah hitung melemahkan kepercayaan pada angkanya.
    say "  ℹ utang errcheck tercatat: $debt_total temuan di $services_checked layanan."
    say "    Bukan nol, dan tidak diklaim nol. Turunkan setiap kali dibayar;"
    say "    rinciannya di $baseline_file."
  fi
fi

# ---------------------------------------------------------------------------
# 2. Versi migrasi duplikat.
#
# Dua migrasi dengan nomor sama membuat goose memilih salah satunya secara
# arbitrer; skema yang terbentuk jadi bergantung urutan berkas, bukan isi.
# ---------------------------------------------------------------------------
say "→ Migration version dupes..."
dup_out="$(ls database/migrations/*.sql 2>/dev/null \
  | sed 's/.*\///; s/^\([0-9]*\).*/\1/' \
  | sort | uniq -d)"
if [ -n "$dup_out" ]; then
  fail "versi migrasi duplikat: $(echo "$dup_out" | tr '\n' ' ')"
else
  say "  ✅ OK"
fi

# ---------------------------------------------------------------------------
# 3. TypeScript — dua aplikasi web.
# ---------------------------------------------------------------------------
for app in admin-dashboard backend/admin-service; do
  say "→ tsc ($app)..."
  if [ ! -d "$app" ]; then
    say "  ⚠ direktori $app tidak ada, dilewati"
    continue
  fi
  if ! command -v npx >/dev/null 2>&1; then
    missing_tools+=("npx")
    say "  ⚠ npx tidak ditemukan"
    continue
  fi
  tsc_out="$(mktemp)"
  if ( cd "$app" && npx --no-install tsc --noEmit ) >"$tsc_out" 2>&1; then
    say "  ✅ OK"
  else
    fail "$app: tsc gagal"
    head -20 "$tsc_out" | sed 's/^/      /'
  fi
  rm -f "$tsc_out"
done

# ---------------------------------------------------------------------------
# Ringkasan. Cacat yang DITEMUKAN dilaporkan lebih dulu daripada tool yang
# hilang: bila keduanya terjadi bersamaan, exit 1 membawa informasi yang lebih
# berguna ("ada yang salah") daripada exit 2 ("ada yang tidak diperiksa").
# Tool yang hilang tetap tidak pernah dilaporkan hijau.
# ---------------------------------------------------------------------------
say ""
if [ "$failures" -gt 0 ]; then
  if [ ${#missing_tools[@]} -gt 0 ]; then
    say "⚠ Tool tidak terpasang (pemeriksaan terkait dilewati): ${missing_tools[*]}"
  fi
  say "❌ check-lint gagal: $failures pemeriksaan bermasalah"
  exit 1
fi

if [ ${#missing_tools[@]} -gt 0 ]; then
  say "❌ Tool tidak terpasang: ${missing_tools[*]}"
  say "   Pemeriksaan yang bergantung padanya TIDAK dijalankan. Skrip ini tidak"
  say "   melaporkan hijau untuk pemeriksaan yang tidak pernah berjalan."
  exit 2
fi

say "✅ check-lint bersih"
exit 0
