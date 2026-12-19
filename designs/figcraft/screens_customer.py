"""Customer Tambal Ban frames, mirrored from android-app-customer
TambalBanHomeScreen.kt + TambalBanSearchScreen.kt (TEMBUS light theme)."""

from fc import *


def safety_banner(y):
    ch = [
        rect(16, y, 358, 88, fill=ACCENT_SOFT, r=18, stroke="#FFD3B0", name="Card / Safety Banner"),
        vector(30, y + 15, 22, 22, ICON_WARN, fill=ORANGE, name="Icon / Warning"),
    ]
    title = "BANTUAN CEPAT SIAGA 24 JAM"
    ch.append(text(60, y + 13, title, size=11, weight=900, color=ACCENT_DARK, ls=0.2, name="Banner Title"))
    body = (
        "Utamakan keselamatan. Menjauh ke area aman dan nyalakan lampu hazard "
        "jika kendaraan berhenti di bahu jalan."
    )
    ch.append(text(60, y + 32, body, size=12, color=ACCENT_DARK, w=298, lh=17, name="Banner Body"))
    return ch, y + 88


def location_card(y):
    ch = [
        rect(16, y, 358, 244, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Lokasi Penjemputan"),
        text(30, y + 14, "Lokasi Penjemputan", size=14, weight=700, color=INK, name="Title"),
        text(30, y + 32, "Lokasi kendaraan saat ini", size=11, color=MUTED),
        vector(340, y + 16, 22, 22, ICON_MY_LOCATION, fill=PRIMARY, name="Icon / My Location"),
    ]
    # Map placeholder
    ch += [
        rect(30, y + 56, 330, 112, fill=SURFVARIANT, r=14, stroke=OUTLINE, name="Map Placeholder"),
        vector(182, y + 78, 26, 26, ICON_PIN, fill=ORANGE, name="Pin"),
        text(30, y + 110, "GPS akurat siap digunakan", size=12, weight=600, color=INK, w=330, align="center"),
        text(30, y + 128, "Lokasi akan dikirim ke server saat order dibuat", size=12, color=MUTED, w=330, align="center"),
    ]
    # GPS status strip
    ch += [
        rect(30, y + 176, 330, 56, fill=PRIMARY_SOFT, r=12, name="GPS Status"),
        vector(40, y + 192, 20, 20, ICON_PIN, fill=PRIMARY),
        text(66, y + 184, "GPS aktif", size=13, weight=600, color=INK),
        text(66, y + 203, "-6.175392, 106.827153", size=11, color=MUTED),
    ]
    b = badge(0, 0, "Akurat", "#D6EFE0", SUCCESS, size=11, h=24)
    bx = 360 - 14 - b["w"]
    ch += [
        rect(bx, y + 192, b["w"], 24, fill="#D6EFE0", r=12),
        text(bx, y + 198, "Akurat", size=11, weight=700, color=SUCCESS, w=b["w"], align="center"),
    ]
    return ch, y + 244


def mode_chips(y):
    ch = [
        # active mode is a state indicator, not a button (UX-SVC-1)
        rect(16, y, 175, 44, fill=PRIMARY, r=14, name="Mode / Tambal Ban (aktif)"),
        text(16, y + 12, "Tambal Ban", size=12, weight=700, color="#FFFFFF", w=175, align="center"),
        rect(199, y, 175, 44, fill=SURFACE, r=14, stroke=OUTLINE, name="Mode / Derek Towing"),
        text(199, y + 12, "Derek Towing", size=12, weight=700, color=INK, w=175, align="center"),
    ]
    return ch, y + 44


def section_head(y, title, action):
    return [
        text(16, y, title, size=17, weight=900, color=INK, name="Section / " + title),
        text(150, y + 5, action, size=11, weight=700, color=ORANGE, w=224, align="right", name="Section Action"),
    ], y + 26


def vehicle_card(x, y, title, sub, selected):
    fill = PRIMARY_SOFT if selected else SURFACE
    stroke = PRIMARY if selected else OUTLINE
    sw = 2 if selected else 1
    icon_bg = PRIMARY if selected else PRIMARY_SOFT
    ch = [
        rect(x, y, 174, 132, fill=fill, r=15, stroke=stroke, sw=sw, name="Vehicle / " + title),
        rect(x + 66, y + 12, 42, 42, fill=icon_bg, r=12, name="Icon Box"),
        # two wheels stand in for the TwoWheeler / DirectionsCar glyph
        ellipse(x + 79, y + 24, 14, 14, stroke="#FFFFFF" if selected else PRIMARY, sw=2),
        ellipse(x + 96, y + 24, 14, 14, stroke="#FFFFFF" if selected else PRIMARY, sw=2),
        text(x, y + 62, title, size=13, weight=700, color=INK, w=174, align="center"),
        text(x, y + 80, sub, size=12, color=MUTED, w=174, align="center"),
        text(x, y + 100, "Tersedia", size=12, weight=600, color=PRIMARY, w=174, align="center"),
    ]
    return ch


def problem_row(x, y, w, label, selected):
    fill = PRIMARY_SOFT if selected else SURFVARIANT
    stroke = PRIMARY if selected else None
    ch = [
        rect(x, y, w, 54, fill=fill, r=12, stroke=stroke, sw=1, name="Problem / " + label),
        vector(x + 14, y + 16, 22, 22, ICON_BUILD, fill=PRIMARY if selected else ORANGE),
        text(x + 46, y + 17, label, size=13, weight=600, color=INK, w=w - 90),
    ]
    ch += checkbox(x + w - 32, y + 17, checked=selected)
    return ch


def courier_rate_card(x, y, w, name, service_label, price, eta, capability, distance, rating, status="Siap melayani", badge_bg=PRIMARY_SOFT, badge_fg=PRIMARY_DARK):
    h = 244
    ch = [rect(x, y, w, h, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Teknisi " + name)]
    ch.append(text(x + 16, y + 16, name, size=15, weight=700, color=INK))
    ch.append(text(x + 16, y + 36, service_label, size=12, color=MUTED))
    bw = int(len(status) * 11 * 0.6 + 20)
    ch += [
        rect(x + w - 16 - bw, y + 16, bw, 24, fill=badge_bg, r=12),
        text(x + w - 16 - bw, y + 22, status, size=11, weight=700, color=badge_fg, w=bw, align="center"),
    ]
    ch.append(text(x + 16, y + 62, price, size=16, weight=700, color=PRIMARY))
    ch.append(text(x + 16 + int(len(price) * 16 * 0.62) + 12, y + 66, eta, size=12, weight=600, color=INK))
    ch.append(text(x + 16, y + 92, capability, size=12, color=MUTED, w=w - 32))
    ch.append(text(x + 16, y + 112, distance, size=12, color=MUTED))
    ch.append(text(x + 16, y + 132, rating, size=12, color=MUTED))
    ch += button(x + 16, y + 164, w - 32, 44, "Pilih", bg=PRIMARY, fg="#FFFFFF", size=14, r=12)
    ch.append(text(x + 16, y + 216, "Tarif per lubang, dibayar di tempat", size=11, color=TERT))
    return ch, y + h


def frame_c1():
    """Layanan Darurat — Tambal Ban: form atas (sampai bukti foto)."""
    ch = top_bar("Layanan Darurat")
    y = 68
    part, y = safety_banner(y)
    ch += part
    y += 12
    part, y = location_card(y)
    ch += part
    y += 12
    part, y = mode_chips(y)
    ch += part
    y += 12
    part, y = section_head(y, "Pilih Jenis Kendaraan", "WAJIB SESUAI DIMENSI")
    ch += part
    ch += vehicle_card(16, y, "Sepeda Motor", "Matic, Bebek, Sport", True)
    ch += vehicle_card(200, y, "Mobil Pribadi", "Sedan, SUV, MPV", False)
    y += 132 + 14

    # hole count
    ch.append(text(16, y, "Jumlah lubang yang perlu ditambal", size=14, weight=700, color=INK))
    y += 22
    ch += [
        rect(16, y, 358, 56, fill=SURFACE, r=14, stroke=PRIMARY, sw=2, name="Input / Jumlah lubang"),
        text(30, y + 9, "Jumlah lubang", size=11, weight=500, color=PRIMARY),
        text(30, y + 25, "1", size=16, weight=500, color=INK),
    ]
    y += 56 + 4
    ch.append(text(16, y, "Maksimal 3 lubang sesuai konfigurasi server.", size=12, color=MUTED))
    y += 20
    ch += [
        rect(16, y, 358, 44, fill=PRIMARY_SOFT, r=12, name="Note / Server"),
        text(30, y + 12, "Harga per lubang dihitung otomatis oleh sistem.", size=12, color=INK, w=330),
    ]
    y += 44 + 14

    part, y = section_head(y, "Detail Masalah (Bisa pilih > 1)", "WAJIB DIPILIH")
    ch += part
    options = [
        ("Ban Bocor Kena Paku / Benda Tajam", True),
        ("Ban Kempis / Kurang Angin", True),
        ("Pentil Rusak / Bocor Halus", False),
        ("Ban Robek / Pasang Ban Cadangan", False),
    ]
    for label, sel in options:
        ch += problem_row(16, y, 358, label, sel)
        y += 54 + 8
    y += 6

    # photo evidence picker
    ch.append(text(16, y, "Foto kondisi kendaraan", size=14, weight=700, color=INK))
    y += 24
    ch += [
        rect(16, y, 110, 82, fill=SURFACE, r=12, stroke=OUTLINE_STRONG, sw=1.5, name="Photo / Empty Slot"),
        vector(58, y + 26, 26, 26, ICON_CAMERA, fill=OUTLINE_STRONG),
        text(16, y + 56, "Tambah foto", size=12, color=MUTED, w=110, align="center"),
        rect(140, y, 234, 82, fill=SURFACE, r=12, stroke=OUTLINE, name="Notes Field"),
        text(154, y + 12, "Catatan untuk teknisi", size=12, color=MUTED),
        text(154, y + 34, "Ban belakang bocor, motor di bahu jalan.", size=12, color=INK, w=206),
    ]
    y += 82
    return frame("C1 · Layanan Darurat — Tambal Ban (form)", 0, 0, 390, y + 16, ch)


def frame_c2():
    """Layanan Darurat — Tambal Ban: quote, teknisi terdekat, CTA (posisi scroll bawah)."""
    ch = []
    y = 16
    # Tarif transparan
    price_card = [
        rect(16, y, 358, 126, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Tarif Transparan"),
        text(30, y + 14, "Tarif transparan", size=14, weight=700, color=INK),
    ]
    bw = 104
    price_card += [
        rect(360 - 14 - bw, y + 12, bw, 24, fill=PRIMARY_SOFT, r=12),
        text(360 - 14 - bw, y + 18, "Quote Tembus", size=11, weight=700, color=PRIMARY_DARK, w=bw, align="center"),
        text(30, y + 44, "Rp 25.000 – Rp 45.000", size=22, weight=900, color=PRIMARY),
        text(
            30, y + 80,
            "Quote final dihitung ulang berdasarkan layanan, lokasi, jarak, dan petugas yang dipilih.",
            size=11, color=MUTED, w=330, lh=15,
        ),
    ]
    ch += price_card
    y += 126 + 16

    part, y = section_head(y, "Teknisi Terdekat", "DATA LIVE")
    ch += part
    part, y = courier_rate_card(
        16, y, 358, "Budi Santoso", "tambal_ban_motor", "Rp 25.000 / lubang", "ETA 12 menit",
        "Kapabilitas: Honda Vario 125", "Jarak 1.2 km", "Rating 4.9 • 214 ulasan",
    )
    ch += part
    y += 12
    part, y = courier_rate_card(
        16, y, 358, "Agus Tirta", "tambal_ban_motor", "Rp 30.000 / lubang", "ETA 18 menit",
        "Kapabilitas: Yamaha NMAX 155", "Jarak 2.5 km", "Rating 4.8 • 150 ulasan",
        status="Bersyarat", badge_bg=ACCENT_SOFT, badge_fg=ACCENT_DARK,
    )
    ch += part
    y += 8
    ch += checkbox(16, y + 2, checked=True)
    ch.append(text(44, y, "Saya memastikan informasi kendaraan dan lokasi sudah sesuai.", size=12, color=MUTED, w=320, lh=16))

    # pinned bottom action bar
    ch += bottom_bar(700, 144, [])
    ch += button(16, 716, 358, 52, "Panggil Teknisi Sekarang • Estimasi 12 menit", bg=ORANGE, fg=ON_ORANGE, size=13, r=14)
    ch.append(text(16, 780, "Quote final dihitung dari lokasi, jenis kendaraan, dan petugas yang tersedia.", size=12, color=MUTED, w=358, align="center", lh=16))
    return frame("C2 · Layanan Darurat — quote, teknisi, CTA", 470, 0, 390, 844, ch)


def identity_card(y):
    ch = [
        rect(16, y, 358, 98, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Tambal Ban"),
        vector(32, y + 22, 28, 28, ICON_BUILD, fill=PRIMARY),
        text(72, y + 18, "Tambal Ban", size=17, weight=700, color=INK),
        text(
            72, y + 40,
            "Lokasi masalah, kapabilitas teknisi, dan ETA untuk jalur bantuan terpendek.",
            size=12, color=MUTED, w=214, lh=16,
        ),
    ]
    bw = 78
    ch += [
        rect(360 - 14 - bw, y + 16, bw, 26, fill=ACCENT_SOFT, r=13),
        text(360 - 14 - bw, y + 22, "Darurat", size=11, weight=700, color=ACCENT_DARK, w=bw, align="center"),
    ]
    return ch, y + 98


def search_field(y, query=None):
    ch = [
        rect(16, y, 358, 56, fill=SURFACE, r=14, stroke=PRIMARY if query else OUTLINE, sw=2 if query else 1, name="Input / Cari teknisi"),
        vector(30, y + 18, 20, 20, ICON_SEARCH, fill=PRIMARY if query else MUTED),
    ]
    if query:
        ch.append(text(58, y + 17, query, size=14, color=INK))
        ch += [
            ellipse(334, y + 18, 20, 20, fill=SURFVARIANT),
            text(334, y + 19, "×", size=15, weight=700, color=MUTED, w=20, align="center"),
        ]
    else:
        ch.append(text(58, y + 18, "Cari nama teknisi...", size=14, color=MUTED))
    return ch, y + 56


def frame_c3():
    """Cari Teknisi — hasil pencarian."""
    ch = top_bar("Cari Teknisi")
    y = 68
    part, y = identity_card(y)
    ch += part
    y += 12
    part, y = search_field(y, query="budi")
    ch += part
    y += 16
    part, y = courier_rate_card(
        16, y, 358, "Budi Santoso", "tambal_ban_motor", "Rp 25.000 / lubang", "ETA 12 menit",
        "Kapabilitas: Honda Vario 125", "Jarak 1.2 km", "Rating 4.9 • 214 ulasan",
    )
    ch += part
    y += 12
    part, y = courier_rate_card(
        16, y, 358, "Budi Hartono", "tambal_ban_mobil", "Rp 45.000 / lubang", "ETA 24 menit",
        "Kapabilitas: Toyota Avanza", "Jarak 3.4 km", "Rating 4.7 • 98 ulasan",
    )
    ch += part
    return frame("C3 · Cari Teknisi — hasil", 940, 0, 390, 844, ch)


def empty_state(y, title, message):
    ch = [
        ellipse(163, y, 64, 64, fill=SURFVARIANT, name="Empty Icon Circle"),
        vector(183, y + 20, 24, 24, ICON_SEARCH, fill=OUTLINE_STRONG),
        text(55, y + 84, title, size=16, weight=700, color=INK, w=280, align="center"),
        text(55, y + 110, message, size=13, color=MUTED, w=280, align="center", lh=18),
    ]
    return ch, y + 160


def frame_c4():
    """Cari Teknisi — state kosong (belum ada kata kunci)."""
    ch = top_bar("Cari Teknisi")
    y = 68
    part, y = identity_card(y)
    ch += part
    y += 12
    part, y = search_field(y)
    ch += part
    part, y = empty_state(y + 90, "Cari teknisi", "Ketik nama teknisi untuk mencari bantuan di sekitar lokasi Anda.")
    ch += part
    return frame("C4 · Cari Teknisi — state kosong", 1410, 0, 390, 620, ch)


def frames():
    return [frame_c1(), frame_c2(), frame_c3(), frame_c4()]
