# Radio Themes

TECHO5 Radio ships with **4 built-in themes** built from pre-rendered Blender artwork embedded in
the add-on binary (`assets/<theme>/`, ~2.6 MB total) and supports **user-supplied themes** read from
a configured library folder (`library.read`).

## How themes work within the TECHO5 API

Themes render on TECHO5's **`look1`** canvas API (`"looks": true` in `addon.json`), combining a
full-screen background image (`image.put`, drawn `cover`), positioned transparent sprite overlays
(`image` slots), `text` slots for the active station and track, and a tappable `list`/`button`
station list placed in each theme's station-list box.

### What a theme CAN do
- Display pre-rendered cabinet, faceplate, or custom artwork at the screen size reported in
  `hello`: Echo Show 5 (`960x480`), Echo Show 8 (`1280x800`), or Echo Spot (`480x480` round).
- Swap the full-screen background between idle and playing/buffering states (`bg_<size>_idle.jpg`
  vs `bg_<size>_playing.jpg`) under one image name (`bg_<theme>`).
- Move a transparent tuning needle sprite (`needle_<size>.png`) across the FM scale by updating
  its canvas slot position without re-uploading any image, and overlay a pressed preset key
  (`key_<size>_N.png`) or highlighted jukebox card (`card_<size>_<label>.png`) at its pixel box.
  User themes can move a needle of their own the same way, calibrated in `theme.json` to the FM
  scale painted on their background.
- Choose any of TECHO5's 11 shipped font families (`inter`, `museomoderno`, `exo`, `overpass`,
  `saira`, `comicneue`, `opensans`, `googlesansflex`, `gomono`, `antonio`, `c64`).
- Render readable text over textured 3D art: omitting an explicit hex color lets `look1` apply
  the device's theme ink with a soft dark translucent backing whenever the pixels behind fail
  4.5:1 WCAG contrast, and user themes may set explicit `#rrggbb` colors that pass 4.5:1 contrast.
- Place scrollable station lists and buttons anywhere outside reserved device zones and inside the
  Echo Spot's circular screen.

### What a theme CANNOT do
- **Skin or recolor buttons or chips:** `button` and `chip` controls always draw in the device's
  own dark translucent theme surfaces and enforce the device's minimum touch target height.
- **Make image slots tappable:** `image` slots do not emit `touch` events; tapping a preset key or
  jukebox card in the artwork is not possible, so station taps go through the paired station list
  buttons (`P1 · ...` on Push-Button, `A1 · ...` on Jukebox).
- **Cover reserved device areas:** No slot may overlap the top-center status pill on Echo Shows,
  the small clock overlay (`"face": {"time": true}`), the full-screen close button, or extend
  outside the Echo Spot's inscribed circle.
- **Exceed image and memory budgets:** Each encoded PNG or JPEG is capped at `256 KB` and
  `1280x800` pixels, and all uploaded images held by the add-on at once must decode to `<= 8 MB`
  of RAM. Built-in themes hold at most one active background (`<= 4.1 MB` decoded at `1280x800`)
  plus one or two small transparent sprites (`< 65 KB` decoded combined), and call `image.drop`
  before switching themes or when an overlay is no longer active.
- **Run continuous frame-by-frame animation:** `look1` scenes are rate-limited to at most 10
  updates/second and are designed for state-driven redraws only (station change, play/stop,
  metadata, settings). Built-in themes never redraw on a timer and defer redraws while the face is
  hidden for night mode or screen off.
- **Mimic a numeric keypad:** TECHO5's scene validator refuses layouts resembling a PIN pad, so
  preset and selection buttons always pair codes with descriptive station names.
- **Bend or rotate a needle:** a needle (built-in or user) slides left and right along a straight,
  evenly spaced `88`–`108` scale at one height; it cannot turn on a pivot, follow a curved dial,
  or use a scale that is not linear in frequency. A user theme has one needle picture for every
  screen size, drawn at its own pixel size.
- **Add preset keys or jukebox cards to a user theme:** user themes get a background, up to three
  panel images (`header`, `playing`, `idle`), and a needle; the pressed-key and lit-card overlays
  are drawn from the built-in themes' own art only.
- **Move the text or station buttons in a user theme freely:** their places come from the theme's
  `layout` (`classic`, `banner`, `split`, `marquee`, or `minimal`); a user theme picks the layout,
  font, colors, text sizes and pictures, and paints its art around them.

---

## Built-in themes

Set the `theme` setting to any built-in theme ID (or leave it blank for **Retro Dial Radio**).
Unknown or removed theme IDs fall back cleanly to `dial`.

### 1. Retro Dial Radio (`dial` — default)
- **Look:** Warm black-walnut cabinet with brass trim, woven hessian speaker cloth behind the
  station list, rotary knobs on Echo Shows, and an illuminated FM dial glass (`88`–`108`) that
  warms up when playing.
- **Font:** `overpass`.
- **Sprites & behavior:** Full-screen `bg_<size>_{idle,playing}.jpg` plus `needle_<size>.png`.
  The tuning needle slot is positioned from the active station's placed FM frequency (`dial.go`,
  using `station_N_dial`, a frequency token in the station name, or automatic gap-filling) via
  `x(f) = x88 + (f - 88) / 20 * (x108 - x88) - anchor_x` and `y = top_y`. Idle parks the needle at
  `88.0`. Switching stations while playing moves the needle slot without uploading any new images.

### 2. Push-Button Radio (`pushbutton`)
- **Look:** Mid-century brushed-metal tabletop radio resting on a walnut surface with a glowing FM
  dial window, perforated grille behind the station list, and 6 mechanical preset keys (`1`–`6`).
- **Font:** `saira`; the first six stations are labeled `P1 · <name>` through `P6 · <name>`.
- **Sprites & behavior:** `bg_<size>_{idle,playing}.jpg`, `needle_<size>.png` (placed with the
  same FM frequency formula, parking at `88.0` when idle), and `key_<size>_{1..6}.png`. When
  playing or buffering preset `N` (the `N`th station in the list, `N <= 6`), `key_<size>_N.png` is
  overlaid at `keys[N-1].box`; stopping playback or playing station 7+ drops `key_pushbutton`.

### 3. Jukebox (`jukebox`)
- **Look:** Mahogany-and-chrome diner jukebox ("Fairhaven Melody 100") with warm lighted arches,
  oxblood speaker cloth behind the station list, and a 10-card title-strip window (`A1`–`A5`,
  `B1`–`B5`).
- **Font:** `antonio`; the first ten stations are labeled `A1 · <name>` through `B5 · <name>`.
- **Sprites & behavior:** `bg_<size>_{idle,playing}.jpg` and `card_<size>_{A1..B5}.png`. When
  playing or buffering the `N`th station (`N <= 10`, ordered `A1..A5, B1..B5`), the matching card
  sprite is overlaid at `cards[N-1].box` if visible for that screen size. On Echo Spot, cards
  `A3`, `A4`, and `A5` are marked `"visible": false` in `layout.json` because they fall outside
  the circular screen and are skipped automatically. Stopping playback drops `card_jukebox`.

### 4. Treehouse Radio (`treehouse`)
- **Look:** Sunlit plank-wall treehouse shelf with a painted wooden toy radio ("Treetop Tunes"),
  felt owl and squirrel, forest view through the window, and a framed chalkboard behind the
  station list.
- **Font:** `comicneue`.
- **Sprites & behavior:** `bg_<size>_{idle,playing}.jpg` plus `needle_<size>.png`, positioned with
  the same FM frequency formula from `dial.go` and parking at `88.0` when idle.

---

## Screen-size adaptation

Every built-in theme ships tailored renders and exact pixel boxes in `assets/<theme>/layout.json`
for all three device sizes:

| Device | Size | Layout |
| --- | --- | --- |
| Echo Show 5 | `960x480` | Wide tabletop framing; Now Playing heading, subtitle, and 1-column station list sit inside each theme's `station_list_box` (`dial`/`pushbutton` grille `[480, 228, 896, 461]`, `jukebox` `[469, 240, 778, 458]`, `treehouse` chalkboard `[552, 130, 867, 379]`). |
| Echo Show 8 | `1280x800` | Native `1280x800` artwork (`<= 170 KB` per baseline JPEG, `~4.1 MB` decoded) with scaled `station_list_box` and sprite coordinates. |
| Echo Spot | `480x480` round | Circular crop with title/track in the upper arc below the small clock (`[110, 72, 370, 118]`) and the 1-column station list in `[110, 330, 370, 412]`, clearing both the top small clock and the bottom full-screen close button while staying strictly inside the inscribed circle. |

---

## Art pipeline

Each theme's source Blender project lives under `art/<theme>/`. Rendering needs Blender 5.3 (set
`BLENDER` to its binary if it is not in `~/.local/opt`) and one Python virtual environment with
Pillow and NumPy at `art/dial/.venv`, which every theme's scripts use
(`python3 -m venv art/dial/.venv && art/dial/.venv/bin/pip install pillow numpy`):

- `make_textures.py` — Generates procedural dial faces, smudges, title-strip cards, and chalkboard
  textures.
- `scene.py`, `realism.py` (and `pb_mats.py` where shared) — Build the 3D cabinet geometry,
  lighting, camera framing for `show5`/`show8`/`spot`, and Cycles materials, rendering raw frames
  into `art/<theme>/out/` (git-ignored).
- `post.py` — Crops/packs final JPEGs (`<= 256 KB`) and transparent PNG sprites, and writes
  `art/<theme>/out/layout.json` with exact pixel boxes, `x88`/`x108` calibration, and sprite
  anchors.
- `NOTES.md` — Design notes, calibration checks, and station-list box coordinates.
- `ASSETS.md` — Per-theme inventory of third-party CC0 textures and fonts.

Only the runtime files needed by the add-on (82 files total across the 4 themes, skipping
`visible: false` cards) are copied from `art/<theme>/out/` into the tracked `assets/<theme>/`
directory by running `./tools/sync-assets.sh` (driven by `assets/MANIFEST.txt`) and embedded into
the Go binary via `//go:embed`.

### Third-party CC0 assets

All third-party photographic textures and environment maps used by the Blender scenes are CC0 1.0
(public domain) from [Poly Haven](https://polyhaven.com/license):

| Asset | Used in | Author | URL | License |
| --- | --- | --- | --- | --- |
| Black Walnut Veneer 02 (`black_walnut_veneer_02`) | `dial`, `pushbutton`, `jukebox` | Jenelle van Heerden | https://polyhaven.com/a/black_walnut_veneer_02 | CC0 1.0 |
| Hessian 380 (`hessian_380`) | `dial`, `jukebox` | colormass / Rico Cilliers | https://polyhaven.com/a/hessian_380 | CC0 1.0 |
| Raw Plank Wall (`raw_plank_wall`) | `treehouse` | Dimitrios Savva | https://polyhaven.com/a/raw_plank_wall | CC0 1.0 |
| White Maple Veneer (`white_maple_veneer`) | `treehouse` | Jenelle van Heerden | https://polyhaven.com/a/white_maple_veneer | CC0 1.0 |
| Bark Brown 02 (`bark_brown_02`) | `treehouse` | Rob Tuytel | https://polyhaven.com/a/bark_brown_02 | CC0 1.0 |
| Polar Fleece (`polar_fleece`) | `treehouse` | colormass / Rico Cilliers | https://polyhaven.com/a/polar_fleece | CC0 1.0 |
| Ninomaru Teien (`forest.exr`, bundled in Blender) | `treehouse` | Greg Zaal | https://polyhaven.com/a/ninomaru_teien | CC0 1.0 |
| Studio HDRI (`interior.exr`, bundled in Blender) | `dial`, `pushbutton`, `jukebox` | Blender | https://www.blender.org/ | Bundled with Blender |

Rendered dial faces and title cards also use Lato (SIL OFL) and DejaVu fonts (free license). All
3D models, shaders, dial layouts, and fictional names ("Fairhaven", "Melody 100", "Treetop Tunes")
are original to this repository. See each `art/<theme>/ASSETS.md` for map-level details.

---

## User themes

Owners can add custom themes without writing code by placing folders with `theme.json` and
PNG/JPEG artwork in the folder assigned to the add-on's **`themes`** library. See
[README.md](README.md#user-themes) for the folder layout, schema, limits, and a complete example.

A user theme can:

- Use any full-screen background picture of its own (drawn `cover` on every screen size).
- Show a panel picture that changes between playing and stopped (`header`, `playing`, `idle`).
- Pick one of five layouts for the station name, track line, and station buttons, one of the
  shipped fonts, its own `#rrggbb` text colors (checked at 4.5:1 contrast), and text sizes.
- Move a tuning needle of its own along an FM scale painted on its background, placed by the playing
  station's frequency and parked at `88.0` when stopped, as the built-in dial does. Its `needle`
  block gives the picture and, for each screen size it supports, the pixel positions of the `88`
  and `108` marks and the needle's top (see
  [Adding a tuning needle](README.md#adding-a-tuning-needle)). A screen size without a block shows
  the theme without a needle.

Every user theme is checked strictly before it is used (the same `look1` checks as the built-in
themes, with the needle checked at every position from `88.0` to `108.0`); a theme that fails any
check falls back to **Retro Dial Radio** and **Test** names the reason.
