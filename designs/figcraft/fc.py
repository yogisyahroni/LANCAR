"""Small helpers that emit FigCraft script steps (node.create trees).

Every screen is built as one node.create of type "frame" with nested children,
so a whole frame lands as a single relaxed step in a headless `figcraft-cli run`.
Coordinates are absolute inside the frame, like Compose's Box/offset model.
"""

BG = "#F7F8F7"
SURFACE = "#FFFFFF"
INK = "#14211A"
MUTED = "#5F6B63"
TERT = "#98A19C"
OUTLINE = "#C7D1CA"
OUTLINE_STRONG = "#718078"
SURFVARIANT = "#EEF3EF"
PRIMARY = "#006437"
PRIMARY_SOFT = "#E8F5EE"
PRIMARY_PALE = "#F4FBF7"
PRIMARY_DARK = "#003A20"
ORANGE = "#FF6A00"
ORANGE_DEEP = "#E95700"
ON_ORANGE = "#111713"
ACCENT_SOFT = "#FFF1E6"
ACCENT_DARK = "#9A3412"
SUCCESS = "#15803D"
WARNING = "#B45309"
ERROR = "#B91C1C"
INFO = "#1D4ED8"

EXEC_BG = "#F7F8F6"
EXEC_FOREST = "#005438"
EXEC_ORANGE = "#FF7800"
EXEC_INK = "#17221D"
EXEC_MUTED = "#6A766F"
EXEC_SOFT_GREEN = "#E8F2EC"
EXEC_SOFT_ORANGE = "#FFF0E5"
EXEC_BORDER = "#DDE6E0"

FONT = "Inter"


def _with_name(node, name):
    if name:
        node["name"] = name
    return node


def rect(x, y, w, h, fill=None, r=0, stroke=None, sw=1, name=None, extra=None, opacity=None):
    props = {}
    if fill:
        props["fill"] = fill
    if r:
        props["cornerRadius"] = r
    if stroke:
        props["stroke"] = stroke
        props["strokeWeight"] = sw
    if opacity is not None:
        props["opacity"] = opacity
    if extra:
        props.update(extra)
    return _with_name({"type": "rectangle", "x": x, "y": y, "width": w, "height": h, "props": props}, name)


def ellipse(x, y, w, h, fill=None, stroke=None, sw=1, name=None, extra=None):
    props = {}
    if fill:
        props["fill"] = fill
    if stroke:
        props["stroke"] = stroke
        props["strokeWeight"] = sw
    if extra:
        props.update(extra)
    return _with_name({"type": "ellipse", "x": x, "y": y, "width": w, "height": h, "props": props}, name)


def vector(x, y, w, h, path, fill=None, stroke=None, sw=1.5, name=None, extra=None):
    props = {}
    if fill:
        props["fill"] = fill
    if stroke:
        props["stroke"] = stroke
        props["strokeWeight"] = sw
    if extra:
        props.update(extra)
    return _with_name(
        {"type": "vector", "x": x, "y": y, "width": w, "height": h, "path": path, "props": props}, name
    )


def text(x, y, s, size=14, weight=400, color=INK, w=None, align=None, lh=None, ls=None, name=None, extra=None):
    props = {"fill": color, "fontSize": size, "fontWeight": weight, "fontFamily": FONT}
    if lh:
        props["lineHeight"] = lh
    if ls:
        props["letterSpacing"] = ls
    if align:
        props["textAlign"] = align
    if extra:
        props.update(extra)
    node = {"type": "text", "x": x, "y": y, "text": s, "props": props}
    if w:
        node["width"] = w
    return _with_name(node, name)


def frame(name, x, y, w, h, children, bg=BG, clip=True, extra=None):
    props = {"fill": bg, "clip": clip}
    if extra:
        props.update(extra)
    return {
        "type": "frame",
        "x": x,
        "y": y,
        "width": w,
        "height": h,
        "name": name,
        "props": props,
        "children": children,
    }


# ── icons (24-unit box, filled) ────────────────────────────────────────────
ICON_BACK = "M15.4 4.6 L14 3.2 L5.2 12 L14 20.8 L15.4 19.4 L8 12 Z"
ICON_PIN = (
    "M12 2 C8.14 2 5 5.14 5 9 C5 13.9 12 22 12 22 C12 22 19 13.9 19 9 C19 5.14 15.86 2 12 2 Z "
    "M12 11.6 C10.56 11.6 9.4 10.44 9.4 9 C9.4 7.56 10.56 6.4 12 6.4 C13.44 6.4 14.6 7.56 14.6 9 "
    "C14.6 10.44 13.44 11.6 12 11.6 Z"
)
ICON_WARN = "M12 2 L22.5 20.5 H1.5 Z"
ICON_CHECK = "M9.2 16.3 L4.9 12 L3.5 13.4 L9.2 19.1 L20.5 7.8 L19.1 6.4 Z"
ICON_MY_LOCATION = (
    "M12 8 A4 4 0 1 0 12 16 A4 4 0 1 0 12 8 Z M12 11 A1 1 0 1 0 12 13 A1 1 0 1 0 12 11 Z "
    "M11 1 H13 V4.1 H11 Z M11 19.9 H13 V23 H11 Z M1 11 H4.1 V13 H1 Z M19.9 11 H23 V13 H19.9 Z"
)
ICON_SEARCH = (
    "M10.5 3 A7.5 7.5 0 1 0 10.5 18 A7.5 7.5 0 1 0 10.5 3 Z "
    "M10.5 5 A5.5 5.5 0 1 1 10.5 16 A5.5 5.5 0 1 1 10.5 5 Z "
    "M15.8 17.2 L21.5 22.9 L22.9 21.5 L17.2 15.8 Z"
)
ICON_STAR = "M12 2 L15.09 8.26 L22 9.27 L17 14.14 L18.18 21.02 L12 17.77 L5.82 21.02 L7 14.14 L2 9.27 L8.91 8.26 Z"
ICON_BOLT = "M13 2 L4 14 H10 L9 22 L20 9 H13 Z"
ICON_CHAT = "M3 4 H21 V17 H8 L3 21 Z"
ICON_CAMERA = "M4 7 H8 L10 4.5 H14 L16 7 H20 V19 H4 Z M12 9 A3.6 3.6 0 1 0 12 16.2 A3.6 3.6 0 1 0 12 9 Z"
ICON_LOCK = "M7 10 V7.5 A5 5 0 0 1 17 7.5 V10 H19 V21 H5 V10 Z M9 10 H15 V7.5 A3 3 0 0 0 9 7.5 Z"
ICON_BUILD = "M14.7 2 L18.2 5.5 L15.5 8.2 L19.3 12 A4.6 4.6 0 0 1 12.6 18.9 L4.5 10.8 A4.6 4.6 0 0 1 11.2 4.1 L13.6 6.5 Z"
ICON_CHECK_CIRCLE = (
    "M12 2 A10 10 0 1 0 12 22 A10 10 0 1 0 12 2 Z "
    "M10.6 16.6 L6 12 L7.4 10.6 L10.6 13.8 L16.6 7.8 L18 9.2 Z"
)


def label(x, y, s, size=12, weight=600, color=MUTED, w=None, align=None, name=None):
    return text(x, y, s, size=size, weight=weight, color=color, w=w, align=align, name=name)


def badge(x, y, s, bg, fg, size=11, h=24, pad=10, weight=700, name=None):
    """Pill badge: caller must place it; width is estimated from the label."""
    w = int(len(s) * size * 0.60 + pad * 2)
    return {
        "node": rect(x, y, w, h, fill=bg, r=h / 2, name=name),
        "tlabel": text(x, y + (h - size * 1.35) / 2, s, size=size, weight=weight, color=fg, w=w, align="center"),
        "w": w,
    }


def card(x, y, w, h, fill=SURFACE, stroke=OUTLINE, r=16, sw=1, name=None, children=None):
    return [
        rect(x, y, w, h, fill=fill, r=r, stroke=stroke, sw=sw, name=name),
    ] + (children or [])


def checkbox(x, y, checked=False, size=20, accent=PRIMARY):
    out = [
        rect(x, y, size, size, fill=accent if checked else SURFACE, r=3, stroke=accent if checked else OUTLINE_STRONG, sw=1.5),
    ]
    if checked:
        out.append(vector(x + 3, y + 3, size - 6, size - 6, ICON_CHECK, fill=SURFACE, name="Check"))
    return out


def top_bar(title, y=0, w=390, bg=BG, ink=INK, back=True):
    out = []
    if back:
        out.append(vector(16, y + 20, 24, 24, ICON_BACK, fill=ink, name="Icon / Back"))
    out.append(text(56, y + 17, title, size=20, weight=700, color=ink, name="Title"))
    return out


def bottom_bar(y, h, children):
    return [rect(0, y, 390, h, fill=SURFACE, name="Bottom Bar")] + children


def button(x, y, w, h, label, bg=PRIMARY, fg="#FFFFFF", size=14, r=12, name=None, icon=None):
    out = [rect(x, y, w, h, fill=bg, r=r, name=name or ("Button / " + label))]
    if icon:
        out.append(vector(x + 16, y + (h - 18) / 2, 18, 18, icon, fill=fg, name="Icon"))
        out.append(text(x + 16 + 18 + 8, y + (h - size * 1.35) / 2, label, size=size, weight=700, color=fg, name="Label"))
    else:
        out.append(text(x, y + (h - size * 1.35) / 2, label, size=size, weight=700, color=fg, w=w, align="center", name="Label"))
    return out


def outline_button(x, y, w, h, label, color=PRIMARY, size=13, r=12):
    return [
        rect(x, y, w, h, fill=SURFACE, r=r, stroke=color, sw=1.5, name="Button Outline / " + label),
        text(x, y + (h - size * 1.35) / 2, label, size=size, weight=700, color=color, w=w, align="center"),
    ]
