#!/usr/bin/env bash
# Gate rahasia: gagal bila ada temuan gitleaks pada berkas yang DILACAK git.
#
# Kenapa skrip ini ada, bukan satu langkah YAML berisi `gitleaks detect`:
#
# 1. Pemindaian mentah atas pohon kerja menyesatkan. Pada 2026-12-19 pemindaian
#    `--no-git` melaporkan 215 "leak", tetapi hanya 20 yang berada di berkas
#    yang dilacak git; sisanya artefak lokal (node_modules, build, graf). Angka
#    tanpa filter seperti itu bukan temuan, dan gate yang bereaksi padanya akan
#    gagal karena hal yang tidak pernah di-commit.
#
# 2. Gate yang melaporkan hijau tanpa memindai apa pun lebih buruk daripada
#    tidak punya gate. Versi pertama skrip ini melakukan tepat kesalahan itu:
#    laporan ditulis ke /tmp, tetapi di WSL `gitleaks` adalah binary Windows
#    sehingga path itu tidak pernah ada, berkas laporan tidak ditemukan, dan
#    skrip menyimpulkan "bersih". Terbukti dengan probe kunci Stripe yang lolos.
#    Karena itu sekarang: laporan memakai path RELATIF di dalam repo (dapat
#    diselesaikan oleh binary Windows maupun Linux), dan laporan yang tidak ada
#    atau kosong berarti exit 2 — bukan "bersih".
#
# 3. Allowlist harus dapat diaudit. Setiap entri di .gitleaks.toml menjelaskan
#    satu temuan yang sudah dibaca barisnya; skrip ini mencetak berkas mana yang
#    lolos sehingga entri itu tidak menjadi selimut permanen.
#
# Keluar 0 bila bersih, 1 bila ada temuan, 2 bila hasil tidak dapat dipercaya.
set -uo pipefail

if ! command -v git >/dev/null 2>&1; then
  echo "GAGAL: git tidak tersedia; daftar berkas terlacak tidak dapat dibaca." >&2
  exit 2
fi

# Di Linux/macOS alatnya bernama `gitleaks`; di WSL yang memanggil binary Windows
# namanya `gitleaks.exe`. Menerima keduanya membuat gate yang sama berjalan di
# mesin pengembang dan di runner CI tanpa cabang logika terpisah.
GITLEAKS_BIN=""
for candidate in gitleaks gitleaks.exe; do
  if command -v "$candidate" >/dev/null 2>&1; then
    GITLEAKS_BIN="$candidate"
    break
  fi
done

if [ -z "$GITLEAKS_BIN" ]; then
  echo "GAGAL: gitleaks tidak tersedia; pemindaian rahasia tidak dapat dijalankan." >&2
  echo "       (penjaga yang tidak bisa memindai tidak boleh melaporkan bersih)" >&2
  exit 2
fi

if [ ! -f .gitleaks.toml ]; then
  echo "GAGAL: .gitleaks.toml tidak ditemukan; allowlist tidak dapat diaudit." >&2
  exit 2
fi

# Path RELATIF, bukan /tmp: binary Windows tidak dapat menulis ke /tmp milik WSL.
REPORT=".secret-scan-report.json"
rm -f "$REPORT"
trap 'rm -f "$REPORT"' EXIT

"$GITLEAKS_BIN" detect \
  --source . \
  --no-git \
  --no-banner \
  --redact \
  --config .gitleaks.toml \
  --report-format json \
  --report-path "$REPORT"
STATUS=$?

# gitleaks keluar 1 saat ada temuan — itu hasil yang wajar, bukan kegagalan alat.
if [ "$STATUS" -ne 0 ] && [ "$STATUS" -ne 1 ]; then
  echo "GAGAL: gitleaks keluar dengan kode $STATUS; hasil tidak dapat dipercaya." >&2
  exit 2
fi

# Inilah penjaga terhadap kegagalan versi pertama: tanpa berkas laporan, kita
# TIDAK tahu apa yang ditemukan, jadi tidak boleh menyimpulkan bersih.
if [ ! -f "$REPORT" ]; then
  echo "GAGAL: laporan gitleaks tidak terbentuk ($REPORT); hasil tidak dapat dipercaya." >&2
  echo "       Kemungkinan binary gitleaks tidak dapat menulis ke path ini." >&2
  exit 2
fi

if ! python3 - "$REPORT" <<'PY'
import json
import subprocess
import sys

try:
    report = json.load(open(sys.argv[1], encoding="utf-8"))
except (json.JSONDecodeError, OSError) as exc:
    print(f"GAGAL: laporan tidak dapat dibaca: {exc}", file=sys.stderr)
    sys.exit(2)

tracked = set(subprocess.run(
    ["git", "ls-files"], capture_output=True, text=True, check=True
).stdout.splitlines())

findings = [f for f in report if f.get("File", "").replace("\\", "/") in tracked]

print(f"Pemindaian penuh: {len(report)} temuan; pada berkas TERLACAK: {len(findings)}")

if not findings:
    print("✅ Tidak ada temuan rahasia pada berkas terlacak.")
    sys.exit(0)

print("❌ Temuan pada berkas terlacak (nilai disembunyikan):", file=sys.stderr)
for f in findings:
    print(f"   {f.get('RuleID')}  {f.get('File')}:{f.get('StartLine')}", file=sys.stderr)
print("", file=sys.stderr)
print("Tindakan: putuskan tiap temuan — kredensial nyata (rotasi + hapus), atau", file=sys.stderr)
print("positif palsu (tambahkan entri .gitleaks.toml DENGAN alasan tertulis).", file=sys.stderr)
sys.exit(1)
PY
then
  exit 1
fi
