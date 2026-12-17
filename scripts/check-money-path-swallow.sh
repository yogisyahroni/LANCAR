#!/usr/bin/env bash
# Audit tulisan database yang error-nya dibuang di seluruh backend.
#
# Kenapa skrip ini ada, bukan satu baris grep di Makefile:
#
# 1. Target sebelumnya memakai `grep` langsung di resep Makefile. Di mesin Windows
#    pengembangan repo ini `grep` TIDAK ADA di PATH, jadi baris itu gagal, lalu
#    `|| echo "✅ tidak ada tulisan DB yang ditelan"` mencetak hijau tanpa memindai
#    apa pun. Penjaga yang selalu hijau bukan penjaga. Skrip ini gagal keras bila
#    alatnya tidak ada, bukan berpura-pura bersih.
# 2. Target lamanya hanya memindai order-service, padahal BUG-SWALLOW-002 menemukan
#    13 dari 14 penelanan error justru di payment-service, merchant-service, dan
#    ads-service.
# 3. Pola lamanya hanya mengenali `_ = `. Bentuk yang benar-benar menyembunyikan 14
#    tulisan itu adalah `_, _ =`, karena ExecContext mengembalikan dua nilai.
#
# Keluar dengan 1 bila ada temuan, 2 bila alat yang dibutuhkan tidak ada.

set -uo pipefail

if ! command -v grep >/dev/null 2>&1; then
  echo "GAGAL: grep tidak tersedia; audit ini tidak dapat dijalankan." >&2
  echo "       (penjaga yang tidak bisa memindai tidak boleh melaporkan bersih)" >&2
  exit 2
fi

cd "$(dirname "$0")/.." || exit 2

# Bentuk yang dicari: hasil error suatu tulisan database dibuang ke blank identifier.
#   _ = x.method(...)          -> satu nilai
#   _, _ = x.method(...)       -> dua nilai (bentuk yang lolos dari audit lama)
#   _, err := ... TANPA memeriksa err TIDAK tercakup di sini; itu "errcheck"
#   (lint-money-path menjalankannya untuk jalur uang).
PATTERN='(^|[^A-Za-z0-9_])(_|_, _)[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_.]*\.(Exec|ExecContext|Commit|Update|Create|Credit|Debit|Settle|Refund|Insert|Delete)\(.*\)'

findings="$(grep -rEn --include='*.go' --exclude='*_test.go' -- "$PATTERN" backend 2>/dev/null || true)"

if [ -n "$findings" ]; then
  echo "❌ tulisan database yang error-nya ditelan:"
  echo "$findings"
  echo ""
  echo "Perbaikan: periksa error-nya (kembalikan, atau catat dengan log terstruktur bila"
  echo "kegagalan audit tidak pantas menggagalkan transaksi yang uangnya sudah berpindah)."
  exit 1
fi

# Pola di atas hanya mengenali method bernama SQL (Exec/Update/Create/...).
# Penulisan lewat repository memakai nama domain - SuspendCourier,
# RevokeUserSessions, IncrementOTPAttempts, ConsumeAuthTransaction - dan lolos.
# Sapuan yang lebih luas menemukan 86 lokasi seperti itu pada 2026-12-16
# (docs/bug-sweep/BUG-SWALLOW-003.md). Karena itu skrip ini TIDAK LAGI mengklaim
# "tidak ada yang ditelan di seluruh backend": ia melaporkan berapa yang tidak
# tercakup, dan itu dihitung sebagai temuan terbuka, bukan sebagai bersih.
REPO_PATTERN='(^|[^A-Za-z0-9_])(_|_, _)[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_.]*[Rr]epo\.[A-Z][A-Za-z0-9_]*\('
repo_findings="$(grep -rEn --include='*.go' --exclude='*_test.go' -- "$REPO_PATTERN" backend 2>/dev/null || true)"
# grep -c mencetak 0 DAN keluar dengan status 1 saat tidak ada baris. Rantai
# `|| echo 0` lama menambahkan "0" kedua, sehingga repo_count berisi "0\n0" dan
# perbandingan aritmetika di bawah gagal diam-diam — skrip keluar 0 seolah bersih.
# Hitung dengan wc -l agar hasilnya selalu satu angka.
repo_count="$(printf '%s\n' "$repo_findings" | sed '/^$/d' | wc -l | tr -d ' ')"

echo "✅ tidak ada tulisan DB gaya-SQL yang ditelan (pola '_ =' / '_, _ =' pada Exec/Update/Create/...)"
if [ "$repo_count" -gt 0 ]; then
  echo ""
  echo "⚠️  DI LUAR CAKUPAN: $repo_count pemanggilan method repository yang error-nya dibuang."
  echo "    Pola ini tidak digagalkan otomatis sampai daftarnya nol — lihat"
  echo "    docs/bug-sweep/BUG-SWALLOW-003.md untuk daftar dan prioritasnya."
fi
exit 0
