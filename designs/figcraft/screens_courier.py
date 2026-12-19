"""Mitra kurir Tambal Ban frames, mirrored from android-app
TambalBanFlowScreen.kt (TambalBanFlow.kt stages), TambalBanProgressSteps and
TambalBanExecutionScreen.kt."""

from fc import *

HDR = "#F5F7F4"


def hero_card(y):
    ch = [
        rect(16, y, 358, 190, fill=PRIMARY_DARK, r=22, name="Hero / Tambal Ban Siaga"),
        vector(34, y + 18, 20, 20, ICON_BUILD, fill="#8DF0A7"),
        text(62, y + 19, "TAMBAL BAN SIAGA", size=11, weight=900, color="#FFFFFF", ls=0.6),
    ]
    pw = 56
    ch += [
        rect(360 - 18 - pw, y + 16, pw, 26, fill="#2E5A45", r=13),
        text(360 - 18 - pw, y + 22, "LIVE", size=11, weight=900, color="#FFFFFF", w=pw, align="center", ls=0.5),
        text(34, y + 50, "Eksekusi tambal ban", size=22, weight=900, color="#FFFFFF"),
        text(34, y + 84, "Rina Kartika • TMBS240117", size=12, color="#C3D3C9"),
        # address surface
        rect(34, y + 112, 322, 62, fill="#0A4A2C", r=14, stroke="#1C5A3C", name="Lokasi Layanan"),
        vector(46, y + 130, 20, 20, ICON_PIN, fill="#8DF0A7"),
        text(74, y + 122, "LOKASI LAYANAN", size=10, weight=700, color="#9FB6A8", ls=0.5),
        text(74, y + 138, "Jl. Pintu Air 3 No.91 G, Jakarta Pusat", size=12, weight=600, color="#FFFFFF", w=240),
    ]
    return ch, y + 190


def progress_bar(y, steps, current):
    ch = []
    n = len(steps)
    centers = [35 + i * (320 / (n - 1)) for i in range(n)]
    for i, cx in enumerate(centers):
        active = i <= current
        is_current = i == current
        size = 28 if is_current else 20
        cy = y + 14 - size / 2
        if i < n - 1:
            nxt = centers[i + 1]
            line_active = i < current
            ch.append(rect(cx + 12, y + 12.5, nxt - cx - 24, 3, fill=PRIMARY if line_active else SURFVARIANT, r=1.5))
        ch.append(ellipse(cx - size / 2, cy, size, size, fill=PRIMARY if active else SURFVARIANT))
        if is_current:
            ch.append(text(cx - size / 2, y + 6, str(i + 1), size=12, weight=700, color="#FFFFFF", w=size, align="center"))
        label = steps[i]
        ch.append(text(cx - 34, y + 26, label, size=10, weight=700 if active else 400,
                       color=PRIMARY if active else MUTED, w=68, align="center", lh=13))
    return ch, y + 60


def customer_info_card(y):
    ch = [
        rect(16, y, 358, 158, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Informasi Pelanggan"),
        text(32, y + 16, "Informasi Pelanggan", size=13, weight=700, color=PRIMARY),
        text(32, y + 40, "Rina Kartika", size=16, weight=700, color=INK),
        ellipse(322, y + 34, 36, 36, fill=PRIMARY_SOFT),
        vector(331, y + 43, 18, 18, ICON_CHAT, fill=PRIMARY),
        rect(32, y + 72, 326, 1, fill=SURFVARIANT),
        rect(32, y + 86, 104, 22, fill=PRIMARY_SOFT, r=11),
        text(32, y + 90, "Lokasi layanan", size=11, weight=700, color=PRIMARY, w=104, align="center"),
        text(
            32, y + 116,
            "Jl. Pintu Air 3 No.91 G, RT.04/RW.02, Jakarta Pusat",
            size=14, color=MUTED, w=326, lh=20,
        ),
    ]
    return ch, y + 158


def bottom_cta(y, label, h=96, secondary=None):
    ch = [rect(0, y, 390, h, fill=SURFACE, name="Bottom Bar")] + [
        rect(0, y, 390, 1, fill=OUTLINE, name="Bottom Bar Divider")
    ]
    if secondary:
        ch += outline_button(16, y + 16, 168, 52, secondary, color=PRIMARY, size=13, r=14)
        ch += button(196, y + 16, 178, 52, label, bg=ORANGE, fg=ON_ORANGE, size=13, r=14)
    else:
        ch += button(16, y + 16, 358, 52, label, bg=ORANGE, fg=ON_ORANGE, size=14, r=14)
    return ch


def frame_k1():
    """Tambal Ban — Menuju Lokasi (stage NAVIGATING_TO_LOCATION)."""
    ch = top_bar("Tambal Ban")
    y = 68
    part, y = hero_card(y)
    ch += part
    y += 16
    ch.append(text(16, y, "Resi: TMBS240117", size=14, weight=500, color=MUTED, w=358, align="center"))
    y += 26
    part, y = progress_bar(y, ["Menuju\nLokasi", "Verifikasi\nWajah", "Inspeksi\nBan", "Pengerjaan", "Selesai"], 0)
    ch += part
    y += 12
    ch.append(text(16, y, "Menuju Lokasi", size=20, weight=700, color=INK, w=358, align="center"))
    y += 28
    ch.append(text(
        30, y,
        "Navigasi ke lokasi customer. Aktifkan GPS agar jarak tiba terhitung akurat.",
        size=14, color=MUTED, w=330, align="center", lh=20,
    ))
    y += 52
    part, y = customer_info_card(y)
    ch += part
    ch += bottom_cta(748, "Navigasi ke Lokasi", secondary="Hubungi")
    return frame("K1 · Tambal Ban — Menuju Lokasi", 0, 0, 390, 844, ch)


def damage_option(y, label, selected):
    ch = [
        rect(28, y, 326, 44, fill="#D9F2F7" if selected else "#F5F7F5", r=14, name="Damage / " + label),
    ]
    if selected:
        ch.append(vector(40, y + 13, 18, 18, ICON_CHECK_CIRCLE, fill="#00AED6"))
        ch.append(text(64, y + 13, label, size=13, weight=700, color="#008EB0"))
    else:
        ch.append(text(44, y + 13, label, size=13, color=INK))
    return ch, y + 44 + 8


def material_row(y, label, checked):
    ch = checkbox(30, y, checked=checked, size=20)
    ch.append(text(60, y + 1, label, size=13, color=INK))
    return ch, y + 20 + 10


def frame_k2():
    """Tambal Ban — Inspeksi Ban (stage INSPECT_TIRE): kerusakan, material, kendaraan, foto."""
    ch = top_bar("Tambal Ban")
    y = 56
    part, y = progress_bar(y, ["Menuju\nLokasi", "Verifikasi\nWajah", "Inspeksi\nBan", "Pengerjaan", "Selesai"], 2)
    ch += part
    y += 8
    ch.append(text(16, y, "Inspeksi Ban", size=20, weight=700, color=INK, w=358, align="center"))
    y += 28
    ch.append(text(
        30, y, "Verifikasi kendaraan, pilih jenis kerusakan, lalu ambil foto kondisi awal ban.",
        size=14, color=MUTED, w=330, align="center", lh=20,
    ))
    y += 46

    # damage + material card
    dmg = [rect(16, y, 358, 388, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Jenis Kerusakan Ban")]
    dmg.append(text(30, y + 16, "Jenis kerusakan ban", size=14, weight=700, color=INK))
    dy = y + 44
    for label, sel in [
        ("Ban Bocor", True), ("Ban Pecah", False), ("Ban Aus / Gundul", False), ("Pentil Rusak", False)
    ]:
        part, dy = damage_option(dy, label, sel)
        dmg += part
    dy += 2
    dmg.append(rect(30, dy, 330, 1, fill=SURFVARIANT))
    dy += 14
    dmg.append(text(30, dy, "Material yang digunakan", size=14, weight=700, color=INK))
    dy += 20
    dmg.append(text(
        30, dy, "Pilih material yang benar-benar dipakai; daftar ini masuk ke laporan layanan.",
        size=12, color=MUTED, w=330, lh=16,
    ))
    dy += 32
    for label, sel in [
        ("Patch kit", True), ("Pentil / valve core", False), ("Karet tambal", True), ("Cairan sealant", False)
    ]:
        part, dy = material_row(dy, label, sel)
        dmg += part
    ch += dmg
    y += 388 + 14

    # vehicle verification card
    veh = [
        rect(16, y, 358, 206, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Verifikasi Kendaraan"),
        text(30, y + 16, "Verifikasi kendaraan", size=14, weight=700, color=INK),
        text(30, y + 36, "Data customer", size=11, weight=600, color=PRIMARY),
        text(30, y + 52, "Honda Vario 125 • B 4821 KJT", size=13, weight=700, color=INK),
        rect(30, y + 78, 330, 1, fill=SURFVARIANT),
        text(30, y + 90, "Hasil pengamatan mitra", size=11, weight=600, color=PRIMARY),
    ]
    fy = y + 112
    for label, value in [("Jenis", "Motor matic"), ("Merek / model", "Honda Vario 125"), ("Nomor polisi", "B 4821 KJT")]:
        veh += [
            rect(30, fy, 330, 26, fill="#F7F8F7", r=8, stroke=OUTLINE, sw=1),
            text(40, fy + 5, label, size=11, color=MUTED),
            text(150, fy + 5, value, size=12, weight=600, color=INK),
        ]
        fy += 30
    ch += veh
    y += 206 + 14

    # inspection photo card
    ch += [
        rect(16, y, 358, 118, fill=SURFACE, r=16, stroke=OUTLINE, name="Card / Foto Kondisi Awal Ban"),
        text(30, y + 16, "Foto kondisi awal ban", size=13, weight=700, color=INK),
        text(30, y + 36, "Ambil foto ban sebelum pekerjaan dimulai sebagai bukti inspeksi.", size=11, color=MUTED, w=330, lh=15),
        rect(30, y + 62, 110, 42, fill=PRIMARY_SOFT, r=12, stroke=PRIMARY, sw=1),
        vector(42, y + 72, 20, 20, ICON_CAMERA, fill=PRIMARY),
        text(68, y + 75, "Ambil foto", size=12, weight=700, color=PRIMARY),
    ]
    y += 118 + 12
    ch += bottom_cta(y, "Lanjut Verifikasi", h=88, secondary="Kendala")
    h = y + 88
    return frame("K2 · Tambal Ban — Inspeksi Ban", 470, 0, 390, h, ch)


def execution_card(x, y, w, h, fill=SURFACE, stroke=None):
    return rect(x, y, w, h, fill=fill, r=16, stroke=stroke, name="Card / Eksekusi")


def frame_k3():
    """Tambal Ban — Eksekusi: protokol keselamatan, SOP, tarif terkunci."""
    ch = []
    y = 20
    # customer strip
    ch += [
        text(16, y, "Rina Kartika", size=16, weight=700, color=EXEC_INK),
        vector(16 + 108, y + 1, 16, 16, ICON_CHECK_CIRCLE, fill=EXEC_FOREST),
        text(16, y + 22, "Honda Vario 125 • B 4821 KJT", size=12, color=EXEC_MUTED),
        ellipse(338, y + 2, 36, 36, fill="#FFF0E5"),
        vector(347, y + 11, 18, 18, ICON_CHAT, fill=EXEC_ORANGE),
    ]
    y += 52
    # address pill
    ch += [
        rect(16, y, 358, 68, fill="#F4F6F4", r=28, name="Address Pill"),
        vector(30, y + 24, 18, 18, ICON_PIN, fill=EXEC_ORANGE),
        text(56, y + 14, "Jl. Pintu Air 3 No.91 G, Jakarta Pusat", size=13, weight=600, color=EXEC_INK, w=300),
        text(56, y + 34, "Pastikan customer berada di titik aman sebelum pengerjaan.", size=11, color=EXEC_MUTED, w=300),
    ]
    y += 68 + 14

    # safety protocol
    ch += [
        rect(16, y, 358, 96, fill=EXEC_SOFT_ORANGE, r=16, name="Card / Protokol Keselamatan"),
        vector(30, y + 16, 24, 24, ICON_WARN, fill=EXEC_ORANGE),
        text(64, y + 14, "PROTOKOL KESELAMATAN BAHU JALAN", size=12, weight=700, color="#9E4B14"),
        text(
            64, y + 34,
            "Pasang kerucut segitiga mini 3m di belakang motor, nyalakan lampu hazard, dan pastikan konsumen menunggu di trotoar aman.",
            size=12, color=EXEC_MUTED, w=296, lh=17,
        ),
    ]
    y += 96 + 14

    # evidence card
    ch += [
        rect(16, y, 358, 196, fill=SURFACE, r=16, name="Card / Bukti Lapangan"),
        rect(16, y, 358, 128, fill="#E9EFEB", r=16, name="Photo Placeholder"),
        vector(180, y + 40, 28, 28, ICON_CAMERA, fill=EXEC_FOREST),
        text(16, y + 78, "Foto verifikasi lapangan belum tersedia", size=12, color=EXEC_MUTED, w=358, align="center"),
        vector(30, y + 142, 20, 20, ICON_BUILD, fill=EXEC_FOREST),
        text(58, y + 140, "IDENTIFIKASI KERUSAKAN", size=10, weight=700, color=EXEC_MUTED, ls=0.5),
        text(58, y + 156, "Ban bocor kena paku — tubeless", size=13, weight=600, color=EXEC_INK),
    ]
    y += 196 + 14

    # SOP card
    sop_items = [
        ("Titik Kebocoran Ditemukan", "Uji air sabun & deteksi luka fisik pada alur ban.", "done"),
        ("Paku Dicabut dengan Extractor", "Benda asing dibersihkan tanpa merusak anyaman sabuk baja.", "done"),
        ("Pemasangan String Vulkanisir Cepat", "Pengaplikasian lem cold-cure anti-rembes sekunder secara merata.", "active"),
        ("Pompa Kalibrasi & Uji Ulang", "Target tekanan mengikuti spesifikasi pabrikan kendaraan.", "todo"),
    ]
    sop_h = 16 + 14 + 26 + 8 + 4 * 58 + 4 + 34 + 16
    sop = [rect(16, y, 358, sop_h, fill=SURFACE, r=16, name="Card / SOP")]
    sop.append(text(30, y + 16, "PROSEDUR STANDAR", size=10, weight=700, color=EXEC_MUTED, ls=0.5))
    sop.append(text(30, y + 34, "SOP Eksekusi Tambal Ban Siaga", size=18, weight=700, color=EXEC_INK))
    pw = 70
    sop += [
        rect(374 - pw - 16, y + 32, pw, 34, fill=EXEC_SOFT_GREEN, r=16),
        text(374 - pw - 16, y + 36, "2/4", size=10, weight=700, color=EXEC_FOREST, w=pw, align="center"),
        text(374 - pw - 16, y + 50, "Selesai", size=10, weight=700, color=EXEC_FOREST, w=pw, align="center"),
    ]
    sy = y + 84
    for title, desc, state in sop_items:
        if state == "active":
            sop.append(rect(24, sy - 2, 342, 54, fill="#FFF8F2", r=14, name="Active Step Row"))
        box_x, box_y = 32, sy + 4
        if state == "done":
            sop.append(rect(box_x, box_y, 20, 20, fill=EXEC_FOREST, r=3))
            sop.append(vector(box_x + 3, box_y + 3, 14, 14, ICON_CHECK, fill="#FFFFFF"))
        else:
            border = EXEC_ORANGE if state == "active" else "#A7B3AC"
            sop.append(rect(box_x, box_y, 20, 20, fill=EXEC_BG, r=3, stroke=border, sw=1.5))
        tcolor = "#9E4B14" if state == "active" else EXEC_INK
        sop.append(text(62, sy, title, size=12, weight=700, color=tcolor, w=250))
        if state == "active":
            apw = 42
            sop += [
                rect(62 + 194, sy + 1, apw, 18, fill=EXEC_ORANGE, r=9),
                text(62 + 194, sy + 4, "Aktif", size=10, weight=700, color="#FFFFFF", w=apw, align="center"),
            ]
        sop.append(text(62, sy + 18, desc, size=11, color=EXEC_MUTED, w=284, lh=15))
        sy += 58
    sop += [
        rect(32, sy + 2, 326, 32, fill=EXEC_SOFT_GREEN, r=16),
        vector(42, sy + 10, 16, 16, ICON_CHECK_CIRCLE, fill=EXEC_FOREST),
        text(64, sy + 10, "Standar pabrikan", size=11, weight=700, color=EXEC_FOREST),
        text(168, sy + 10, "Ikuti spesifikasi kendaraan", size=11, color=EXEC_FOREST),
    ]
    ch += sop
    y += sop_h + 14

    # locked tariff card
    tar_h = 206
    tar = [
        rect(16, y, 358, tar_h, fill=SURFACE, r=16, name="Card / Tarif Terkunci"),
        vector(30, y + 16, 18, 18, ICON_LOCK, fill=EXEC_FOREST),
        text(56, y + 16, "Tarif Resmi Terkunci", size=13, weight=700, color=EXEC_INK),
    ]
    pw2 = 168
    tar += [
        rect(374 - pw2 - 16, y + 12, pw2, 26, fill=EXEC_SOFT_GREEN, r=13),
        text(374 - pw2 - 16, y + 18, "PASTI PAS • BEBAS PUNGLI", size=10, weight=700, color=EXEC_FOREST, w=pw2, align="center"),
        text(30, y + 52, "Jasa Tambal Ban", size=12, color=EXEC_MUTED),
        text(230, y + 52, "Rp 25.000", size=12, weight=600, color=EXEC_INK, w=130, align="right"),
        text(30, y + 72, "Biaya Panggilan Siaga On-Demand", size=12, color=EXEC_MUTED),
        text(230, y + 72, "Rp 7.000", size=12, weight=600, color=EXEC_INK, w=130, align="right"),
        rect(30, y + 98, 330, 56, fill=EXEC_SOFT_GREEN, r=14, name="Total Penghasilan"),
        text(42, y + 108, "TOTAL PENGHASILAN MITRA", size=10, weight=700, color=EXEC_FOREST),
        text(42, y + 124, "Otomatis Masuk Dompet TEMBUS", size=11, color=EXEC_FOREST),
        text(220, y + 114, "Rp 28.800", size=18, weight=900, color=EXEC_FOREST, w=130, align="right"),
        vector(30, y + 168, 16, 16, ICON_CHECK_CIRCLE, fill=EXEC_FOREST),
        text(54, y + 168, "Garansi penanganan 24 jam bebas bocor halus sekunder.", size=11, color=EXEC_MUTED, w=310),
    ]
    ch += tar
    y += tar_h

    # bottom action
    by = y + 18
    ch += [
        rect(0, by, 390, 96, fill=SURFACE, name="Bottom Bar"),
        rect(0, by, 390, 1, fill=EXEC_BORDER),
    ]
    ch += button(16, by + 20, 358, 56, "Ambil Foto Bukti Tuntas (Watermark GPS)", bg=EXEC_ORANGE, fg="#FFFFFF", size=13, r=16)
    return frame("K3 · Tambal Ban — Eksekusi, SOP, Tarif Terkunci", 940, 0, 390, by + 96, ch)


def frames():
    return [frame_k1(), frame_k2(), frame_k3()]
