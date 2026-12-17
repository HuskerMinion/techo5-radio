package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

//go:embed assets/dial assets/pushbutton assets/jukebox assets/treehouse
var themeAssets embed.FS

const (
	defaultThemeID = "dial"

	slotNeedleID   = "slot_needle"
	slotKeyID      = "slot_key"
	slotCardID     = "slot_card"
	slotStationsID = "slot_stations"
)

// ScreenSpec describes the target display geometry reported in hello.
type ScreenSpec struct {
	Family string
	Width  int
	Height int
	Round  bool
}

func screenSpecForDevice(dev addonapi.Device) ScreenSpec {
	round := dev.Family == "spot"
	w, h := dev.Width, dev.Height
	if w <= 0 || h <= 0 {
		if round {
			w, h = 480, 480
		} else {
			w, h = 960, 480
		}
	}
	return ScreenSpec{
		Family: dev.Family,
		Width:  w,
		Height: h,
		Round:  round,
	}
}

func (s ScreenSpec) sizeKey() string {
	if s.Round {
		return "spot"
	}
	if s.Width >= 1200 || s.Height >= 700 {
		return "show8"
	}
	return "show5"
}

func (s ScreenSpec) cacheTag() string {
	return fmt.Sprintf("%s_%dx%d_%t", s.sizeKey(), s.Width, s.Height, s.Round)
}

func (s ScreenSpec) LookOptions() addonapi.LookOptions {
	return addonapi.LookOptions{
		Width:    s.Width,
		Height:   s.Height,
		Round:    s.Round,
		Face:     true,
		ShowTime: true,
	}
}

type artImageMeta struct {
	File    string `json:"file,omitempty"`
	Quality int    `json:"quality,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
}

type artNeedleSpec struct {
	File       string  `json:"file,omitempty"`
	SpriteSize [2]int  `json:"sprite_size"`
	AnchorX    float64 `json:"anchor_x"`
	TopY       int     `json:"top_y"`
	Bytes      int     `json:"bytes,omitempty"`
}

type artKeySpec struct {
	Key   int    `json:"key"`
	File  string `json:"file"`
	Box   [4]int `json:"box"`
	Bytes int    `json:"bytes,omitempty"`
}

type artCardSpec struct {
	Station int    `json:"station"`
	Label   string `json:"label"`
	File    string `json:"file,omitempty"`
	Box     []int  `json:"box,omitempty"`
	Visible *bool  `json:"visible,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
}

func (c artCardSpec) isVisible() bool {
	return (c.Visible == nil || *c.Visible) && c.File != "" && len(c.Box) == 4
}

type artSizeLayout struct {
	Res            [2]int         `json:"res"`
	X88            float64        `json:"x88,omitempty"`
	X108           float64        `json:"x108,omitempty"`
	BGIdle         artImageMeta   `json:"bg_idle"`
	BGPlaying      artImageMeta   `json:"bg_playing"`
	Needle         *artNeedleSpec `json:"needle,omitempty"`
	Keys           []artKeySpec   `json:"keys,omitempty"`
	Cards          []artCardSpec  `json:"cards,omitempty"`
	StationListBox []int          `json:"station_list_box,omitempty"`
}

func (l artSizeLayout) bgFile(sizeKey string, active bool) string {
	if active {
		if l.BGPlaying.File != "" {
			return l.BGPlaying.File
		}
		return fmt.Sprintf("bg_%s_playing.jpg", sizeKey)
	}
	if l.BGIdle.File != "" {
		return l.BGIdle.File
	}
	return fmt.Sprintf("bg_%s_idle.jpg", sizeKey)
}

func (l artSizeLayout) needleFile(sizeKey string) string {
	if l.Needle != nil && l.Needle.File != "" {
		return l.Needle.File
	}
	return fmt.Sprintf("needle_%s.png", sizeKey)
}

// defaultStationListBoxes supplies the grille/list pixel boxes documented in art/dial/NOTES.md
// and art/pushbutton/NOTES.md for layouts whose layout.json omits station_list_box.
var defaultStationListBoxes = map[string][4]int{
	"show5": {480, 228, 896, 461},
	"show8": {640, 408, 1195, 718},
	"spot":  {110, 330, 370, 412},
}

func (l artSizeLayout) stationListBox(sizeKey string) [4]int {
	if len(l.StationListBox) == 4 {
		return [4]int{
			l.StationListBox[0],
			l.StationListBox[1],
			l.StationListBox[2],
			l.StationListBox[3],
		}
	}
	if box, ok := defaultStationListBoxes[sizeKey]; ok {
		return box
	}
	return defaultStationListBoxes["show5"]
}

var (
	layoutCacheMu sync.Mutex
	layoutCache   = map[string]map[string]artSizeLayout{}
)

func loadThemeLayout(themeID string) (map[string]artSizeLayout, error) {
	layoutCacheMu.Lock()
	if cached, ok := layoutCache[themeID]; ok {
		layoutCacheMu.Unlock()
		return cached, nil
	}
	layoutCacheMu.Unlock()

	raw, err := themeAssets.ReadFile(path.Join("assets", themeID, "layout.json"))
	if err != nil {
		return nil, fmt.Errorf("read %s layout.json: %w", themeID, err)
	}
	var parsed map[string]artSizeLayout
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse %s layout.json: %w", themeID, err)
	}

	layoutCacheMu.Lock()
	layoutCache[themeID] = parsed
	layoutCacheMu.Unlock()
	return parsed, nil
}

func loadThemeSizeLayout(themeID, sizeKey string) (artSizeLayout, error) {
	all, err := loadThemeLayout(themeID)
	if err != nil {
		return artSizeLayout{}, err
	}
	lay, ok := all[sizeKey]
	if !ok {
		return artSizeLayout{}, fmt.Errorf("theme %q layout.json missing size %q", themeID, sizeKey)
	}
	if lay.Res[0] <= 0 || lay.Res[1] <= 0 {
		return artSizeLayout{}, fmt.Errorf("theme %q size %q invalid res %v", themeID, sizeKey, lay.Res)
	}
	return lay, nil
}

// builtinTheme describes one of the four pre-rendered art themes shipped with the add-on.
type builtinTheme struct {
	ID          string
	Name        string
	Aliases     []string
	Font        string
	HasNeedle   bool
	HasKeys     bool
	HasCards    bool
	LabelFormat func(index int, st Station) string
}

func (th builtinTheme) bgImageName() string     { return "bg_" + th.ID }
func (th builtinTheme) needleImageName() string { return "needle_" + th.ID }
func (th builtinTheme) keyImageName() string    { return "key_" + th.ID }
func (th builtinTheme) cardImageName() string   { return "card_" + th.ID }

var builtinThemes = []builtinTheme{
	{
		ID:        "dial",
		Name:      "Retro Dial Radio",
		Aliases:   []string{"retro_dial", "retro", "analog", "vintage"},
		Font:      "overpass",
		HasNeedle: true,
	},
	{
		ID:        "pushbutton",
		Name:      "Push-Button Radio",
		Aliases:   []string{"push_button", "push-button", "presets", "vintage_push"},
		Font:      "saira",
		HasNeedle: true,
		HasKeys:   true,
		LabelFormat: func(idx int, st Station) string {
			if idx < 6 {
				return fmt.Sprintf("P%d · %s", idx+1, st.Name)
			}
			return st.Name
		},
	},
	{
		ID:       "jukebox",
		Name:     "Jukebox",
		Aliases:  []string{"diner"},
		Font:     "antonio",
		HasCards: true,
		LabelFormat: func(idx int, st Station) string {
			if idx < 10 {
				row := 'A' + rune(idx/5)
				col := idx%5 + 1
				return fmt.Sprintf("%c%d · %s", row, col, st.Name)
			}
			return st.Name
		},
	},
	{
		ID:        "treehouse",
		Name:      "Treehouse Radio",
		Aliases:   []string{"tree_house", "tree-house", "treetop", "kids"},
		Font:      "comicneue",
		HasNeedle: true,
	},
}

func lookupBuiltinTheme(raw string) (builtinTheme, bool) {
	key := strings.ToLower(strings.TrimSpace(raw))
	if key == "" {
		return builtinThemes[0], true
	}
	for _, th := range builtinThemes {
		if strings.EqualFold(th.ID, key) || strings.EqualFold(th.Name, key) {
			return th, true
		}
		for _, alias := range th.Aliases {
			if strings.EqualFold(alias, key) {
				return th, true
			}
		}
	}
	return builtinTheme{}, false
}

func pixelBoxToFrac(res [2]int, box [4]int) [4]float64 {
	w, h := float64(res[0]), float64(res[1])
	return [4]float64{
		float64(box[0]) / w,
		float64(box[1]) / h,
		float64(box[2]-box[0]) / w,
		float64(box[3]-box[1]) / h,
	}
}

// needleSlotBox returns the fractional [x, y, w, h] box for the needle sprite at freqMHz using
// x(f) = x88 + (f - 88) / 20 * (x108 - x88) - anchor_x and y = top_y.
func needleSlotBox(lay artSizeLayout, freqMHz float64) [4]float64 {
	f := clampDialMHz(freqMHz)
	n := lay.Needle
	w, h := float64(lay.Res[0]), float64(lay.Res[1])
	x := lay.X88 + (f-dialMinMHz)/dialSpanMHz*(lay.X108-lay.X88)
	left := x - n.AnchorX
	return [4]float64{
		left / w,
		float64(n.TopY) / h,
		float64(n.SpriteSize[0]) / w,
		float64(n.SpriteSize[1]) / h,
	}
}

// imagePlan returns the map of image.put name -> embedded asset path needed for the current
// theme, screen size, playback state, and active station index.
func (th builtinTheme) imagePlan(spec ScreenSpec, np nowPlayingView) (map[string]string, error) {
	sizeKey := spec.sizeKey()
	lay, err := loadThemeSizeLayout(th.ID, sizeKey)
	if err != nil {
		return nil, err
	}

	active := np.playing || np.buffering
	plan := map[string]string{
		th.bgImageName(): path.Join("assets", th.ID, lay.bgFile(sizeKey, active)),
	}

	if th.HasNeedle && lay.Needle != nil {
		plan[th.needleImageName()] = path.Join("assets", th.ID, lay.needleFile(sizeKey))
	}
	if th.HasKeys && active && np.activeIndex >= 0 && np.activeIndex < len(lay.Keys) {
		plan[th.keyImageName()] = path.Join("assets", th.ID, lay.Keys[np.activeIndex].File)
	}
	if th.HasCards && active && np.activeIndex >= 0 && np.activeIndex < len(lay.Cards) {
		if card := lay.Cards[np.activeIndex]; card.isVisible() {
			plan[th.cardImageName()] = path.Join("assets", th.ID, card.File)
		}
	}

	return plan, nil
}

// buildStationListBlock builds the scrollable list of tappable station buttons used by both
// built-in art themes (single-column inside the theme's station-list box) and user themes.
func buildStationListBlock(singleCol bool, visible []Station, activeIndex int, formatLabel func(index int, st Station) string) addonapi.Block {
	makeBtn := func(idx int) addonapi.Block {
		st := visible[idx]
		rawLabel := st.Name
		if formatLabel != nil {
			rawLabel = formatLabel(idx, st)
		}
		label := sanitizeText(rawLabel, addonapi.MaxBlockLabel, false)
		if label == "" {
			label = fmt.Sprintf("Station %d", idx+1)
		}
		icon := "mdi:radio"
		if idx == activeIndex {
			icon = "mdi:stop"
		}
		btn := addonapi.Button(tileID(idx), label, icon)
		btn.Weight = 1
		return btn
	}

	cols := 2
	if singleCol || len(visible) == 1 {
		cols = 1
	}
	rows := make([]addonapi.Block, 0, (len(visible)+cols-1)/cols)
	for i := 0; i < len(visible); i += cols {
		if cols == 1 {
			row := addonapi.Row(makeBtn(i))
			row.Spacing = "small"
			rows = append(rows, row)
			continue
		}
		first := makeBtn(i)
		var second addonapi.Block
		if i+1 < len(visible) {
			second = makeBtn(i + 1)
		} else {
			second = addonapi.Spacer()
			second.Weight = 1
		}
		row := addonapi.Row(first, second)
		row.Spacing = "small"
		rows = append(rows, row)
	}
	list := addonapi.List(addonapi.Section{Items: rows})
	list.Spacing = "small"
	return list
}

func (th builtinTheme) buildScene(spec ScreenSpec, stations []Station, np nowPlayingView) addonapi.Block {
	sizeKey := spec.sizeKey()
	lay, err := loadThemeSizeLayout(th.ID, sizeKey)
	if err != nil {
		return addonapi.Canvas(th.bgImageName(), th.Font)
	}

	var slots []addonapi.Slot

	if th.HasNeedle && lay.Needle != nil {
		freq := dialNeedleMHz(stations, np)
		nb := needleSlotBox(lay, freq)
		img := addonapi.ImageNamed(th.needleImageName())
		img.Fit = "cover"
		slots = append(slots, addonapi.CanvasSlot(slotNeedleID, nb[0], nb[1], nb[2], nb[3], img))
	}

	active := np.playing || np.buffering
	if th.HasKeys && active && np.activeIndex >= 0 && np.activeIndex < len(lay.Keys) {
		k := lay.Keys[np.activeIndex]
		kb := pixelBoxToFrac(lay.Res, k.Box)
		img := addonapi.ImageNamed(th.keyImageName())
		img.Fit = "cover"
		slots = append(slots, addonapi.CanvasSlot(slotKeyID, kb[0], kb[1], kb[2], kb[3], img))
	}

	if th.HasCards && active && np.activeIndex >= 0 && np.activeIndex < len(lay.Cards) {
		c := lay.Cards[np.activeIndex]
		if c.isVisible() {
			cb := pixelBoxToFrac(lay.Res, [4]int{c.Box[0], c.Box[1], c.Box[2], c.Box[3]})
			img := addonapi.ImageNamed(th.cardImageName())
			img.Fit = "cover"
			slots = append(slots, addonapi.CanvasSlot(slotCardID, cb[0], cb[1], cb[2], cb[3], img))
		}
	}

	stationHeading := sanitizeText(np.station, addonapi.MaxText, false)
	if stationHeading == "" {
		stationHeading = "Radio"
	}
	titleBlock := addonapi.Text(stationHeading)
	titleBlock.ID = blockNPStation
	titleBlock.Size = addonapi.SizeBody
	if spec.Round {
		titleBlock.Size = addonapi.SizeSmall
	}
	titleBlock.Bold = true
	titleBlock.Align = "center"
	titleBlock.MaxLines = 1

	subText := sanitizeText(np.subtitle, addonapi.MaxText, false)
	if subText == "" {
		subText = "Tap a station to play"
	}
	trackBlock := addonapi.Text(subText)
	trackBlock.ID = blockNPTrack
	trackBlock.Size = addonapi.SizeSmall
	trackBlock.Align = "center"
	trackBlock.MaxLines = 1

	slBox := lay.stationListBox(sizeKey)
	var titleBox, trackBox, listBox, refreshBox [4]float64
	if spec.Round {
		listBox = pixelBoxToFrac(lay.Res, slBox)
		refreshBox = pixelBoxToFrac(lay.Res, [4]int{140, 346, 340, 396})
		// Place station title and track in the upper Spot arc below the small clock (y=28..66)
		// and above every theme's dial/cards, leaving the bottom arc (y>=418) clear for the
		// full-screen close button.
		titleBox = pixelBoxToFrac(lay.Res, [4]int{110, 72, 370, 96})
		trackBox = pixelBoxToFrac(lay.Res, [4]int{110, 96, 370, 118})
	} else {
		padX, padY := 8, 6
		titleH, trackH, gap := 32, 26, 4
		btnW, btnH := 220, 60
		if sizeKey == "show8" {
			padX, padY = 12, 8
			titleH, trackH, gap = 44, 34, 6
			btnW, btnH = 300, 80
		}
		x0 := slBox[0] + padX
		x1 := slBox[2] - padX
		y0 := slBox[1] + padY
		y1 := slBox[3] - padY

		titleBox = pixelBoxToFrac(lay.Res, [4]int{x0, y0, x1, y0 + titleH})
		trackY0 := y0 + titleH + 2
		trackBox = pixelBoxToFrac(lay.Res, [4]int{x0, trackY0, x1, trackY0 + trackH})
		listY0 := trackY0 + trackH + gap
		listBox = pixelBoxToFrac(lay.Res, [4]int{x0, listY0, x1, y1})

		if avail := x1 - x0; btnW > avail {
			btnW = avail
		}
		midX := (x0 + x1) / 2
		midY := (listY0 + y1) / 2
		refreshBox = pixelBoxToFrac(lay.Res, [4]int{midX - btnW/2, midY - btnH/2, midX + btnW/2, midY + btnH/2})
	}

	// Text slots omit an explicit hex color so look1 applies the device's theme ink and soft dark
	// rounded backing whenever the artwork behind fails 4.5:1 WCAG contrast.
	slots = append(slots,
		addonapi.CanvasSlot(blockNPStation, titleBox[0], titleBox[1], titleBox[2], titleBox[3], titleBlock),
		addonapi.CanvasSlot(blockNPTrack, trackBox[0], trackBox[1], trackBox[2], trackBox[3], trackBlock),
	)

	visible := stations
	if len(visible) > maxDisplayStations {
		visible = visible[:maxDisplayStations]
	}
	if len(visible) == 0 {
		refreshBtn := addonapi.Button(btnRefresh, "Refresh", "mdi:refresh")
		slots = append(slots, addonapi.CanvasSlot(btnRefresh, refreshBox[0], refreshBox[1], refreshBox[2], refreshBox[3], refreshBtn))
	} else {
		stationList := buildStationListBlock(true, visible, np.activeIndex, th.LabelFormat)
		slots = append(slots, addonapi.CanvasSlot(slotStationsID, listBox[0], listBox[1], listBox[2], listBox[3], stationList))
	}

	return addonapi.Canvas(th.bgImageName(), th.Font, slots...)
}
