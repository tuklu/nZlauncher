"""Draws the wordmark: brush letters, the burning ring round the Z, the cloth woven through.

uv run --with fonttools python wordmark.py Knewave-Regular.ttf ../wordmark.svg
The font is Knewave (Open Font License): https://github.com/google/fonts/tree/main/ofl/knewave
"""
import math
import sys

from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont

INK, GOLD, RED, SHADE, CREAM = "#1d1024", "#ffb92e", "#e8281f", "#a3142a", "#fff6e6"
font = TTFont(sys.argv[1])
glyphs, names = font.getGlyphSet(), font.getBestCmap()
SCALE = 304.5 / font["head"].unitsPerEm
BASE = 300
LINE = 9

letters, boxes, x = [], [], 110
for c in "nZlauncher":
    grow = 1.17 if c == "Z" else 1
    glyph = glyphs[names[ord(c)]]
    box = BoundsPen(glyphs); glyph.draw(box)
    x += 24 if c == "Z" else 0
    down = 12 if c == "Z" else 0
    pen = SVGPathPen(glyphs, lambda v: f"{v:.1f}")
    glyph.draw(TransformPen(pen, (SCALE * grow, 0, 0, -SCALE * grow, x, BASE + down)))
    letters.append(pen.getCommands())
    boxes.append((x + box.bounds[0] * SCALE * grow, BASE + down - box.bounds[3] * SCALE * grow, x + box.bounds[2] * SCALE * grow, BASE + down - box.bounds[1] * SCALE * grow))
    x += glyph.width * SCALE * grow + (26 if c == "Z" else 3)
z = boxes[1]
cx, cy = (z[0] + z[2]) / 2, (z[1] + z[3]) / 2
R, TALL, LEAN = 146, 136, math.radians(-14)


def ring(a, r=0):
    u, v = math.cos(a) * (R + r), math.sin(a) * (TALL + r)
    return cx + u * math.cos(LEAN) - v * math.sin(LEAN), cy + u * math.sin(LEAN) + v * math.cos(LEAN)


def path(points, close=True):
    return "M" + "L".join(f"{a:.1f} {b:.1f}" for a, b in points) + ("Z" if close else "")


def arc(start, end):
    pts = [ring(math.radians(start + (end - start) * i / 60)) for i in range(61)]
    d = path(pts, False)
    glint = path([ring(math.radians(start + 8 + (end - start - 16) * i / 60), 4) for i in range(61)], False)
    return (f'<path d="{d}" stroke="{INK}" stroke-width="{24 + 2 * LINE}"/><path d="{d}" stroke="{GOLD}" stroke-width="24"/>'
            f'<path d="{glint}" stroke="#ffe9a8" stroke-width="5" stroke-linecap="round"/>')


def smooth(points, steps=24):
    pts = [tuple(2 * a - b for a, b in zip(points[0], points[1])), *points, tuple(2 * a - b for a, b in zip(points[-1], points[-2]))]
    made = []
    for a, b, c, d in zip(pts, pts[1:], pts[2:], pts[3:]):
        for i in range(steps):
            t = i / steps
            made.append(tuple(.5 * (2 * q + (r - p) * t + (2 * p - 5 * q + 4 * r - s) * t * t + (3 * q - p - 3 * r + s) * t ** 3) for p, q, r, s in zip(a, b, c, d)))
    return made + [points[-1]]


def flames(count, long, wide, color, line=0, inset=0):
    """Tongues round the top of the ring, blown to the left."""
    made = []
    for k in range(count):
        a = math.radians(158 + 200 * k / (count - 1))
        far = long * (.62 + .38 * [1, .3, .75, .1, .9, .45][k % 6]) * (.55 + .45 * math.sin(math.pi * k / (count - 1)))
        spine = smooth([ring(a, inset), ring(a - .10, far * .40), ring(a - .30, far * .72), ring(a - .40, far)], 8)
        left, right = [], []
        for i, p in enumerate(spine):
            q, o = spine[min(i + 1, len(spine) - 1)], spine[max(i - 1, 0)]
            dx, dy = q[0] - o[0], q[1] - o[1]
            n, t = math.hypot(dx, dy), i / (len(spine) - 1)
            w = wide * (1 - t ** 1.5)
            left.append((p[0] - dy / n * w, p[1] + dx / n * w)); right.append((p[0] + dy / n * w, p[1] - dx / n * w))
        made.append(path(left + right[::-1]))
    d = "".join(made)
    return (f'<path d="{d}" fill="{INK}" stroke="{INK}" stroke-width="{2 * line}"/>' if line else "") + f'<path d="{d}" fill="{color}"/>'


end = boxes[-1][2]
low = BASE + 34
cloth = smooth([(-46, BASE - 112, 1), (-14, BASE - 60, 16), (30, BASE - 44, 24), (100, BASE + 8, 26), (190, BASE + 46, 26), (cx - 60, BASE + 30, 26), (cx + 70, BASE + 14, 26), (cx + 200, BASE + 40, 26),
                (cx + 360, BASE + 44, 25), (cx + 520, BASE + 20, 25), (cx + 690, BASE + 40, 25), (cx + 860, BASE + 46, 25), (cx + 1020, BASE + 18, 25), (cx + 1180, BASE + 28, 25), (end - 40, BASE + 34, 25), (end + 50, BASE - 24, 24), (end + 104, BASE - 104, 22), (end + 158, BASE - 120, 18), (end + 210, BASE - 184, 1)])


def strip(start, stop, grow=0):
    top, bottom = [], []
    for i in range(start, stop + 1):
        p, q, o = cloth[i], cloth[min(i + 1, len(cloth) - 1)], cloth[max(i - 1, 0)]
        dx, dy = q[0] - o[0], q[1] - o[1]
        n = math.hypot(dx, dy)
        w = max(p[2], 0) + grow
        p = (p[0], p[1] + 8)
        top.append((p[0] + dy / n * w, p[1] - dx / n * w)); bottom.append((p[0] - dy / n * w, p[1] + dx / n * w))
    return top, bottom


def ribbon(start, stop):
    a, b = strip(start, stop, LINE)
    c, d = strip(start, stop)
    low_ = [(p[0] + (q[0] - p[0]) * (.50 + .22 * math.sin((start + i) * .085)), p[1] + (q[1] - p[1]) * (.50 + .22 * math.sin((start + i) * .085))) for i, (p, q) in enumerate(zip(c, d))]
    return f'<path d="{path(a + b[::-1])}" fill="{INK}"/><path d="{path(c + d[::-1])}" fill="{RED}"/><path d="{path(low_ + d[::-1])}" fill="{SHADE}"/>'




def write(which):
    d = "".join(letters[i] for i in which)
    return f'<path d="{d}" stroke="{INK}" stroke-width="{2 * LINE + 4}"/><path d="{d}" fill="{CREAM}"/>'


left, top, right, bottom = -62, -66, end + 226, BASE + 96
svg = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="{left:.0f} {top} {right - left:.0f} {bottom - top}" role="img" aria-label="nZlauncher"><g fill="none" stroke-linejoin="round">
{flames(17, 122, 24, RED, LINE)}{flames(17, 84, 17, "#ff7a1a")}{flames(17, 52, 10, "#ffd257")}
{arc(0, 360)}
{write(range(10))}
{arc(-62, 100)}
{ribbon(0, len(cloth) - 1)}
{write([0])}{write([1])}{write([5])}{write([7])}{write([9])}
</g></svg>'''
open(sys.argv[2], "w").write(svg)
