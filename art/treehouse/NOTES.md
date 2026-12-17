# Treehouse art (Blender, v1)

For a child's room, fun and welcoming to any child. A chunky painted wooden toy radio ("Treetop Tunes", an
invented label) sits on the shelf of a treehouse window in warm afternoon light:
- rounded coral body, cream front, a sky-blue ring round a wide dial (FM 88..108 in chunky colored numbers),
  a blue drilled speaker, a sunny-yellow and a teal knob, maple feet; paint rubbed to bare maple on a few edges;
- a felt owl perched on top, a felt squirrel peeking round the left side with its bushy tail up behind;
- leaves and branches outside (out of focus, sunlit), a string of colorful bunting flags along the top;
- a chalkboard hung beside the window, lower right, with tiny chalk doodles only in its corners (star,
  flower, heart), a chalk stick and an eraser on the shelf. The station list goes on the chalkboard.

States: `idle` = dial unlit (grayer cream). `playing` = the dial glows warm (plus a little light spill and
halation) and four small painted-wood music notes float round the radio.

## Files
- `th_layout.py`: shared layout constants (meters), the dial scale (U0/U1 = 88/108 on the plate).
- `make_textures.py`: the dial face (`tex/dial_face.png`) and chalkboard surface (`tex/chalk.png`).
- `scene.py`: builds the scene and renders one image. Variants `idle`, `playing`, `needle` (transparent
  needle sprite at 88.0 MHz with its shadow, shadow catcher).
- `realism.py`: the node helper shared with the other themes.
- `post.py`: vignette, grain, halation, JPEGs (<= 256 KB), needle sprites, `out/layout.json`, previews.
- `render_all.sh`: renders all nine images and runs `post.py`. `treehouse.blend` is the saved Show 8 scene.

## Needle (same method as the dial radio)
The dial faces the camera straight on, so frequency maps linearly to x:

    x(f) = x88 + (f - 88) / 20 * (x108 - x88)
    left = round(x(f) - anchor_x)
    top  = top_y

| size | x88 | x108 | anchor_x | top_y | sprite |
|---|---|---|---|---|---|
| show5 960x480 | 197.5 | 386.5 | 7.5 | 229 | 23x61 |
| show8 1280x800 | 233.0 | 505.4 | 11.0 | 386 | 32x85 |
| spot 480x480 | 135.6 | 282.0 | 6.6 | 210 | 19x49 |

The needle is left out of the backgrounds. It sits under the dial glass, so the glass gloss does not cover it.

## Station list area (the chalkboard surface, inside its frame)
- show5: 552,130 to 867,379
- show8: 742,242 to 1195,599
- spot: the board is at the right edge of the circle (398,138 to 634,324), so the rows sit low and centered
  as in the other themes: 110,330 to 370,412 (they cover the radio's knobs).

Dial window: show5 167,222 to 417,295; show8 189,373 to 550,479; spot 112,205 to 306,262.
The top-left 200x80 is plank wall (calm); the top-center 240x48 is plank wall with the bunting string
passing below it (on Show 5 the string reaches about y 45 at the pill's right end).

## Files and sizes
| file | bytes |
|---|---|
| bg_show5_idle / playing .jpg | 70,513 / 70,960 |
| bg_show8_idle / playing .jpg | 130,921 / 131,985 |
| bg_spot_idle / playing .jpg | 39,112 / 39,312 |
| needle_show5 / show8 / spot .png | 2,168 / 2,678 / 1,557 |

All JPEGs are quality 86.

## Render
- Cycles on GPU 0 only (`CUDA_VISIBLE_DEVICES=0`), OptiX device and OptiX denoiser, nice 10, 512 adaptive
  samples, AgX "Medium High Contrast", exposure -0.35.
- Camera: 100 mm lens, straight on, f/2.8 focused on the radio front. Frame width 1.08 m (Show 5),
  1.00 m (Show 8), 0.70 m (Spot, centered on the radio).
- Light: a warm low sun through the window (rim light on the toys, a sun patch on the shelf), a big warm
  room light from front left, a soft fill from the right, the forest HDRI outside.
- Times (wall clock), idle / playing / needle: show5 6.0 / 6.7 / 2.3 s, show8 10.0 / 10.8 / 2.7 s,
  spot 4.4 / 5.1 / 2.2 s. Whole set about 50 s.
- Fixes during the build: the first palette was given in sRGB-looking numbers as linear values, so
  everything came out pastel; the paint-wear mask covered too much of the radio; the felt sheen whitened
  the animals; the playing dial glow was too weak to tell from idle; the bunting was lowered to clear the
  Show 5 status pill; the Spot was reframed left so the squirrel is in the circle.
