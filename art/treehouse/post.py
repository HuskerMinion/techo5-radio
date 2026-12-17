"""Post-process treehouse raw renders into backgrounds, needle sprites, layout.json and previews."""
import json
import os
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "out")
LIMIT = 256 * 1024
FONT = "/usr/share/fonts/truetype/lato/Lato-Semibold.ttf"
NAMES = ["KEXP 90.3", "BBC Radio 6 Music", "SomaFM Groove Salad", "KCRW 89.9"]


def finish(img, round_screen=False, bloom=0.0):
    r = np.random.default_rng(3)
    a = np.asarray(img.convert("RGB"), np.float32) / 255.0
    if bloom > 0:
        lum = a.max(axis=2)
        hi = np.clip((lum - 0.75) / 0.25, 0, 1)[..., None] * a
        hb = Image.fromarray((hi * 255).astype(np.uint8)).filter(ImageFilter.GaussianBlur(img.size[0] / 100))
        a = 1 - (1 - a) * (1 - bloom * np.asarray(hb, np.float32) / 255.0)
    h, w = a.shape[:2]
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx, ny = (xx - w / 2) / (w / 2), (yy - h / 2) / (h / 2)
    r2 = nx ** 2 + ny ** 2 if round_screen else (nx ** 2) * 0.75 + (ny ** 2) * 0.6
    a = a * (1.0 - 0.18 * np.clip(r2, 0, 1.6) ** 1.4)[..., None]
    a = a + r.normal(0, 0.005, a.shape[:2])[..., None]
    return Image.fromarray((a.clip(0, 1) * 255 + 0.5).astype(np.uint8))


def save_jpeg(img, path):
    for q in (86, 84, 82, 80, 77, 74, 70, 65):
        img.save(path, "JPEG", quality=q, optimize=True, progressive=False, subsampling="4:2:0")
        if os.path.getsize(path) <= LIMIT:
            return q
    raise SystemExit(f"{path} still over 256 KB")


layout = {}
for size in ("show5", "show8", "spot"):
    g = json.load(open(os.path.join(OUT, f"geom_{size}.json")))
    W, H = g["res"]
    rs = size == "spot"
    e = {"res": [W, H], "x88": round(g["x88_px"], 1), "x108": round(g["x108_px"], 1)}
    for variant in ("idle", "playing"):
        img = finish(Image.open(os.path.join(OUT, f"raw_{size}_{variant}.png")), rs, 0.25 if variant == "playing" else 0.0)
        path = os.path.join(OUT, f"bg_{size}_{variant}.jpg")
        q = save_jpeg(img, path)
        e[f"bg_{variant}"] = {"file": os.path.basename(path), "quality": q, "bytes": os.path.getsize(path)}
    n = Image.open(os.path.join(OUT, f"raw_{size}_needle.png")).convert("RGBA")
    al = np.asarray(n)[..., 3]
    ys, xs = np.where(al > 2)
    x0, x1 = max(xs.min() - 2, 0), min(xs.max() + 3, W)
    y0, y1 = max(ys.min() - 2, 0), min(ys.max() + 3, H)
    sprite = n.crop((x0, y0, x1, y1))
    sp_path = os.path.join(OUT, f"needle_{size}.png")
    sprite.save(sp_path, optimize=True)
    anchor_x = g["needle_x_px"] - x0
    e["needle"] = {"file": os.path.basename(sp_path), "sprite_size": list(sprite.size), "anchor_x": round(anchor_x, 1), "top_y": int(y0), "bytes": os.path.getsize(sp_path)}
    cx0, cy0, cx1, cy1 = g["chalk_px"]
    e["station_list_box"] = [int(round(cx0)), int(round(cy0)), int(round(cx1)), int(round(cy1))]
    if rs:
        e["chalkboard_box"] = e["station_list_box"]
        e["station_list_box"] = [110, 330, 370, 412]
    e["dial_window_box"] = [int(round(v)) for v in g["dial_px"]]
    layout[size] = e

    for variant, freq in (("idle", 87.8), ("playing", 90.3)):
        pv = Image.open(os.path.join(OUT, f"bg_{size}_{variant}.jpg")).convert("RGBA")
        xf = g["x88_px"] + (freq - 88.0) / 20.0 * (g["x108_px"] - g["x88_px"])
        pv.alpha_composite(sprite, (int(round(xf - anchor_x)), int(y0)))
        ov = Image.new("RGBA", pv.size, (0, 0, 0, 0))
        d = ImageDraw.Draw(ov)
        if rs:
            fnt = ImageFont.truetype(FONT, 22)
            for i, bx in enumerate([(110, 330, 370, 368), (130, 376, 350, 412)]):
                d.rounded_rectangle(bx, 14, fill=(0, 0, 0, 150) if i else (30, 16, 4, 175))
                d.text((bx[0] + 16, (bx[1] + bx[3]) / 2), NAMES[i], font=fnt, fill=(255, 255, 255, 235), anchor="lm")
        else:
            band = (cy1 - cy0) / 4.0
            inset = max(4, int(band * 0.12))
            rh = int(band - 2 * inset)
            fnt = ImageFont.truetype(FONT, int(rh * 0.5))
            x0r, x1r = int(cx0 + inset * 2), int(cx1 - inset * 2)
            for i, nm in enumerate(NAMES):
                y = int(cy0 + i * band + inset)
                d.rounded_rectangle((x0r, y, x1r, y + rh), rh // 3, fill=(0, 0, 0, 150) if i else (40, 22, 6, 175))
                d.text((x0r + int(rh * 0.45), y + rh / 2), nm, font=fnt, fill=(255, 255, 255, 240), anchor="lm")
                if i == 0 and variant == "playing":
                    d.text((x1r - int(rh * 0.45), y + rh / 2), "playing", font=fnt, fill=(255, 205, 120, 235), anchor="rm")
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
print(json.dumps(layout, indent=1))
