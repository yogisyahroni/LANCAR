#!/usr/bin/env python3
"""Bangkitkan docs/agent/REVIEW-DIGEST.md dari docs/agent/review-queue/*.md.

WP-00 meminta pemilik dapat meninjau seluruh antrean review dalam satu sesi.
Antrean itu tumbuh dengan DUA format yang berbeda karena ditulis pada masa yang
berbeda, dan keduanya harus terbaca:

  format 1 (2026-12-26 dan 2026-12-27):
      # REVIEW — judul
      **Tag:** `[REVIEW:authz]`
      **Tanggal:** 2026-12-26
      ## Apa yang berubah

  format 2 (penanda tugas LB-*):
      # Review queue — LB-012
      - task: LB-012 split ...
      - tags: [REVIEW:authz]
      - reason: ...
      - evidence: docs/task-evidence/LB-012.md

Parser di sini dipakai bersama oleh `scripts/readiness-matrix.py`, supaya angka
jumlah entri di matriks dan di digest tidak pernah berbeda.

Pemakaian:
    python scripts/review-digest.py            # tulis docs/agent/REVIEW-DIGEST.md
    python scripts/review-digest.py --check    # exit 1 bila berkas akan berubah
"""

from __future__ import annotations

import argparse
import re
import sys
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
QUEUE = ROOT / "docs" / "agent" / "review-queue"
DIGEST = ROOT / "docs" / "agent" / "REVIEW-DIGEST.md"

TAG_RE = re.compile(r"\[REVIEW:([a-z]+)\]")
BOLD_TAG_RE = re.compile(r"^\*\*Tag:\*\*\s*(.*)$", re.MULTILINE)
BULLET_FIELD_RE = re.compile(r"^-\s*([a-z_]+):\s*(.*)$")


def _continuation(lines: list[str], index: int) -> str:
    """Baris lanjutan setelah field bernilai: menjorok, dan bukan field baru."""
    extra: list[str] = []
    for line in lines[index + 1:]:
        if not line.strip():
            break
        if BULLET_FIELD_RE.match(line) or line.startswith("#"):
            break
        if not line.startswith((" ", "\t")):
            break
        extra.append(line.strip())
    return " ".join(extra).strip()


def parse_entry(path: Path) -> dict:
    """Satu entri antrean review, apa pun formatnya."""
    text = path.read_text(encoding="utf-8")
    lines = text.split("\n")

    title = ""
    for line in lines:
        if line.startswith("# "):
            title = line[2:].strip()
            break

    tags = sorted({m.group(1) for m in TAG_RE.finditer(text)})

    fields: dict[str, str] = {}
    for i, line in enumerate(lines):
        match = BULLET_FIELD_RE.match(line)
        if match:
            value = match.group(2).strip()
            more = _continuation(lines, i)
            fields[match.group(1)] = (value + (" " + more if more else "")).strip()

    # Format 1: tag di baris bold, tanggal bold, judul perubahan di heading.
    if not tags:
        bold = BOLD_TAG_RE.search(text)
        if bold:
            tags = sorted({m.group(1) for m in TAG_RE.finditer(bold.group(1))})
    date_match = re.search(r"^\*\*Tanggal:\*\*\s*(\S+)", text, re.MULTILINE)
    date = date_match.group(1) if date_match else ""
    if not date:
        # Format 2 tidak menulis tanggal berkas; pakai nama berkas bila ada pola tanggal.
        m = re.match(r"(\d{4}-\d{2}-\d{2})", path.stem)
        date = m.group(1) if m else ""

    summary = fields.get("reason") or fields.get("task") or ""
    if not summary:
        # Format 1: ringkas dari heading "## Apa yang berubah" berikut tabelnya.
        m = re.search(r"^##\s*Apa yang berubah\s*$(.*?)(?=^##\s)", text, re.MULTILINE | re.DOTALL)
        if m:
            rows = [
                line.strip()
                for line in m.group(1).split("\n")
                if line.strip().startswith("|") and "---" not in line
            ]
            summary = "; ".join(rows[1:4]) if len(rows) > 1 else ""

    evidence = fields.get("evidence", "")
    if not evidence:
        m = re.search(r"docs/task-evidence/[A-Za-z0-9._-]+\.md", text)
        evidence = m.group(0) if m else ""

    task = fields.get("task", path.stem)

    return {
        "id": path.stem,
        "path": path,
        "title": title,
        "task": task,
        "tags": tags,
        "date": date,
        "summary": summary,
        "evidence": evidence,
    }


def collect() -> list[dict]:
    entries = []
    for path in sorted(QUEUE.glob("*.md")):
        if path.stem.lower() == "readme":
            continue
        entries.append(parse_entry(path))
    return entries


def _cell(text: str, limit: int = 220) -> str:
    flat = " ".join(text.split()).replace("|", "\\|")
    if len(flat) > limit:
        flat = flat[: limit - 1].rstrip() + "…"
    return flat


def render(entries: list[dict]) -> str:
    now = datetime.now(timezone.utc).strftime("%Y-%m-%d")
    priority = {"money": 0, "authz": 1, "pii": 2, "migration": 3}

    def rank(entry: dict) -> tuple:
        tags = entry["tags"] or ["zzz"]
        return (min(priority.get(t, 9) for t in tags), entry["id"])

    ordered = sorted(entries, key=rank)

    lines = [
        "# REVIEW DIGEST — antrean review LANCAR",
        "",
        f"Dibangkitkan `scripts/review-digest.py` pada {now} (UTC). **Jangan disunting tangan.**",
        "",
        "Antrean ini berisi perubahan yang sudah boleh berada di `staging` tetapi **belum boleh ke",
        "produksi** sampai pemilik membersihkannya (`AGENTS.md` §14.10). Agent tidak berwenang",
        "mencabutnya. Urutan tabel: uang lebih dulu, lalu authz, PII, migrasi.",
        "",
        f"Jumlah entri: **{len(entries)}**.",
        "",
        "| # | Entri | Prioritas | Tanggal | Ringkasan | Bukti |",
        "|---|---|---|---|---|---|",
    ]

    for index, entry in enumerate(ordered, start=1):
        tags = ", ".join(f"`[REVIEW:{t}]`" for t in entry["tags"]) or "—"
        evidence = f"`{entry['evidence']}`" if entry["evidence"] else "—"
        lines.append(
            f"| {index} | `{entry['id']}` | {tags} | {entry['date'] or '—'} | "
            f"{_cell(entry['summary'])} | {evidence} |"
        )

    counts: dict[str, int] = {}
    for entry in entries:
        for tag in entry["tags"] or ["(tanpa tag)"]:
            counts[tag] = counts.get(tag, 0) + 1

    lines += [
        "",
        "## Rekap per tag",
        "",
        "| Tag | Entri |",
        "|---|---|",
    ]
    for tag in sorted(counts):
        lines.append(f"| `{tag}` | {counts[tag]} |")

    missing = [e["id"] for e in entries if not e["summary"]]
    lines += [
        "",
        "## Yang diminta dari pemilik",
        "",
        "1. Tinjau entri bertag `money` lebih dulu: itu jalur uang, dan kesalahan di sana",
        "   tidak terlihat dari test yang lulus.",
        "2. Entri tanpa ringkasan harus dilengkapi penulisnya sebelum ditinjau:",
        "   " + (", ".join(f"`{m}`" for m in missing) if missing else "tidak ada."),
        "3. Setelah ditinjau, tanda tangani `docs/agent/verification/<TASK-ID>.md` lewat VERIFIER,",
        "   lalu entri itu boleh dicabut dari antrean.",
        "",
    ]
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--check", action="store_true", help="exit 1 bila berkas akan berubah")
    parser.add_argument("--stdout", action="store_true", help="cetak, jangan tulis berkas")
    args = parser.parse_args()

    rendered = render(collect())

    if args.stdout:
        sys.stdout.write(rendered)
        return 0

    current = DIGEST.read_text(encoding="utf-8") if DIGEST.exists() else None
    if args.check:
        if current == rendered:
            print(f"{DIGEST.relative_to(ROOT)}: tidak berubah")
            return 0
        print(
            f"{DIGEST.relative_to(ROOT)}: TIDAK sesuai antrean. "
            "Jalankan `python scripts/review-digest.py` lalu commit hasilnya.",
            file=sys.stderr,
        )
        return 1

    if current != rendered:
        DIGEST.write_text(rendered, encoding="utf-8")
        print(f"{DIGEST.relative_to(ROOT)}: ditulis ulang")
    else:
        print(f"{DIGEST.relative_to(ROOT)}: sudah sesuai, tidak diubah")
    return 0


if __name__ == "__main__":
    sys.exit(main())
