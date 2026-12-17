"""Draws the toy radio's dial face and the chalkboard surface."""
import os, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from th_layout import *
TEX = os.path.join(HERE, "tex")
rng = np.random.default_rng(5)
BLACK = "/usr/share/fonts/truetype/lato/Lato-Black.ttf"
BOLD = "/usr/share/fonts/truetype/lato/Lato-Bold.ttf"

# ---- dial face: cream, chunky colorful numbers, rounded ticks
W, H = 2112, 528
img = Image.new("RGB", (W, H), (238, 224, 190))
d = ImageDraw.Draw(img)
fx = lambda f: (U0 + (f - 88) / 20 * (U1 - U0)) * W
cols = [(214, 86, 70), (236, 168, 52), (82, 160, 120), (70, 130, 190), (150, 104, 176), (214, 86, 70)]
fnum = ImageFont.truetype(BLACK, 150)
base = int(H * 0.47)
for i in range(0, 41):
    f = 88 + i * 0.5
    x = fx(f)
    if i % 4 == 0:
        h, w = 70, 14
    elif i % 2 == 0:
        h, w = 44, 10
    else:
        h, w = 26, 8
    d.rounded_rectangle((x - w / 2, base - h, x + w / 2, base), w / 2, fill=(92, 70, 52))
for k, f in enumerate((88, 92, 96, 100, 104, 108)):
    d.text((fx(f), base + 22), str(f), font=fnum, fill=cols[k], anchor="mt")
d.rounded_rectangle((fx(88) - 10, base + 2, fx(108) + 10, base + 10), 4, fill=(92, 70, 52))
fs = ImageFont.truetype(BOLD, 44)
d.text((W * 0.045, base - 20), "FM", font=fs, fill=(92, 70, 52), anchor="mm")
# little stars and a sun along the top
for x in (W * 0.30, W * 0.70):
    d.text((x, 52), "★", font=ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 56), fill=(236, 168, 52), anchor="mm")
d.text((W / 2, 70), "TREETOP TUNES", font=ImageFont.truetype(BLACK, 54), fill=(92, 70, 52), anchor="mm")
a = np.asarray(img, np.float32)
a *= (1 - 0.05 * rng.random(a.shape[:2]))[..., None]
yy, xx = np.mgrid[0:H, 0:W]
a *= (1 - 0.10 * ((xx / W - 0.5) ** 2 * 4))[..., None]
Image.fromarray(a.clip(0, 255).astype(np.uint8)).filter(ImageFilter.GaussianBlur(1.0)).save(os.path.join(TEX, "dial_face.png"))

# ---- chalkboard: slate with soft eraser smudges, chalk dust, tiny doodles only in the corners
W = int((CB_X1 - CB_X0) * TEX_PPM); H = int((CB_Z1 - CB_Z0) * TEX_PPM)
base = np.zeros((H, W, 3), np.float32) + np.array([30, 40, 36], np.float32)
sm = Image.fromarray((rng.random((H // 40, W // 40)) * 255).astype(np.uint8)).resize((W, H), Image.BICUBIC).filter(ImageFilter.GaussianBlur(30))
s = np.asarray(sm, np.float32) / 255
base += (s[..., None] - 0.5) * 18
# horizontal eraser swipes
sw = Image.new("L", (W, H), 0)
ds = ImageDraw.Draw(sw)
for _ in range(14):
    y = rng.uniform(0, H); x0 = rng.uniform(-200, W * 0.5); x1 = x0 + rng.uniform(300, W)
    ds.rounded_rectangle((x0, y, x1, y + rng.uniform(60, 140)), 60, fill=int(rng.uniform(10, 26)))
sw = sw.filter(ImageFilter.GaussianBlur(22))
base += np.asarray(sw, np.float32)[..., None] * np.array([0.9, 1.0, 0.95])
base += rng.normal(0, 3.0, (H, W))[..., None]
img = Image.fromarray(base.clip(0, 255).astype(np.uint8))
dc = ImageDraw.Draw(img)
chalk = (214, 214, 200)
def star(cx, cy, r, col):
    import math
    pts = []
    for i in range(10):
        rr = r if i % 2 == 0 else r * 0.45
        a = -math.pi / 2 + i * math.pi / 5
        pts.append((cx + rr * math.cos(a), cy + rr * math.sin(a)))
    dc.line(pts + [pts[0]], fill=col, width=9, joint="curve")
star(W - 70, 70, 42, (236, 214, 120))
star(W - 150, 50, 22, chalk)
# a little flower bottom-left, a heart bottom-right
dc.line([(70, H - 20), (70, H - 95)], fill=(150, 210, 150), width=8)
for k in range(5):
    import math
    a = k * 2 * math.pi / 5
    dc.ellipse((70 + 24 * math.cos(a) - 16, H - 120 + 24 * math.sin(a) - 16, 70 + 24 * math.cos(a) + 16, H - 120 + 24 * math.sin(a) + 16), outline=(240, 170, 190), width=7)
dc.text((W - 80, H - 75), "♥", font=ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 90), fill=(240, 150, 160), anchor="mm")
img = img.filter(ImageFilter.GaussianBlur(1.6))
# chalk grain: break up the strokes
a = np.asarray(img, np.float32)
lum = a.mean(axis=2, keepdims=True)
mask = (lum > 70).astype(np.float32)
a = a * (1 - mask * 0.35 * rng.random((H, W, 1)))
Image.fromarray(a.clip(0, 255).astype(np.uint8)).save(os.path.join(TEX, "chalk.png"))
print("ok", W, H)
