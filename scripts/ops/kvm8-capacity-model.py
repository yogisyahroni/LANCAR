#!/usr/bin/env python3
"""Memproyeksikan kapasitas KVM 8 dari biaya CPU per request yang terukur.

Kenapa skrip ini ada: pengukuran hanya bisa dilakukan di laptop (Docker
Desktop/WSL2, 4 vCPU). Yang diukur di sana adalah BIAYA PER REQUEST, dan biaya itu
tidak berubah karena pindah mesin - yang berubah hanya berapa banyak core yang
tersedia untuk membayarnya. Jadi proyeksi ke KVM 8 adalah aritmetika, selama angka
biaya per request-nya jujur.

Yang TIDAK diproyeksikan: latency absolut. Disk, jaringan, dan noisy neighbour
berbeda antara WSL2 dan VPS. Skrip ini hanya menjawab "muat atau tidak".

Pemakaian:
  python3 scripts/ops/kvm8-capacity-model.py
  python3 scripts/ops/kvm8-capacity-model.py --target-points-per-sec 5000
"""

from __future__ import annotations

import argparse
import math
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]

# Diukur 2026-12-13 pada jalur sync, 20 titik per request, SETELAH perbaikan
# indeks dan planning.
#   gateway : 14,83% core pada 20 req/s -> 7,4 mcore/req
#             78% rata-rata pada 86,47 req/s -> 9,0 mcore/req
#   database: 45,8% core pada 50 req/s -> 9,2 mcore/req
#             63,6% core pada 86,47 req/s -> 7,4 mcore/req
#   order   : 27,1% core pada 86,47 req/s -> 3,1 mcore/req
# Rentang dipakai, bukan satu angka, karena biaya per request naik saat sistem
# mendekati saturasi. Rata-ratanya sengaja dipakai, bukan batas bawah.
# Nama logis -> nama service di docker-compose.prod.yml. Keduanya berbeda, dan
# memakai nama logis langsung sebagai kunci caps membuat lookup selalu gagal
# sehingga semua cap jatuh ke nilai default.
MCORE = {
    "api-gateway": (7.4, 9.0),
    "db": (7.4, 9.2),
    "order-service": (3.1, 3.1),
}
BATCH = 20  # titik GPS per request sync


def _mem_mb(value) -> float:
    if not value:
        return 0.0
    text = str(value).strip().upper()
    if text.endswith("G"):
        return float(text[:-1]) * 1024
    if text.endswith("M"):
        return float(text[:-1])
    return float(text) / (1024 * 1024)


def read_prod_caps() -> dict[str, dict[str, float]]:
    """Ambil limits cpus/memory per service dari docker-compose.prod.yml.

    Dibaca lewat YAML, bukan regex: pembatas blok berbasis regex salah membaca
    api-gateway dan order-service sebagai 1,0 core padahal 1,5 dan 2,0.
    """
    doc = yaml.safe_load((ROOT / "docker-compose.prod.yml").read_text(encoding="utf-8"))
    caps: dict[str, dict[str, float]] = {}
    for svc in ("db", "api-gateway", "order-service"):
        res = (doc.get("services", {}).get(svc, {}).get("deploy") or {}).get("resources") or {}
        limits = res.get("limits") or {}
        caps[svc] = {
            "cpus": float(limits.get("cpus", 1.0)),
            "mem_mb": _mem_mb(limits.get("memory")),
        }
    return caps


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--vcpu", type=int, default=8, help="vCPU KVM 8 (default 8)")
    ap.add_argument("--ram-gb", type=int, default=32, help="RAM KVM 8 (default 32)")
    ap.add_argument(
        "--target-points-per-sec",
        type=float,
        default=10_000,
        help=f"target puncak titik/detik (1 request sync = {BATCH} titik)",
    )
    args = ap.parse_args()

    caps = read_prod_caps()
    req_s = args.target_points_per_sec / BATCH

    print("proyeksi KVM 8\n")
    print(f"  host              : {args.vcpu} vCPU / {args.ram_gb} GB")
    print(f"  target titik/detik: {args.target_points_per_sec:,.0f}")
    print(f"  batch             : {BATCH} titik/request -> {req_s:,.1f} req/s")
    print()

    # Postgres satu primary: tidak diskalakan dengan menambah replika seperti
    # service stateless, jadi kelebihannya dilaporkan sebagai kekurangan.
    single_instance = {"db"}

    rows = []
    for svc, (lo, hi) in MCORE.items():
        per_req = (lo + hi) / 2
        need_cores = req_s * per_req / 1000
        cap = caps.get(svc, {"cpus": 1.0, "mem_mb": 512})
        if svc in single_instance:
            verdict = "cukup" if need_cores <= cap["cpus"] else "KURANG"
            detail = f"| cap {cap['cpus']:.2f} core (1 primary) -> {verdict}"
            containers = 1
        else:
            containers = math.ceil(need_cores / cap["cpus"])
            detail = f"| cap {cap['cpus']:.2f} core/container -> {containers} container"
        rows.append((svc, per_req, need_cores, cap["cpus"], containers))
        print(f"  {svc:<14} {per_req:5.1f} mcore/req -> {need_cores:6.2f} core  {detail}")

    total_cores = sum(r[2] for r in rows)
    print()
    print(f"  total core dibutuhkan : {total_cores:.2f} dari {args.vcpu} vCPU")
    if total_cores <= args.vcpu:
        print(f"  -> MUAT, sisa {args.vcpu - total_cores:.2f} core")
    else:
        print(f"  -> TIDAK MUAT, kurang {total_cores - args.vcpu:.2f} core")

    per_point = sum((lo + hi) / 2 for lo, hi in MCORE.values()) / 1000 / BATCH
    ceiling = args.vcpu / per_point
    print()
    print(f"  biaya per titik       : {per_point * 1000:.3f} mcore")
    print(f"  plafon teoretis       : {ceiling:,.0f} titik/detik ({ceiling / BATCH:,.0f} req/s)")
    print()
    print("Catatan:")
    print("  - Ini BIAYA CPU, bukan latency. Latency tidak diproyeksikan; disk dan")
    print("    jaringan VPS berbeda dari WSL2.")
    print("  - Biaya per request diukur saat sistem mendekati saturasi, jadi")
    print("    proyeksi ini cenderung konservatif.")
    print("  - Cap container yang lebih kecil dari kebutuhan mengikat lebih dulu")
    print("    daripada jumlah vCPU host - itu terlihat di kolom 'container'.")
    print("  - db dibatasi 2G memory di prod. Untuk 32 GB host itu yang membatasi,")
    print("    bukan RAM host-nya.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
