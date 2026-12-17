# Radio for TECHO5

A TECHO5 add-on that turns an Echo Show or Echo Spot into a dedicated, themed radio player using
a home face (`face1`, `look1`), the device's built-in radio (`radio1`), and optional user-supplied
themes loaded from a library folder (`library1`).

Choose **Radio** under **Clock style** so the device rests on it instead of the clock: a themed
radio faceplate shows the current station (plus artist and song title when reported by the built-in
radio) above tappable station tiles. Tap a station to play it; tap the playing station to stop it.

The add-on declares TECHO5's small clock overlay (`"face": {"time": true}`), so the time stays
visible in the device's 12- or 24-hour format without adding a device setting. All audio decoding
is handled by the device itself.

## Themes

TECHO5 Radio defaults to the **Retro Dial Radio** (`dial`) theme and ships **4 built-in themes**
rendered in Blender and embedded in the add-on binary (tailored to Echo Show 5 `960x480`, Echo
Show 8 `1280x800`, and Echo Spot `480x480` round, with state-driven redraws only):

- `dial` — **Retro Dial Radio** *(default)*: walnut cabinet, woven speaker cloth, backlit FM scale (`88`–`108`) with a moving red tuning needle positioned by each station's placed frequency
- `pushbutton` — **Push-Button Radio**: brushed metal faceplate, FM tuning needle, and 6 mechanical preset keys (`P1`–`P6`) that depress when presets 1–6 play
- `jukebox` — **Jukebox**: mahogany-and-chrome diner jukebox with warm dome lighting and 10 selection-strip cards (`A1`–`A5`, `B1`–`B5`) that highlight the playing station
- `treehouse` — **Treehouse Radio**: sunlit wooden treehouse shelf, toy radio with moving FM tuning needle, felt woodland friends, and a chalkboard station list

See [THEMES.md](THEMES.md) for full descriptions of each built-in theme, the Blender art pipeline
and CC0 asset credits, and what the TECHO5 `look1` API allows and does not allow.

## User themes

You can add your own themes without writing code by assigning a network-share folder to the
add-on's **`themes`** library use (`library.read`) on the device's setup page, then setting the
`theme` setting to a theme folder's name.

Each user theme is a subfolder inside that library containing `theme.json` plus optional PNG or
JPEG images:

```text
themes/
  midnight-vinyl/
    theme.json
    bg.png
    on_air.png
    standby.png
    needle.png
```

### Example `theme.json`

```json
{
  "name": "Midnight Vinyl",
  "layout": "banner",
  "font": "saira",
  "colors": {
    "title": "#f5e6c8",
    "subtitle": "#b8d0f0",
    "ground": "#121620"
  },
  "text_sizes": {
    "title": "title",
    "subtitle": "body"
  },
  "images": {
    "background": "bg.png",
    "playing": "on_air.png",
    "idle": "standby.png"
  },
  "needle": {
    "image": "needle.png",
    "anchor_x": 7,
    "show5": {"x88": 255, "x108": 705, "y": 289},
    "show8": {"x88": 340, "x108": 940, "y": 465},
    "spot": {"x88": 60, "x108": 420, "y": 279}
  }
}
```

### Format reference and validation limits

- **`layout`** *(required)*: one of `"classic"`, `"banner"`, `"split"`, `"marquee"`, or `"minimal"`.
  Every layout automatically adapts to Echo Show 5/8 and Echo Spot (staying inside the Spot circle
  and clear of the status pill and small clock).
- **`name`** *(optional)*: display name shown in logs and **Test** output (up to 40 characters).
- **`font`** *(optional)*: one of TECHO5's shipped fonts (`""`, `inter`, `museomoderno`, `exo`,
  `overpass`, `saira`, `comicneue`, `opensans`, `googlesansflex`, `gomono`, `antonio`, `c64`).
- **`colors`** *(optional)*: `#rrggbb` hex values for `title`, `subtitle`, and `ground` (backdrop
  fallback color for contrast checks). Explicit text colors must meet TECHO5's **4.5:1 WCAG
  contrast** ratio against the background pixels behind the text slot; omit a color to let the
  device choose a readable fallback automatically.
- **`text_sizes`** *(optional)*: `title` and `subtitle` sizes from `small`, `body`, `title`, `huge`.
- **`images`** *(optional)*: plain file names in the theme folder (no subdirectories or `..`),
  `.png`, `.jpg`, or `.jpeg` only, for up to 4 roles: `background` (full-screen cover backdrop),
  `header` (static banner/artwork), `playing` (shown when playing or buffering), and `idle` (shown
  when stopped).
- **`needle`** *(optional)*: a tuning needle that moves along an FM scale painted on your background,
  the way the built-in Retro Dial's needle does (see [Adding a tuning needle](#adding-a-tuning-needle)).
- **Strict limits:** `theme.json` <= 16 KB (unknown fields are rejected), at most 16 files in a
  theme folder, each image (the needle included) <= 256 KB encoded and <= `1280x800` pixels, and all
  images in the theme combined <= `8 MB` decoded in RAM.
- **Safe fallback:** If the library is unreachable, the folder is missing, or any validation check
  fails, the add-on logs the exact reason, reports it in **Test** (and on the idle status line),
  and falls back cleanly to the built-in **Retro Dial Radio** theme.

### Adding a tuning needle

Paint an FM scale (`88` to `108`, left to right, in a straight line) into your background, save the
needle as its own small picture (a transparent PNG works best), and tell the add-on where the scale
sits on each screen size. The needle then moves to the playing station's place on the dial (its
`station_N_dial` setting, a frequency in its name such as `KEXP 90.3`, or a free spot picked for it,
exactly as on the built-in dial) and parks at `88.0` when nothing is playing. Changing stations only
moves the needle; no picture is sent again.

```json
"needle": {
  "image": "needle.png",
  "anchor_x": 7,
  "show5": {"x88": 255, "x108": 705, "y": 289},
  "show8": {"x88": 340, "x108": 940, "y": 465},
  "spot": {"x88": 60, "x108": 420, "y": 279}
}
```

- **`image`** *(required)*: the needle picture, a plain `.png`, `.jpg`, or `.jpeg` file name in the
  theme folder, under the same limits as the other images (it counts toward the 16 files and the
  `8 MB` budget). It is drawn at its own pixel size, one picture for every screen size.
- **`show5`**, **`show8`**, **`spot`**: where the scale sits on each screen, in whole pixels of that
  screen: Echo Show 5 `960x480`, Echo Show 8 `1280x800`, Echo Spot `480x480`. Each block needs all
  three numbers:
  - `x88`: the x position of the `88` mark,
  - `x108`: the x position of the `108` mark (to the right of `x88`),
  - `y`: where the needle's top edge goes.

  Leave out a size you have not calibrated: on that screen the theme works without a needle, and
  **Test** says so. The Skylight Calendar uses the `show8` numbers (its wider screen may put the
  needle slightly off your marks).
- **`anchor_x`** *(optional)*: which column of the needle picture points at the frequency, counted
  in pixels from its left edge. Leave it out for the middle (half the picture's width).

**Finding the numbers.** Your background is scaled to cover the whole screen and cropped evenly at
the edges that do not fit, so measure on a copy at the screen's own size:

1. In an image editor (GIMP, Krita, Paint.NET, Photoshop, or anything that shows the pointer's pixel
   position), scale a copy of the background until it covers the screen, then crop the middle to
   the screen size. A `1280x800` picture becomes `960x600` cropped to `960x480` for the Echo Show 5
   (60 px off the top and bottom), stays as it is for the Echo Show 8, and becomes `768x480` cropped
   to `480x480` for the Echo Spot (144 px off each side). If you painted a background at the
   screen's size, use it as is.
2. Point at the `88` mark and read its x: that is `x88`. Do the same at the `108` mark for `x108`.
3. Pick the y where the needle's top should sit, usually the top of the scale.
4. Repeat for each screen size you want a needle on, then press **Test**.

**What is checked.** `x88` must be left of `x108`, all numbers inside the screen, and the needle
picture must stay on screen at every position from `88.0` to `108.0`. Across that whole path it
must also stay clear of the device's own areas, the status pill (top center on the Shows) and the
small clock (top left on the Shows, top center on the Spot), and inside the Spot's circle. A needle
that breaks any of these makes the theme fall back to **Retro Dial Radio**, with the reason in
**Test** (for example `needle.show8 fails display validation between 88.0 and 108.0: bad_request:
slot "slot_needle" overlaps the device's status pill`). The needle is drawn under the station name,
the track line, and the station buttons, whose places come from your `layout`, so paint the scale
where your layout leaves the background showing.

## Stations

- **Default (device Radio list):** By default, the tiles mirror the stations on the device's own
  Radio page (favorites, saved, and nearby) through `radio.list`, played via `radio.play` /
  `radio.stop` and kept in sync through `radio.state`.
- **Custom stream list (settings):** Configuring one or more custom stations in the add-on's
  settings (name, `http://` or `https://` stream URL, and optional FM dial position `88.0`–`108.0`)
  replaces the device list on the face. Custom streams are validated before use and played through
  the device's built-in audio player (`media.play` / `media.stop`), while `face1` keeps the home
  face on screen over Now Playing. Clearing all custom entries returns to the device's own Radio
  list.
- **FM dial placement:** Every station is placed on the `88.0`–`108.0` FM band using its
  `station_N_dial` setting if set, otherwise an FM frequency token in its name (such as `90.3` in
  `KEXP 90.3` or `97.1` in `Hot 97.1 FM`), and otherwise automatically in the largest open gap
  (staying clear of placed stations and nudging overlapping marks apart).

## Install

Install **Radio** (`techo5-radio`) from TECHO5's add-on catalog on the device's setup page.

- **Supported devices:** Echo Shows (`960x480` and `1280x800`) and Echo Spot (`480x480` round).
  Not available on Echo Dots or other headless devices. The Skylight Calendar (`1920x1080`) gets
  the Echo Show 8 art as it is, not adjusted for its wider screen: the art is cropped a little at
  the top and bottom, so the needle, keys and station list may sit slightly off the drawn parts.
- **Capabilities:** `commands`, `library.read`, `media`, `radio.control`, `screen`, `screen.face`,
  `settings`
- **Manifest features:** `"looks": true`, `"face": {"time": true}`, library use `"themes"`
- **Catalog requires:** `api1`, `screen1`, `face1`, `look1`, `radio1`, `library1`
- **Resources:** a memory budget of 32 MB (`memory_mb`; it uses about 6-11 MB with the built-in
  themes and about 24 MB at most while loading a large user theme, needle included), unprivileged (`root: false`),
  no open ports. It keeps no files of its own: the only flash writes are a few lines in its own
  bounded log (a start line, and a line when something fails), and the settings, which the daemon
  saves when you press **Save**.

Once installed, open **Settings → Clock style** on the device (or the Clock style select in Home
Assistant) and pick **Radio** to rest on the radio face. You can also open it anytime from the
**Add-ons** tab in the drawer.

## Settings

All fields are optional. Leave `theme` blank for **Retro Dial Radio**, and leave station fields
blank to use the device's own Radio page list.

| Setting | Description |
| --- | --- |
| `theme` | Built-in theme ID (`dial`, `pushbutton`, `jukebox`, `treehouse`) or a folder name inside the `themes` library |
| `station_1_name` … `station_5_name` | Tile label (up to 40 characters; defaults to the stream host if omitted) |
| `station_1_url` … `station_5_url` | `http://` or `https://` stream URL (up to 1024 characters) |
| `station_1_dial` … `station_5_dial` | Optional FM frequency `88.0`–`108.0` to place the station on the dial; leave empty to use a frequency in its name or a free spot |

Press **Test** on the add-on's setup card to validate the selected theme (including user theme JSON,
images, contrast, and budget), custom stream URLs, and dial positions before saving. Non-`http`/`https`
schemes (`ftp://`, `file://`, `javascript:`), missing hosts, invalid ports, spaces or control
characters, `localhost`, loopback (`127.0.0.0/8`, `::1`), link-local (`169.254.0.0/16`),
multicast, and unspecified addresses are refused.

## Home Assistant & voice commands

The add-on exposes two commands through `esphome.<device>_addon_command`:

- `play` (`args`: `{"station": "<name>"}`) — matches a station in the active list by exact name,
  then unique case-insensitive prefix or substring, and starts it.
- `stop` (no arguments; also gets a `button.<device>_addon_techo5_radio_stop` entity) — stops the
  currently playing station or stream.

To trigger a station by voice ("play <station>"), add a Home Assistant sentence-trigger automation
that calls `esphome.<device>_addon_command`:

```yaml
trigger:
  - platform: conversation
    command:
      - "play radio {station}"
action:
  - action: esphome.kitchen_addon_command
    data:
      addon: techo5-radio
      command: play
      args: '{"station": "{{ trigger.slots.station }}"}'
    response_variable: answer
  - set_conversation_response: "{{ answer.text }}"
```

## Try it without a device

Build the binary and run it against TECHO5's fake daemon:

```
go build -o techo5-radio .
cd ../techo5/echod
go run ./cmd/techo5-addon-fake \
  -manifest ../../techo5-radio/addon.json \
  -png /tmp/radio.png \
  -- ../../techo5-radio/techo5-radio
```

Pass `-family spot` for Echo Spot (`480x480` round), `-size show8|show5|spot` to choose the screen
the PNG is drawn for, or `-library themes=/path/to/your/themes` to test custom user themes. The fake
always tells the add-on a Show is `960x480` (`-size` changes only the drawing), so the Echo Show 8
art is not used on the wire; the tests check the `1280x800` layouts. Interactive commands in
`techo5-addon-fake`:

- `face shown` — draw the home face to `/tmp/radio-face.png` (and `face night` / `face off` to
  test redraw deferral)
- `settings {"theme":"jukebox"}` — switch themes live (`dial`, `pushbutton`, `jukebox`,
  `treehouse`, or a user theme folder name)
- `touch st_0 page` — tap the first station tile (tap again to stop; watch the dial needle move or
  preset key depress)
- `radio play KEXP`, `radio artist Eagles`, `radio title Take It Easy`, `radio stop` — simulate
  built-in radio playback and metadata updates
- `settings {"station_1_name":"Jazz FM","station_1_url":"https://stream.example.org/jazz.mp3"}` —
  switch to a custom station list live
- `test {"theme":"midnight-vinyl"}` — validate a user theme and custom URLs before saving
- `command play {"station":"kexp"}` / `command stop` — test Home Assistant commands

## Build & test

The tracked pre-rendered art in `assets/` is embedded into the binary with `go:embed`. When
re-rendering artwork under `art/<theme>/out/`, sync the needed runtime files into `assets/` first:

```
./tools/sync-assets.sh
```

Run the unit tests (including all four built-in themes across all three screen sizes, needle
placement formula, preset key and jukebox card mapping, removed-theme fallback, user theme
loading/fallback, user theme needles, and the wire-level fake daemon test):

```
go test -race ./...
```

Build release binaries for Echo devices (or run `./build.sh`):

```
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o techo5-radio-arm64 .
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o techo5-radio-arm .
```

## License

MIT
