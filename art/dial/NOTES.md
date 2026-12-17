# Retro Dial Radio art (Blender, v3 realism pass)

An original 1950s walnut tabletop radio (invented maker name "Fairhaven"), rendered in Blender 5.3.1 Cycles.
The images are built from these files:

- `make_textures.py`: PIL/numpy. Draws the printed FM dial (2730x390, 88 to 108 MHz at u = 0.10 to 0.90), the backlight falloff and the tileable speaker-cloth weave.
- `scene.py`: builds the scene and renders one image. Arguments: `--size show5|show8|spot`, `--variant idle|playing|needle`, `--samples`, `--freq`, `--out`.
- `render_all.sh`: renders all nine raw images, saves `radio_dial.blend`, then runs `post.py`.
- `realism.py` (v3): material builders that `scene.py` runs in place of the v2 procedural ones. They add the photographed walnut and cloth, worn lacquer on the corners and edges, dust in the recesses, tarnished brass, worn Bakelite rims, glass smudges and rubbed paint on the labels. Assets and licenses are listed in ASSETS.md.
- `scene_v2.py`, `post_v2.py` and `out/v2/`: the v2 version, kept for comparison.
- `post.py`: adds a light vignette and film grain, exports the JPEGs (stepping quality down if a file goes over 256 KB), crops the needle sprites and makes the previews (`out/layout.json`).

## Files (out/)

| file | size | bytes |
|---|---|---|
| bg_show5_idle.jpg / _playing.jpg | 960x480 | 74,125 / 77,011 |
| bg_show8_idle.jpg / _playing.jpg | 1280x800 | 134,833 / 138,798 |
| bg_spot_idle.jpg / _playing.jpg | 480x480 | 32,594 / 33,461 |
| needle_show5.png | 21x109 RGBA | 2,626 |
| needle_show8.png | 26x144 RGBA | 3,603 |
| needle_spot.png | 14x67 RGBA | 1,631 |

All JPEGs are quality 86 and well under the 256 KB limit. In the backgrounds the needle is left out.
`idle` = dial unlit (room light only) and pilot jewel dark. `playing` = dial backlit in warm amber and the jewel lit.

## Placing the needle

The dial glass faces the camera straight on, so frequency maps linearly to x:

    x(f) = x88 + (f - 88) / 20 * (x108 - x88)
    sprite_left = round(x(f) - anchor_x)
    sprite_top  = top_y

| size | x88 px | x108 px | anchor_x | top_y | sprite |
|---|---|---|---|---|---|
| show5 960x480 | 164.1 | 795.9 | 12.1 | 93 | 21x109 |
| show8 1280x800 | 218.7 | 1061.3 | 14.7 | 228 | 26x144 |
| spot 480x480 | 54.0 | 426.0 | 8.0 | 169 | 14x67 |

`anchor_x` is the needle's centerline inside the sprite. The sprite holds the needle and its soft shadow
on the dial (shadow catcher). The glass reflection does not cover the needle sprite.

## Layout boxes (px, top-left to bottom-right)

| size | dial window | speaker cloth (inside brass frame) |
|---|---|---|
| show5 | (71,80) to (889,208) | (480,228) to (896,461) |
| show8 | (95,210) to (1185,381) | (640,408) to (1195,718) |
| spot | (0,163) to (480,238), clipped by the circle | (240,250) to (480,387) |

Three slim brass rods split the cloth into four equal bands. The preview puts one station row in each band,
so the rods work as row dividers. The top-left 200x80 px is calm wood (Show 5) or dark wall (Show 8),
and the top-center 240x48 px holds no detail.

## Render settings

- Cycles on GPU 0 only (`CUDA_VISIBLE_DEVICES=0`, RTX 5060 Ti), OptiX device and OptiX denoiser, at nice 10.
- 512 adaptive samples, AgX view, "Medium High Contrast" look.
- Camera: 100 mm lens, straight on, depth of field at f/2.8 focused on the front panel (the backdrop and table go soft, the dial stays sharp). Frame width 0.66 m (Show 5 and Show 8) or 0.56 m (Spot).
- Lighting: key softbox top-left, cool fill on the right, rim light from behind, a warm spot making a soft pool of light on the backdrop, and a dim interior.exr world. The dial glass has a faint diagonal "window" glint that is brighter where the glass is smudged.
- In `playing`, the dial's own room-lit cream is dimmed so the amber backlight dominates, and the print blocks the light, so it keeps its contrast. Warm light spills from the dial, and `post.py` adds a soft lens halation (bloom) around the glow.
- Render times for v3 (wall clock, scene build included): show5 11.0 / 12.2 / 2.9 s, show8 17.6 / 17.9 / 3.5 s, spot 6.8 / 6.8 / 2.3 s (idle / playing / needle). The whole set takes about 1.5 minutes of GPU time. After a Blender restart, the first render with the AO-node shaders spends about 2 minutes compiling OptiX kernels, once.
- The dial geometry and cameras did not change from v2, so x88, x108, anchor_x and top_y are identical.
