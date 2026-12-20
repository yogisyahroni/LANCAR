#!/usr/bin/env python3
"""Hitung test yang di-SKIP dari keluaran `go test -json`, lalu tulis satu berkas JSON.

Kenapa berkas ini ada: gate coverage gagal bila profil hilang, tetapi test yang
di-skip tetap meninggalkan profil yang sah. Test ber-DB yang diam-diam skip
menurunkan coverage tanpa ada yang bisa membedakan "kode berubah" dari "test
berhenti berjalan". Yang kedua adalah gate yang mengukur ketiadaan.

Kenapa menulis SATU objek utuh, bukan menambal berkas sedikit demi sedikit:
versi pertama skrip ini menambahkan entri satu per satu ke berkas yang sedang
dibuka, lalu menutupnya di langkah terakhir dengan mengecek
`teks.endswith('}')`. Setiap entri berakhir dengan `}` milik objek di dalamnya,
jadi pemeriksaan itu selalu bernilai benar, penutup luar tidak pernah ditulis,
dan runtutan workflow gagal dengan JSONDecodeError. Merakit JSON secara manual
seperti itu hanya menambah cara untuk salah. Sekarang semua hasil dikumpulkan
di memori dan diserialkan sekali oleh `json.dump`.

Usage:
    go-skip-count.py <output.json> <service>=<input.json> [<service>=<input.json> ...]
"""

import json
import sys


def count_skips(text):
    """Hitung test yang di-skip, bukan paket yang di-skip.

    `go test -json` mengeluarkan Action="skip" untuk dua hal berbeda: tingkat
    paket (tanpa field Test, biasanya "tidak ada berkas test") dan tingkat test
    (dengan field Test). Hanya yang kedua berarti test yang tidak dijalankan;
    mencampur keduanya membuat layanan dengan satu paket tanpa test tampak
    seperti pelanggaran kanari.
    """
    names = []
    for raw in text.splitlines():
        line = raw.strip()
        if not line.startswith("{"):
            continue  # pesan build error dan obrolan go lainnya
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue  # stream terpotong tidak boleh menjatuhkan penghitung
        if event.get("Action") != "skip":
            continue
        test = event.get("Test")
        if not test:
            continue
        pkg = event.get("Package")
        names.append(pkg + "." + test if pkg else test)
    names.sort()
    return {"skips": len(names), "names": names}


def parse_pair(arg):
    if "=" not in arg:
        raise SystemExit("argumen harus berbentuk <service>=<input.json>: " + arg)
    service, path = arg.split("=", 1)
    if not service or not path:
        raise SystemExit("pasangan kosong pada argumen: " + arg)
    return service, path


def main(argv):
    if len(argv) < 2:
        print(__doc__, file=sys.stderr)
        return 2

    output_path = argv[0]
    pairs = [parse_pair(a) for a in argv[1:]]

    result = {}
    for service, path in pairs:
        try:
            with open(path, encoding="utf-8", errors="replace") as handle:
                counts = count_skips(handle.read())
        except FileNotFoundError:
            # Berkas keluaran hilang berarti langkah ukur tidak berjalan untuk
            # layanan itu. Dicatat sebagai null, bukan nol: "tidak diukur" dan
            # "nol skip" adalah dua fakta berbeda.
            result[service] = {"skips": None, "names": [], "error": "input tidak ditemukan"}
            print("  " + service + ": TIDAK DIUKUR (berkas keluaran tidak ada)")
            continue
        result[service] = counts
        print("  " + service + ": " + str(counts["skips"]) + " test di-skip")

    with open(output_path, "w", encoding="utf-8") as out:
        json.dump(result, out, indent=2, sort_keys=True)
        out.write("\n")

    # Baca ulang dengan parser yang sama yang akan dipakai gate. Bila berkas ini
    # tidak bisa diparse, seluruh kanari tidak berarti apa-apa.
    with open(output_path, encoding="utf-8") as check:
        parsed = json.load(check)
    print("skip-counts.json valid: " + str(len(parsed)) + " layanan -> " + output_path)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
