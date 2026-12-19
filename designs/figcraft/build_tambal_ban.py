"""Build the Tambal Ban design file for FigCraft.

Source of truth: the LANCAR/TEMBUS repo
  android-app-customer/.../screens/service/TambalBanHomeScreen.kt
  android-app-customer/.../screens/service/TambalBanSearchScreen.kt
  android-app/.../screens/service/TambalBanFlowScreen.kt
  android-app/.../screens/service/TambalBanExecutionScreen.kt
  android-app-customer/.../ui/theme/Color.kt (tokens)

Run:
  python3 designs/figcraft/build_tambal_ban.py
then
  figcraft-cli run designs/figcraft/_build/tambal_ban.json --out <file.figcraft>
"""

import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import fc  # noqa: E402
import screens_customer  # noqa: E402
import screens_courier  # noqa: E402

REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
STITCH = os.path.join(REPO, "designs", "stitch")
BUILD = os.path.join(HERE, "_build")

REFERENCE = [
    ("tambal_v1_final.png", "Beranda Tambal Ban — Stitch v1 (Agu 2026)"),
    ("tambal_search.png", "Cari layanan"),
    ("tambal_detail_tubeless.png", "Detail — Tambal Ban Tubeless"),
    ("tambal_detail_standar.png", "Detail — Tambal Ban Standar"),
    ("tambal_detail_ganti.png", "Detail — Ganti Ban Luar"),
    ("tambal_detail_nitrogen.png", "Detail — Isi Angin Nitrogen"),
    ("tambal_teknisi_budi.png", "Teknisi — Budi Santoso"),
    ("tambal_teknisi_agus.png", "Teknisi — Agus Tirta"),
    ("tambal_booking.png", "Konfirmasi booking"),
]


def page_step(cmd, **params):
    return {"command": cmd, "params": params}


def build():
    steps = []

    # ── Page 1: Customer ───────────────────────────────────────────────────
    steps.append(page_step("page.rename", name="01 · Customer — Tambal Ban"))
    for f in screens_customer.frames():
        steps.append({"command": "node.create", "params": f})

    # ── Page 2: Mitra kurir ───────────────────────────────────────────────
    steps.append(page_step("page.add", name="02 · Mitra Kurir — Tambal Ban"))
    for f in screens_courier.frames():
        steps.append({"command": "node.create", "params": f})

    # ── Page 3: Referensi aset repo ───────────────────────────────────────
    steps.append(page_step("page.add", name="03 · Referensi — Aset Stitch Repo"))
    steps.append({
        "command": "node.create",
        "params": fc.text(
            0, -60,
            "Referensi desain Tambal Ban yang sudah ada di repo (designs/stitch) — dibiarkan utuh sebagai pembanding.",
            size=16, weight=600, color=fc.MUTED, w=1500,
        ),
    })
    x = 0
    for name, label in REFERENCE:
        path = os.path.join(STITCH, name)
        if not os.path.exists(path):
            continue
        steps.append({
            "command": "image.place",
            "params": {"path": path, "x": x, "y": 0, "height": 512, "name": name},
        })
        steps.append({
            "command": "node.create",
            "params": fc.text(x, 528, label, size=12, weight=600, color=fc.INK, w=220, lh=16),
        })
        x += 240

    # open on the customer page
    steps.append(page_step("page.select", index=0))
    steps.append(page_step("page.setOpening"))
    return steps


def main():
    os.makedirs(BUILD, exist_ok=True)
    steps = build()
    out = os.path.join(BUILD, "tambal_ban.json")
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(steps, fh, ensure_ascii=False, indent=1)
    frames = [s["params"]["name"] for s in steps if s["command"] == "node.create" and s["params"]["type"] == "frame"]
    print("steps:", len(steps))
    for f in frames:
        print(" -", f)
    print("script:", out)


if __name__ == "__main__":
    main()
