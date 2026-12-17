"""Post-process jukebox raw renders into backgrounds, lit title-card sprites, layout.json and previews."""
import json
import os
import sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "out")
LIMIT = 256 * 1024
rng = np.random.default_rng(3)
FONT = "/usr/share/fonts/truetype/lato/Lato-Semibold.ttf"
NAMES = ["KEXP 90.3", "BBC Radio 6 Music", "SomaFM Groove Salad", "KCRW 89.9"]


def finish(img, round_screen=False, bloom=0.0, seed=3):
    r = np.random.default_rng(seed)
    a = np.asarray(img.convert("RGB"), np.float32) / 255.0
    if bloom > 0:
        lum = a.max(axis=2)
        hi = np.clip((lum - 0.70) / 0.30, 0, 1)[..., None] * a
        hb = Image.fromarray((hi * 255).astype(np.uint8)).filter(ImageFilter.GaussianBlur(img.size[0] / 90))
        a = 1 - (1 - a) * (1 - bloom * np.asarray(hb, np.float32) / 255.0)
    h, w = a.shape[:2]
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx, ny = (xx - w / 2) / (w / 2), (yy - h / 2) / (h / 2)
    r2 = nx ** 2 + ny ** 2 if round_screen else (nx ** 2) * 0.75 + (ny ** 2) * 0.6
    a = a * (1.0 - 0.20 * np.clip(r2, 0, 1.6) ** 1.4)[..., None]
    a = a + r.normal(0, 0.006, a.shape[:2])[..., None]
    return Image.fromarray((a.clip(0, 1) * 255 + 0.5).astype(np.uint8))


def save_jpeg(img, path):
    for q in (86, 84, 82, 80, 77, 74, 70, 65):
        img.save(path, "JPEG", quality=q, optimize=True, progressive=False, subsampling="4:2:0")
        if os.path.getsize(path) <= LIMIT:
            return q
    raise SystemExit(f"{path} still over 256 KB")


def feather(crop, k=2):
    cw, ch = crop.size
    a = np.full((ch, cw), 255, np.float32)
    for i in range(k):
        f = (i + 1) / (k + 1)
        a[i, :] = np.minimum(a[i, :], 255 * f); a[-1 - i, :] = np.minimum(a[-1 - i, :], 255 * f)
        a[:, i] = np.minimum(a[:, i], 255 * f); a[:, -1 - i] = np.minimum(a[:, -1 - i], 255 * f)
    crop = crop.convert("RGBA")
    crop.putalpha(Image.fromarray(a.astype(np.uint8)))
    return crop


layout = {}
for size in ("show5", "show8", "spot"):
    g = json.load(open(os.path.join(OUT, f"geom_{size}.json")))
    W, H = g["res"]
    rs = size == "spot"
    e = {"res": [W, H]}
    for variant in ("idle", "playing"):
        img = finish(Image.open(os.path.join(OUT, f"raw_{size}_{variant}.png")), rs, 0.40 if variant == "playing" else 0.0)
        path = os.path.join(OUT, f"bg_{size}_{variant}.jpg")
        q = save_jpeg(img, path)
        e[f"bg_{variant}"] = {"file": os.path.basename(path), "quality": q, "bytes": os.path.getsize(path)}
    sel = finish(Image.open(os.path.join(OUT, f"raw_{size}_select.png")), rs, 0.40)
    e["cards"] = []
    sprites = []
    for i, c in enumerate(g["cards"]):
        x0, y0, x1, y1 = c["box_px"]
        box = (int(np.floor(x0)), int(np.floor(y0)), int(np.ceil(x1)), int(np.ceil(y1)))
        visible = box[0] >= 0 and box[1] >= 0 and box[2] <= W and box[3] <= H
        if rs:  # only cards wholly inside the round screen
            cx, cy = W / 2, H / 2
            visible = visible and all(((px - cx) ** 2 + (py - cy) ** 2) ** 0.5 < W / 2 - 2 for px in box[0::2] for py in box[1::2])
        if not visible:
            e["cards"].append({"station": i + 1, "label": c["label"], "visible": False})
            continue
        sp = feather(sel.crop(box))
        fn = f"card_{size}_{c['label']}.png"
        sp.save(os.path.join(OUT, fn), optimize=True)
        sprites.append((sp, box))
        e["cards"].append({"station": i + 1, "label": c["label"], "file": fn, "box": list(box), "bytes": os.path.getsize(os.path.join(OUT, fn))})
    gx0, gy0, gx1, gy1 = g["grille_px"]
    e["station_list_box"] = [int(round(gx0)), int(round(gy0)), int(round(gx1)), int(round(gy1))]
    if rs:  # the grille runs past the round screen: the Spot rows sit low and centered, as in the other themes
        e["station_list_box"] = [110, 330, 370, 412]
        e["grille_box"] = [int(round(gx0)), int(round(gy0)), int(round(gx1)), int(round(gy1))]
    e["title_window_box"] = [int(round(v)) for v in g["window_px"]]
    e["card_mapping"] = ("station N = the Nth saved station = card N in the order A1..A5, B1..B5; when station N is playing, "
                         "paste card_<size>_<label>.png at cards[N-1].box (top-left x0,y0) over bg_<size>_playing.jpg; "
                         "none in idle; cards marked visible=false are off screen for that size")
    layout[size] = e

    for variant in ("idle", "playing"):
        pv = Image.open(os.path.join(OUT, f"bg_{size}_{variant}.jpg")).convert("RGBA")
        if variant == "playing" and sprites:
            pv.alpha_composite(sprites[0][0], sprites[0][1][:2])
        ov = Image.new("RGBA", pv.size, (0, 0, 0, 0))
        d = ImageDraw.Draw(ov)
        if rs:
            fnt = ImageFont.truetype(FONT, 22)
            rows = [(110, 330, 370, 368), (130, 376, 350, 412)]
            for i, bx in enumerate(rows):
                d.rounded_rectangle(bx, 14, fill=(0, 0, 0, 150) if i else (30, 10, 6, 175))
                d.text((bx[0] + 16, (bx[1] + bx[3]) / 2), NAMES[i], font=fnt, fill=(255, 255, 255, 235), anchor="lm")
        else:
            band = (gy1 - gy0) / 4.0
            inset = max(4, int(band * 0.12))
            rh = int(band - 2 * inset)
            fnt = ImageFont.truetype(FONT, int(rh * 0.5))
            x0r, x1r = int(gx0 + inset * 2), int(gx1 - inset * 2)
            for i, nm in enumerate(NAMES):
                y = int(gy0 + i * band + inset)
                d.rounded_rectangle((x0r, y, x1r, y + rh), rh // 3, fill=(0, 0, 0, 165) if i else (40, 10, 6, 185))
                d.text((x0r + int(rh * 0.45), y + rh / 2), nm, font=fnt, fill=(255, 255, 255, 240), anchor="lm")
                if i == 0 and variant == "playing":
                    d.text((x1r - int(rh * 0.45), y + rh / 2), "playing", font=fnt, fill=(255, 196, 120, 230), anchor="rm")
            pw, ph = int(W * 0.25 * 0.8), int(H * 0.1 * 0.7)
            d.rounded_rectangle((W // 2 - pw // 2, 8, W // 2 + pw // 2, 8 + ph), ph // 2, fill=(0, 0, 0, 120))
            d.text((W // 2, 8 + ph / 2), "Wi-Fi  ·  Radio", font=ImageFont.truetype(FONT, int(ph * 0.55)), fill=(255, 255, 255, 220), anchor="mm")
            d.text((int(W * 0.03), int(H * 0.02)), "7:42", font=ImageFont.truetype(FONT, int(H * 0.075)), fill=(255, 255, 255, 235), anchor="la")
        pv.alpha_composite(ov)
        if rs:
            mask = Image.new("L", pv.size, 0)
            ImageDraw.Draw(mask).ellipse((0, 0, W - 1, H - 1), fill=255)
            pv = Image.composite(pv, Image.new("RGBA", pv.size, (0, 0, 0, 255)), mask)
        pv.convert("RGB").save(os.path.join(OUT, f"preview_{size}_{variant}.png"), optimize=True)

json.dump(layout, open(os.path.join(OUT, "layout.json"), "w"), indent=1)
print(json.dumps({k: {kk: vv for kk, vv in v.items() if kk != "cards"} for k, v in layout.items()}, indent=1))
