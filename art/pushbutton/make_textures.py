"""Generate procedural image textures for the dial radio scene (PIL + numpy).

Outputs in tex/:
  dial_face.png   printed FM dial glass (albedo), 2730x390 (7:1), scale 88..108 at u=0.10..0.90
  dial_glow.png   grayscale backlight falloff (bulbs at both ends)
  cloth_col.png   tileable speaker-cloth weave color, 1024x1024
  cloth_h.png     tileable weave height map
"""
import os
import math
import numpy as np
from PIL import Image, ImageDraw, ImageFont, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
TEX = os.path.join(HERE, "tex")
os.makedirs(TEX, exist_ok=True)
rng = np.random.default_rng(7)

LATO = "/usr/share/fonts/truetype/lato/"
SERIF = "/usr/share/fonts/truetype/dejavu/DejaVuSerif-Bold.ttf"

# ---------------------------------------------------------------- dial face
W, H = 2730, 390
U0, U1 = 0.10, 0.90  # 88 and 108


def fx(f):
    return (U0 + (f - 88.0) / 20.0 * (U1 - U0)) * W


# aged ivory base with soft mottling
base = np.zeros((H, W, 3), np.float32)
ivory = np.array([30, 32, 38], np.float32)  # black glass field
base[:] = ivory
noise = rng.normal(0, 1, (H // 8, W // 8)).astype(np.float32)
nimg = Image.fromarray(((noise * 20) + 128).clip(0, 255).astype(np.uint8)).resize((W, H), Image.BICUBIC)
nimg = nimg.filter(ImageFilter.GaussianBlur(20))
n = (np.asarray(nimg, np.float32) - 128) / 128.0
base *= (1 + 0.05 * n[..., None])
# slight yellowing toward the edges
yy, xx = np.mgrid[0:H, 0:W].astype(np.float32)
edge = np.minimum(np.minimum(xx, W - xx) / W, np.minimum(yy, H - yy) / H * 3)
base *= (0.97 + 0.03 * np.clip(edge * 6, 0, 1))[..., None]
img = Image.fromarray(base.clip(0, 255).astype(np.uint8))
d = ImageDraw.Draw(img)

ink = (234, 226, 206)
red = (96, 196, 180)  # seafoam accent, matches the case
gold = (196, 196, 190)
band = (14, 14, 16)

# dark bands top and bottom with gold pinstripes
bt = 62
d.rectangle([0, 0, W, bt], fill=band)
d.rectangle([0, H - bt, W, H], fill=band)
for y in (bt - 9, H - bt + 7):
    d.line([(0, y), (W, y)], fill=gold, width=3)
for y in (8, H - 10):
    d.line([(0, y), (W, y)], fill=gold, width=2)

f_band = ImageFont.truetype(LATO + "Lato-Semibold.ttf", 30)
f_num = ImageFont.truetype(SERIF, 74)
f_small = ImageFont.truetype(LATO + "Lato-Bold.ttf", 34)
f_tiny = ImageFont.truetype(LATO + "Lato-Regular.ttf", 22)


def ctext(x, y, s, font, fill):
    b = d.textbbox((0, 0), s, font=font)
    d.text((x - (b[2] + b[0]) / 2, y - (b[3] + b[1]) / 2), s, font=font, fill=fill)


# band lettering (spaced caps), gold on dark
ctext(W * 0.5, bt / 2 - 2, "F   R   E   Q   U   E   N   C   Y      M   O   D   U   L   A   T   I   O   N", f_band, gold)
ctext(W * 0.5, H - bt / 2 + 2, "·   F A I R H A V E N   ·   H I G H   F I D E L I T Y   ·", f_band, gold)

# scale: baseline, ticks, numerals
yb = 205  # baseline
d.line([(fx(87.5), yb), (fx(108.5), yb)], fill=ink, width=6)
f = 87.5
while f <= 108.51:
    x = fx(f)
    k = round(f * 10)
    if k % 20 == 0:  # even MHz
        d.line([(x, yb - 46), (x, yb + 4)], fill=ink, width=8)
    elif k % 10 == 0:
        d.line([(x, yb - 30), (x, yb + 2)], fill=ink, width=6)
    else:
        d.line([(x, yb - 16), (x, yb + 1)], fill=ink, width=4)
    f += 0.5 if False else 0.25
    f = round(f, 2)
for m in range(88, 109, 2):
    ctext(fx(m), yb + 62, str(m), f_num, ink)
# little red diamonds between numerals (odd MHz)
for m in range(89, 108, 2):
    x = fx(m)
    d.polygon([(x, yb + 52), (x + 8, yb + 62), (x, yb + 72), (x - 8, yb + 62)], fill=red)
ctext(W * 0.045, yb - 2, "FM", f_small, red)
ctext(W * 0.955, yb - 2, "MHz", f_small, ink)
ctext(W * 0.045, yb + 40, "88-108", f_tiny, ink)
ctext(W * 0.955, yb + 40, "MC", f_tiny, ink)

img = img.filter(ImageFilter.GaussianBlur(0.8))
img.save(os.path.join(TEX, "dial_face.png"))

# backlight falloff: two bulbs behind the ends, plus a soft center lift
gx = xx / W
gy = yy / H
glow = 0.55 * np.exp(-((gx - 0.08) ** 2) / 0.02) + 0.55 * np.exp(-((gx - 0.92) ** 2) / 0.02) + 0.45
glow *= 0.80 + 0.20 * np.exp(-((gy - 0.5) ** 2) / 0.08)
glow = glow / glow.max()
Image.fromarray((glow * 255).astype(np.uint8)).save(os.path.join(TEX, "dial_glow.png"))

# ---------------------------------------------------------------- speaker cloth
N = 1024
T = 8  # pixels per thread
nth = N // T  # 128 threads per tile
# thread color variation: gold/tan base with occasional darker and lighter threads
warp_c = rng.normal(0, 1, nth)
weft_c = rng.normal(0, 1, nth)
tan = np.array([150, 120, 78], np.float32)
dark = np.array([70, 52, 36], np.float32)
light = np.array([205, 180, 128], np.float32)


def thread_col(v, flecks):
    c = tan * (1 + 0.06 * v)
    return c


warp_cols = np.stack([thread_col(v, 0) for v in warp_c])
weft_cols = np.stack([thread_col(v, 0) for v in weft_c])
# flecks: a few dark brown and gold threads in a pattern
for i in range(nth):
    if i % 4 == 1:
        warp_cols[i] = tan * 0.55 * (1 + 0.05 * warp_c[i])
    if i % 8 == 3:
        weft_cols[i] = tan * 1.25
    if i % 4 == 3:
        weft_cols[i] = tan * 0.70

ys, xs = np.mgrid[0:N, 0:N]
ti = ys // T  # weft index (row)
tj = xs // T  # warp index (col)
py = (ys % T + 0.5) / T - 0.5
px = (xs % T + 0.5) / T - 0.5
# 2/2 basket-like twill: which thread is on top
over = ((ti + tj) // 2 % 2) == 0
col = np.where(over[..., None], warp_cols[tj], weft_cols[ti])
# height: rounded thread profile across its width, lower at crossings
prof_warp = np.cos(px * np.pi) ** 0.7
prof_weft = np.cos(py * np.pi) ** 0.7
h = np.where(over, 0.55 + 0.45 * prof_warp, 0.55 + 0.45 * prof_weft)
# small gaps between threads
gap = (np.abs(px) > 0.44) | (np.abs(py) > 0.44)
h = np.where(gap, h * 0.55, h)
shade = 0.70 + 0.30 * h
col = col * shade[..., None]
# fiber fuzz
fz = rng.normal(0, 1, (N, N)).astype(np.float32)
col *= (1 + 0.05 * fz)[..., None]
Image.fromarray(col.clip(0, 255).astype(np.uint8)).save(os.path.join(TEX, "cloth_col.png"))
Image.fromarray((h * 255).clip(0, 255).astype(np.uint8)).save(os.path.join(TEX, "cloth_h.png"))
print("textures written to", TEX)

# ---------------------------------------------------------------- glass smudges (v3)
# fingerprints + a wipe streak, grayscale 0..1, mapped over the whole dial glass (0.562 x 0.088 m)
GW, GH = 2048, 320
sy, sx = np.mgrid[0:GH, 0:GW].astype(np.float32)
sm = np.zeros((GH, GW), np.float32)


def blur_noise(shape, cell, sigma):
    n0 = rng.normal(0, 1, (max(2, shape[0] // cell), max(2, shape[1] // cell))).astype(np.float32)
    im = Image.fromarray(((n0 * 30) + 128).clip(0, 255).astype(np.uint8)).resize((shape[1], shape[0]), Image.BICUBIC)
    im = im.filter(ImageFilter.GaussianBlur(sigma))
    return (np.asarray(im, np.float32) - 128) / 64.0


warp = blur_noise((GH, GW), 6, 4)
mask_n = blur_noise((GH, GW), 10, 6)
prints = [(260, 230, 60, 80, 0.5), (420, 250, 55, 74, -0.3), (1720, 90, 58, 78, 0.2), (1880, 120, 52, 70, -0.4), (980, 290, 50, 66, 0.1)]
for (cx, cy, a, b, ang) in prints:
    ca, sa = math.cos(ang), math.sin(ang)
    dx, dy = sx - cx, sy - cy
    u = (dx * ca + dy * sa) / a
    v = (-dx * sa + dy * ca) / b
    r = np.sqrt(u * u + v * v) + 0.06 * warp
    ridges = 0.55 + 0.25 * np.cos(2 * math.pi * r * (13 + 2 * warp))
    fall = np.clip(1 - r, 0, 1) ** 0.6
    breakup = np.clip(0.5 + 0.7 * mask_n, 0, 1)
    sm = np.maximum(sm, ridges * fall * breakup * 0.7)
# a soft wipe arc across the left-center
wipe = np.exp(-(((sy - 160 - 60 * np.sin(sx / 700.0)) / 38.0) ** 2)) * np.clip((sx - 150) / 300, 0, 1) * np.clip((1300 - sx) / 300, 0, 1)
streaks = 0.5 + 0.5 * np.sin(sy * 0.9 + 3 * warp)
sm = np.maximum(sm, wipe * (0.6 + 0.4 * streaks) * 0.18)
# overall faint haze/dust
sm += 0.06 * np.clip(0.5 + 0.5 * blur_noise((GH, GW), 4, 2), 0, 1)
Image.fromarray((sm.clip(0, 1) * 255).astype(np.uint8)).save(os.path.join(TEX, "glass_smudge.png"))
print("glass smudge written")
