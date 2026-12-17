package main

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestParseDialSetting(t *testing.T) {
	valid := []struct {
		in   string
		want float64
	}{
		{"88", 88.0},
		{"88.0", 88.0},
		{"90.3", 90.3},
		{"97.5", 97.5},
		{"101.1", 101.1},
		{"108", 108.0},
		{"108.0", 108.0},
		{"  94.9  ", 94.9},
		{"100.25", 100.25},
	}
	for _, tc := range valid {
		got, ok := parseDialSetting(tc.in)
		if !ok || !almostEqual(got, tc.want, 1e-9) {
			t.Errorf("parseDialSetting(%q) = (%v, %t), want (%v, true)", tc.in, got, ok, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"abc",
		"90.3 FM",
		"FM 90.3",
		"87.9",
		"108.1",
		"0",
		"999",
		"-90.3",
		"+90.3",
		"9_0.3",
		"1e2",
		"90.",
		".5",
		"90.3.1",
		"NaN",
		"Inf",
	}
	for _, raw := range invalid {
		if got, ok := parseDialSetting(raw); ok {
			t.Errorf("parseDialSetting(%q) = (%v, true), want (_, false)", raw, got)
		}
	}
}

func TestParseDialFromName(t *testing.T) {
	cases := []struct {
		name   string
		want   float64
		wantOK bool
	}{
		{"KEXP 90.3", 90.3, true},
		{"BBC Radio 6 Music", 0, false},
		{"Hot 97.1 FM", 97.1, true},
		{"89.9 KCRW", 89.9, true},
		{"WNYC (93.9)", 93.9, true},
		{"101.1 The Wiz", 101.1, true},
		{"WXPN 88.5", 88.5, true},
		{"Edge Low 88.0", 88.0, true},
		{"Edge High 108.0", 108.0, true},
		{"KUOW 94.9FM", 94.9, true},
		{"Classic 98.1MHz", 98.1, true},
		{"Stream 2.0 - 91.5 Live", 91.5, true},
		{"Jazz 24", 0, false},
		{"Radio 100", 0, false},
		{"87.9 Too Low", 0, false},
		{"108.1 Too High", 0, false},
		{"101.15 Extra Digit", 0, false},
		{"1090.3 AM", 0, false},
		{"198.51.100.1", 0, false},
		{"Version 90.3.1", 0, false},
		{"90.3beta", 0, false},
		{"v90.3", 0, false},
		{"090.3 Leading Zero", 0, false},
		{"", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseDialFromName(tc.name)
		if ok != tc.wantOK || (tc.wantOK && !almostEqual(got, tc.want, 1e-9)) {
			t.Errorf("parseDialFromName(%q) = (%v, %t), want (%v, %t)", tc.name, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestDialSettingPrecedenceAndFallback(t *testing.T) {
	stations := []Station{
		{Name: "KEXP 90.3", Dial: "105.5"},
		{Name: "Hot 97.1 FM", Dial: "bad"},
		{Name: "WNYC 93.9", Dial: "120.0"},
		{Name: "BBC Radio 6 Music", Dial: "not-a-freq"},
	}
	pos := placeDialStations(stations)
	if len(pos) != len(stations) {
		t.Fatalf("len(pos) = %d, want %d", len(pos), len(stations))
	}
	if !almostEqual(pos[0], 105.5, 1e-6) {
		t.Errorf("station 0 explicit Dial override = %.3f, want 105.5", pos[0])
	}
	if !almostEqual(pos[1], 97.1, 1e-6) {
		t.Errorf("station 1 fallback to name = %.3f, want 97.1", pos[1])
	}
	if !almostEqual(pos[2], 93.9, 1e-6) {
		t.Errorf("station 2 out-of-range fallback to name = %.3f, want 93.9", pos[2])
	}
	// Largest open gap among {93.9, 97.1, 105.5} is [97.1, 105.5], midpoint 101.3.
	if !almostEqual(pos[3], 101.3, 1e-6) {
		t.Errorf("station 3 unplaced fallback = %.3f, want 101.3", pos[3])
	}
}

func TestPlaceDialStationsEvenSpread(t *testing.T) {
	if got := placeDialStations(nil); got != nil {
		t.Fatalf("placeDialStations(nil) = %v, want nil", got)
	}

	single := placeDialStations([]Station{{Name: "BBC Radio 6 Music"}})
	if len(single) != 1 || !almostEqual(single[0], 98.0, 1e-6) {
		t.Fatalf("single unplaced = %v, want [98.0]", single)
	}

	four := placeDialStations([]Station{
		{Name: "Alpha"},
		{Name: "Beta"},
		{Name: "Gamma"},
		{Name: "Delta"},
	})
	want := []float64{92.0, 96.0, 100.0, 104.0}
	for i := range want {
		if !almostEqual(four[i], want[i], 1e-6) {
			t.Errorf("even spread[%d] = %.3f, want %.3f", i, four[i], want[i])
		}
	}
}

func TestPlaceDialStationsGapFilling(t *testing.T) {
	t.Run("fills_largest_gaps_in_list_order", func(t *testing.T) {
		stations := []Station{
			{Name: "KEXP 90.3"},
			{Name: "BBC Radio 6 Music"},
			{Name: "Jazz 24"},
		}
		pos := placeDialStations(stations)
		if !almostEqual(pos[0], 90.3, 1e-6) {
			t.Errorf("placed KEXP = %.3f, want 90.3", pos[0])
		}
		// First unplaced splits [90.3, 108.0] at 99.15.
		if !almostEqual(pos[1], 99.15, 1e-6) {
			t.Errorf("first unplaced = %.3f, want 99.15", pos[1])
		}
		// Second unplaced splits [90.3, 99.15] at 94.725.
		if !almostEqual(pos[2], 94.725, 1e-6) {
			t.Errorf("second unplaced = %.3f, want 94.725", pos[2])
		}
		for _, idx := range []int{1, 2} {
			if math.Abs(pos[idx]-pos[0]) < dialGapMarginMHz-1e-6 {
				t.Errorf("unplaced[%d]=%.3f too close to placed %.3f", idx, pos[idx], pos[0])
			}
		}
	})

	t.Run("respects_0_6_mhz_margin_over_narrow_interior_gaps", func(t *testing.T) {
		// Placed every 1.1 MHz starting at 88.9 through 107.6:
		// every interior gap is 1.1 MHz (midpoint would be only 0.55 MHz from placed stations),
		// while the left edge gap [88.0, 88.9] allows 88.3 (0.6 MHz away from 88.9).
		var stations []Station
		for f := 88.9; f <= 107.65; f += 1.1 {
			stations = append(stations, Station{Name: fmt.Sprintf("FM %.1f", f), Dial: fmt.Sprintf("%.1f", f)})
		}
		stations = append(stations, Station{Name: "Unplaced"})
		pos := placeDialStations(stations)
		unplaced := pos[len(pos)-1]
		for i := 0; i < len(pos)-1; i++ {
			if dist := math.Abs(unplaced - pos[i]); dist < dialGapMarginMHz-1e-6 {
				t.Fatalf("unplaced=%.3f is %.3f MHz from placed[%d]=%.3f, want >= 0.6", unplaced, dist, i, pos[i])
			}
		}
		if unplaced < dialMinMHz || unplaced > dialMaxMHz {
			t.Fatalf("unplaced=%.3f out of [88.0, 108.0]", unplaced)
		}
	})

	t.Run("crowded_dial_falls_back_gracefully", func(t *testing.T) {
		// Placed every 1.0 MHz from 88.0 to 108.0 (no 0.6 MHz clearance anywhere).
		var stations []Station
		for f := 88.0; f <= 108.01; f += 1.0 {
			stations = append(stations, Station{Name: fmt.Sprintf("FM %.1f", f), Dial: fmt.Sprintf("%.1f", f)})
		}
		stations = append(stations, Station{Name: "Extra"})
		pos := placeDialStations(stations)
		extra := pos[len(pos)-1]
		if extra < dialMinMHz || extra > dialMaxMHz {
			t.Fatalf("extra=%.3f out of [88.0, 108.0]", extra)
		}
		for i := 0; i < len(pos)-1; i++ {
			if dist := math.Abs(extra - pos[i]); dist < dialMinSepMHz-1e-6 {
				t.Fatalf("extra=%.3f is %.3f MHz from station[%d]=%.3f, want >= 0.4", extra, dist, i, pos[i])
			}
		}
	})
}

func TestPlaceDialStationsNudging(t *testing.T) {
	cases := []struct {
		name  string
		dials []string
		want  []float64
	}{
		{
			name:  "exact_duplicate_nudged_symmetrically",
			dials: []string{"90.3", "90.3"},
			want:  []float64{90.1, 90.5},
		},
		{
			name:  "near_duplicate_nudged_symmetrically",
			dials: []string{"90.3", "90.5"},
			want:  []float64{90.2, 90.6},
		},
		{
			name:  "exact_0_4_apart_untouched",
			dials: []string{"90.3", "90.7"},
			want:  []float64{90.3, 90.7},
		},
		{
			name:  "left_edge_clamped_within_88_108",
			dials: []string{"88.0", "88.0"},
			want:  []float64{88.0, 88.4},
		},
		{
			name:  "right_edge_clamped_within_88_108",
			dials: []string{"108.0", "108.0"},
			want:  []float64{107.6, 108.0},
		},
		{
			name:  "three_way_collision_centered",
			dials: []string{"90.3", "90.3", "90.3"},
			want:  []float64{89.9, 90.3, 90.7},
		},
		{
			name:  "chain_merge_near_right_edge",
			dials: []string{"107.4", "108.0", "108.0"},
			want:  []float64{107.2, 107.6, 108.0},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stations := make([]Station, len(tc.dials))
			for i, d := range tc.dials {
				stations[i] = Station{Name: fmt.Sprintf("Station %d", i+1), Dial: d}
			}
			got := placeDialStations(stations)
			for i, want := range tc.want {
				if !almostEqual(got[i], want, 1e-6) {
					t.Errorf("got[%d] = %.4f, want %.4f (full=%v)", i, got[i], want, got)
				}
				if got[i] < dialMinMHz || got[i] > dialMaxMHz {
					t.Errorf("got[%d] = %.4f outside [88.0, 108.0]", i, got[i])
				}
			}
		})
	}

	t.Run("oversaturated_stays_in_band", func(t *testing.T) {
		stations := make([]Station, 60)
		for i := range stations {
			stations[i] = Station{Name: fmt.Sprintf("S%d", i), Dial: "90.3"}
		}
		got := placeDialStations(stations)
		for i, v := range got {
			if v < dialMinMHz || v > dialMaxMHz {
				t.Fatalf("got[%d] = %.4f outside [88.0, 108.0]", i, v)
			}
			if i > 0 && got[i] <= got[i-1] {
				t.Fatalf("got[%d]=%.4f not strictly greater than got[%d]=%.4f", i, got[i], i-1, got[i-1])
			}
		}
	})
}

func TestDialNeedleFractionForPlacedStations(t *testing.T) {
	stations := []Station{
		{Name: "High 105.0"},
		{Name: "KEXP 90.3"},
		{Name: "Center", Dial: "98.0"},
		{Name: "Low", Dial: "88.0"},
		{Name: "Top", Dial: "108.0"},
	}

	if got := dialNeedleFraction(stations, -1); !almostEqual(got, 0.08, 1e-9) {
		t.Errorf("idle dialNeedleFraction = %.6f, want 0.08", got)
	}
	if got := dialNeedleFraction(stations, 99); !almostEqual(got, 0.08, 1e-9) {
		t.Errorf("out-of-range dialNeedleFraction = %.6f, want 0.08", got)
	}

	wantFracs := []float64{
		0.08 + 0.84*(105.0-88.0)/20.0,
		0.08 + 0.84*(90.3-88.0)/20.0,
		0.50,
		0.08,
		0.92,
	}
	for i, want := range wantFracs {
		if got := dialNeedleFraction(stations, i); !almostEqual(got, want, 1e-6) {
			t.Errorf("dialNeedleFraction(stations, %d) = %.6f, want %.6f", i, got, want)
		}
	}

	// Built-in Retro Dial needle slot reflects placed frequency rather than list order:
	// station 0 (105.0) must sit well to the right of station 1 (90.3).
	dialTheme, ok := lookupBuiltinTheme("dial")
	if !ok {
		t.Fatal("dial theme not found")
	}
	spec := ScreenSpec{Family: "show", Width: 960, Height: 480}
	lay, err := loadThemeSizeLayout("dial", "show5")
	if err != nil {
		t.Fatalf("loadThemeSizeLayout: %v", err)
	}
	sceneHigh := dialTheme.buildScene(spec, stations, nowPlayingView{playing: true, station: stations[0].Name, activeIndex: 0})
	sceneLow := dialTheme.buildScene(spec, stations, nowPlayingView{playing: true, station: stations[1].Name, activeIndex: 1})
	xHigh := mustFindSlot(t, sceneHigh, slotNeedleID).Box[0]
	xLow := mustFindSlot(t, sceneLow, slotNeedleID).Box[0]
	wantHigh := needleSlotBox(lay, 105.0)[0]
	wantLow := needleSlotBox(lay, 90.3)[0]
	if !almostEqual(xHigh, wantHigh, 1e-9) {
		t.Errorf("105.0 needle slot X = %.6f, want %.6f", xHigh, wantHigh)
	}
	if !almostEqual(xLow, wantLow, 1e-9) {
		t.Errorf("90.3 needle slot X = %.6f, want %.6f", xLow, wantLow)
	}
	if xHigh <= xLow {
		t.Errorf("expected station 0 (105.0) needle X=%.6f > station 1 (90.3) needle X=%.6f", xHigh, xLow)
	}
}

func TestCustomStationDialSettingsAndRedraw(t *testing.T) {
	stations, errs := parseCustomStations(map[string]any{
		"station_1_name": "KEXP",
		"station_1_url":  "https://stream.example.org/kexp.mp3",
		"station_1_dial": "90.3",
		"station_2_name": "Bad Dial Station",
		"station_2_url":  "https://stream.example.org/other.mp3",
		"station_2_dial": "200.5",
		"station_3_dial": "99.9",
	})
	if len(errs) != 2 {
		t.Fatalf("len(errs) = %d (%v), want 2 (invalid dial + dial without URL)", len(errs), errs)
	}
	if len(stations) != 2 {
		t.Fatalf("len(stations) = %d, want 2", len(stations))
	}
	if stations[0].Dial != "90.3" {
		t.Errorf("stations[0].Dial = %q, want 90.3", stations[0].Dial)
	}

	ctx := context.Background()
	fake := newFakeDeviceAPI("show", nil)
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	// settings.test accepts valid dial position and rejects out-of-range dial position.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
		Call: 11,
		Values: map[string]any{
			"station_1_name": "KEXP",
			"station_1_url":  "https://stream.example.org/kexp.mp3",
			"station_1_dial": "90.3",
		},
	}))
	if len(fake.testReplies) != 1 || !fake.testReplies[0].OK {
		t.Fatalf("valid dial settings.test reply = %+v, want ok=true", fake.testReplies)
	}

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
		Call: 12,
		Values: map[string]any{
			"station_1_name": "KEXP",
			"station_1_url":  "https://stream.example.org/kexp.mp3",
			"station_1_dial": "200.5",
		},
	}))
	if len(fake.testReplies) != 2 || fake.testReplies[1].OK {
		t.Fatalf("invalid dial settings.test reply = %+v, want ok=false", fake.testReplies)
	}

	// Updating station_1_dial while playing moves slot_needle in the scene without re-uploading images.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{
		Values: map[string]any{
			"station_1_name": "KEXP",
			"station_1_url":  "https://stream.example.org/kexp.mp3",
			"station_1_dial": "90.3",
		},
	}))
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	needleBefore := mustFindSlot(t, fake.lastScene(t), slotNeedleID).Box[0]
	putsBefore := len(fake.putCalls)

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{
		Values: map[string]any{
			"station_1_name": "KEXP",
			"station_1_url":  "https://stream.example.org/kexp.mp3",
			"station_1_dial": "104.5",
		},
	}))
	needleAfter := mustFindSlot(t, fake.lastScene(t), slotNeedleID).Box[0]
	if needleAfter <= needleBefore {
		t.Fatalf("changing station_1_dial from 90.3 to 104.5 did not move needle right (before=%.6f after=%.6f)", needleBefore, needleAfter)
	}
	if len(fake.putCalls) != putsBefore {
		t.Fatalf("moving needle slot should not re-upload images (extra puts=%v)", fake.putCalls[putsBefore:])
	}
}
