package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"maps"
	"path"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

const (
	themeLibraryUse = "themes"

	maxThemeJSONBytes      = 16 << 10
	maxUserThemeFolders    = 32
	maxUserThemeFiles      = 16
	maxUserThemeImageCount = 5
	maxThemeNameRunes      = 40
)

var validUserLayouts = []string{"classic", "banner", "split", "marquee", "minimal"}

type userThemeConfig struct {
	Name      string              `json:"name,omitempty"`
	Layout    string              `json:"layout"`
	Font      string              `json:"font,omitempty"`
	Colors    userThemeColors     `json:"colors,omitempty"`
	TextSizes userThemeTextSizes  `json:"text_sizes,omitempty"`
	Images    userThemeImageSlots `json:"images,omitempty"`
	Needle    *userThemeNeedle    `json:"needle,omitempty"`
}

// userThemeNeedle is a theme's own tuning needle: a picture moved along the theme's FM scale the way
// the built-in dial's needle is, calibrated per screen size by where 88 and 108 sit on the art.
type userThemeNeedle struct {
	Image   string           `json:"image"`
	Show5   *userNeedleScale `json:"show5,omitempty"`
	Show8   *userNeedleScale `json:"show8,omitempty"`
	Spot    *userNeedleScale `json:"spot,omitempty"`
	AnchorX *int             `json:"anchor_x,omitempty"`
}

// userNeedleScale is where the FM scale sits on one screen size, in pixels of that screen.
type userNeedleScale struct {
	X88  *int `json:"x88"`
	X108 *int `json:"x108"`
	Y    *int `json:"y"`
}

func (n *userThemeNeedle) scaleFor(sizeKey string) *userNeedleScale {
	switch sizeKey {
	case "show5":
		return n.Show5
	case "show8":
		return n.Show8
	case "spot":
		return n.Spot
	}
	return nil
}

// userThemeScreenRes is the pixel size a user theme's needle numbers are measured in for each
// screen size: the size the built-in art is rendered at.
var userThemeScreenRes = map[string][2]int{
	"show5": {960, 480},
	"show8": {1280, 800},
	"spot":  {480, 480},
}

// loadedNeedle is a user theme's needle placed for the current screen size, in that size's pixels.
type loadedNeedle struct {
	Res       [2]int
	X88, X108 int
	Y         int
	AnchorX   int
	W, H      int
}

// box returns the needle's [x, y, w, h] canvas box at freqMHz: x(f) = x88 + (f-88)/20*(x108-x88) - anchor_x.
func (n *loadedNeedle) box(freqMHz float64) [4]float64 {
	f := clampDialMHz(freqMHz)
	w, h := float64(n.Res[0]), float64(n.Res[1])
	x := float64(n.X88) + (f-dialMinMHz)/dialSpanMHz*float64(n.X108-n.X88) - float64(n.AnchorX)
	return [4]float64{x / w, float64(n.Y) / h, float64(n.W) / w, float64(n.H) / h}
}

// sweep returns the box the needle covers on its way from 88.0 to 108.0, which holds the needle's
// box at every frequency.
func (n *loadedNeedle) sweep() [4]float64 {
	w, h := float64(n.Res[0]), float64(n.Res[1])
	left := float64(n.X88 - n.AnchorX)
	right := float64(n.X108 - n.AnchorX + n.W)
	return [4]float64{left / w, float64(n.Y) / h, (right - left) / w, float64(n.H) / h}
}

type userThemeColors struct {
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Ground   string `json:"ground,omitempty"`
}

type userThemeTextSizes struct {
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
}

type userThemeImageSlots struct {
	Background string `json:"background,omitempty"`
	Header     string `json:"header,omitempty"`
	Playing    string `json:"playing,omitempty"`
	Idle       string `json:"idle,omitempty"`
}

// loadedUserTheme is a validated, ready-to-render user theme loaded from the themes library.
type loadedUserTheme struct {
	Folder    string
	Config    userThemeConfig
	Ground    uint32
	HasGround bool

	// ContentKey is a hash of Images (names and bytes), part of the upload cache key.
	ContentKey string

	// Image bytes keyed by their image.put name ("ut_bg", "ut_header", "ut_playing", "ut_idle").
	Images map[string][]byte

	// Mapped image.put name for each configured role ("" if not configured).
	BGName      string
	HeaderName  string
	PlayingName string
	IdleName    string
	NeedleName  string

	// Needle is the theme's needle placed for this screen size; nil when the theme has none or has
	// no block for this size (NeedleSkipped).
	Needle        *loadedNeedle
	NeedleSkipped string
}

// needleNote describes the theme's needle on this screen for the Test answer.
func (u *loadedUserTheme) needleNote() string {
	switch {
	case u.Needle != nil:
		return " with its tuning needle"
	case u.NeedleSkipped != "":
		return fmt.Sprintf(" (its needle has no %s block, so no needle is drawn on this screen)", u.NeedleSkipped)
	}
	return ""
}

func (u *loadedUserTheme) displayName() string {
	if u.Config.Name != "" {
		return u.Config.Name
	}
	return u.Folder
}

func (u *loadedUserTheme) activePanelImage(np nowPlayingView) string {
	if np.playing || np.buffering {
		if u.PlayingName != "" {
			return u.PlayingName
		}
		if u.HeaderName != "" {
			return u.HeaderName
		}
		return u.IdleName
	}
	if u.IdleName != "" {
		return u.IdleName
	}
	if u.HeaderName != "" {
		return u.HeaderName
	}
	return u.PlayingName
}

func (u *loadedUserTheme) buildScene(spec ScreenSpec, stations []Station, np nowPlayingView) addonapi.Block {
	if u.Needle == nil {
		return u.sceneWithNeedle(spec, stations, np, nil)
	}
	nb := u.Needle.box(dialNeedleMHz(stations, np))
	return u.sceneWithNeedle(spec, stations, np, &nb)
}

// sceneWithNeedle builds the scene with the needle drawn in needleBox (none when nil), under the
// text and the station list as on the built-in dial.
func (u *loadedUserTheme) sceneWithNeedle(spec ScreenSpec, stations []Station, np nowPlayingView, needleBox *[4]float64) addonapi.Block {
	panelName := u.activePanelImage(np)
	hasPanel := panelName != ""

	stationHeading := sanitizeText(np.station, addonapi.MaxText, false)
	if stationHeading == "" {
		stationHeading = "Radio"
	}
	titleSize := u.Config.TextSizes.Title
	if titleSize == "" {
		titleSize = addonapi.SizeTitle
	}
	if spec.Round && (titleSize == addonapi.SizeHuge || titleSize == addonapi.SizeTitle) {
		titleSize = addonapi.SizeBody
	}
	titleBlock := addonapi.Text(stationHeading)
	titleBlock.ID = blockNPStation
	titleBlock.Size = titleSize
	titleBlock.Bold = true
	titleBlock.Align = "center"
	titleBlock.MaxLines = 1

	subText := sanitizeText(np.subtitle, addonapi.MaxText, false)
	if subText == "" {
		subText = "Tap a station to play"
	}
	subSize := u.Config.TextSizes.Subtitle
	if subSize == "" {
		subSize = addonapi.SizeBody
	}
	if spec.Round && subSize != addonapi.SizeSmall {
		subSize = addonapi.SizeSmall
	}
	trackBlock := addonapi.Text(subText)
	trackBlock.ID = blockNPTrack
	trackBlock.Size = subSize
	trackBlock.Align = "center"
	trackBlock.MaxLines = 2

	var slots []addonapi.Slot
	if needleBox != nil && u.NeedleName != "" {
		img := addonapi.ImageNamed(u.NeedleName)
		img.Fit = "cover"
		slots = append(slots, addonapi.CanvasSlot(slotNeedleID, needleBox[0], needleBox[1], needleBox[2], needleBox[3], img))
	}
	addText := func(id string, box [4]float64, b addonapi.Block, col string) {
		if col != "" {
			slots = append(slots, addonapi.CanvasSlot(id, box[0], box[1], box[2], box[3], b, col))
		} else {
			slots = append(slots, addonapi.CanvasSlot(id, box[0], box[1], box[2], box[3], b))
		}
	}
	addPanel := func(box [4]float64) {
		if !hasPanel {
			return
		}
		img := addonapi.ImageNamed(panelName)
		img.Fit = "contain"
		slots = append(slots, addonapi.CanvasSlot("slot_panel", box[0], box[1], box[2], box[3], img))
	}

	var stationBox, refreshBox [4]float64
	if spec.Round {
		if hasPanel && u.Config.Layout != "minimal" {
			addPanel([4]float64{0.22, 0.16, 0.56, 0.16})
			addText(blockNPStation, [4]float64{0.14, 0.34, 0.72, 0.10}, titleBlock, u.Config.Colors.Title)
			addText(blockNPTrack, [4]float64{0.12, 0.45, 0.76, 0.09}, trackBlock, u.Config.Colors.Subtitle)
			stationBox = [4]float64{0.18, 0.56, 0.64, 0.28}
			refreshBox = [4]float64{0.25, 0.62, 0.50, 0.14}
		} else {
			addText(blockNPStation, [4]float64{0.20, 0.18, 0.60, 0.12}, titleBlock, u.Config.Colors.Title)
			addText(blockNPTrack, [4]float64{0.14, 0.31, 0.72, 0.10}, trackBlock, u.Config.Colors.Subtitle)
			stationBox = [4]float64{0.16, 0.43, 0.68, 0.41}
			refreshBox = [4]float64{0.25, 0.56, 0.50, 0.14}
		}
	} else {
		switch u.Config.Layout {
		case "banner":
			if hasPanel {
				addPanel([4]float64{0.05, 0.14, 0.90, 0.23})
				addText(blockNPStation, [4]float64{0.06, 0.39, 0.88, 0.09}, titleBlock, u.Config.Colors.Title)
				addText(blockNPTrack, [4]float64{0.06, 0.48, 0.88, 0.08}, trackBlock, u.Config.Colors.Subtitle)
				stationBox = [4]float64{0.05, 0.58, 0.90, 0.37}
				refreshBox = [4]float64{0.30, 0.68, 0.40, 0.14}
			} else {
				addText(blockNPStation, [4]float64{0.06, 0.15, 0.88, 0.11}, titleBlock, u.Config.Colors.Title)
				addText(blockNPTrack, [4]float64{0.06, 0.27, 0.88, 0.09}, trackBlock, u.Config.Colors.Subtitle)
				stationBox = [4]float64{0.05, 0.39, 0.90, 0.56}
				refreshBox = [4]float64{0.30, 0.56, 0.40, 0.14}
			}
		case "split":
			if hasPanel {
				addPanel([4]float64{0.04, 0.15, 0.42, 0.44})
				addText(blockNPStation, [4]float64{0.04, 0.62, 0.42, 0.13}, titleBlock, u.Config.Colors.Title)
				addText(blockNPTrack, [4]float64{0.04, 0.76, 0.42, 0.14}, trackBlock, u.Config.Colors.Subtitle)
			} else {
				addText(blockNPStation, [4]float64{0.04, 0.28, 0.42, 0.16}, titleBlock, u.Config.Colors.Title)
				addText(blockNPTrack, [4]float64{0.04, 0.46, 0.42, 0.18}, trackBlock, u.Config.Colors.Subtitle)
			}
			stationBox = [4]float64{0.49, 0.15, 0.47, 0.80}
			refreshBox = [4]float64{0.56, 0.44, 0.32, 0.14}
		case "marquee":
			addText(blockNPStation, [4]float64{0.06, 0.16, 0.88, 0.12}, titleBlock, u.Config.Colors.Title)
			addText(blockNPTrack, [4]float64{0.06, 0.29, 0.88, 0.09}, trackBlock, u.Config.Colors.Subtitle)
			if hasPanel {
				addPanel([4]float64{0.25, 0.40, 0.50, 0.12})
				stationBox = [4]float64{0.05, 0.54, 0.90, 0.41}
				refreshBox = [4]float64{0.30, 0.66, 0.40, 0.14}
			} else {
				stationBox = [4]float64{0.05, 0.41, 0.90, 0.54}
				refreshBox = [4]float64{0.30, 0.58, 0.40, 0.14}
			}
		case "minimal":
			addText(blockNPStation, [4]float64{0.08, 0.18, 0.84, 0.13}, titleBlock, u.Config.Colors.Title)
			addText(blockNPTrack, [4]float64{0.08, 0.32, 0.84, 0.09}, trackBlock, u.Config.Colors.Subtitle)
			stationBox = [4]float64{0.08, 0.46, 0.84, 0.48}
			refreshBox = [4]float64{0.30, 0.60, 0.40, 0.14}
		default: // "classic"
			if hasPanel {
				addText(blockNPStation, [4]float64{0.06, 0.15, 0.75, 0.10}, titleBlock, u.Config.Colors.Title)
				addText(blockNPTrack, [4]float64{0.06, 0.26, 0.75, 0.08}, trackBlock, u.Config.Colors.Subtitle)
				addPanel([4]float64{0.83, 0.15, 0.12, 0.19})
			} else {
				addText(blockNPStation, [4]float64{0.06, 0.15, 0.88, 0.10}, titleBlock, u.Config.Colors.Title)
				addText(blockNPTrack, [4]float64{0.06, 0.26, 0.88, 0.08}, trackBlock, u.Config.Colors.Subtitle)
			}
			stationBox = [4]float64{0.05, 0.37, 0.90, 0.58}
			refreshBox = [4]float64{0.30, 0.56, 0.40, 0.14}
		}
	}

	visible := stations
	if len(visible) > maxDisplayStations {
		visible = visible[:maxDisplayStations]
	}
	if len(visible) == 0 {
		refreshBtn := addonapi.Button(btnRefresh, "Refresh", "mdi:refresh")
		slots = append(slots, addonapi.CanvasSlot(btnRefresh, refreshBox[0], refreshBox[1], refreshBox[2], refreshBox[3], refreshBtn))
	} else {
		singleCol := spec.Round || u.Config.Layout == "split"
		stationList := buildStationListBlock(singleCol, visible, np.activeIndex, nil)
		slots = append(slots, addonapi.CanvasSlot("slot_stations", stationBox[0], stationBox[1], stationBox[2], stationBox[3], stationList))
	}

	return addonapi.Canvas(u.BGName, u.Config.Font, slots...)
}

// libraryFileReader reads whole bounded files from a library use (backed by library.open +
// LibraryData in production and by an in-memory map in tests).
type libraryFileReader interface {
	ReadFile(ctx context.Context, use, relPath string, maxBytes int64) ([]byte, error)
	Close() error
}

type daemonLibraryReader struct {
	api      deviceAPI
	sockPath string

	mu   sync.Mutex
	data *addonapi.LibraryData
}

func newDaemonLibraryReader(api deviceAPI, sockPath string) *daemonLibraryReader {
	return &daemonLibraryReader{api: api, sockPath: sockPath}
}

func (r *daemonLibraryReader) getData(ctx context.Context) (*addonapi.LibraryData, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data != nil && r.data.Err() == nil {
		return r.data, nil
	}
	if r.data != nil {
		_ = r.data.Close()
		r.data = nil
	}
	ld, err := addonapi.DialLibraryData(ctx, r.sockPath)
	if err != nil {
		return nil, err
	}
	r.data = ld
	return ld, nil
}

func (r *daemonLibraryReader) ReadFile(ctx context.Context, use, relPath string, maxBytes int64) ([]byte, error) {
	if err := addonapi.ValidLibraryPath(relPath); err != nil {
		return nil, err
	}
	h, err := r.api.LibraryOpen(ctx, use, relPath, false)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = r.api.LibraryClose(ctx, h.Handle)
	}()
	if h.Size > maxBytes {
		return nil, fmt.Errorf("%s is %d bytes (limit %d)", relPath, h.Size, maxBytes)
	}
	ld, err := r.getData(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect library data socket: %w", err)
	}
	capSize := maxBytes + 1
	if h.Size >= 0 && h.Size < maxBytes {
		capSize = h.Size + 1
	}
	buf := make([]byte, 0, capSize)
	chunk := make([]byte, min(int64(64<<10), maxBytes+1))
	var off int64
	for {
		n, rerr := ld.ReadAtContext(ctx, h.Handle, chunk, off)
		if n > 0 {
			if int64(len(buf)+n) > maxBytes {
				return nil, fmt.Errorf("%s exceeds %d byte limit", relPath, maxBytes)
			}
			buf = append(buf, chunk[:n]...)
			off += int64(n)
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return nil, fmt.Errorf("read %s: %w", relPath, rerr)
		}
		if n == 0 {
			break
		}
	}
	return buf, nil
}

func (r *daemonLibraryReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		return nil
	}
	err := r.data.Close()
	r.data = nil
	return err
}

func validateThemeFolderName(name string) error {
	if name == "" {
		return fmt.Errorf("theme folder name is empty")
	}
	if len(name) > 64 {
		return fmt.Errorf("theme folder name is longer than 64 bytes")
	}
	if !utf8.ValidString(name) {
		return fmt.Errorf("theme folder name is not valid UTF-8")
	}
	if strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\:`) {
		return fmt.Errorf("theme folder name %q must be a plain folder name", name)
	}
	if strings.ContainsFunc(name, unicode.IsControl) || addonapi.HasHidden(name) {
		return fmt.Errorf("theme folder name %q holds hidden or control characters", name)
	}
	return addonapi.ValidLibraryPath(name)
}

func validateThemeImageFilename(field, fname string) error {
	if fname == "" {
		return nil
	}
	if strings.HasPrefix(fname, ".") || strings.ContainsAny(fname, `/\:`) {
		return fmt.Errorf("%s %q must be a plain file name in the theme folder", field, fname)
	}
	if strings.ContainsFunc(fname, unicode.IsControl) || addonapi.HasHidden(fname) {
		return fmt.Errorf("%s %q holds hidden or control characters", field, fname)
	}
	ext := strings.ToLower(path.Ext(fname))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return fmt.Errorf("%s %q must be a .png, .jpg, or .jpeg file", field, fname)
	}
	return addonapi.ValidLibraryPath(fname)
}

func parseHexColor24(s string) (uint32, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

func validateUserThemeConfig(cfg *userThemeConfig) (ground uint32, hasGround bool, err error) {
	if cfg.Name != "" {
		if !utf8.ValidString(cfg.Name) || addonapi.HasHidden(cfg.Name) {
			return 0, false, fmt.Errorf("theme.json name contains invalid or hidden characters")
		}
		if utf8.RuneCountInString(cfg.Name) > maxThemeNameRunes {
			return 0, false, fmt.Errorf("theme.json name exceeds %d characters", maxThemeNameRunes)
		}
	}
	if !slices.Contains(validUserLayouts, cfg.Layout) {
		return 0, false, fmt.Errorf("theme.json layout %q is not supported (choose one of: %s)",
			cfg.Layout, strings.Join(validUserLayouts, ", "))
	}
	if !addonapi.ValidLookFont(cfg.Font) {
		return 0, false, fmt.Errorf("theme.json font %q is not a shipped font", cfg.Font)
	}
	if cfg.Colors.Title != "" {
		if _, ok := parseHexColor24(cfg.Colors.Title); !ok {
			return 0, false, fmt.Errorf("theme.json colors.title %q must be #rrggbb", cfg.Colors.Title)
		}
	}
	if cfg.Colors.Subtitle != "" {
		if _, ok := parseHexColor24(cfg.Colors.Subtitle); !ok {
			return 0, false, fmt.Errorf("theme.json colors.subtitle %q must be #rrggbb", cfg.Colors.Subtitle)
		}
	}
	if cfg.Colors.Ground != "" {
		v, ok := parseHexColor24(cfg.Colors.Ground)
		if !ok {
			return 0, false, fmt.Errorf("theme.json colors.ground %q must be #rrggbb", cfg.Colors.Ground)
		}
		ground = v
		hasGround = true
	}
	if cfg.TextSizes.Title != "" && !slices.Contains(addonapi.TextSizes, cfg.TextSizes.Title) {
		return 0, false, fmt.Errorf("theme.json text_sizes.title %q must be one of: %s",
			cfg.TextSizes.Title, strings.Join(addonapi.TextSizes, ", "))
	}
	if cfg.TextSizes.Subtitle != "" && !slices.Contains(addonapi.TextSizes, cfg.TextSizes.Subtitle) {
		return 0, false, fmt.Errorf("theme.json text_sizes.subtitle %q must be one of: %s",
			cfg.TextSizes.Subtitle, strings.Join(addonapi.TextSizes, ", "))
	}
	if err := validateThemeImageFilename("images.background", cfg.Images.Background); err != nil {
		return 0, false, err
	}
	if err := validateThemeImageFilename("images.header", cfg.Images.Header); err != nil {
		return 0, false, err
	}
	if err := validateThemeImageFilename("images.playing", cfg.Images.Playing); err != nil {
		return 0, false, err
	}
	if err := validateThemeImageFilename("images.idle", cfg.Images.Idle); err != nil {
		return 0, false, err
	}
	if err := validateUserNeedle(cfg.Needle); err != nil {
		return 0, false, err
	}
	return ground, hasGround, nil
}

// validateUserNeedle checks the needle block's numbers on their own; the checks that need the
// needle picture's size are in placeUserNeedle.
func validateUserNeedle(n *userThemeNeedle) error {
	if n == nil {
		return nil
	}
	if n.Image == "" {
		return fmt.Errorf("needle.image is missing")
	}
	if err := validateThemeImageFilename("needle.image", n.Image); err != nil {
		return err
	}
	if n.Show5 == nil && n.Show8 == nil && n.Spot == nil {
		return fmt.Errorf("needle has no show5, show8, or spot block")
	}
	if n.AnchorX != nil && *n.AnchorX < 0 {
		return fmt.Errorf("needle.anchor_x %d must not be negative", *n.AnchorX)
	}
	for _, sizeKey := range []string{"show5", "show8", "spot"} {
		sc := n.scaleFor(sizeKey)
		if sc == nil {
			continue
		}
		res := userThemeScreenRes[sizeKey]
		switch {
		case sc.X88 == nil || sc.X108 == nil || sc.Y == nil:
			return fmt.Errorf("needle.%s needs x88, x108, and y", sizeKey)
		case *sc.X88 >= *sc.X108:
			return fmt.Errorf("needle.%s x88 (%d) must be left of x108 (%d)", sizeKey, *sc.X88, *sc.X108)
		case *sc.X88 < 0 || *sc.X108 >= res[0]:
			return fmt.Errorf("needle.%s x88 and x108 must be pixel columns of the %dx%d screen (0 to %d)",
				sizeKey, res[0], res[1], res[0]-1)
		case *sc.Y < 0 || *sc.Y >= res[1]:
			return fmt.Errorf("needle.%s y (%d) must be inside the %dx%d screen (0 to %d)",
				sizeKey, *sc.Y, res[0], res[1], res[1]-1)
		}
	}
	return nil
}

// placeUserNeedle places the needle for sizeKey from its picture's pixel size w x h, refusing a
// needle that would leave the screen anywhere from 88.0 to 108.0.
func placeUserNeedle(n *userThemeNeedle, sizeKey string, w, h int) (*loadedNeedle, error) {
	sc := n.scaleFor(sizeKey)
	res := userThemeScreenRes[sizeKey]
	anchor := w / 2
	if n.AnchorX != nil {
		anchor = *n.AnchorX
		if anchor >= w {
			return nil, fmt.Errorf("needle.anchor_x %d is not a pixel column of the needle picture (0 to %d)", anchor, w-1)
		}
	}
	ln := &loadedNeedle{Res: res, X88: *sc.X88, X108: *sc.X108, Y: *sc.Y, AnchorX: anchor, W: w, H: h}
	if left := ln.X88 - anchor; left < 0 {
		return nil, fmt.Errorf("needle.%s: at 88.0 the needle starts at x=%d, left of the screen", sizeKey, left)
	}
	if right := ln.X108 - anchor + w; right > res[0] {
		return nil, fmt.Errorf("needle.%s: at 108.0 the needle ends at x=%d, past the screen's right edge (%d)",
			sizeKey, right, res[0])
	}
	if bottom := ln.Y + h; bottom > res[1] {
		return nil, fmt.Errorf("needle.%s: the %d px tall needle at y=%d ends at y=%d, below the screen (%d)",
			sizeKey, h, ln.Y, bottom, res[1])
	}
	return ln, nil
}

// checkUserImage checks an image from its header only and says what it takes in RAM decoded (four
// bytes a pixel, eight for a 16-bit PNG, never less than its own size). It never decodes the pixels:
// addonapi.ImageBytes bounds the header at 1280x800 and the daemon refuses pixels that differ from
// the header, so the header is all the add-on needs.
func checkUserImage(fname string, data []byte) (decodedCost int, err error) {
	if len(data) == 0 {
		return 0, fmt.Errorf("image %q is empty", fname)
	}
	if len(data) > addonapi.MaxImage {
		return 0, fmt.Errorf("image %q is %d bytes (limit %d)", fname, len(data), addonapi.MaxImage)
	}
	if err := addonapi.ImageBytes(data); err != nil {
		return 0, fmt.Errorf("image %q: %w", fname, err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("image %q could not be read: %w", fname, err)
	}
	if format != "png" && format != "jpeg" {
		return 0, fmt.Errorf("image %q format %q is not PNG or JPEG", fname, format)
	}
	if err := addonapi.ImageSize(cfg.Width, cfg.Height); err != nil {
		return 0, fmt.Errorf("image %q: %w", fname, err)
	}
	bpp := 4
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model, color.Alpha16Model:
		bpp = 8
	}
	return max(cfg.Width*cfg.Height*bpp, len(data)), nil
}

// contrastSampleLong is the longest side of the background copy ValidLook measures contrast on.
const contrastSampleLong = 640

// contrastSample decodes a background once and returns a box-filtered copy at most
// contrastSampleLong pixels on its longer side (smaller if needed to stay under addonapi.MaxImage),
// encoded as a PNG, for ValidLook's contrast check.
// ValidLook decodes the background it is given, and is called for both the idle and the playing
// scene; handing it the small copy keeps the theme load from holding a full-size decode (about
// 8 MB for a 1280x800 progressive JPEG or 16-bit PNG) twice more. Contrast is measured as means
// over cells of the text's box, which a box filter keeps.
func contrastSample(data []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	f := (max(w, h) + contrastSampleLong - 1) / contrastSampleLong
	if f <= 1 {
		return data, nil
	}
	dw, dh := max(1, w/f), max(1, h/f)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	// RGBA64At returns a struct, where At boxes every pixel's color on the heap; every decoded PNG
	// and JPEG has it.
	px := func(x, y int) (r, g, b, a uint32) { return src.At(x, y).RGBA() }
	if fast, ok := src.(image.RGBA64Image); ok {
		px = func(x, y int) (r, g, b, a uint32) {
			c := fast.RGBA64At(x, y)
			return uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)
		}
	}
	n := uint32(f * f)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var r, g, bl, a uint32
			for yy := 0; yy < f; yy++ {
				for xx := 0; xx < f; xx++ {
					pr, pg, pb, pa := px(b.Min.X+x*f+xx, b.Min.Y+y*f+yy)
					r, g, bl, a = r+pr, g+pg, bl+pb, a+pa
				}
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i+0] = uint8(r / n >> 8)
			dst.Pix[i+1] = uint8(g / n >> 8)
			dst.Pix[i+2] = uint8(bl / n >> 8)
			dst.Pix[i+3] = uint8(a / n >> 8)
		}
	}
	src = nil // let the full-size decode go before encoding the copy
	// A photo's copy as a PNG can be larger than the JPEG it came from, and ValidLook refuses an
	// image over addonapi.MaxImage: halve the copy until it fits. Cell means survive the halving.
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	for {
		var buf bytes.Buffer
		if err := enc.Encode(&buf, dst); err != nil {
			return nil, err
		}
		if buf.Len() <= addonapi.MaxImage || dst.Bounds().Dx() < 2 || dst.Bounds().Dy() < 2 {
			return buf.Bytes(), nil
		}
		dst = halve(dst)
	}
}

// halve is a 2x2 box filter of an RGBA image.
func halve(src *image.RGBA) *image.RGBA {
	w, h := src.Bounds().Dx()/2, src.Bounds().Dy()/2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := dst.PixOffset(x, y)
			for c := 0; c < 4; c++ {
				var sum int
				for yy := 0; yy < 2; yy++ {
					for xx := 0; xx < 2; xx++ {
						sum += int(src.Pix[src.PixOffset(2*x+xx, 2*y+yy)+c])
					}
				}
				dst.Pix[o+c] = uint8(sum / 4)
			}
		}
	}
	return dst
}

// userImagesKey is a short hash of a theme's image names and bytes, so an edited theme saved under
// the same folder name is uploaded again.
func userImagesKey(images map[string][]byte) string {
	names := make([]string, 0, len(images))
	for name := range images {
		names = append(names, name)
	}
	slices.Sort(names)
	h := sha256.New()
	for _, name := range names {
		fmt.Fprintf(h, "%s:%d:", name, len(images[name]))
		h.Write(images[name])
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// listLibraryThemes scans the top level of the "themes" library for candidate theme folders.
func listLibraryThemes(ctx context.Context, api deviceAPI) ([]string, string, error) {
	statuses, err := api.LibraryStatus(ctx)
	if err != nil {
		if addonapi.CodeOf(err) == addonapi.CodeUnavailable || addonapi.CodeOf(err) == addonapi.CodeDenied {
			return nil, addonapi.LibraryNone, nil
		}
		return nil, addonapi.LibraryUnreachable, err
	}
	state := addonapi.LibraryNone
	for _, st := range statuses {
		if st.Use == themeLibraryUse {
			state = st.State
			break
		}
	}
	if state != addonapi.LibraryOK {
		return nil, state, nil
	}

	var folders []string
	cursor := ""
	for {
		page, err := api.LibraryList(ctx, themeLibraryUse, "", cursor)
		if err != nil {
			return nil, addonapi.LibraryUnreachable, err
		}
		for _, e := range page.Entries {
			if !e.Dir || strings.HasPrefix(e.Name, ".") {
				continue
			}
			if err := validateThemeFolderName(e.Name); err != nil {
				continue
			}
			folders = append(folders, e.Name)
			if len(folders) >= maxUserThemeFolders {
				return folders, addonapi.LibraryOK, nil
			}
		}
		if page.Cursor == "" {
			break
		}
		cursor = page.Cursor
	}
	return folders, addonapi.LibraryOK, nil
}

// loadUserTheme reads and strictly validates a user theme folder from the "themes" library for spec.
func loadUserTheme(ctx context.Context, api deviceAPI, reader libraryFileReader, folder string, spec ScreenSpec) (*loadedUserTheme, error) {
	if err := validateThemeFolderName(folder); err != nil {
		return nil, err
	}
	// A load (for Save and for Test alike) reads up to five images (four roles and a needle) and decodes the background once;
	// hand that memory back right away, so a second load does not stack on the first's garbage and
	// the add-on stays well inside its memory budget.
	defer debug.FreeOSMemory()
	statuses, err := api.LibraryStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("themes library unavailable: %w", err)
	}
	libState := addonapi.LibraryNone
	for _, st := range statuses {
		if st.Use == themeLibraryUse {
			libState = st.State
			break
		}
	}
	switch libState {
	case addonapi.LibraryNone:
		return nil, fmt.Errorf("no themes library folder is configured")
	case addonapi.LibraryUnreachable:
		return nil, fmt.Errorf("themes library is unreachable")
	}

	// List the theme folder to verify entry count and that theme.json exists.
	entries, err := api.LibraryList(ctx, themeLibraryUse, folder, "")
	if err != nil {
		return nil, fmt.Errorf("open theme folder %q: %w", folder, err)
	}
	if len(entries.Entries) > maxUserThemeFiles || entries.Cursor != "" {
		return nil, fmt.Errorf("theme folder %q contains more than %d files", folder, maxUserThemeFiles)
	}
	fileSizes := make(map[string]int64, len(entries.Entries))
	for _, e := range entries.Entries {
		if !e.Dir {
			fileSizes[e.Name] = e.Size
		}
	}
	if sz, ok := fileSizes["theme.json"]; !ok {
		return nil, fmt.Errorf("theme folder %q is missing theme.json", folder)
	} else if sz > maxThemeJSONBytes {
		return nil, fmt.Errorf("theme.json is %d bytes (limit %d)", sz, maxThemeJSONBytes)
	}

	rawJSON, err := reader.ReadFile(ctx, themeLibraryUse, path.Join(folder, "theme.json"), maxThemeJSONBytes)
	if err != nil {
		return nil, fmt.Errorf("read theme.json: %w", err)
	}
	var cfg userThemeConfig
	if err := addonapi.Unmarshal(rawJSON, &cfg); err != nil {
		return nil, fmt.Errorf("invalid theme.json: %w", err)
	}
	ground, hasGround, err := validateUserThemeConfig(&cfg)
	if err != nil {
		return nil, err
	}

	loaded := &loadedUserTheme{
		Folder:    folder,
		Config:    cfg,
		Ground:    ground,
		HasGround: hasGround,
		Images:    map[string][]byte{},
	}

	type imageRole struct {
		slotName string
		filename string
		target   *string
	}
	roles := []imageRole{
		{slotName: "ut_bg", filename: cfg.Images.Background, target: &loaded.BGName},
		{slotName: "ut_header", filename: cfg.Images.Header, target: &loaded.HeaderName},
		{slotName: "ut_playing", filename: cfg.Images.Playing, target: &loaded.PlayingName},
		{slotName: "ut_idle", filename: cfg.Images.Idle, target: &loaded.IdleName},
	}
	// The needle is read only on a screen size it has a block for; elsewhere it is not drawn.
	sizeKey := spec.sizeKey()
	if cfg.Needle != nil {
		if cfg.Needle.scaleFor(sizeKey) != nil {
			roles = append(roles, imageRole{slotName: "ut_needle", filename: cfg.Needle.Image, target: &loaded.NeedleName})
		} else {
			loaded.NeedleSkipped = sizeKey
		}
	}

	byFilename := map[string]string{}
	totalCost := 0
	for _, role := range roles {
		if role.filename == "" {
			continue
		}
		if existing, ok := byFilename[role.filename]; ok {
			*role.target = existing
			continue
		}
		if len(loaded.Images) >= maxUserThemeImageCount {
			return nil, fmt.Errorf("user theme defines more than %d images", maxUserThemeImageCount)
		}
		sz, ok := fileSizes[role.filename]
		if !ok {
			return nil, fmt.Errorf("image %q not found in theme folder %q", role.filename, folder)
		}
		if sz > addonapi.MaxImage {
			return nil, fmt.Errorf("image %q is %d bytes (limit %d)", role.filename, sz, addonapi.MaxImage)
		}
		data, err := reader.ReadFile(ctx, themeLibraryUse, path.Join(folder, role.filename), addonapi.MaxImage)
		if err != nil {
			return nil, fmt.Errorf("read image %q: %w", role.filename, err)
		}
		cost, err := checkUserImage(role.filename, data)
		if err != nil {
			return nil, err
		}
		totalCost += cost
		if totalCost > addonapi.MaxLookBudget {
			return nil, fmt.Errorf("theme images decode to %d bytes (limit %d)", totalCost, addonapi.MaxLookBudget)
		}
		loaded.Images[role.slotName] = data
		byFilename[role.filename] = role.slotName
		*role.target = role.slotName
	}

	if loaded.NeedleName != "" {
		// Header only, as checkUserImage: the size the needle is drawn at.
		nc, _, err := image.DecodeConfig(bytes.NewReader(loaded.Images[loaded.NeedleName]))
		if err != nil {
			return nil, fmt.Errorf("image %q could not be read: %w", cfg.Needle.Image, err)
		}
		loaded.Needle, err = placeUserNeedle(cfg.Needle, sizeKey, nc.Width, nc.Height)
		if err != nil {
			return nil, err
		}
	}

	// Validate the assembled look scene (both idle and playing states) with addonapi.ValidLook
	// so layout bounds, Spot circle containment, reserved zones, budget, and 4.5:1 WCAG contrast
	// are enforced strictly before activating the theme.
	loaded.ContentKey = userImagesKey(loaded.Images)

	// ValidLook decodes the background for its contrast check; give it a small copy decoded once
	// here rather than letting it decode the full image for each state.
	checkImages := loaded.Images
	if loaded.BGName != "" {
		sample, err := contrastSample(loaded.Images[loaded.BGName])
		if err != nil {
			return nil, fmt.Errorf("background image %q could not be decoded: %w", cfg.Images.Background, err)
		}
		checkImages = maps.Clone(loaded.Images)
		checkImages[loaded.BGName] = sample
	}
	opts := spec.LookOptions()
	if hasGround {
		opts.Ground = ground
		if ground == 0 {
			opts.TextColor = 0xffffff
		}
	}
	sampleStations := []Station{{Name: "Sample FM"}}
	idle := nowPlayingView{playing: false, station: "Radio", subtitle: "Tap a station to play", activeIndex: -1}
	playing := nowPlayingView{playing: true, station: "Sample FM", subtitle: "Artist — Track", activeIndex: 0}
	validScene := func(scene addonapi.Block) error {
		lookRaw, err := addonapi.Marshal(scene)
		if err != nil {
			return fmt.Errorf("marshal theme scene: %w", err)
		}
		return addonapi.ValidLook(lookRaw, checkImages, opts)
	}
	for _, np := range []nowPlayingView{idle, playing} {
		if err := validScene(loaded.sceneWithNeedle(spec, sampleStations, np, nil)); err != nil {
			return nil, fmt.Errorf("theme fails display validation: %w", err)
		}
	}
	if loaded.Needle != nil {
		// The needle parked at 88.0 (idle), at 108.0 (playing), and the whole box it sweeps between
		// them: a reserved zone between the ends (the Show's top-center status pill) is caught too.
		at88, at108, sweep := loaded.Needle.box(dialMinMHz), loaded.Needle.box(dialMaxMHz), loaded.Needle.sweep()
		for _, c := range []struct {
			where string
			np    nowPlayingView
			box   *[4]float64
		}{
			{"at 88.0", idle, &at88},
			{"at 108.0", playing, &at108},
			{"between 88.0 and 108.0", playing, &sweep},
		} {
			if err := validScene(loaded.sceneWithNeedle(spec, sampleStations, c.np, c.box)); err != nil {
				return nil, fmt.Errorf("needle.%s fails display validation %s: %w", sizeKey, c.where, err)
			}
		}
	}

	return loaded, nil
}
