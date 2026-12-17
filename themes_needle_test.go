package main

import (
	"context"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

type needleTestSize struct {
	name   string
	family string
	w, h   int
	block  string // the theme.json needle block for this size
	x88    float64
	x108   float64
	y      float64
}

var needleTestSizes = []needleTestSize{
	{"show5", "show", 960, 480, `"show5": {"x88": 160, "x108": 800, "y": 150}`, 160, 800, 150},
	{"show8", "show", 1280, 800, `"show8": {"x88": 200, "x108": 1080, "y": 300}`, 200, 1080, 300},
	{"spot", "spot", 480, 480, `"spot": {"x88": 100, "x108": 380, "y": 200}`, 100, 380, 200},
}

// needleFake sets up a device of the given size with a user theme folder "tuner" holding a dark
// background, a 16x90 needle, and the theme.json given.
func needleFake(t *testing.T, sz needleTestSize, themeJSON string) *fakeDeviceAPI {
	t.Helper()
	fake := newFakeDeviceAPI(sz.family, []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "WNYC 93.9", Source: addonapi.RadioSourceSaved},
		{Name: "Jazz 24", Source: addonapi.RadioSourceSaved},
	})
	fake.welcome.Device.Width, fake.welcome.Device.Height = sz.w, sz.h
	fake.libraryState = addonapi.LibraryOK
	fake.libraryFiles["tuner/theme.json"] = []byte(themeJSON)
	fake.libraryFiles["tuner/bg.png"] = makeSolidPNG(t, sz.w, sz.h, color.RGBA{R: 18, G: 22, B: 32, A: 255})
	fake.libraryFiles["tuner/needle.png"] = makeSolidPNG(t, 16, 90, color.RGBA{R: 220, G: 40, B: 30, A: 255})
	fake.welcome.Settings = map[string]any{"theme": "tuner"}
	return fake
}

func needleThemeJSON(blocks string) string {
	return `{"layout": "classic", "images": {"background": "bg.png"},
		"needle": {"image": "needle.png", ` + blocks + `}}`
}

func TestUserThemeNeedleMovesAndParks(t *testing.T) {
	ctx := context.Background()
	for _, sz := range needleTestSizes {
		t.Run(sz.name, func(t *testing.T) {
			fake := needleFake(t, sz, needleThemeJSON(sz.block))
			ctrl := newControllerWithLibrary(fake, fake)
			if err := ctrl.init(ctx); err != nil {
				t.Fatalf("init: %v", err)
			}
			if ctrl.activeUser == nil {
				t.Fatalf("user theme fell back: %q", ctrl.themeStatus)
			}
			if _, ok := fake.images["ut_needle"]; !ok {
				t.Fatal("needle image was not put")
			}
			stations := ctrl.activeStations()
			placed := placeDialStations(stations)
			res := userThemeScreenRes[sz.name]
			anchor := 8.0 // half the 16 px needle
			wantLeft := func(f float64) float64 {
				return sz.x88 + (f-88)/20*(sz.x108-sz.x88) - anchor
			}
			check := func(label string, f float64) {
				t.Helper()
				slot := mustFindSlot(t, fake.lastScene(t), slotNeedleID)
				if slot.Block.Name != "ut_needle" {
					t.Errorf("%s: needle slot image = %q, want ut_needle", label, slot.Block.Name)
				}
				got := []float64{slot.Box[0] * float64(res[0]), slot.Box[1] * float64(res[1]),
					slot.Box[2] * float64(res[0]), slot.Box[3] * float64(res[1])}
				want := []float64{wantLeft(f), sz.y, 16, 90}
				for i := range got {
					if math.Abs(got[i]-want[i]) > 1e-6 {
						t.Errorf("%s: needle box (px) = %v, want %v", label, got, want)
						break
					}
				}
			}

			check("idle", 88)
			putsBefore := len(fake.putCalls)
			for i := range stations {
				ctrl.handleScreen(ctx, addonapi.ScreenEvent{
					Event: addonapi.EventTouch,
					Touch: addonapi.TouchEvent{ID: tileID(i), On: addonapi.OnPage},
				})
				check("playing "+stations[i].Name, placed[i])
			}
			if math.Abs(placed[0]-90.3) > 1e-9 || math.Abs(placed[1]-93.9) > 1e-9 {
				t.Errorf("name-token placement = %v, want 90.3 and 93.9 first", placed)
			}
			// Stop: tap the playing station again; the needle parks at 88.0.
			ctrl.handleScreen(ctx, addonapi.ScreenEvent{
				Event: addonapi.EventTouch,
				Touch: addonapi.TouchEvent{ID: tileID(len(stations) - 1), On: addonapi.OnPage},
			})
			check("stopped", 88)
			if len(fake.putCalls) != putsBefore {
				t.Errorf("moving the needle put images again: %v", fake.putCalls[putsBefore:])
			}

			ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
				Call: 7, Values: map[string]any{"theme": "tuner"},
			}))
			if len(fake.testReplies) != 1 || !fake.testReplies[0].OK ||
				!strings.Contains(fake.testReplies[0].Text, "with its tuning needle") {
				t.Errorf("settings.test reply = %+v, want ok and the needle named", fake.testReplies)
			}
		})
	}
}

func TestUserThemeNeedleCustomStationDialAndAnchor(t *testing.T) {
	ctx := context.Background()
	sz := needleTestSizes[1]
	fake := needleFake(t, sz, `{"layout": "classic", "images": {"background": "bg.png"},
		"needle": {"image": "needle.png", "anchor_x": 3, `+sz.block+`}}`)
	fake.welcome.Settings = map[string]any{
		"theme":          "tuner",
		"station_1_name": "Night Owl",
		"station_1_url":  "https://example.com/owl.mp3",
		"station_1_dial": "101.5",
	}
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}
	if ctrl.activeUser == nil {
		t.Fatalf("user theme fell back: %q", ctrl.themeStatus)
	}
	np := nowPlayingView{playing: true, station: "Night Owl", activeIndex: 0}
	scene := ctrl.activeUser.buildScene(ctrl.spec, ctrl.activeStations(), np)
	slot := mustFindSlot(t, scene, slotNeedleID)
	want := sz.x88 + (101.5-88)/20*(sz.x108-sz.x88) - 3
	if got := slot.Box[0] * 1280; math.Abs(got-want) > 1e-6 {
		t.Errorf("needle left at 101.5 = %.3f px, want %.3f", got, want)
	}
}

func TestUserThemeNeedleMissingSizeSkipped(t *testing.T) {
	ctx := context.Background()
	// Only a show5 block: on the Show 8 and the Spot the needle is not drawn and not read.
	for _, sz := range needleTestSizes[1:] {
		t.Run(sz.name, func(t *testing.T) {
			fake := needleFake(t, sz, needleThemeJSON(needleTestSizes[0].block))
			ctrl := newControllerWithLibrary(fake, fake)
			if err := ctrl.init(ctx); err != nil {
				t.Fatalf("init: %v", err)
			}
			if ctrl.activeUser == nil {
				t.Fatalf("user theme fell back: %q", ctrl.themeStatus)
			}
			if _, ok := findSlot(fake.lastScene(t), slotNeedleID); ok {
				t.Error("needle drawn on a size with no block")
			}
			if _, ok := fake.images["ut_needle"]; ok {
				t.Error("needle image put on a size with no block")
			}
			ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
				Call: 8, Values: map[string]any{"theme": "tuner"},
			}))
			if len(fake.testReplies) != 1 || !fake.testReplies[0].OK {
				t.Fatalf("settings.test reply = %+v, want ok", fake.testReplies)
			}
			text := fake.testReplies[0].Text
			if !strings.Contains(text, "no "+sz.name+" block") || strings.Count(text, "needle") != 2 {
				t.Errorf("settings.test text = %q, want the missing %s block named once", text, sz.name)
			}
		})
	}
}

func TestUserThemeNeedleInvalidFallsBack(t *testing.T) {
	ctx := context.Background()
	show5, show8, spot := needleTestSizes[0], needleTestSizes[1], needleTestSizes[2]
	cases := []struct {
		name  string
		size  needleTestSize
		json  string
		extra map[string][]byte
		want  string
	}{
		{"bad_name", show8, `{"layout": "classic", "needle": {"image": "../needle.png", ` + show8.block + `}}`, nil, "needle.image"},
		{"bad_ext", show8, `{"layout": "classic", "needle": {"image": "needle.gif", ` + show8.block + `}}`, nil, ".png"},
		{"no_image", show8, `{"layout": "classic", "needle": {` + show8.block + `}}`, nil, "needle.image is missing"},
		{"no_blocks", show8, `{"layout": "classic", "needle": {"image": "needle.png"}}`, nil, "no show5, show8, or spot block"},
		{"missing_y", show8, needleThemeJSON(`"show8": {"x88": 200, "x108": 1080}`), nil, "needs x88, x108, and y"},
		{"x88_not_left", show8, needleThemeJSON(`"show8": {"x88": 900, "x108": 900, "y": 300}`), nil, "must be left of x108"},
		{"x88_right_of_x108", show8, needleThemeJSON(`"show8": {"x88": 1000, "x108": 300, "y": 300}`), nil, "must be left of x108"},
		{"x108_off_screen", show8, needleThemeJSON(`"show8": {"x88": 200, "x108": 1400, "y": 300}`), nil, "pixel columns of the 1280x800 screen"},
		{"x108_at_screen_width", show8, needleThemeJSON(`"show8": {"x88": 200, "x108": 1280, "y": 300}`), nil, "pixel columns of the 1280x800 screen"},
		{"y_off_screen", show5, needleThemeJSON(`"show5": {"x88": 160, "x108": 800, "y": 480}`), nil, "inside the 960x480 screen"},
		{"float_number", show8, needleThemeJSON(`"show8": {"x88": 200.5, "x108": 1080, "y": 300}`), nil, "invalid theme.json"},
		{"unknown_field", show8, needleThemeJSON(`"show8": {"x88": 200, "x108": 1080, "y": 300, "x98": 640}`), nil, "invalid theme.json"},
		{"negative_anchor", show8, `{"layout": "classic", "needle": {"image": "needle.png", "anchor_x": -1, ` + show8.block + `}}`, nil, "anchor_x"},
		{"anchor_past_width", show8, `{"layout": "classic", "needle": {"image": "needle.png", "anchor_x": 17, ` + show8.block + `}}`, nil, "anchor_x"},
		{"left_edge_at_88", show8, needleThemeJSON(`"show8": {"x88": 4, "x108": 1080, "y": 300}`), nil, "left of the screen"},
		{"right_edge_at_108", show8, needleThemeJSON(`"show8": {"x88": 200, "x108": 1275, "y": 300}`), nil, "right edge"},
		{"bottom_edge", show8, needleThemeJSON(`"show8": {"x88": 200, "x108": 1080, "y": 750}`), nil, "below the screen"},
		// The Show's small time sits top left: the needle parked at 88.0 covers it.
		{"small_time_at_88", show8, needleThemeJSON(`"show8": {"x88": 60, "x108": 1080, "y": 20}`), nil, "at 88.0"},
		// A needle only reaching the top-center status pill at 108.0.
		{"status_pill_at_108", show8, needleThemeJSON(`"show8": {"x88": 280, "x108": 640, "y": 0}`), nil, "at 108.0"},
		// Both ends clear of the status pill, but the sweep between them crosses it.
		{"status_pill_between", show8, needleThemeJSON(`"show8": {"x88": 280, "x108": 1100, "y": 0}`), nil, "between 88.0 and 108.0"},
		// On the Spot, the ends of a scale high up leave the circle.
		{"spot_circle", spot, needleThemeJSON(`"spot": {"x88": 10, "x108": 460, "y": 200}`), nil, "circle"},
		{"spot_small_time", spot, needleThemeJSON(`"spot": {"x88": 150, "x108": 330, "y": 30}`), nil, "small time"},
		{"needle_too_big", show8, needleThemeJSON(show8.block),
			map[string][]byte{"tuner/needle.png": make([]byte, addonapi.MaxImage+1)}, "limit"},
		{"needle_corrupt", show8, needleThemeJSON(show8.block),
			map[string][]byte{"tuner/needle.png": []byte("not a png")}, "needle.png"},
		{"needle_missing", show8, needleThemeJSON(show8.block),
			map[string][]byte{"tuner/needle.png": nil}, "not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := needleFake(t, tc.size, tc.json)
			for k, v := range tc.extra {
				if v == nil {
					delete(fake.libraryFiles, k)
				} else {
					fake.libraryFiles[k] = v
				}
			}
			ctrl := newControllerWithLibrary(fake, fake)
			if err := ctrl.init(ctx); err != nil {
				t.Fatalf("init should fall back cleanly, got: %v", err)
			}
			if ctrl.activeUser != nil {
				t.Fatal("bad needle accepted")
			}
			if ctrl.activeBuiltin.ID != defaultThemeID || fake.lastScene(t).Image != "bg_dial" {
				t.Fatalf("fallback = %q (scene image %q), want the dial", ctrl.activeBuiltin.ID, fake.lastScene(t).Image)
			}
			if !strings.Contains(ctrl.themeStatus, tc.want) {
				t.Errorf("themeStatus = %q, want substring %q", ctrl.themeStatus, tc.want)
			}
			ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
				Call: 9, Values: map[string]any{"theme": "tuner"},
			}))
			if len(fake.testReplies) != 1 || fake.testReplies[0].OK {
				t.Fatalf("settings.test reply = %+v, want ok=false", fake.testReplies)
			}
		})
	}
}

// The needle counts toward the 8 MB decoded budget like any other theme image.
func TestUserThemeNeedleCountsTowardBudget(t *testing.T) {
	ctx := context.Background()
	sz := needleTestSizes[1]
	fake := needleFake(t, sz, `{"layout": "banner",
		"images": {"background": "bg.png", "idle": "off.png"},
		"needle": {"image": "big.png", "show8": {"x88": 0, "x108": 1, "y": 0}}}`)
	fake.libraryFiles["tuner/off.png"] = makeSolidPNG(t, 1280, 800, color.RGBA{R: 40, G: 44, B: 52, A: 255})
	fake.libraryFiles["tuner/big.png"] = makeSolidPNG(t, 1279, 800, color.RGBA{R: 40, G: 44, B: 52, A: 255})
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}
	if ctrl.activeUser != nil || !strings.Contains(ctrl.themeStatus, "decode to") {
		t.Fatalf("over-budget needle: activeUser=%v status=%q", ctrl.activeUser != nil, ctrl.themeStatus)
	}
}
