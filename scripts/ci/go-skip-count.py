#!/usr/bin/env python3
"""Hitung test yang di-SKIP dari keluaran `go test -json` satu layanan.

Kenapa berkas ini ada: gate coverage gagal bila profil hilang, tetapi test yang
di-skip tetap meninggalkan profil yang sah. Test ber-DB yang diam-diam skip
menurunkan coverage tanpa ada yang bisa membedakan "kode berubah" dari "test
berhenti berjalan". Yang kedua adalah gate yang mengukur ketiadaan.

Dipakai oleh .github/workflows/coverage-gate.yml, yang menulis satu entri per
layanan ke ci/skip-counts.json secara bertahap.

Usage:
    go-skip-count.py <input.json> <service-dir> <output.json> <is-first:0|1>
"""

import json
import sys


def count_skips(text):
    """Hitung test yang di-skip, bukan paket yang di-skip.

    `go test -json` mengeluarkan Action="skip" dua kali untuk dua hal berbeda:
    tingkat paket (tanpa field Test, biasanya "tidak ada berkas test") dan
    tingkat test (dengan field Test). Hanya yang kedua berarti test yang tidak
    dijalankan; mencampur keduanya membuat layanan dengan satu paket tanpa test
    tampak seperti pelanggaran kanari.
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


def main(argv):
    if len(argv) < 3:
        print(__doc__, file=sys.stderr)
        return 2

    input_path, service_dir, output_path = argv[0], argv[1], argv[2]
    is_first = (argv[3] if len(argv) > 3 else "0") == "1"

    with open(input_path, encoding="utf-8", errors="replace") as handle:
        result = count_skips(handle.read())

    # Tulis bertahap: buka kurung kurawal sekali, sisipkan objek per layanan,
    # dan biarkan langkah terakhir di workflow menutupnya. Ini menghindari
    # membaca-ubah-menulis berkas yang sama 15 kali.
    with open(output_path, "a", encoding="utf-8") as out:
        if not is_first:
            out.write(",\n")
        out.write('  ' + json.dumps(service_dir) + ": " + json.dumps(result))

    print(f"  {service_dir}: {result['skips']} test di-skip")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
