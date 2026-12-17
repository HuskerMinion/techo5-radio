"""Draws the title-strip rack (cards) and its masks for the jukebox."""
import os, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from jb_layout import *

TEX = os.path.join(HERE, "tex")
rng = np.random.default_rng(7)
W = int((WIN_X1 - WIN_X0) * TEX_PPM)
H = int((WIN_Z1 - WIN_Z0) * TEX_PPM)
MONO = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf"
SANS = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
# invented titles and artists (no real songs)
SONGS = [
    ("MOONLIGHT ON ROUTE NINE", "The Velvetones", "SATURDAY SWING"),
    ("CHERRY LANE BOOGIE", "Dottie Marsh", "PAPER HEART"),
    ("BLUE NEON DREAMS", "Rex Calloway", "LATE BUS HOME"),
    ("SODA FOUNTAIN SWEETHEART", "The Starlets", "OH MY, OH MY"),
    ("HIGHWAY HOP", "Buddy Lane Trio", "COOL WATER WALTZ"),
    ("JUKEBOX JAMBOREE", "Lou & The Sparks", "SLOW DANCE"),
    ("PINK CADET SHUFFLE", "Marlene Holt", "TELL ME TRUE"),
    ("STARDUST AVENUE", "The Four Corners", "WALKING SHOES"),
    ("ROCKET RIDE", "Johnny Vance", "MIDNIGHT TRAIN"),
    ("DINER AT DAWN", "Peggy Rae", "SUGAR & SPICE"),
]
BAND = [(178, 30, 36), (24, 60, 140)]

col = Image.new("RGB", (W, H), (14, 13, 16))
mask = Image.new("RGB", (W, H), (0, 0, 0))  # R = card paper, G = selection frame ring
dc, dm = ImageDraw.Draw(col), ImageDraw.Draw(mask)
fsm = ImageFont.truetype(MONO, 17)
fart = ImageFont.truetype(SANS, 17)
flab = ImageFont.truetype(SANS, 24)


def px(x, z):
    return ((x - WIN_X0) * TEX_PPM, (WIN_Z1 - z) * TEX_PPM)


for i, (lab, cx, cz) in enumerate(card_centers()):
    x0, y0 = px(cx - CARD_W / 2, cz + CARD_H / 2)
    x1, y1 = px(cx + CARD_W / 2, cz - CARD_H / 2)
    x0, y0, x1, y1 = int(x0), int(y0), int(x1), int(y1)
    # selection frame ring around the card
    dm.rounded_rectangle((x0 - 9, y0 - 9, x1 + 9, y1 + 9), 10, outline=(0, 255, 0), width=6)
    # a slight per-card skew of paper tone, rotated by a hair
    card = Image.new("RGB", (x1 - x0, y1 - y0), (236, 226, 200))
    cd = ImageDraw.Draw(card)
    cw, ch = card.size
    band = BAND[i % 2]
    cd.rectangle((0, 0, cw, 5), fill=band)
    cd.rectangle((0, ch - 6, cw, ch), fill=band)
    cd.rectangle((0, ch // 2 - 15, cw, ch // 2 + 15), fill=band)
    song_a, artist, song_b = SONGS[i]
    cd.text((cw / 2 + 20, 25), song_a, font=fsm, fill=(40, 34, 30), anchor="mm")
    cd.text((cw / 2 + 20, ch / 2), artist, font=fart, fill=(246, 238, 220), anchor="mm")
    cd.text((cw / 2 + 20, ch - 26), song_b, font=fsm, fill=(40, 34, 30), anchor="mm")
    # selection number box at the left
    cd.rectangle((6, 12, 50, ch - 12), fill=(246, 238, 220), outline=(40, 34, 30), width=2)
    cd.text((28, ch / 2), lab, font=flab, fill=(30, 26, 24), anchor="mm")
    a = np.asarray(card, np.float32)
    a *= rng.uniform(0.96, 1.02)
    a *= (1 - 0.06 * rng.random(a.shape[:2]))[..., None]  # paper tooth
    yy = np.linspace(0, 1, a.shape[0])[:, None, None]
    a *= 1 - 0.08 * yy * rng.random()  # slight yellowing to one side
    card = Image.fromarray(a.clip(0, 255).astype(np.uint8)).filter(ImageFilter.GaussianBlur(0.6))
    col.paste(card, (x0, y0))
    dm.rectangle((x0, y0, x1, y1), fill=(255, mask.getpixel((x0, y0))[1], 0))
# soften the ring
m = np.asarray(mask).copy()
g = Image.fromarray(m[..., 1]).filter(ImageFilter.GaussianBlur(3))
m[..., 1] = np.asarray(g)
Image.fromarray(m).save(os.path.join(TEX, "rack_mask.png"))
col.save(os.path.join(TEX, "rack_col.png"))
print("rack", W, H)
