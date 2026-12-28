"""Draw Chen's app icon (the "Mixtape" cassette, Ember colours) and every
image Expo needs from it. Run from the repo root:

    python3 scripts/generate_app_icons.py

The mark is defined on a 100-unit grid, the same one the logo board used:
the cassette body spans x 12-88, y 24-78.
"""
from pathlib import Path

from PIL import Image, ImageDraw

OUT = Path(__file__).resolve().parent.parent / "assets" / "images"
SS = 4  # supersampling factor

BODY_TOP = (0xC4, 0x53, 0x0A)     # chen orangeDim
BODY_BOTTOM = (0x7A, 0x31, 0x08)  # burnt rust
PEACH = (0xF3, 0xB2, 0x7C)        # accentSecondary
CREAM = (0xF8, 0xEE, 0xE7)        # textPrimary
INK = (0x05, 0x04, 0x04)          # bg
PAGE_TOP = (0x25, 0x13, 0x0A)     # pageTop
SPLASH_LIGHT = "#F8EEE7"
SPLASH_DARK = "#050404"
ANDROID_BG = "#120907"            # pageMiddle


def vgradient(w, h, top, bottom):
    img = Image.new("RGBA", (w, h))
    d = ImageDraw.Draw(img)
    for y in range(h):
        t = y / max(1, h - 1)
        d.line([(0, y), (w, y)], fill=tuple(round(a + (b - a) * t) for a, b in zip(top, bottom)) + (255,))
    return img


def draw_mark(canvas, ox, oy, s, mono=False):
    """Draw the cassette with its 100-unit grid origin at (ox, oy), s px per unit."""
    u = lambda v: v * s
    box = lambda x0, y0, x1, y1: [ox + u(x0), oy + u(y0), ox + u(x1), oy + u(y1)]
    w, h = canvas.size

    if mono:
        # One colour: the body with the window cut out, the reels inside it.
        layer = Image.new("L", (w, h), 0)
        d = ImageDraw.Draw(layer)
        d.rounded_rectangle(box(12, 24, 88, 78), radius=u(11), fill=255)
        d.rounded_rectangle(box(24, 35, 76, 57), radius=u(11), fill=0)
        for cx in (36, 64):
            d.ellipse(box(cx - 7, 39, cx + 7, 53), fill=255)
            d.ellipse(box(cx - 2.5, 43.5, cx + 2.5, 48.5), fill=0)
        d.polygon([(ox + u(x), oy + u(y)) for x, y in ((30, 78), (35, 66), (65, 66), (70, 78))], fill=0)
        white = Image.new("RGBA", (w, h), (255, 255, 255, 255))
        canvas.paste(white, (0, 0), layer)
        return

    # Body: a vertical gradient masked to the rounded rectangle.
    x0, y0, x1, y1 = [round(v) for v in box(12, 24, 88, 78)]
    grad = vgradient(x1 - x0, y1 - y0, BODY_TOP, BODY_BOTTOM)
    mask = Image.new("L", grad.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, grad.size[0] - 1, grad.size[1] - 1], radius=u(11), fill=255)
    canvas.paste(grad, (x0, y0), mask)

    # Tape guide at the bottom: ink at 35% over the body, blended on its own
    # layer (drawing translucent fill straight onto RGBA replaces pixels).
    guide = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(guide).polygon(
        [(ox + u(x), oy + u(y)) for x, y in ((30, 78), (35, 66), (65, 66), (70, 78))], fill=INK + (89,))
    canvas.alpha_composite(guide)

    d = ImageDraw.Draw(canvas)
    d.rounded_rectangle(box(24, 35, 76, 57), radius=u(11), fill=INK)
    for cx, col in ((36, PEACH), (64, CREAM)):
        d.ellipse(box(cx - 7, 39, cx + 7, 53), fill=col)
        d.ellipse(box(cx - 2.5, 43.5, cx + 2.5, 48.5), fill=INK)


def tile(size, rounded=False):
    """The mark on the app's page fade, as on the logo board."""
    S = size * SS
    img = vgradient(S, S, PAGE_TOP, INK)
    draw_mark(img, 0, 0, S / 100)
    if rounded:
        mask = Image.new("L", (S, S), 0)
        ImageDraw.Draw(mask).rounded_rectangle([0, 0, S - 1, S - 1], radius=S * 0.225, fill=255)
        out = Image.new("RGBA", (S, S), (0, 0, 0, 0))
        out.paste(img, (0, 0), mask)
        img = out
    return img.resize((size, size), Image.LANCZOS)


def centred(size, scale_units, mono=False):
    """The mark alone on transparency, `scale_units` grid units across the image."""
    S = size * SS
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    s = S / scale_units
    # Centre the body (x 12-88, y 24-78; centre 50, 51).
    draw_mark(img, S / 2 - 50 * s, S / 2 - 51 * s, s, mono=mono)
    return img.resize((size, size), Image.LANCZOS)


def main():
    # iOS / default icon: opaque square, no transparency (App Store rule).
    tile(1024).convert("RGB").save(OUT / "icon.png")
    # Android adaptive: the mark must sit inside the central 66% safe circle.
    # Body diagonal ~93 units; 145 units across keeps it inside that circle (93/145 < 0.66).
    centred(1024, 145).save(OUT / "android-icon-foreground.png")
    centred(1024, 145, mono=True).save(OUT / "android-icon-monochrome.png")
    vgradient(1024, 1024, PAGE_TOP, INK).convert("RGB").save(OUT / "android-icon-background.png")
    # Splash: the mark alone; Expo draws it 200 wide on the splash colour.
    centred(1024, 80).save(OUT / "splash-icon.png")
    # Web tab icon.
    tile(48, rounded=True).save(OUT / "favicon.png")
    print("wrote icon, android foreground/background/monochrome, splash-icon and favicon to", OUT)


if __name__ == "__main__":
    main()
