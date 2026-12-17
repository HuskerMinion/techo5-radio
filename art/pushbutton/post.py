"""Post-process raw renders into the add-on's backgrounds, needle sprites and previews."""
import json
import os
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "out")
LIMIT = 256 * 1024
rng = np.random.default_rng(3)
FONT = "/usr/share/fonts/truetype/lato/Lato-Semibold.ttf"


def finish(img, round_screen=False, bloom=0.0):
    a = np.asarray(img.convert("RGB"), np.float32) / 255.0
    if bloom > 0:
        # soft halation around the lit dial and jewel (what a camera lens does with a glowing lamp)
        lum = a.max(axis=2)
        hi = np.clip((lum - 0.72) / 0.28, 0, 1)[..., None] * a
        hb = Image.fromarray((hi * 255).astype(np.uint8)).filter(ImageFilter.GaussianBlur(img.size[0] / 90))
        a = 1 - (1 - a) * (1 - bloom * np.asarray(hb, np.float32) / 255.0)
    h, w = a.shape[:2]
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx = (xx - w / 2) / (w / 2)
    ny = (yy - h / 2) / (h / 2)
    if round_screen:
        r2 = nx ** 2 + ny ** 2
    else:
        r2 = (nx ** 2) * 0.75 + (ny ** 2) * 0.6
    vig = 1.0 - 0.22 * np.clip(r2, 0, 1.6) ** 1.4
    a = a * vig[..., None]
    a = a + rng.normal(0, 0.006, a.shape[:2])[..., None]  # faint film grain
    return Image.fromarray((a.clip(0, 1) * 255 + 0.5).astype(np.uint8))


def save_jpeg(img, path):
    for q in (86, 84, 82, 80, 77, 74, 70, 65):
        img.save(path, "JPEG", quality=q, optimize=True, progressive=False, subsampling="4:2:0")
        if os.path.getsize(path) <= LIMIT:
            return q
    raise SystemExit(f"{path} still over 256 KB")


def rrect(d, box, r, fill):
    d.rounded_rectangle(box, r, fill=fill)


notes = {}
for size in ("show5", "show8", "spot"):
    g = json.load(open(os.path.join(OUT, f"geom_{size}.json")))
    W, H = g["res"]
    entry = {"res": [W, H], "x88": round(g["x88_px"], 1), "x108": round(g["x108_px"], 1)}
    for variant in ("idle", "playing"):
        raw = Image.open(os.path.join(OUT, f"raw_{size}_{variant}.png"))
        img = finish(raw, round_screen=(size == "spot"), bloom=0.35 if variant == "playing" else 0.0)
        path = os.path.join(OUT, f"bg_{size}_{variant}.jpg")
        q = save_jpeg(img, path)
        entry[f"bg_{variant}"] = {"quality": q, "bytes": os.path.getsize(path)}
    # needle sprite: crop the transparent render to its alpha bbox (+2 px)
    n = Image.open(os.path.join(OUT, f"raw_{size}_needle.png")).convert("RGBA")
    al = np.asarray(n)[..., 3]
    ys, xs = np.where(al > 2)
    x0, x1 = max(xs.min() - 2, 0), min(xs.max() + 3, W)
    y0, y1 = max(ys.min() - 2, 0), min(ys.max() + 3, H)
    sprite = n.crop((x0, y0, x1, y1))
    sp_path = os.path.join(OUT, f"needle_{size}.png")
    sprite.save(sp_path, optimize=True)
    anchor_x = g["needle_x_px"] - x0  # needle centerline inside the sprite
    entry["needle"] = {
        "sprite_size": list(sprite.size),
        "anchor_x": round(anchor_x, 1),
        "top_y": int(y0),
        "bytes": os.path.getsize(sp_path),
    }
    # pressed preset keys: crops of the "keys" render (playing light, all keys pressed in), feathered edges
    kraw = Image.open(os.path.join(OUT, f"raw_{size}_keys.png")).convert("RGB")
    kimg = finish(kraw, round_screen=(size == "spot"), bloom=0.35)
    entry["keys"] = []
    key_sprites = []
    for i, (kx0, ky0, kx1, ky1) in enumerate(g["key_boxes_px"]):
        box = (int(kx0), int(ky0), int(np.ceil(kx1)), int(np.ceil(ky1)))
        crop = kimg.crop(box).convert("RGBA")
        cw_, ch_ = crop.size
        a = np.full((ch_, cw_), 255, np.float32)
        for k in range(2):
            f = (k + 1) / 3.0
            a[k, :] = np.minimum(a[k, :], 255 * f); a[-1 - k, :] = np.minimum(a[-1 - k, :], 255 * f)
            a[:, k] = np.minimum(a[:, k], 255 * f); a[:, -1 - k] = np.minimum(a[:, -1 - k], 255 * f)
        crop.putalpha(Image.fromarray(a.astype(np.uint8)))
        kp = os.path.join(OUT, f"key_{size}_{i + 1}.png")
        crop.save(kp, optimize=True)
        key_sprites.append((crop, box))
        entry["keys"].append({"key": i + 1, "file": os.path.basename(kp), "box": list(box), "bytes": os.path.getsize(kp)})
    notes[size] = entry

    def place(bg, freq):
        x = g["x88_px"] + (freq - 88.0) / 20.0 * (g["x108_px"] - g["x88_px"])
        left = int(round(x - anchor_x))
        out = bg.convert("RGBA")
        out.alpha_composite(sprite, (left, int(y0)))
        return out

    for variant, freq in (("idle", 87.8), ("playing", 90.3)):
        bg = Image.open(os.path.join(OUT, f"bg_{size}_{variant}.jpg"))
        pv = place(bg, freq)
        if variant == "playing":
            pv.alpha_composite(key_sprites[0][0], key_sprites[0][1][:2])
        ov = Image.new("RGBA", pv.size, (0, 0, 0, 0))
        d = ImageDraw.Draw(ov)
        names = ["KEXP 90.3", "BBC Radio 6 Music", "SomaFM Groove Salad", "KCRW 89.9"]
        if size == "spot":
            fnt = ImageFont.truetype(FONT, 22)
            rows = [(110, 330, 370, 368), (130, 376, 350, 412)]
            for i, (bx) in enumerate(rows):
                fill = (0, 0, 0, 150) if i else (20, 12, 4, 170)
                rrect(d, bx, 14, fill)
                d.text((bx[0] + 16, (bx[1] + bx[3]) / 2), names[i], font=fnt, fill=(255, 255, 255, 235), anchor="lm")
        else:
            # four even rows across the perforated grille
            (gx0, gy0), (gx1, gy1) = g["grille_px"]
            band = (gy1 - gy0) / 4.0
            inset = max(4, int(band * 0.12))
            rh = int(band - 2 * inset)
            fnt = ImageFont.truetype(FONT, int(rh * 0.5))
            x0r, x1r = int(gx0 + inset * 2), int(gx1 - inset * 2)
            for i, nm in enumerate(names):
                y = int(gy0 + i * band + inset)
                fill = (0, 0, 0, 165) if i else (30, 16, 4, 185)
                rrect(d, (x0r, y, x1r, y + rh), rh // 3, fill)
                d.text((x0r + int(rh * 0.45), y + rh / 2), nm, font=fnt, fill=(255, 255, 255, 240), anchor="lm")
                if i == 0 and variant == "playing":
                    d.text((x1r - int(rh * 0.45), y + rh / 2), "playing", font=fnt, fill=(255, 196, 120, 230), anchor="rm")
            # status pill and clock area mocks
            pw, ph = int(W * 0.25 * 0.8), int(H * 0.1 * 0.7)
            rrect(d, (W // 2 - pw // 2, 8, W // 2 + pw // 2, 8 + ph), ph // 2, (0, 0, 0, 120))
            sf = ImageFont.truetype(FONT, int(ph * 0.55))
            d.text((W // 2, 8 + ph / 2), "Wi-Fi  ·  Radio", font=sf, fill=(255, 255, 255, 220), anchor="mm")
            cf = ImageFont.truetype(FONT, int(H * 0.075))
            d.text((int(W * 0.03), int(H * 0.02)), "7:42", font=cf, fill=(255, 255, 255, 235), anchor="la")
        pv.alpha_composite(ov)
        if size == "spot":
            mask = Image.new("L", pv.size, 0)
            ImageDraw.Draw(mask).ellipse((0, 0, W - 1, H - 1), fill=255)
            black = Image.new("RGBA", pv.size, (0, 0, 0, 255))
            pv = Image.composite(pv, black, mask)
        pv.convert("RGB").save(os.path.join(OUT, f"preview_{size}_{variant}.png"), optimize=True)

json.dump(notes, open(os.path.join(OUT, "layout.json"), "w"), indent=1)
print(json.dumps(notes, indent=1))
