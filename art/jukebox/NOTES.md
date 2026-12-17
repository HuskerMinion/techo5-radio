# Jukebox art (Blender, v1)

An original 1950s-style jukebox front by the invented maker "Fairhaven" ("Melody 100"), standing in a diner.
Not a replica of any real model. It has:
- a mahogany hood around a lit arch of fluted colored glass (nine segments: blue, green, amber, ruby, gold),
  with chrome ribs, a concentric chrome arc and a chrome half-rosette, lit from two lamps behind;
- a ruby lacquered front panel with a chrome sill, the "Fairhaven" chrome script and a lower chrome trim;
- glowing bubble tubes (orange to red liquid, rising bubbles) in chrome channels on the two pilasters;
- a chrome-framed title-strip window with ten selection cards, A1..A5 and B1..B5 (invented titles);
- a chrome-framed speaker grille (dark oxblood cloth, three chrome bars making four bands) for the station list;
- a row of ten ivory selector buttons (seen on Show 8 and Spot).
Wear is light: rubbed lacquer edges, dust in seams, pitting and haze on the chrome, smudges and a soft
window glint on the title-window glass. Backdrop: an out-of-focus diner wall (cream, red band, mint tile),
blurred pendant lamps and neon, a counter edge.

States: `idle` = arch, tubes and card lamps low (glass dark, about 10 % lamp level).
`playing` = arch, tubes and cards fully lit, warm spill on the cabinet, plus a soft halation in post.

## Files
- `jb_layout.py`: shared layout constants (meters) and card positions.
- `make_textures.py`: draws the title-card rack (`tex/rack_col.png`) and its mask (`tex/rack_mask.png`:
  R = card paper, G = the selection ring around each card).
- `scene.py`: builds the scene and renders one image. Variants: `idle`, `playing`, `select` (playing
  light with every card lit as selected, cropped per card in post).
- `realism.py` (from the dial radio) and `pb_mats.py` (from the push-button radio): wood, chrome, lacquer, ivory.
- `post.py`: vignette, grain, halation, JPEG export (<= 256 KB), card sprites, `out/layout.json`, previews.
- `render_all.sh`: renders everything (9 images) and runs `post.py`. `jukebox.blend` is the saved Show 8 scene.

## Selection card sprite (the moving part)
Files `card_<size>_<label>.png`: the card lit brightly with a glowing red-orange selection ring around it,
an opaque crop with 2 px feathered edges. When station N is playing, paste card N (order A1..A5, B1..B5)
at its box's top-left over `bg_<size>_playing.jpg`. No card in idle. Also in `layout.json` as `cards`.

| size | A1..A5 boxes (x0,y0,x1,y1) | B1..B5 boxes |
|---|---|---|
| show5 | x 185..298; y 243-287, 285-328, 327-370, 369-412, 411-454 | x 301..414; same rows |
| show8 | x 215..377; y 380-441, 440-502, 500-562, 561-622, 621-683 | x 382..544; same rows |
| spot | A1 12,212,99,245 · A2 12,244,99,278 (A3..A5 off the round screen) | x 102..189; y 212-245, 244-278, 276-310, 309-342, 341-375 |

On the Spot, A3, A4 and A5 fall outside the circle and have no sprite (`visible: false`).

## Station list area
The grille inside its chrome frame. The three chrome bars split it into four equal bands, so one row fits
in each band (as in the previews):
- show5: 469,240 to 778,458
- show8: 625,374 to 1069,688
- spot: the grille runs past the circle, so the rows sit low and centered as in the other themes:
  110,330 to 370,412 (grille itself 232,209 to 470,378).

The title window: show5 182,240 to 416,458; show8 211,374 to 548,688. Top-left 200x80 is out-of-focus
wall; the top-center 240x48 is wall above the hood (the hood crown is at y 47 on Show 5, y 96 on Show 8).

## Files and sizes
| file | bytes |
|---|---|
| bg_show5_idle / playing .jpg | 76,020 / 77,195 |
| bg_show8_idle / playing .jpg | 155,996 / 157,801 |
| bg_spot_idle / playing .jpg | 41,371 / 41,644 |
| card_show5_*.png | about 8 KB each (113x44) |
| card_show8_*.png | about 15.5 KB each (162x61) |
| card_spot_*.png | about 5 KB each (87x33) |

All JPEGs are quality 86.

## Render
- Cycles on GPU 0 only (`CUDA_VISIBLE_DEVICES=0`), OptiX device and OptiX denoiser, nice 10, 512 adaptive
  samples, AgX "Medium High Contrast".
- Camera: 100 mm lens, straight on, f/2.0 focused on the front panel. Frame width 1.08 m (Show 5),
  1.00 m (Show 8), 0.70 m (Spot).
- Times (wall clock, scene build included), idle / playing / select: show5 11.8 / 20.0 / 34.3 s,
  show8 24.3 / 17.9 / 17.0 s, spot 8.7 / 8.4 / 8.2 s (the GPU was shared, so the times vary). Whole set
  about 2.5 minutes.
- Fixes during the build: the camera matrix was not updated before projecting the boxes (fixed with a
  view-layer update); the cutter for the window and grille left a 3 mm skin of the front panel over them;
  a smooth-shaded cylinder rosette rendered as a ball (now a bevelled half-disc); the arch and tubes were
  blown out to pastel at first; idle needed darker unlit glass to read as "off".
