# Push-button radio art (Blender, v1)

The radio is an original late-1950s tabletop design by the invented maker "Fairhaven", the same family
as the dial radio. It has:
- a glossy seafoam Bakelite-style case;
- a brushed-aluminum upper faceplate with a chrome beltline that wraps the front;
- a black-glass dial whose cream print glows amber when playing, with the same FM 88–108 scale and needle as the dial radio;
- six chunky piano-style preset keys with chrome caps and ivory faces, in a chrome-framed slot;
- a perforated metal speaker grille in the lower right, where the station list goes.

Wear is light: rubbed case edges, dust in seams and recesses, slight pitting and haze on the chrome, and
worn printed key numbers. The radio sits on a dark walnut table in front of a soft-focus backdrop.

Files:
- `scene.py`: builds the scene and renders one image. Variants: `idle`, `playing`, `needle` and `keys`.
- `pb_mats.py`: the case, chrome, brushed aluminum, perforated grille and ivory materials.
- `realism.py`: shared with the dial radio (glass, wood, worn paint).
- `make_textures.py`: the dial print.
- `post.py` and `render_all.sh`: same pipeline as the dial radio.

## Needle (same method as the dial radio)
The needle sits under the glass and moves linearly from 88 to 108 MHz:

    x(f) = x88 + (f - 88) / 20 * (x108 - x88)
    left = round(x(f) - anchor_x)
    top  = top_y

| size | x88 | x108 | anchor_x | top_y | sprite |
|---|---|---|---|---|---|
| show5 960x480 | 164.1 | 795.9 | 12.1 | 93 | 28x110 |
| show8 1280x800 | 218.7 | 1061.3 | 15.7 | 228 | 37x145 |
| spot 480x480 | 85.0 | 444.3 | 8.0 | 155 | 18x65 |

The dial geometry and the Show cameras are the same as the dial radio, so x88 and x108 on the Shows are
identical. The Spot is framed a little wider (0.58 m, centered slightly left) to fit the keys inside the circle.

## Preset keys
Files: `key_<size>_<1..6>.png`, opaque crops with 2 px feathered edges. Each shows that key PRESSED IN,
in playing light. To show station N as pressed, paste `key_<size>_N.png` at its box's top-left
(x0, y0), over the playing background.

| size | key boxes x0,y0,x1,y1 (1..6) |
|---|---|
| show5 | 69,296,131,388 · 130,296,192,388 · 191,296,253,388 · 252,296,314,388 · 313,296,375,388 · 374,296,437,388 |
| show8 | 92,498,174,621 · 173,498,256,621 · 255,498,337,621 · 336,498,419,621 · 418,498,500,621 · 499,498,582,621 |
| spot | 31,272,66,325 · 65,272,101,325 · 100,272,136,325 · 135,272,171,325 · 170,272,206,325 · 205,272,241,325 |

How a pressed key maps to the playing station (also in layout.json as `key_mapping`):
- Key N is preset N, which is the Nth saved station in the list order.
- When the playing station is preset N, paste `key_<size>_N.png` at `keys[N-1].box` (its top-left x0, y0) over `bg_<size>_playing.jpg`.
- No key is pressed when the playing station is not one of the first six, and none in idle.
- In the v1 preview images the pressed key is hard to see (key 1 for KEXP). The sprite is correct, so the code should paste it as described above.

On the Spot, key 1 sits near the circle's edge.

## Station list area
The perforated grille, inside its chrome frame:
- show5: 480,228 to 896,461
- show8: 640,408 to 1195,718

The top-left 200x80 and the top-center 240x48 fall on plain case, faceplate or backdrop.

## Files and sizes
| file | bytes |
|---|---|
| bg_show5_idle / playing .jpg | 84,194 / 88,601 |
| bg_show8_idle / playing .jpg | 158,269 / 164,139 |
| bg_spot_idle / playing .jpg | 36,121 / 37,717 |
| needle_show5 / show8 / spot .png | 3,561 / 4,922 / 2,394 |
| key_*.png | about 9 KB (Show 5), 15 KB (Show 8), 3 KB (Spot) each |

All JPEGs are quality 86.

## Render
- Cycles on GPU 0 only, OptiX device and OptiX denoiser, nice 10, 512 adaptive samples, AgX "Medium High Contrast".
- Camera: 100 mm lens, straight on, depth of field at f/2.8.
- Render times per size (idle / playing / needle / keys): show5 8.8 / 8.9 / 1.7 / 8.6 s, show8 16.1 / 16.2 / 2.2 / 16.0 s, spot 4.9 / 4.9 / 1.4 / 4.9 s. The whole set takes about 95 s.
- Fixes during the build:
  - A boolean cut for the key slot broke the case mesh into a stray dark wedge, so the slot is a dark plate on the face instead.
  - The fill light is hidden from reflections.
  - The key light is large and soft.
