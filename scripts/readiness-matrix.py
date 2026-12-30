#!/usr/bin/env python3
"""Bangun ulang docs/PRODUCTION-READINESS-MATRIX.md dari sumber terukur.

WP-00 meminta matriks yang dibangun ulang oleh skrip, bukan disalin tangan, dan
yang menghasilkan keluaran sama saat dijalankan dua kali. Karena itu pekerjaan
skrip ini dipisah menjadi dua sumber yang berbeda jenis:

  TERUKUR   angka rute dan kontrak, dibangkitkan dari gate yang sudah ada
            (`scripts/openapi_route_drift.mjs --json`) dan dari glob spec.
            Bagian ini SELALU ditulis ulang; menyuntingnya dengan tangan akan
            hilang pada jalankan berikutnya.

  TANGAN    temuan verifikasi manual, koreksi, keadaan terukur per topik,
            matriks fitur, party matrix, dan checklist yang dibaca ulang dari
            `docs/readiness-matrix-preserved.md`. Skrip ini memverifikasi
            penandanya ADA dan berhenti bila hilang, supaya temuan tangan tidak
            pernah terhapus diam-diam.

Sumber ketiga: `docs/agent/review-queue/*.md`, dihitung dengan parser yang juga
dipakai `scripts/review-digest.py` agar angkanya tidak pernah berbeda.

Pemakaian:
    python scripts/readiness-matrix.py            # tulis berkas
    python scripts/readiness-matrix.py --check    # gagal bila berkas akan berubah
    python scripts/readiness-matrix.py --stdout   # cetak saja, tidak menulis
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MATRIX = ROOT / "docs" / "PRODUCTION-READINESS-MATRIX.md"
PRESERVED = ROOT / "docs" / "readiness-matrix-preserved.md"
REVIEW_QUEUE = ROOT / "docs" / "agent" / "review-queue"
GATE = ROOT / "scripts" / "openapi_route_drift.mjs"

# Penanda wajib di berkas preserved. Hilangnya salah satu berarti temuan tangan
# akan lenyap dari matriks, jadi skrip berhenti alih-alih menulis berkas separuh.
REQUIRED_MARKERS = [
    "## Peringatan tentang angka rute",
    "### Hasil verifikasi tangan",
    "## Permukaan klien",
    "## Matriks fitur",
]

# Spec yang tidak terikat pada layanan di gate. Rute layanan-layanan ini belum
# punya gerbang drift, jadi dicatat apa adanya sebagai kekurangan yang terukur,
# bukan diberi tanda aman.
EXTRA_SPECS = [
    ("developer-platform", "docs/developer/openapi.yaml"),
    ("ride (order-service)", "docs/ride-hailing/openapi.yaml"),
]


def run_gate() -> dict:
    """Jalankan gate dan kembalikan payload JSON-nya."""
    result = subprocess.run(
        ["node", str(GATE), "--json"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        check=False,
    )
    if not result.stdout.strip():
        sys.exit(f"gate tidak menghasilkan JSON (exit {result.returncode}): {result.stderr.strip()}")
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError as exc:  # pragma: no cover - diagnosa
        sys.exit(f"keluaran gate bukan JSON: {exc}")


def review_entries() -> list[dict]:
    """Entri antrean review, dibaca dengan parser yang sama seperti digest."""
    sys.path.insert(0, str(ROOT / "scripts"))
    from review_digest import parse_entry  # noqa: PLC0415 - impor tertunda

    entries = []
    for path in sorted(REVIEW_QUEUE.glob("*.md")):
        if path.stem.lower() == "readme":
            continue
        entries.append(parse_entry(path))
    return entries


def head_sha() -> str:
    try:
        return subprocess.run(
            ["git", "rev-parse", "--short", "HEAD"],
            cwd=ROOT,
            capture_output=True,
            text=True,
            check=True,
        ).stdout.strip()
    except (subprocess.CalledProcessError, FileNotFoundError):  # pragma: no cover
        return "UNKNOWN"


def marked_region(gate: dict, entries: list[dict]) -> str:
    """Bagian yang dibangkitkan. Isinya hanya fakta yang baru saja diukur."""
    lines: list[str] = []
    now = datetime.now(timezone.utc)
    total_review = len(entries)
    by_tag: dict[str, int] = {}
    for entry in entries:
        for tag in entry["tags"] or ["(tanpa tag)"]:
            by_tag[tag] = by_tag.get(tag, 0) + 1

    lines.append("<!-- BEGIN GENERATED: rute, kontrak, antrean review — jangan disunting tangan. -->")
    lines.append("")
    lines.append(f"**Tanggal pengukuran:** {now.strftime('%Y-%m-%d')} (UTC)")
    # Do not embed HEAD in the generated body: committing the generated matrix
    # changes HEAD and would make the next --check fail solely because of its
    # own commit. The commit SHA remains available from the invoking command and
    # is recorded in the evidence/closure documents.
    lines.append("**Branch:** `staging`")
    lines.append(
        "**Sumber angka:** `scripts/openapi_route_drift.mjs --json` (rute dan kontrak), "
        "glob spec di bawah, dan `docs/agent/review-queue/*.md`. Jalankan "
        "`python scripts/readiness-matrix.py` untuk membangun ulang bagian ini."
    )
    lines.append("")
    lines.append("## Rute dan kontrak per layanan (terukur)")
    lines.append("")
    lines.append(
        "| Service | Rute | Infra | Tanpa kontrak | Izin | Karantina | Kontrak yatim | Status | Spec |"
    )
    lines.append("|---|---|---|---|---|---|---|---|---|")
    for svc in gate["services"]:
        spec = svc.get("contract") or "—"
        spec_cell = f"`{spec}`" if svc.get("contractExists") else f"**BELUM** ({spec})"
        lines.append(
            "| {svc} | {routes} | {infra} | {und} | {allow} | {q} | {phantom} | {status} | {spec} |".format(
                svc=svc["service"],
                routes=svc.get("routes") if svc.get("routes") is not None else "—",
                infra=svc.get("infra") if svc.get("infra") is not None else "—",
                und=svc.get("undocumented", "—"),
                allow=svc.get("allowed", "—"),
                q=svc.get("quarantine", 0),
                phantom=svc.get("phantom", "—"),
                status=svc.get("status", "—"),
                spec=spec_cell,
            )
        )
    lines.append("")
    lines.append(
        "Layanan yang belum punya gerbang drift (tidak muncul di gate, jadi rutenya belum "
        "terukur) dan spec yang ada di luar gerbang:"
    )
    lines.append("")
    lines.append("| Spec | Keadaan |")
    lines.append("|---|---|")
    for name, rel in EXTRA_SPECS:
        exists = (ROOT / rel).exists()
        lines.append(f"| {name} | {'ADA' if exists else '**BELUM**'} (`{rel}`) |")
    lines.append("")
    lines.append("## Antrean review (terukur)")
    lines.append("")
    lines.append(f"Jumlah entri: **{total_review}**.")
    lines.append("")
    lines.append("| Tag | Entri |")
    lines.append("|---|---|")
    for tag in sorted(by_tag):
        lines.append(f"| `{tag}` | {by_tag[tag]} |")
    lines.append("")
    lines.append("Rincian per entri ada di `docs/agent/REVIEW-DIGEST.md` (dibangkitkan skrip yang sama).")
    lines.append("")
    lines.append("<!-- END GENERATED -->")
    lines.append("")
    return "\n".join(lines)


def preserved_region() -> str:
    if not PRESERVED.exists():
        sys.exit(f"{PRESERVED.relative_to(ROOT)} tidak ada — temuan tangan tidak bisa dipulihkan")
    text = PRESERVED.read_text(encoding="utf-8")
    missing = [m for m in REQUIRED_MARKERS if m not in text]
    if missing:
        sys.exit(
            "berkas preserved kehilangan penanda wajib: " + ", ".join(missing) + "\n"
            "Berhenti: menulis matriks sekarang akan menghapus temuan tangan."
        )
    return text


def render() -> str:
    gate = run_gate()
    entries = review_entries()
    header = [
        "# PRODUCTION READINESS MATRIX — LANCAR",
        "",
        "Status: **alat kerja, bukan sertifikat.** Kolom yang belum diperiksa ditulis `NOT_CHECKED`,",
        "bukan dikosongkan dan bukan diberi tanda aman.",
        "",
        "Berkas ini dibangkitkan oleh `scripts/readiness-matrix.py`. Bagian di antara penanda",
        "`BEGIN GENERATED` dan `END GENERATED` ditulis ulang setiap kali; bagian sesudahnya adalah",
        "temuan tangan dari `docs/readiness-matrix-preserved.md`.",
        "",
        "---",
        "",
    ]
    return "\n".join(header) + marked_region(gate, entries) + "\n" + preserved_region()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--check", action="store_true", help="exit 1 bila berkas akan berubah")
    parser.add_argument("--stdout", action="store_true", help="cetak, jangan tulis berkas")
    args = parser.parse_args()

    rendered = render()

    if args.stdout:
        sys.stdout.write(rendered)
        return 0

    current = MATRIX.read_text(encoding="utf-8") if MATRIX.exists() else None
    if args.check:
        if current == rendered:
            print(f"{MATRIX.relative_to(ROOT)}: tidak berubah")
            return 0
        print(
            f"{MATRIX.relative_to(ROOT)}: TIDAK sesuai sumber terukur. "
            "Jalankan `python scripts/readiness-matrix.py` lalu commit hasilnya.",
            file=sys.stderr,
        )
        return 1

    if current != rendered:
        MATRIX.write_text(rendered, encoding="utf-8")
        print(f"{MATRIX.relative_to(ROOT)}: ditulis ulang")
    else:
        print(f"{MATRIX.relative_to(ROOT)}: sudah sesuai, tidak diubah")
    return 0


if __name__ == "__main__":
    sys.exit(main())
