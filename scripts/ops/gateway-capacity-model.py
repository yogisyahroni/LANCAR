#!/usr/bin/env python3
"""Menghitung kapasitas api-gateway dari biaya CPU per request yang terukur.

Kenapa skrip ini ada: batas HPA (`maxReplicas`) dan reservation CPU selama ini
angka yang tidak diturunkan dari apa pun. ADR 0004 D1 melarang menurunkan
kapasitas puncak, tetapi larangan itu tidak bisa dijaga kalau kapasitas puncak
tidak pernah dibandingkan dengan target yang tertulis.

Skrip ini menyambungkan tiga angka yang sudah ada di repo dan mencetak
konsekuensinya:

  - target puncak        : docs/adr/0004 (10.000 req/s tracking)
  - biaya per request    : diukur oleh scripts/load/gateway-cpu-ab.sh
  - kapasitas per pod    : deploy/k8s/api-gateway.yaml + hpa-api-gateway.yaml

Keluarannya tabel, bukan gerbang CI. Alasannya: biaya per request diukur di
Docker Desktop/WSL2, bukan di perangkat produksi, jadi angkanya indikatif. Yang
tidak indikatif adalah aritmetikanya - begitu biaya per request diukur di
produksi, `--mcore-per-request` menggantinya dan tabel ini menjadi keputusan.

Pemakaian:
  python3 scripts/ops/gateway-capacity-model.py
  python3 scripts/ops/gateway-capacity-model.py --mcore-per-request 2.5
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]

# Diukur 2026-12-13 lewat scripts/load/gateway-cpu-ab.sh pada 400 titik/detik
# (PERF_RPS=20 x PERF_BATCH=20, 0% gagal, p95 31.7ms). Dua run memberi 7.4 dan
# 8.6; rentang itu dicetak supaya pembaca tidak menganggapnya presisi semu.
DEFAULT_MCORE = 7.4
MCORE_HIGH = 8.6


def read_k8s_gateway() -> dict[str, object]:
    """Ambil requests/limits CPU dari manifest, jangan hardcode."""
    text = (ROOT / "deploy/k8s/api-gateway.yaml").read_text(encoding="utf-8")
    out: dict[str, object] = {}
    for kind in ("requests", "limits"):
        # blok resources: { requests: { cpu: 300m ... } }
        block = re.search(
            rf"{kind}:\s*\n((?:\s+\w+:.*\n)+)", text
        )
        if not block:
            continue
        cpu = re.search(r"cpu:\s*\"?([0-9.]+m?)\"?", block.group(1))
        if cpu:
            out[kind] = cpu.group(1)
    return out


def read_hpa() -> dict[str, int]:
    text = (ROOT / "deploy/k8s/hpa-api-gateway.yaml").read_text(encoding="utf-8")
    return {
        "minReplicas": int(re.search(r"minReplicas:\s*(\d+)", text).group(1)),
        "maxReplicas": int(re.search(r"maxReplicas:\s*(\d+)", text).group(1)),
        "targetUtilization": int(
            re.search(r"averageUtilization:\s*(\d+)", text).group(1)
        ),
    }


def read_peak_target() -> int:
    """Target tracking ping dari ADR 0004, dalam req/s."""
    text = (ROOT / "docs/adr/0004-elastic-capacity-and-hot-path-amplification.md").read_text(
        encoding="utf-8"
    )
    m = re.search(r"Tracking ping\*\*\s*\|\s*\*\*([\d.]+)\s*req/s", text)
    if not m:
        m = re.search(r"Tracking ping.*?([\d.]+)\s*req/s", text)
    if not m:
        raise SystemExit("target tracking ping tidak ditemukan di ADR 0004")
    return int(m.group(1).replace(".", ""))


def cpu_millis(value: str) -> int:
    return int(value[:-1]) if value.endswith("m") else int(float(value) * 1000)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--mcore-per-request",
        type=float,
        default=DEFAULT_MCORE,
        help=f"biaya CPU gateway per request terukur (default {DEFAULT_MCORE})",
    )
    args = ap.parse_args()

    gw = read_k8s_gateway()
    hpa = read_hpa()
    peak = read_peak_target()

    requests_m = cpu_millis(str(gw.get("requests", "300m")))
    limits_m = cpu_millis(str(gw.get("limits", "2")))
    # HPA menskala saat pemakaian mencapai persentase dari *requests*, bukan limits.
    scale_at_m = requests_m * hpa["targetUtilization"] // 100

    mcore = args.mcore_per_request
    rps_at_threshold = scale_at_m / mcore      # req/s per pod saat HPA mulai menambah
    rps_at_limit = limits_m / mcore            # req/s per pod kalau limit dipakai penuh

    print("kapasitas api-gateway\n")
    print(f"  target puncak (ADR 0004)     : {peak:,} req/s")
    print(f"  biaya terukur per request    : {mcore} mcore"
          f"  (rentang ukur {DEFAULT_MCORE}-{MCORE_HIGH})")
    print()
    print(f"  requests.cpu                 : {requests_m}m per pod")
    print(f"  limits.cpu                   : {limits_m}m per pod")
    print(f"  HPA menskala pada            : {scale_at_m}m "
          f"({hpa['targetUtilization']}% dari requests)")
    print(f"  HPA replika                  : {hpa['minReplicas']}..{hpa['maxReplicas']}")
    print()
    print(f"  throughput per pod @ threshold: {rps_at_threshold:7.1f} req/s")
    print(f"  throughput per pod @ limit    : {rps_at_limit:7.1f} req/s")
    print()
    ceiling_threshold = rps_at_threshold * hpa["maxReplicas"]
    ceiling_limit = rps_at_limit * hpa["maxReplicas"]
    print(f"  plafon klaster @ maxReplicas ({hpa['maxReplicas']}) "
          f"berbasis threshold : {ceiling_threshold:9.0f} req/s")
    print(f"  plafon klaster @ maxReplicas ({hpa['maxReplicas']}) "
          f"berbasis limit     : {ceiling_limit:9.0f} req/s")
    print()
    need_threshold = peak / rps_at_threshold
    need_limit = peak / rps_at_limit
    print(f"  replika dibutuhkan utk {peak:,} req/s")
    print(f"    dengan target util  : {need_threshold:9.0f} pod")
    print(f"    dengan limit penuh  : {need_limit:9.0f} pod")
    print()
    short = peak / ceiling_limit
    print(f"  kesenjangan (limit penuh): {short:5.1f}x dari plafon yang diizinkan")
    print()
    print("Catatan: biaya per request diukur di Docker Desktop/WSL2, bukan di")
    print("perangkat produksi. Angka replika di atas adalah aritmetika yang benar")
    print("atas input yang masih indikatif. Ukur ulang di produksi, lalu jalankan")
    print("ulang skrip ini dengan --mcore-per-request <hasil>.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
