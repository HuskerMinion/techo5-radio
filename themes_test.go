package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

func makeSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode solid png %dx%d: %v", w, h, err)
	}
	return buf.Bytes()
}

func findSlot(root addonapi.Block, id string) (addonapi.Slot, bool) {
	for _, s := range root.Slots {
		if s.ID == id {
			return s, true
		}
	}
	return addonapi.Slot{}, false
}

func mustFindSlot(t *testing.T, root addonapi.Block, id string) addonapi.Slot {
	t.Helper()
	s, ok := findSlot(root, id)
	if !ok {
		t.Fatalf("slot %q not found in scene", id)
	}
	return s
}

func TestAllBuiltinThemesAllSizes(t *testing.T) {
	wantIDs := []string{"dial", "pushbutton", "jukebox", "treehouse"}
	gotIDs := make([]string, len(builtinThemes))
	for i, th := range builtinThemes {
		gotIDs[i] = th.ID
	}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("builtinThemes IDs = %v, want %v", gotIDs, wantIDs)
	}

	specs := []struct {
		name string
		spec ScreenSpec
	}{
		{"show5", ScreenSpec{Family: "show", Width: 960, Height: 480, Round: false}},
		{"show8", ScreenSpec{Family: "show", Width: 1280, Height: 800, Round: false}},
		{"spot", ScreenSpec{Family: "spot", Width: 480, Height: 480, Round: true}},
	}

	sampleStations := []Station{
		{Name: "KEXP 90.3"},
		{Name: "BBC Radio 6 Music"},
		{Name: "Jazz 24"},
		{Name: "NPR News"},
		{Name: "WFMU"},
		{Name: "SomaFM Groove Salad"},
		{Name: "FIP Paris"},
		{Name: "KCRW 89.9"},
		{Name: "WNYC 93.9"},
		{Name: "WXPN 88.5"},
		{Name: "Radio Paradise"},
	}

	states := []struct {
		name     string
		stations []Station
		np       nowPlayingView
	}{
		{
			name:     "empty",
			stations: nil,
			np:       nowPlayingView{station: "Radio", subtitle: "Tap Refresh", activeIndex: -1},
		},
		{
			name:     "idle",
			stations: sampleStations[:4],
			np:       nowPlayingView{station: "Radio", subtitle: "Tap a station to play", activeIndex: -1},
		},
		{
			name:     "playing_first",
			stations: sampleStations[:4],
			np:       nowPlayingView{playing: true, station: "KEXP 90.3", subtitle: "Khruangbin — People Everywhere", activeIndex: 0},
		},
		{
			name:     "playing_preset3",
			stations: sampleStations,
			np:       nowPlayingView{playing: true, station: "Jazz 24", subtitle: "Live radio", activeIndex: 2},
		},
		{
			name:     "playing_cardB2",
			stations: sampleStations,
			np:       nowPlayingView{playing: true, station: "FIP Paris", subtitle: "Live radio", activeIndex: 6},
		},
		{
			name:     "playing_beyond10",
			stations: sampleStations,
			np:       nowPlayingView{playing: true, station: "Radio Paradise", subtitle: "Live radio", activeIndex: 10},
		},
	}

	for _, th := range builtinThemes {
		for _, sc := range specs {
			for _, st := range states {
				name := th.ID + "/" + sc.name + "/" + st.name
				t.Run(name, func(t *testing.T) {
					plan, err := th.imagePlan(sc.spec, st.np)
					if err != nil {
						t.Fatalf("imagePlan: %v", err)
					}
					files := make(map[string][]byte, len(plan))
					totalCost := 0
					for imgName, assetPath := range plan {
						data, rerr := themeAssets.ReadFile(assetPath)
						if rerr != nil {
							t.Fatalf("read %s: %v", assetPath, rerr)
						}
						if len(data) > addonapi.MaxImage {
							t.Fatalf("%s (%s) = %d bytes, over MaxImage %d", imgName, assetPath, len(data), addonapi.MaxImage)
						}
						w, h, derr := addonapi.ImageDimensions(data)
						if derr != nil {
							t.Fatalf("%s ImageDimensions: %v", assetPath, derr)
						}
						if err := addonapi.ImageSize(w, h); err != nil {
							t.Fatalf("%s ImageSize(%dx%d): %v", assetPath, w, h, err)
						}
						if imgName == th.bgImageName() && (w != sc.spec.Width || h != sc.spec.Height) {
							t.Fatalf("bg %s dimensions = %dx%d, want %dx%d", assetPath, w, h, sc.spec.Width, sc.spec.Height)
						}
						totalCost += addonapi.ImageCost(w, h, len(data))
						files[imgName] = data
					}
					if totalCost > addonapi.MaxLookBudget {
						t.Fatalf("decoded budget = %d > MaxLookBudget %d", totalCost, addonapi.MaxLookBudget)
					}

					scene := th.buildScene(sc.spec, st.stations, st.np)
					opts := sc.spec.LookOptions()
					if err := addonapi.ValidCanvas(scene, opts, nil); err != nil {
						t.Fatalf("ValidCanvas(face): %v", err)
					}
					fullOpts := addonapi.LookOptions{
						Width:  sc.spec.Width,
						Height: sc.spec.Height,
						Round:  sc.spec.Round,
						Full:   true,
					}
					if err := addonapi.ValidCanvas(scene, fullOpts, nil); err != nil {
						t.Fatalf("ValidCanvas(full): %v", err)
					}
					raw, err := addonapi.Marshal(scene)
					if err != nil {
						t.Fatalf("Marshal scene: %v", err)
					}
					if err := addonapi.ValidLook(raw, files, opts); err != nil {
						t.Fatalf("ValidLook: %v", err)
					}
				})
			}
		}
	}
}

func TestNeedlePlacementFormula(t *testing.T) {
	specs := []struct {
		name string
		spec ScreenSpec
	}{
		{"show5", ScreenSpec{Family: "show", Width: 960, Height: 480}},
		{"show8", ScreenSpec{Family: "show", Width: 1280, Height: 800}},
		{"spot", ScreenSpec{Family: "spot", Width: 480, Height: 480, Round: true}},
	}
	needleThemeIDs := []string{"dial", "pushbutton", "treehouse"}

	for _, id := range needleThemeIDs {
		th, ok := lookupBuiltinTheme(id)
		if !ok {
			t.Fatalf("theme %q not found", id)
		}
		for _, sc := range specs {
			t.Run(id+"/"+sc.name, func(t *testing.T) {
				lay, err := loadThemeSizeLayout(th.ID, sc.name)
				if err != nil {
					t.Fatalf("loadThemeSizeLayout: %v", err)
				}
				w, h := float64(lay.Res[0]), float64(lay.Res[1])

				// Verify formula at 88, 98, and 108 MHz.
				for _, freq := range []float64{88.0, 98.0, 108.0} {
					stations := []Station{{Name: "Test FM", Dial: fmt.Sprintf("%.1f", freq)}}
					np := nowPlayingView{playing: true, station: "Test FM", activeIndex: 0}
					scene := th.buildScene(sc.spec, stations, np)
					slot := mustFindSlot(t, scene, slotNeedleID)

					wantLeft := lay.X88 + (freq-88.0)/20.0*(lay.X108-lay.X88) - lay.Needle.AnchorX
					gotLeft := slot.Box[0] * w
					gotTop := slot.Box[1] * h
					gotW := slot.Box[2] * w
					gotH := slot.Box[3] * h

					if math.Abs(gotLeft-wantLeft) > 1e-6 {
						t.Errorf("f=%.1f left = %.4f, want %.4f", freq, gotLeft, wantLeft)
					}
					if math.Abs(gotTop-float64(lay.Needle.TopY)) > 1e-6 {
						t.Errorf("f=%.1f top_y = %.4f, want %d", freq, gotTop, lay.Needle.TopY)
					}
					if math.Abs(gotW-float64(lay.Needle.SpriteSize[0])) > 1e-6 {
						t.Errorf("f=%.1f width = %.4f, want %d", freq, gotW, lay.Needle.SpriteSize[0])
					}
					if math.Abs(gotH-float64(lay.Needle.SpriteSize[1])) > 1e-6 {
						t.Errorf("f=%.1f height = %.4f, want %d", freq, gotH, lay.Needle.SpriteSize[1])
					}
				}

				// Idle parks at the left end (88 MHz).
				stations := []Station{{Name: "High 105.0", Dial: "105.0"}}
				idleScene := th.buildScene(sc.spec, stations, nowPlayingView{station: "Radio", activeIndex: -1})
				idleSlot := mustFindSlot(t, idleScene, slotNeedleID)
				wantIdleLeft := lay.X88 - lay.Needle.AnchorX
				if gotLeft := idleSlot.Box[0] * w; math.Abs(gotLeft-wantIdleLeft) > 1e-6 {
					t.Errorf("idle needle left = %.4f, want %.4f (parked at 88)", gotLeft, wantIdleLeft)
				}
			})
		}
	}
}

func TestPushbuttonKey3AndJukeboxCardB2(t *testing.T) {
	specs := []struct {
		name string
		spec ScreenSpec
	}{
		{"show5", ScreenSpec{Family: "show", Width: 960, Height: 480}},
		{"show8", ScreenSpec{Family: "show", Width: 1280, Height: 800}},
		{"spot", ScreenSpec{Family: "spot", Width: 480, Height: 480, Round: true}},
	}

	stations := make([]Station, 11)
	for i := range stations {
		stations[i] = Station{Name: fmt.Sprintf("Station %d", i+1)}
	}

	pb, ok := lookupBuiltinTheme("pushbutton")
	if !ok {
		t.Fatal("pushbutton theme not found")
	}
	for _, sc := range specs {
		t.Run("pushbutton_key3_"+sc.name, func(t *testing.T) {
			lay, err := loadThemeSizeLayout("pushbutton", sc.name)
			if err != nil {
				t.Fatalf("loadThemeSizeLayout: %v", err)
			}
			// 3rd station (index 2) -> preset key 3.
			np := nowPlayingView{playing: true, station: stations[2].Name, activeIndex: 2}
			plan, err := pb.imagePlan(sc.spec, np)
			if err != nil {
				t.Fatalf("imagePlan: %v", err)
			}
			wantAsset := fmt.Sprintf("assets/pushbutton/key_%s_3.png", sc.name)
			if got := plan[pb.keyImageName()]; got != wantAsset {
				t.Fatalf("key asset = %q, want %q", got, wantAsset)
			}

			scene := pb.buildScene(sc.spec, stations, np)
			slot := mustFindSlot(t, scene, slotKeyID)
			if slot.Block.Name != pb.keyImageName() {
				t.Errorf("slot_key image = %q, want %q", slot.Block.Name, pb.keyImageName())
			}
			wantBox := pixelBoxToFrac(lay.Res, lay.Keys[2].Box)
			for i := range wantBox {
				if math.Abs(slot.Box[i]-wantBox[i]) > 1e-9 {
					t.Errorf("slot_key box[%d] = %.6f, want %.6f", i, slot.Box[i], wantBox[i])
				}
			}
			if btn := mustFind(t, scene, tileID(2)); !strings.HasPrefix(btn.Label, "P3 · ") {
				t.Errorf("pushbutton tile 2 label = %q, want P3 prefix", btn.Label)
			}

			// Idle and 7th station (index 6) must not place a key overlay.
			for _, offNP := range []nowPlayingView{
				{station: "Radio", activeIndex: -1},
				{playing: true, station: stations[6].Name, activeIndex: 6},
			} {
				offPlan, err := pb.imagePlan(sc.spec, offNP)
				if err != nil {
					t.Fatalf("off imagePlan: %v", err)
				}
				if _, exists := offPlan[pb.keyImageName()]; exists {
					t.Errorf("unexpected key image in plan for np=%+v: %v", offNP, offPlan)
				}
				offScene := pb.buildScene(sc.spec, stations, offNP)
				if _, exists := findSlot(offScene, slotKeyID); exists {
					t.Errorf("unexpected slot_key for np=%+v", offNP)
				}
			}
		})
	}

	jb, ok := lookupBuiltinTheme("jukebox")
	if !ok {
		t.Fatal("jukebox theme not found")
	}
	for _, sc := range specs {
		t.Run("jukebox_cardB2_"+sc.name, func(t *testing.T) {
			lay, err := loadThemeSizeLayout("jukebox", sc.name)
			if err != nil {
				t.Fatalf("loadThemeSizeLayout: %v", err)
			}
			// 7th station (index 6) -> card B2 in order A1..A5, B1..B5.
			np := nowPlayingView{playing: true, station: stations[6].Name, activeIndex: 6}
			plan, err := jb.imagePlan(sc.spec, np)
			if err != nil {
				t.Fatalf("imagePlan: %v", err)
			}
			wantAsset := fmt.Sprintf("assets/jukebox/card_%s_B2.png", sc.name)
			if got := plan[jb.cardImageName()]; got != wantAsset {
				t.Fatalf("card asset = %q, want %q", got, wantAsset)
			}

			scene := jb.buildScene(sc.spec, stations, np)
			slot := mustFindSlot(t, scene, slotCardID)
			if slot.Block.Name != jb.cardImageName() {
				t.Errorf("slot_card image = %q, want %q", slot.Block.Name, jb.cardImageName())
			}
			wantBox := pixelBoxToFrac(lay.Res, [4]int{lay.Cards[6].Box[0], lay.Cards[6].Box[1], lay.Cards[6].Box[2], lay.Cards[6].Box[3]})
			for i := range wantBox {
				if math.Abs(slot.Box[i]-wantBox[i]) > 1e-9 {
					t.Errorf("slot_card box[%d] = %.6f, want %.6f", i, slot.Box[i], wantBox[i])
				}
			}
			if btn := mustFind(t, scene, tileID(6)); !strings.HasPrefix(btn.Label, "B2 · ") {
				t.Errorf("jukebox tile 6 label = %q, want B2 prefix", btn.Label)
			}

			// Idle and 11th station (index 10) must not place a card overlay.
			for _, offNP := range []nowPlayingView{
				{station: "Radio", activeIndex: -1},
				{playing: true, station: stations[10].Name, activeIndex: 10},
			} {
				offPlan, err := jb.imagePlan(sc.spec, offNP)
				if err != nil {
					t.Fatalf("off imagePlan: %v", err)
				}
				if _, exists := offPlan[jb.cardImageName()]; exists {
					t.Errorf("unexpected card image in plan for np=%+v: %v", offNP, offPlan)
				}
				offScene := jb.buildScene(sc.spec, stations, offNP)
				if _, exists := findSlot(offScene, slotCardID); exists {
					t.Errorf("unexpected slot_card for np=%+v", offNP)
				}
			}
		})
	}

	// On Spot, cards A3, A4, A5 (indices 2, 3, 4) are marked visible:false and must be skipped.
	spotSpec := ScreenSpec{Family: "spot", Width: 480, Height: 480, Round: true}
	for _, hiddenIdx := range []int{2, 3, 4} {
		np := nowPlayingView{playing: true, station: stations[hiddenIdx].Name, activeIndex: hiddenIdx}
		plan, err := jb.imagePlan(spotSpec, np)
		if err != nil {
			t.Fatalf("spot hidden idx %d imagePlan: %v", hiddenIdx, err)
		}
		if _, exists := plan[jb.cardImageName()]; exists {
			t.Errorf("spot index %d (visible:false) should not schedule card image", hiddenIdx)
		}
		scene := jb.buildScene(spotSpec, stations, np)
		if _, exists := findSlot(scene, slotCardID); exists {
			t.Errorf("spot index %d (visible:false) should not place slot_card", hiddenIdx)
		}
	}
}

func TestRemovedThemesFallBackToDial(t *testing.T) {
	removed := []string{
		"c64",
		"commodore",
		"car",
		"car_cassette",
		"car_8track",
		"8-track",
		"cathedral",
		"boombox",
		"ghettoblaster",
	}

	ctx := context.Background()
	for _, id := range removed {
		t.Run(id, func(t *testing.T) {
			if th, ok := lookupBuiltinTheme(id); ok {
				t.Fatalf("lookupBuiltinTheme(%q) = (%q, true), want (_, false)", id, th.ID)
			}

			fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
				{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
			})
			fake.welcome.Settings = map[string]any{"theme": id}

			ctrl := newControllerWithLibrary(fake, fake)
			if err := ctrl.init(ctx); err != nil {
				t.Fatalf("init(%q) should fall back cleanly, got %v", id, err)
			}
			if ctrl.activeUser != nil {
				t.Fatalf("activeUser should be nil for removed theme %q", id)
			}
			if ctrl.activeBuiltin.ID != defaultThemeID {
				t.Fatalf("activeBuiltin.ID = %q, want %q", ctrl.activeBuiltin.ID, defaultThemeID)
			}
			scene := fake.lastScene(t)
			if scene.Image != "bg_dial" {
				t.Errorf("scene.Image = %q, want bg_dial", scene.Image)
			}
			mustFindSlot(t, scene, slotNeedleID)
		})
	}
}

func TestControllerImageCachingAndSwitching(t *testing.T) {
	ctx := context.Background()
	fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "Jazz 24", Source: addonapi.RadioSourceSaved},
		{Name: "WFMU 105.1", Source: addonapi.RadioSourceNearby},
	})
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	countPuts := func(name string) int {
		n := 0
		for _, p := range fake.putCalls {
			if p == name {
				n++
			}
		}
		return n
	}

	if countPuts("bg_dial") != 1 || countPuts("needle_dial") != 1 {
		t.Fatalf("initial puts = %v, want 1 bg_dial and 1 needle_dial", fake.putCalls)
	}

	// Play station 0 (idle -> playing): swaps bg_dial to playing art, keeps needle_dial cached.
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	if countPuts("bg_dial") != 2 || countPuts("needle_dial") != 1 {
		t.Fatalf("after play st_0 puts = %v, want 2 bg_dial and 1 needle_dial", fake.putCalls)
	}
	needle0 := mustFindSlot(t, fake.lastScene(t), slotNeedleID).Box[0]

	// Switch to station 2 while playing: zero extra image uploads, needle slot moves right.
	putsBefore := len(fake.putCalls)
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(2), On: addonapi.OnPage},
	})
	if len(fake.putCalls) != putsBefore {
		t.Fatalf("switching station while playing caused extra PutImage calls: %v", fake.putCalls[putsBefore:])
	}
	needle2 := mustFindSlot(t, fake.lastScene(t), slotNeedleID).Box[0]
	if needle2 <= needle0 {
		t.Errorf("needle X for 105.1 (%.4f) should be right of 90.3 (%.4f)", needle2, needle0)
	}

	// Track metadata update on same station: zero extra image uploads.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventRadioState, addonapi.RadioState{
		Playing: true,
		Station: "WFMU 105.1",
		Artist:  "Stereolab",
		Title:   "French Disko",
		Live:    true,
	}))
	if len(fake.putCalls) != putsBefore {
		t.Fatalf("track metadata caused extra PutImage calls: %v", fake.putCalls[putsBefore:])
	}

	// Switch theme to pushbutton while playing preset 3 (index 2): drops dial images before putting pushbutton images.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{
		Values: map[string]any{"theme": "pushbutton"},
	}))
	if _, ok := fake.images["bg_dial"]; ok {
		t.Fatal("bg_dial should be dropped after switching to pushbutton")
	}
	if _, ok := fake.images["needle_dial"]; ok {
		t.Fatal("needle_dial should be dropped after switching to pushbutton")
	}
	for _, want := range []string{"bg_pushbutton", "needle_pushbutton", "key_pushbutton"} {
		if _, ok := fake.images[want]; !ok {
			t.Fatalf("missing %q after switching to pushbutton while playing preset 3", want)
		}
	}

	// Stopping playback drops key_pushbutton and switches bg_pushbutton back to idle without re-uploading needle_pushbutton.
	needlePutsBefore := countPuts("needle_pushbutton")
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(2), On: addonapi.OnPage},
	})
	if _, ok := fake.images["key_pushbutton"]; ok {
		t.Fatal("key_pushbutton should be dropped when playback stops")
	}
	if countPuts("needle_pushbutton") != needlePutsBefore {
		t.Errorf("needle_pushbutton should stay cached on stop")
	}

	// Switch to jukebox and treehouse cleanly.
	for _, next := range []struct {
		id     string
		wantBG string
	}{
		{"jukebox", "bg_jukebox"},
		{"treehouse", "bg_treehouse"},
	} {
		ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{
			Values: map[string]any{"theme": next.id},
		}))
		if _, ok := fake.images[next.wantBG]; !ok {
			t.Fatalf("missing %q after switching to %q", next.wantBG, next.id)
		}
		if fake.lastScene(t).Image != next.wantBG {
			t.Fatalf("scene.Image = %q, want %q", fake.lastScene(t).Image, next.wantBG)
		}
	}
}

func TestUserThemeLoadAndFallback(t *testing.T) {
	ctx := context.Background()
	darkBG := makeSolidPNG(t, 640, 320, color.RGBA{R: 18, G: 22, B: 32, A: 255})
	playIcon := makeSolidPNG(t, 240, 120, color.RGBA{R: 32, G: 160, B: 96, A: 255})
	idleIcon := makeSolidPNG(t, 240, 120, color.RGBA{R: 64, G: 72, B: 88, A: 255})
	lightBG := makeSolidPNG(t, 640, 320, color.RGBA{R: 245, G: 245, B: 245, A: 255})

	// Test every supported user layout across Show 5, Show 8, and Spot.
	for _, layout := range validUserLayouts {
		for _, fam := range []struct {
			name   string
			family string
			w, h   int
		}{
			{"show5", "show", 960, 480},
			{"show8", "show", 1280, 800},
			{"spot", "spot", 480, 480},
		} {
			t.Run("layout_"+layout+"_"+fam.name, func(t *testing.T) {
				fake := newFakeDeviceAPI(fam.family, []addonapi.RadioStation{
					{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
					{Name: "Jazz 24", Source: addonapi.RadioSourceSaved},
				})
				fake.welcome.Device.Width = fam.w
				fake.welcome.Device.Height = fam.h
				fake.libraryState = addonapi.LibraryOK
				fake.libraryFiles["midnight/theme.json"] = []byte(`{
					"name": "Midnight Vinyl",
					"layout": "` + layout + `",
					"font": "saira",
					"colors": {"title": "#f5e6c8", "subtitle": "#b8d0f0", "ground": "#121620"},
					"text_sizes": {"title": "title", "subtitle": "body"},
					"images": {"background": "bg.png", "playing": "on.png", "idle": "off.png"}
				}`)
				fake.libraryFiles["midnight/bg.png"] = darkBG
				fake.libraryFiles["midnight/on.png"] = playIcon
				fake.libraryFiles["midnight/off.png"] = idleIcon
				fake.welcome.Settings = map[string]any{"theme": "midnight"}

				ctrl := newControllerWithLibrary(fake, fake)
				if err := ctrl.init(ctx); err != nil {
					t.Fatalf("init: %v", err)
				}
				if ctrl.activeUser == nil {
					t.Fatalf("expected user theme active, got fallback status: %q", ctrl.themeStatus)
				}
				if ctrl.themeStatus != "" {
					t.Errorf("unexpected themeStatus = %q", ctrl.themeStatus)
				}
				scene := fake.lastScene(t)
				if scene.Image != "ut_bg" {
					t.Errorf("scene.Image = %q, want ut_bg", scene.Image)
				}
				if scene.Font != "saira" {
					t.Errorf("scene.Font = %q, want saira", scene.Font)
				}
				if layout != "minimal" {
					if panel := mustFind(t, scene, "slot_panel"); panel.Name != "ut_idle" {
						t.Errorf("idle slot_panel image = %q, want ut_idle", panel.Name)
					}
				}

				// Starting playback switches panel image from ut_idle to ut_playing without re-uploading images.
				putsBefore := len(fake.putCalls)
				ctrl.handleScreen(ctx, addonapi.ScreenEvent{
					Event: addonapi.EventTouch,
					Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
				})
				if len(fake.putCalls) != putsBefore {
					t.Errorf("user theme re-uploaded images on play (%d extra calls)", len(fake.putCalls)-putsBefore)
				}
				if layout != "minimal" {
					if panel := mustFind(t, fake.lastScene(t), "slot_panel"); panel.Name != "ut_playing" {
						t.Errorf("playing slot_panel image = %q, want ut_playing", panel.Name)
					}
				}

				// settings.test accepts valid user theme.
				ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
					Call:   42,
					Values: map[string]any{"theme": "midnight"},
				}))
				if len(fake.testReplies) != 1 || !fake.testReplies[0].OK {
					t.Fatalf("settings.test reply = %+v, want ok=true", fake.testReplies)
				}
			})
		}
	}

	// Bad user themes must fall back cleanly to built-in Retro Dial Radio with a clear error message.
	badCases := []struct {
		name      string
		libState  string
		folder    string
		files     map[string][]byte
		wantError string
	}{
		{
			name:      "library_unreachable",
			libState:  addonapi.LibraryUnreachable,
			folder:    "custom",
			files:     map[string][]byte{},
			wantError: "unreachable",
		},
		{
			name:     "missing_theme_json",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/bg.png": darkBG,
			},
			wantError: "missing theme.json",
		},
		{
			name:     "malformed_json",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic",`),
			},
			wantError: "invalid theme.json",
		},
		{
			name:     "unknown_json_field",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "mystery": 123}`),
			},
			wantError: "invalid theme.json",
		},
		{
			name:     "unknown_layout",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "neon_grid"}`),
			},
			wantError: "not supported",
		},
		{
			name:     "unknown_font",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "font": "papyrus"}`),
			},
			wantError: "not a shipped font",
		},
		{
			name:     "bad_hex_color",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "colors": {"title": "red"}}`),
			},
			wantError: "#rrggbb",
		},
		{
			name:     "missing_image_file",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "images": {"background": "missing.png"}}`),
			},
			wantError: "not found",
		},
		{
			name:     "path_traversal_image",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "images": {"background": "../secret.png"}}`),
			},
			wantError: "plain file name",
		},
		{
			name:     "corrupt_image_bytes",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "images": {"background": "bad.png"}}`),
				"broken/bad.png":    []byte("not a png at all"),
			},
			wantError: "bad.png",
		},
		{
			name:     "oversized_image",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{"layout": "classic", "images": {"background": "huge.png"}}`),
				"broken/huge.png":   bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, addonapi.MaxImage/4+10),
			},
			wantError: "limit",
		},
		{
			name:     "budget_exceeded",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{
					"layout": "banner",
					"images": {"background": "bg.png", "playing": "on.png", "idle": "off.png"}
				}`),
				"broken/bg.png":  makeSolidPNG(t, 1280, 800, color.RGBA{R: 18, G: 22, B: 32, A: 255}),
				"broken/on.png":  makeSolidPNG(t, 1280, 800, color.RGBA{R: 24, G: 80, B: 48, A: 255}),
				"broken/off.png": makeSolidPNG(t, 1280, 800, color.RGBA{R: 40, G: 44, B: 52, A: 255}),
			},
			wantError: "decode to",
		},
		{
			name:     "low_contrast_text",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{
					"layout": "classic",
					"colors": {"title": "#dddddd"},
					"images": {"background": "bg.png"}
				}`),
				"broken/bg.png": lightBG,
			},
			wantError: "display validation",
		},
		{
			// A full-size background is checked through its downscaled contrast sample.
			name:     "low_contrast_text_full_size",
			libState: addonapi.LibraryOK,
			folder:   "broken",
			files: map[string][]byte{
				"broken/theme.json": []byte(`{
					"layout": "classic",
					"colors": {"title": "#dddddd"},
					"images": {"background": "bg.png"}
				}`),
				"broken/bg.png": makeSolidPNG(t, 1280, 800, color.RGBA{R: 245, G: 245, B: 245, A: 255}),
			},
			wantError: "display validation",
		},
	}

	for _, tc := range badCases {
		t.Run("bad_"+tc.name, func(t *testing.T) {
			fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
				{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
			})
			fake.libraryState = tc.libState
			for k, v := range tc.files {
				fake.libraryFiles[k] = v
			}
			fake.welcome.Settings = map[string]any{"theme": tc.folder}

			ctrl := newControllerWithLibrary(fake, fake)
			if err := ctrl.init(ctx); err != nil {
				t.Fatalf("init should fall back cleanly, got error: %v", err)
			}
			if ctrl.activeUser != nil {
				t.Fatal("expected fallback to built-in theme, but activeUser is non-nil")
			}
			if ctrl.activeBuiltin.ID != defaultThemeID {
				t.Fatalf("fallback theme = %q, want %q", ctrl.activeBuiltin.ID, defaultThemeID)
			}
			if !strings.Contains(strings.ToLower(ctrl.themeStatus), strings.ToLower(tc.wantError)) {
				t.Errorf("themeStatus = %q, want substring %q", ctrl.themeStatus, tc.wantError)
			}
			scene := fake.lastScene(t)
			if scene.Image != "bg_dial" {
				t.Errorf("fallback scene.Image = %q, want bg_dial", scene.Image)
			}

			// settings.test must refuse the bad user theme with a clear error message.
			ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
				Call:   99,
				Values: map[string]any{"theme": tc.folder},
			}))
			if len(fake.testReplies) != 1 || fake.testReplies[0].OK {
				t.Fatalf("settings.test reply = %+v, want ok=false", fake.testReplies)
			}
			if !strings.Contains(strings.ToLower(fake.testReplies[0].Text), strings.ToLower(tc.wantError)) {
				t.Errorf("settings.test text = %q, want substring %q", fake.testReplies[0].Text, tc.wantError)
			}
		})
	}

	// Library becoming reachable later via library.state reloads the configured user theme.
	t.Run("library_state_reload", func(t *testing.T) {
		fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
			{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		})
		fake.libraryState = addonapi.LibraryUnreachable
		fake.libraryFiles["studio/theme.json"] = []byte(`{
			"name": "Studio Dark",
			"layout": "minimal",
			"colors": {"title": "#ffffff", "subtitle": "#cccccc"},
			"images": {"background": "bg.png"}
		}`)
		fake.libraryFiles["studio/bg.png"] = darkBG
		fake.welcome.Settings = map[string]any{"theme": "studio"}

		ctrl := newControllerWithLibrary(fake, fake)
		if err := ctrl.init(ctx); err != nil {
			t.Fatalf("init: %v", err)
		}
		if ctrl.activeUser != nil || fake.lastScene(t).Image != "bg_dial" {
			t.Fatal("expected initial fallback to bg_dial while library unreachable")
		}

		fake.libraryState = addonapi.LibraryOK
		ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventLibraryState, addonapi.LibraryStatus{
			Use:   themeLibraryUse,
			State: addonapi.LibraryOK,
			Name:  "NAS Themes",
		}))
		if ctrl.activeUser == nil || fake.lastScene(t).Image != "ut_bg" {
			t.Fatalf("expected user theme to activate after library.state ok; activeUser=%v image=%q status=%q",
				ctrl.activeUser, fake.lastScene(t).Image, ctrl.themeStatus)
		}
	})
}

// TestEditedUserThemeReuploaded checks that saving the settings again after a user theme's files
// changed (same folder name) puts the new images, including a role that was not there before.
func TestEditedUserThemeReuploaded(t *testing.T) {
	ctx := context.Background()
	fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
	})
	fake.libraryState = addonapi.LibraryOK
	bg1 := makeSolidPNG(t, 1280, 800, color.RGBA{R: 18, G: 22, B: 32, A: 255})
	fake.libraryFiles["edit/theme.json"] = []byte(`{"layout": "classic", "images": {"background": "bg.png"}}`)
	fake.libraryFiles["edit/bg.png"] = bg1
	fake.welcome.Settings = map[string]any{"theme": "edit"}

	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}
	if ctrl.activeUser == nil {
		t.Fatalf("user theme not active: %q", ctrl.themeStatus)
	}
	if !bytes.Equal(fake.images["ut_bg"], bg1) {
		t.Fatal("first background was not put")
	}

	// Saving unchanged settings puts nothing again.
	putsBefore := len(fake.putCalls)
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{Values: map[string]any{"theme": "edit"}}))
	if len(fake.putCalls) != putsBefore {
		t.Fatalf("unchanged theme was put again: %v", fake.putCalls[putsBefore:])
	}

	// Edit the files: a new background and two added roles.
	bg2 := makeSolidPNG(t, 1280, 800, color.RGBA{R: 30, G: 12, B: 20, A: 255})
	fake.libraryFiles["edit/theme.json"] = []byte(`{"layout": "classic",
		"images": {"background": "bg.png", "idle": "off.png", "playing": "on.png"}}`)
	fake.libraryFiles["edit/bg.png"] = bg2
	fake.libraryFiles["edit/off.png"] = makeSolidPNG(t, 240, 120, color.RGBA{R: 64, G: 72, B: 88, A: 255})
	fake.libraryFiles["edit/on.png"] = makeSolidPNG(t, 240, 120, color.RGBA{R: 32, G: 160, B: 96, A: 255})
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{Values: map[string]any{"theme": "edit"}}))
	if ctrl.activeUser == nil {
		t.Fatalf("edited theme not active: %q", ctrl.themeStatus)
	}
	if !bytes.Equal(fake.images["ut_bg"], bg2) {
		t.Error("edited background was not put again")
	}
	for _, name := range []string{"ut_idle", "ut_playing"} {
		if _, ok := fake.images[name]; !ok {
			t.Errorf("added image %s was not put", name)
		}
	}
	if panel := mustFind(t, fake.lastScene(t), "slot_panel"); panel.Name != "ut_idle" {
		t.Errorf("slot_panel image = %q, want ut_idle", panel.Name)
	}
}

// A real photo as a user background loads: its contrast copy can encode larger than the JPEG it
// came from, and must still fit what ValidLook accepts (the built-in renders as user themes).
func TestUserThemePhotoBackgroundLoads(t *testing.T) {
	ctx := context.Background()
	for _, theme := range []string{"dial", "pushbutton", "jukebox", "treehouse"} {
		bg, err := os.ReadFile("assets/" + theme + "/bg_show8_idle.jpg")
		if err != nil {
			t.Fatal(err)
		}
		t.Run(theme, func(t *testing.T) {
			fake := newFakeDeviceAPI("show", []addonapi.RadioStation{{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite}})
			fake.welcome.Device.Width, fake.welcome.Device.Height = 1280, 800
			fake.libraryState = addonapi.LibraryOK
			fake.libraryFiles["photo/theme.json"] = []byte(`{"layout": "classic", "images": {"background": "bg.jpg"}}`)
			fake.libraryFiles["photo/bg.jpg"] = bg
			fake.welcome.Settings = map[string]any{"theme": "photo"}
			ctrl := newControllerWithLibrary(fake, fake)
			if err := ctrl.init(ctx); err != nil {
				t.Fatalf("init: %v", err)
			}
			if ctrl.activeUser == nil {
				t.Fatalf("a %d-byte photo background fell back: %q", len(bg), ctrl.themeStatus)
			}
		})
	}
}
