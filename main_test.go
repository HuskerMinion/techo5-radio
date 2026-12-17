package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

type mediaPlayCall struct {
	kind  string
	url   string
	title string
}

type fakeDeviceAPI struct {
	welcome     addonapi.Welcome
	radioList   []addonapi.RadioStation
	radioStatus addonapi.RadioState
	mediaStatus addonapi.MediaState
	faceStatus  addonapi.FaceStatus

	radioPlayErr  error
	radioStopErr  error
	startMediaErr error
	stopMediaErr  error
	putImageErr   error

	nextMediaID  int
	playedRadio  []string
	stoppedRadio int
	startedMedia []mediaPlayCall
	stoppedMedia int
	scenes       []addonapi.Block
	cmdReplies   []addonapi.CommandReply
	testReplies  []addonapi.SettingsReply
	closedScreen int

	images    map[string][]byte
	putCalls  []string
	dropCalls []string

	libraryState string
	libraryFiles map[string][]byte
	nextHandle   uint32
	openHandles  map[uint32]string
}

func newFakeDeviceAPI(family string, stations []addonapi.RadioStation) *fakeDeviceAPI {
	caps := []string{
		addonapi.CapCommands,
		addonapi.CapLibraryRead,
		addonapi.CapMedia,
		addonapi.CapRadioControl,
		addonapi.CapScreen,
		addonapi.CapScreenFace,
		addonapi.CapSettings,
	}
	w, h := 960, 480
	if family == "spot" {
		w, h = 480, 480
	}
	dev := addonapi.Device{
		Family:   family,
		Width:    w,
		Height:   h,
		Language: "en",
	}
	welcome := addonapi.Welcome{
		API:          addonapi.Version,
		Addon:        "techo5-radio",
		Capabilities: caps,
		Device:       dev,
	}
	face := addonapi.FaceStatus{
		Chosen: true,
		Shown:  true,
		Reason: addonapi.FaceReasonShown,
	}
	return &fakeDeviceAPI{
		welcome:      welcome,
		radioList:    stations,
		faceStatus:   face,
		images:       map[string][]byte{},
		libraryState: addonapi.LibraryNone,
		libraryFiles: map[string][]byte{},
		openHandles:  map[uint32]string{},
	}
}

func (f *fakeDeviceAPI) Welcome() addonapi.Welcome { return f.welcome }

func (f *fakeDeviceAPI) RadioList(context.Context) ([]addonapi.RadioStation, error) {
	return slices.Clone(f.radioList), nil
}

func (f *fakeDeviceAPI) RadioPlay(_ context.Context, station string) error {
	f.playedRadio = append(f.playedRadio, station)
	if f.radioPlayErr != nil {
		return f.radioPlayErr
	}
	f.radioStatus = addonapi.RadioState{
		Playing: true,
		Station: station,
		Live:    true,
	}
	return nil
}

func (f *fakeDeviceAPI) RadioStop(context.Context) error {
	f.stoppedRadio++
	if f.radioStopErr != nil {
		return f.radioStopErr
	}
	f.radioStatus = addonapi.RadioState{}
	return nil
}

func (f *fakeDeviceAPI) RadioStatus(context.Context) (addonapi.RadioState, error) {
	return f.radioStatus, nil
}

func (f *fakeDeviceAPI) StartMedia(_ context.Context, kind, url, title string) (string, error) {
	f.startedMedia = append(f.startedMedia, mediaPlayCall{kind: kind, url: url, title: title})
	if f.startMediaErr != nil {
		return "", f.startMediaErr
	}
	f.nextMediaID++
	id := fmt.Sprintf("m-%d", f.nextMediaID)
	f.mediaStatus = addonapi.MediaState{
		Media: id,
		Kind:  kind,
		State: addonapi.MediaBuffering,
	}
	return id, nil
}

func (f *fakeDeviceAPI) StopMedia(context.Context) error {
	f.stoppedMedia++
	if f.stopMediaErr != nil {
		return f.stopMediaErr
	}
	f.mediaStatus = addonapi.MediaState{State: addonapi.MediaIdle}
	return nil
}

func (f *fakeDeviceAPI) MediaStatus(context.Context) (addonapi.MediaState, error) {
	return f.mediaStatus, nil
}

func (f *fakeDeviceAPI) FaceStatus(context.Context) (addonapi.FaceStatus, error) {
	return f.faceStatus, nil
}

var (
	_ deviceAPI         = (*fakeDeviceAPI)(nil)
	_ libraryFileReader = (*fakeDeviceAPI)(nil)
)

func imageBytesCost(b []byte) (int, error) {
	w, h, err := addonapi.ImageDimensions(b)
	if err != nil {
		return 0, err
	}
	return addonapi.ImageCost(w, h, len(b)), nil
}

func (f *fakeDeviceAPI) PutImage(_ context.Context, name string, b []byte) (addonapi.ImageBudget, error) {
	f.putCalls = append(f.putCalls, name)
	if f.putImageErr != nil {
		return addonapi.ImageBudget{}, f.putImageErr
	}
	if !addonapi.ValidName(name) {
		return addonapi.ImageBudget{}, addonapi.Errorf(addonapi.CodeBadRequest, "bad image name %q", name)
	}
	if _, err := imageBytesCost(b); err != nil {
		return addonapi.ImageBudget{}, err
	}
	prev, existed := f.images[name]
	if !existed && len(f.images) >= addonapi.MaxImageNames {
		return addonapi.ImageBudget{}, addonapi.Errorf(addonapi.CodeTooLarge, "too many images (%d)", addonapi.MaxImageNames)
	}
	f.images[name] = slices.Clone(b)
	used := 0
	for _, img := range f.images {
		cost, err := imageBytesCost(img)
		if err != nil {
			if existed {
				f.images[name] = prev
			} else {
				delete(f.images, name)
			}
			return addonapi.ImageBudget{}, err
		}
		used += cost
	}
	if used > addonapi.MaxImageBudget {
		if existed {
			f.images[name] = prev
		} else {
			delete(f.images, name)
		}
		return addonapi.ImageBudget{}, addonapi.Errorf(addonapi.CodeTooLarge, "image budget exceeded (%d > %d)", used, addonapi.MaxImageBudget)
	}
	return addonapi.ImageBudget{Used: used, Budget: addonapi.MaxImageBudget}, nil
}

func (f *fakeDeviceAPI) DropImage(_ context.Context, name string) (addonapi.ImageBudget, error) {
	f.dropCalls = append(f.dropCalls, name)
	delete(f.images, name)
	used := 0
	for _, img := range f.images {
		if cost, err := imageBytesCost(img); err == nil {
			used += cost
		}
	}
	return addonapi.ImageBudget{Used: used, Budget: addonapi.MaxImageBudget}, nil
}

func (f *fakeDeviceAPI) LibraryStatus(context.Context) ([]addonapi.LibraryStatus, error) {
	return []addonapi.LibraryStatus{
		{Use: themeLibraryUse, State: f.libraryState},
	}, nil
}

func (f *fakeDeviceAPI) LibraryList(_ context.Context, use, relPath, _ string) (addonapi.LibraryList, error) {
	if use != themeLibraryUse {
		return addonapi.LibraryList{}, addonapi.Errorf(addonapi.CodeNotFound, "unknown library use %q", use)
	}
	if f.libraryState != addonapi.LibraryOK {
		return addonapi.LibraryList{}, addonapi.Errorf(addonapi.CodeUnavailable, "library state is %s", f.libraryState)
	}
	prefix := ""
	if relPath != "" {
		prefix = relPath + "/"
	}
	seen := map[string]addonapi.LibraryEntry{}
	for fullPath, data := range f.libraryFiles {
		if prefix != "" && !strings.HasPrefix(fullPath, prefix) {
			continue
		}
		rest := strings.TrimPrefix(fullPath, prefix)
		if rest == "" {
			continue
		}
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			dir := rest[:idx]
			if _, ok := seen[dir]; !ok {
				seen[dir] = addonapi.LibraryEntry{Name: dir, Dir: true}
			}
		} else {
			seen[rest] = addonapi.LibraryEntry{Name: rest, Dir: false, Size: int64(len(data))}
		}
	}
	if relPath != "" && len(seen) == 0 {
		return addonapi.LibraryList{}, addonapi.Errorf(addonapi.CodeNotFound, "folder %q not found", relPath)
	}
	names := make([]string, 0, len(seen))
	for k := range seen {
		names = append(names, k)
	}
	slices.Sort(names)
	out := make([]addonapi.LibraryEntry, 0, len(names))
	for _, k := range names {
		out = append(out, seen[k])
	}
	return addonapi.LibraryList{Entries: out}, nil
}

func (f *fakeDeviceAPI) LibraryOpen(_ context.Context, use, relPath string, _ bool) (addonapi.LibraryHandle, error) {
	if use != themeLibraryUse || f.libraryState != addonapi.LibraryOK {
		return addonapi.LibraryHandle{}, addonapi.Errorf(addonapi.CodeUnavailable, "library unavailable")
	}
	data, ok := f.libraryFiles[relPath]
	if !ok {
		return addonapi.LibraryHandle{}, addonapi.Errorf(addonapi.CodeNotFound, "file %q not found", relPath)
	}
	f.nextHandle++
	f.openHandles[f.nextHandle] = relPath
	return addonapi.LibraryHandle{Handle: f.nextHandle, Size: int64(len(data))}, nil
}

func (f *fakeDeviceAPI) LibraryClose(_ context.Context, handle uint32) error {
	delete(f.openHandles, handle)
	return nil
}

func (f *fakeDeviceAPI) ReadFile(_ context.Context, use, relPath string, maxBytes int64) ([]byte, error) {
	if use != themeLibraryUse || f.libraryState != addonapi.LibraryOK {
		return nil, addonapi.Errorf(addonapi.CodeUnavailable, "library unavailable")
	}
	clean := path.Clean(relPath)
	data, ok := f.libraryFiles[clean]
	if !ok {
		return nil, addonapi.Errorf(addonapi.CodeNotFound, "file %q not found", clean)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s is %d bytes (limit %d)", clean, len(data), maxBytes)
	}
	return slices.Clone(data), nil
}

func (f *fakeDeviceAPI) Close() error { return nil }

func (f *fakeDeviceAPI) SetScene(_ context.Context, on string, root addonapi.Block) error {
	if root.Type == addonapi.BlockCanvas {
		spec := screenSpecForDevice(f.welcome.Device)
		if err := addonapi.ValidCanvas(root, spec.LookOptions(), nil); err != nil {
			return err
		}
		for _, imgName := range root.Images() {
			if _, ok := f.images[imgName]; !ok {
				return addonapi.Errorf(addonapi.CodeBadRequest, "scene references missing image %q", imgName)
			}
		}
		if root.Image != "" {
			raw, err := addonapi.Marshal(root)
			if err != nil {
				return err
			}
			if err := addonapi.ValidLook(raw, f.images, spec.LookOptions()); err != nil {
				return err
			}
		}
	} else {
		if err := addonapi.ValidScene(on, root, nil); err != nil {
			return err
		}
	}
	f.scenes = append(f.scenes, root.Clone())
	return nil
}

func (f *fakeDeviceAPI) CloseScreen(context.Context) error {
	f.closedScreen++
	return nil
}

func (f *fakeDeviceAPI) ReplyCommand(_ context.Context, call uint64, ok bool, text string) error {
	f.cmdReplies = append(f.cmdReplies, addonapi.CommandReply{Call: call, OK: ok, Text: text})
	return nil
}

func (f *fakeDeviceAPI) ReplyTest(_ context.Context, call uint64, ok bool, text string) error {
	f.testReplies = append(f.testReplies, addonapi.SettingsReply{Call: call, OK: ok, Text: text})
	return nil
}

func (f *fakeDeviceAPI) lastScene(t *testing.T) addonapi.Block {
	t.Helper()
	if len(f.scenes) == 0 {
		t.Fatal("no scenes have been set")
	}
	return f.scenes[len(f.scenes)-1]
}

func mustFind(t *testing.T, root addonapi.Block, id string) *addonapi.Block {
	t.Helper()
	b, ok := root.Find(id)
	if !ok {
		t.Fatalf("block %q not found in scene", id)
	}
	return b
}

func makeEvent(t *testing.T, name string, data any) addonapi.Event {
	t.Helper()
	raw, err := addonapi.Marshal(data)
	if err != nil {
		t.Fatalf("marshal event %s: %v", name, err)
	}
	return addonapi.Event{Event: name, Data: raw}
}

func TestManifest(t *testing.T) {
	raw, err := os.ReadFile("addon.json")
	if err != nil {
		t.Fatalf("read addon.json: %v", err)
	}
	var m struct {
		ID           string                `json:"id"`
		Version      string                `json:"version"`
		Command      []string              `json:"command"`
		Ports        []int                 `json:"ports"`
		Root         bool                  `json:"root"`
		MemoryMB     int                   `json:"memory_mb"`
		API          int                   `json:"api"`
		Looks        bool                  `json:"looks"`
		Capabilities []string              `json:"capabilities"`
		Face         *addonapi.FaceOptions `json:"face"`
		Libraries    []addonapi.LibraryUse `json:"libraries"`
		Commands     []addonapi.Command    `json:"commands"`
		Settings     *addonapi.Settings    `json:"settings"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal addon.json: %v", err)
	}
	if m.ID != "techo5-radio" {
		t.Fatalf("id = %q, want techo5-radio", m.ID)
	}
	if m.API != addonapi.Version {
		t.Fatalf("api = %d, want %d", m.API, addonapi.Version)
	}
	if m.Root {
		t.Fatal("root must be false")
	}
	if !m.Looks {
		t.Fatal("looks must be true for themed canvas home faces")
	}
	if len(m.Ports) != 0 {
		t.Fatalf("ports = %v, want empty", m.Ports)
	}
	if m.MemoryMB <= 0 || m.MemoryMB > 32 {
		t.Fatalf("memory_mb = %d, want modest (1..32)", m.MemoryMB)
	}
	if m.Face == nil || !m.Face.Time {
		t.Fatalf("face = %+v, want time: true", m.Face)
	}
	wantCaps := []string{
		addonapi.CapCommands,
		addonapi.CapLibraryRead,
		addonapi.CapMedia,
		addonapi.CapRadioControl,
		addonapi.CapScreen,
		addonapi.CapScreenFace,
		addonapi.CapSettings,
	}
	for _, capName := range wantCaps {
		if !slices.Contains(m.Capabilities, capName) {
			t.Errorf("missing capability %q in %v", capName, m.Capabilities)
		}
	}
	for _, capName := range m.Capabilities {
		if !slices.Contains(addonapi.Capabilities, capName) {
			t.Errorf("unknown capability %q", capName)
		}
	}
	if err := addonapi.ValidLibraryUses(m.Libraries); err != nil {
		t.Fatalf("ValidLibraryUses: %v", err)
	}
	if len(m.Libraries) != 1 || m.Libraries[0].ID != themeLibraryUse {
		t.Fatalf("libraries = %+v, want single %q use", m.Libraries, themeLibraryUse)
	}
	if err := addonapi.ValidCommands(m.Commands); err != nil {
		t.Fatalf("ValidCommands: %v", err)
	}
	if m.Settings == nil {
		t.Fatal("settings missing")
	}
	if err := m.Settings.Valid(); err != nil {
		t.Fatalf("settings.Valid: %v", err)
	}
	if !m.Settings.Test {
		t.Fatal("settings.test should be true")
	}
	fieldKeys := make(map[string]addonapi.Setting, len(m.Settings.Fields))
	for _, f := range m.Settings.Fields {
		fieldKeys[f.Key] = f
	}
	if _, ok := fieldKeys["theme"]; !ok {
		t.Fatal("settings.fields missing theme field")
	}
	for i := 1; i <= customSlotCount; i++ {
		for _, suffix := range []string{"name", "url", "dial"} {
			key := fmt.Sprintf("station_%d_%s", i, suffix)
			if _, ok := fieldKeys[key]; !ok {
				t.Errorf("settings.fields missing %q", key)
			}
		}
	}
}

func TestListToTiles(t *testing.T) {
	ctx := context.Background()
	stations := []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "BBC Radio 6 Music", Source: addonapi.RadioSourceSaved},
		{Name: "NPR News", Source: addonapi.RadioSourceNearby},
	}

	fake := newFakeDeviceAPI("show", stations)
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	scene := fake.lastScene(t)
	if scene.Type != addonapi.BlockCanvas {
		t.Fatalf("scene type = %q, want canvas", scene.Type)
	}
	if scene.Image != "bg_dial" {
		t.Fatalf("default canvas image = %q, want bg_dial", scene.Image)
	}
	if np := mustFind(t, scene, blockNPStation); np.Text != "Radio" {
		t.Errorf("np_station = %q, want Radio", np.Text)
	}
	for i, want := range stations {
		btn := mustFind(t, scene, tileID(i))
		if btn.Type != addonapi.BlockButton {
			t.Errorf("%s type = %q, want button", tileID(i), btn.Type)
		}
		if btn.Label != want.Name {
			t.Errorf("%s label = %q, want %q", tileID(i), btn.Label, want.Name)
		}
		if btn.Icon != "mdi:radio" {
			t.Errorf("%s icon = %q, want mdi:radio", tileID(i), btn.Icon)
		}
	}
	stationList := mustFind(t, scene, "slot_stations")
	if stationList.Type != addonapi.BlockList {
		t.Fatalf("slot_stations type = %q, want list", stationList.Type)
	}
	rows := stationList.Sections[0].Items
	if len(rows) != 3 {
		t.Fatalf("show rows = %d, want 3 single-column rows for 3 stations", len(rows))
	}
	for i, row := range rows {
		if len(row.Children) != 1 {
			t.Fatalf("show row %d should have 1 child, got %d", i, len(row.Children))
		}
	}

	// Spot uses one tile per row for the circular screen.
	spotFake := newFakeDeviceAPI("spot", stations[:2])
	spotCtrl := newControllerWithLibrary(spotFake, spotFake)
	if err := spotCtrl.init(ctx); err != nil {
		t.Fatalf("spot init: %v", err)
	}
	spotScene := spotFake.lastScene(t)
	spotRows := mustFind(t, spotScene, "slot_stations").Sections[0].Items
	if len(spotRows) != 2 {
		t.Fatalf("spot rows = %d, want 2", len(spotRows))
	}
	if len(spotRows[0].Children) != 1 || len(spotRows[1].Children) != 1 {
		t.Fatalf("spot rows should have 1 tile each")
	}

	// Empty list shows a Refresh button and reloads stations when tapped.
	emptyFake := newFakeDeviceAPI("show", nil)
	emptyCtrl := newControllerWithLibrary(emptyFake, emptyFake)
	if err := emptyCtrl.init(ctx); err != nil {
		t.Fatalf("empty init: %v", err)
	}
	mustFind(t, emptyFake.lastScene(t), btnRefresh)

	emptyFake.radioList = stations[:1]
	emptyCtrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: btnRefresh, On: addonapi.OnPage},
	})
	if btn := mustFind(t, emptyFake.lastScene(t), tileID(0)); btn.Label != "KEXP 90.3" {
		t.Errorf("after refresh st_0 = %q, want KEXP 90.3", btn.Label)
	}
}

func TestTapPlaysAndTapPlayingStops(t *testing.T) {
	ctx := context.Background()
	stations := []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "BBC Radio 6 Music", Source: addonapi.RadioSourceSaved},
	}
	fake := newFakeDeviceAPI("show", stations)
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	// Tap tile 0 -> plays KEXP 90.3.
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	if len(fake.playedRadio) != 1 || fake.playedRadio[0] != "KEXP 90.3" {
		t.Fatalf("playedRadio = %v, want [KEXP 90.3]", fake.playedRadio)
	}
	scene := fake.lastScene(t)
	if np := mustFind(t, scene, blockNPStation); np.Text != "KEXP 90.3" {
		t.Errorf("np_station = %q, want KEXP 90.3", np.Text)
	}
	if btn := mustFind(t, scene, tileID(0)); btn.Icon != "mdi:stop" {
		t.Errorf("st_0 icon = %q, want mdi:stop", btn.Icon)
	}
	if btn := mustFind(t, scene, tileID(1)); btn.Icon != "mdi:radio" {
		t.Errorf("st_1 icon = %q, want mdi:radio", btn.Icon)
	}

	// Tap tile 0 again while playing -> stops radio.
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	if fake.stoppedRadio != 1 {
		t.Fatalf("stoppedRadio = %d, want 1", fake.stoppedRadio)
	}
	scene = fake.lastScene(t)
	if np := mustFind(t, scene, blockNPStation); np.Text != "Radio" {
		t.Errorf("after stop np_station = %q, want Radio", np.Text)
	}
	if btn := mustFind(t, scene, tileID(0)); btn.Icon != "mdi:radio" {
		t.Errorf("after stop st_0 icon = %q, want mdi:radio", btn.Icon)
	}

	// Tap tile 0 then tap tile 1 -> switches stations.
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(1), On: addonapi.OnPage},
	})
	if len(fake.playedRadio) != 3 || fake.playedRadio[2] != "BBC Radio 6 Music" {
		t.Fatalf("playedRadio = %v, want 3rd entry BBC Radio 6 Music", fake.playedRadio)
	}
	scene = fake.lastScene(t)
	if btn := mustFind(t, scene, tileID(0)); btn.Icon != "mdi:radio" {
		t.Errorf("st_0 icon after switch = %q, want mdi:radio", btn.Icon)
	}
	if btn := mustFind(t, scene, tileID(1)); btn.Icon != "mdi:stop" {
		t.Errorf("st_1 icon after switch = %q, want mdi:stop", btn.Icon)
	}
}

func TestCustomListReplacesDeviceList(t *testing.T) {
	ctx := context.Background()
	deviceStations := []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "NPR News", Source: addonapi.RadioSourceSaved},
	}
	fake := newFakeDeviceAPI("show", deviceStations)
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}
	if btn := mustFind(t, fake.lastScene(t), tileID(0)); btn.Label != "KEXP 90.3" {
		t.Fatalf("initial st_0 = %q, want KEXP 90.3", btn.Label)
	}

	// Configure two custom stations via settings event.
	customVals := map[string]any{
		"station_1_name": "Jazz FM",
		"station_1_url":  "https://stream.example.org/jazz.mp3",
		"station_2_name": "Local FM",
		"station_2_url":  "http://198.51.100.10:8000/live",
	}
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{Values: customVals}))

	scene := fake.lastScene(t)
	if btn := mustFind(t, scene, tileID(0)); btn.Label != "Jazz FM" {
		t.Fatalf("custom st_0 = %q, want Jazz FM", btn.Label)
	}
	if btn := mustFind(t, scene, tileID(1)); btn.Label != "Local FM" {
		t.Fatalf("custom st_1 = %q, want Local FM", btn.Label)
	}
	if _, ok := scene.Find(tileID(2)); ok {
		t.Fatal("device stations should not appear when custom list is set")
	}

	// Tap custom tile 0 -> starts audio via media.play, not radio.play.
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	if len(fake.playedRadio) != 0 {
		t.Fatalf("playedRadio = %v, want none for custom stream", fake.playedRadio)
	}
	if len(fake.startedMedia) != 1 {
		t.Fatalf("startedMedia = %d, want 1", len(fake.startedMedia))
	}
	gotCall := fake.startedMedia[0]
	if gotCall.kind != addonapi.MediaAudio || gotCall.url != "https://stream.example.org/jazz.mp3" || gotCall.title != "Jazz FM" {
		t.Fatalf("startedMedia[0] = %+v", gotCall)
	}
	scene = fake.lastScene(t)
	if np := mustFind(t, scene, blockNPStation); np.Text != "Jazz FM" {
		t.Errorf("np_station = %q, want Jazz FM", np.Text)
	}
	if tr := mustFind(t, scene, blockNPTrack); tr.Text != "Connecting…" {
		t.Errorf("np_track while buffering = %q, want Connecting…", tr.Text)
	}
	if btn := mustFind(t, scene, tileID(0)); btn.Icon != "mdi:stop" {
		t.Errorf("active custom tile icon = %q, want mdi:stop", btn.Icon)
	}

	// media.state playing updates subtitle.
	ctrl.handleMedia(ctx, addonapi.MediaState{
		Media: "m-1",
		Kind:  addonapi.MediaAudio,
		State: addonapi.MediaPlaying,
	})
	if tr := mustFind(t, fake.lastScene(t), blockNPTrack); !strings.Contains(tr.Text, "Playing stream") {
		t.Errorf("np_track while playing = %q, want Playing stream message", tr.Text)
	}

	// Tap active custom tile -> stops media.
	ctrl.handleScreen(ctx, addonapi.ScreenEvent{
		Event: addonapi.EventTouch,
		Touch: addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage},
	})
	if fake.stoppedMedia != 1 {
		t.Fatalf("stoppedMedia = %d, want 1", fake.stoppedMedia)
	}
	if btn := mustFind(t, fake.lastScene(t), tileID(0)); btn.Icon != "mdi:radio" {
		t.Errorf("stopped custom tile icon = %q, want mdi:radio", btn.Icon)
	}

	// Clearing custom stations restores the device's Radio list.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{
		Values: map[string]any{},
	}))
	scene = fake.lastScene(t)
	if btn := mustFind(t, scene, tileID(0)); btn.Label != "KEXP 90.3" {
		t.Fatalf("restored st_0 = %q, want KEXP 90.3", btn.Label)
	}
	if btn := mustFind(t, scene, tileID(1)); btn.Label != "NPR News" {
		t.Fatalf("restored st_1 = %q, want NPR News", btn.Label)
	}
}

func TestRadioStateUpdatesFace(t *testing.T) {
	ctx := context.Background()
	stations := []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "BBC Radio 6 Music", Source: addonapi.RadioSourceSaved},
	}
	fake := newFakeDeviceAPI("show", stations)
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	// External playback update with station, artist, and title updates the face.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventRadioState, addonapi.RadioState{
		Playing: true,
		Station: "BBC Radio 6 Music",
		Artist:  "Eagles",
		Title:   "Take It Easy",
		Live:    true,
	}))
	scene := fake.lastScene(t)
	if np := mustFind(t, scene, blockNPStation); np.Text != "BBC Radio 6 Music" {
		t.Errorf("np_station = %q, want BBC Radio 6 Music", np.Text)
	}
	if tr := mustFind(t, scene, blockNPTrack); tr.Text != "Eagles — Take It Easy" {
		t.Errorf("np_track = %q, want Eagles — Take It Easy", tr.Text)
	}
	if btn := mustFind(t, scene, tileID(1)); btn.Icon != "mdi:stop" {
		t.Errorf("st_1 icon = %q, want mdi:stop", btn.Icon)
	}

	// Title-only metadata update does not re-upload any images.
	putsBefore := len(fake.putCalls)
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventRadioState, addonapi.RadioState{
		Playing: true,
		Station: "BBC Radio 6 Music",
		Title:   "Morning Show",
		Live:    true,
	}))
	if tr := mustFind(t, fake.lastScene(t), blockNPTrack); tr.Text != "Morning Show" {
		t.Errorf("np_track = %q, want Morning Show", tr.Text)
	}
	if len(fake.putCalls) != putsBefore {
		t.Errorf("metadata-only update caused %d extra PutImage calls (want 0)", len(fake.putCalls)-putsBefore)
	}

	// Night mode defers redraws until the face is shown again.
	scenesBeforeNight := len(fake.scenes)
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventFaceState, addonapi.FaceStatus{
		Chosen: true,
		Shown:  false,
		Reason: addonapi.FaceReasonNight,
	}))
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventRadioState, addonapi.RadioState{
		Playing: true,
		Station: "BBC Radio 6 Music",
		Artist:  "Fleetwood Mac",
		Title:   "Dreams",
		Live:    true,
	}))
	if len(fake.scenes) != scenesBeforeNight {
		t.Fatalf("scene redrawn during night mode: got %d, want %d", len(fake.scenes), scenesBeforeNight)
	}

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventFaceState, addonapi.FaceStatus{
		Chosen: true,
		Shown:  true,
		Reason: addonapi.FaceReasonShown,
	}))
	if len(fake.scenes) != scenesBeforeNight+1 {
		t.Fatalf("scene not flushed when face shown again: got %d, want %d", len(fake.scenes), scenesBeforeNight+1)
	}
	if tr := mustFind(t, fake.lastScene(t), blockNPTrack); tr.Text != "Fleetwood Mac — Dreams" {
		t.Errorf("flushed np_track = %q, want Fleetwood Mac — Dreams", tr.Text)
	}

	// Radio stopped resets the face.
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventRadioState, addonapi.RadioState{
		Playing: false,
	}))
	scene = fake.lastScene(t)
	if np := mustFind(t, scene, blockNPStation); np.Text != "Radio" {
		t.Errorf("after stop np_station = %q, want Radio", np.Text)
	}
	if btn := mustFind(t, scene, tileID(1)); btn.Icon != "mdi:radio" {
		t.Errorf("after stop st_1 icon = %q, want mdi:radio", btn.Icon)
	}
}

func TestBadURLsRefused(t *testing.T) {
	validCases := []struct {
		in   string
		want string
	}{
		{"http://198.51.100.10:8000/stream", "http://198.51.100.10:8000/stream"},
		{"https://stream.example.org/radio.aac?token=1", "https://stream.example.org/radio.aac?token=1"},
		{"  HTTP://stream.example.org/live  ", "http://stream.example.org/live"},
	}
	for _, tc := range validCases {
		got, err := validateStreamURL(tc.in)
		if err != nil {
			t.Errorf("validateStreamURL(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("validateStreamURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"ftp://stream.example.org/radio.mp3",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"http://localhost:8000/stream",
		"http://radio.localhost/stream",
		"http://127.0.0.1:8000/stream",
		"http://[::1]:8000/stream",
		"http://169.254.169.254/latest",
		"http://0.0.0.0:8000/stream",
		"http://224.0.0.1:8000/stream",
		"http:///missing-host",
		"http://stream.example.org:99999/stream",
		"http://stream.example.org/has space",
		"http://stream.example.org/\x07bell",
		"http://stream.example.org/" + strings.Repeat("a", addonapi.MaxURL),
	}
	for _, raw := range invalidCases {
		if got, err := validateStreamURL(raw); err == nil {
			t.Errorf("validateStreamURL(%q) = %q, want error", raw, got)
		}
	}

	// parseCustomStations refuses bad entries and keeps valid ones.
	stations, errs := parseCustomStations(map[string]any{
		"station_1_name": "Bad Scheme",
		"station_1_url":  "ftp://stream.example.org/a",
		"station_2_name": "Loopback",
		"station_2_url":  "http://127.0.0.1:8000/live",
		"station_3_name": "No URL",
		"station_3_url":  "",
		"station_4_name": "",
		"station_4_url":  "https://stream.example.org/good.mp3",
	})
	if len(errs) != 3 {
		t.Fatalf("len(errs) = %d (%v), want 3", len(errs), errs)
	}
	if len(stations) != 1 || stations[0].Name != "stream.example.org" || stations[0].URL != "https://stream.example.org/good.mp3" {
		t.Fatalf("stations = %+v, want 1 valid station", stations)
	}

	// Settings with only bad URLs keep the device list and refuse via settings.test.
	ctx := context.Background()
	fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
	})
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	badSettings := map[string]any{
		"station_1_name": "Bad Local",
		"station_1_url":  "http://127.0.0.1:8000/stream",
	}
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettings, addonapi.Values{Values: badSettings}))
	if ctrl.hasCustom {
		t.Fatal("hasCustom must remain false when all custom URLs are refused")
	}
	if btn := mustFind(t, fake.lastScene(t), tileID(0)); btn.Label != "KEXP 90.3" {
		t.Errorf("device list should stay active, got st_0 = %q", btn.Label)
	}

	badTest := map[string]any{
		"station_1_name": "Bad",
		"station_1_url":  "file:///etc/passwd",
	}
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
		Call:   7,
		Values: badTest,
	}))
	if len(fake.testReplies) != 1 || fake.testReplies[0].Call != 7 || fake.testReplies[0].OK {
		t.Fatalf("bad settings.test reply = %+v, want call=7 ok=false", fake.testReplies)
	}

	goodTest := map[string]any{
		"station_1_name": "Jazz FM",
		"station_1_url":  "https://stream.example.org/jazz.mp3",
	}
	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventSettingsTest, addonapi.SettingsTest{
		Call:   8,
		Values: goodTest,
	}))
	if len(fake.testReplies) != 2 || fake.testReplies[1].Call != 8 || !fake.testReplies[1].OK {
		t.Fatalf("good settings.test reply = %+v, want call=8 ok=true", fake.testReplies)
	}
}

func TestCommands(t *testing.T) {
	ctx := context.Background()
	fake := newFakeDeviceAPI("show", []addonapi.RadioStation{
		{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
		{Name: "BBC Radio 6 Music", Source: addonapi.RadioSourceSaved},
	})
	ctrl := newControllerWithLibrary(fake, fake)
	if err := ctrl.init(ctx); err != nil {
		t.Fatalf("init: %v", err)
	}

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventCommand, addonapi.CommandEvent{
		Call:    1,
		Command: "play",
		Args:    map[string]any{"station": "kexp"},
		From:    "action",
	}))
	if len(fake.cmdReplies) != 1 || !fake.cmdReplies[0].OK {
		t.Fatalf("play reply = %+v, want ok=true", fake.cmdReplies)
	}
	if len(fake.playedRadio) != 1 || fake.playedRadio[0] != "KEXP 90.3" {
		t.Fatalf("playedRadio = %v, want [KEXP 90.3]", fake.playedRadio)
	}

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventCommand, addonapi.CommandEvent{
		Call:    2,
		Command: "play",
		Args:    map[string]any{"station": "no such station"},
		From:    "action",
	}))
	if len(fake.cmdReplies) != 2 || fake.cmdReplies[1].OK {
		t.Fatalf("unknown station reply = %+v, want ok=false", fake.cmdReplies)
	}

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventCommand, addonapi.CommandEvent{
		Call:    3,
		Command: "stop",
		From:    "action",
	}))
	if len(fake.cmdReplies) != 3 || !fake.cmdReplies[2].OK || fake.stoppedRadio != 1 {
		t.Fatalf("stop reply = %+v, stoppedRadio = %d", fake.cmdReplies, fake.stoppedRadio)
	}

	ctrl.handleEvent(ctx, makeEvent(t, addonapi.EventCommand, addonapi.CommandEvent{
		Call:    4,
		Command: "stop",
		From:    "button",
	}))
	if len(fake.cmdReplies) != 4 || !fake.cmdReplies[3].OK {
		t.Fatalf("idle stop reply = %+v, want ok=true", fake.cmdReplies)
	}
}

func TestWireFakeDaemon(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "api.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	defer ln.Close()

	sceneCh := make(chan addonapi.Block, 16)
	playCh := make(chan string, 4)
	stopCh := make(chan struct{}, 4)

	var writeMu sync.Mutex
	var srvConn net.Conn
	connCh := make(chan net.Conn, 1)

	sendFrame := func(conn net.Conn, v any) error {
		b, err := addonapi.Marshal(v)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		return addonapi.WriteFrame(conn, b)
	}

	sendEvent := func(conn net.Conn, name string, data any) {
		t.Helper()
		raw, err := addonapi.Marshal(data)
		if err != nil {
			t.Fatalf("marshal event %s: %v", name, err)
		}
		if err := sendFrame(conn, addonapi.Event{Event: name, Data: raw}); err != nil {
			t.Fatalf("write event %s: %v", name, err)
		}
	}

	serverErr := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		connCh <- conn

		storedImages := map[string][]byte{}
		replyOK := func(id uint64, res any) error {
			var raw json.RawMessage
			if res != nil {
				b, err := addonapi.Marshal(res)
				if err != nil {
					return err
				}
				raw = b
			}
			return sendFrame(conn, addonapi.Response{ID: id, OK: true, Result: raw})
		}

		for {
			b, _, err := addonapi.ReadFrame(conn, addonapi.MaxImageMessage)
			if err != nil {
				serverErr <- nil
				return
			}
			var req addonapi.Request
			if err := addonapi.Unmarshal(b, &req); err != nil {
				serverErr <- err
				return
			}
			switch req.Op {
			case addonapi.OpHello:
				caps := []string{
					addonapi.CapCommands,
					addonapi.CapLibraryRead,
					addonapi.CapMedia,
					addonapi.CapRadioControl,
					addonapi.CapScreen,
					addonapi.CapScreenFace,
					addonapi.CapSettings,
				}
				dev := addonapi.Device{Family: "show", Width: 960, Height: 480, Language: "en"}
				err = replyOK(req.ID, addonapi.Welcome{
					API:          addonapi.Version,
					Addon:        "techo5-radio",
					Capabilities: caps,
					Device:       dev,
				})
			case addonapi.OpRadioList:
				list := []addonapi.RadioStation{
					{Name: "KEXP 90.3", Source: addonapi.RadioSourceFavorite},
					{Name: "Jazz 24", Source: addonapi.RadioSourceSaved},
				}
				err = replyOK(req.ID, addonapi.RadioList{Stations: list})
			case addonapi.OpRadioStatus:
				err = replyOK(req.ID, addonapi.RadioState{})
			case addonapi.OpMediaStatus:
				err = replyOK(req.ID, addonapi.MediaState{State: addonapi.MediaIdle})
			case addonapi.OpFaceStatus:
				err = replyOK(req.ID, addonapi.FaceStatus{Chosen: true, Shown: true, Reason: addonapi.FaceReasonShown})
			case addonapi.OpLibraryStatus:
				err = replyOK(req.ID, addonapi.LibraryStatuses{
					Uses: []addonapi.LibraryStatus{{Use: themeLibraryUse, State: addonapi.LibraryNone}},
				})
			case addonapi.OpImagePut:
				var p addonapi.ImagePut
				if uerr := addonapi.Unmarshal(req.Args, &p); uerr != nil {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "%v", uerr)})
				} else if !addonapi.ValidName(p.Name) {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "bad image name %q", p.Name)})
				} else if _, berr := imageBytesCost(p.Data); berr != nil {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeOf(berr), "%v", berr)})
				} else {
					prev, existed := storedImages[p.Name]
					if !existed && len(storedImages) >= addonapi.MaxImageNames {
						err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeTooLarge, "too many images (%d)", addonapi.MaxImageNames)})
						break
					}
					storedImages[p.Name] = slices.Clone(p.Data)
					used := 0
					for _, data := range storedImages {
						if cost, cerr := imageBytesCost(data); cerr == nil {
							used += cost
						}
					}
					if used > addonapi.MaxImageBudget {
						if existed {
							storedImages[p.Name] = prev
						} else {
							delete(storedImages, p.Name)
						}
						err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeTooLarge, "image budget exceeded (%d > %d)", used, addonapi.MaxImageBudget)})
					} else {
						err = replyOK(req.ID, addonapi.ImageBudget{Used: used, Budget: addonapi.MaxImageBudget})
					}
				}
			case addonapi.OpImageDrop:
				var d addonapi.ImageDrop
				if uerr := addonapi.Unmarshal(req.Args, &d); uerr != nil {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "%v", uerr)})
				} else {
					delete(storedImages, d.Name)
					used := 0
					for _, data := range storedImages {
						if cost, cerr := imageBytesCost(data); cerr == nil {
							used += cost
						}
					}
					err = replyOK(req.ID, addonapi.ImageBudget{Used: used, Budget: addonapi.MaxImageBudget})
				}
			case addonapi.OpSceneSet:
				var ss addonapi.SceneSet
				if uerr := addonapi.Unmarshal(req.Args, &ss); uerr != nil {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "%v", uerr)})
				} else if ss.Scene.Type == addonapi.BlockCanvas {
					opts := addonapi.LookOptions{Width: 960, Height: 480, Face: true, ShowTime: true}
					if verr := addonapi.ValidCanvas(ss.Scene, opts, nil); verr != nil {
						err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "%v", verr)})
					} else {
						sceneCh <- ss.Scene
						err = replyOK(req.ID, nil)
					}
				} else if verr := addonapi.ValidScene(ss.On, ss.Scene, nil); verr != nil {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "%v", verr)})
				} else {
					sceneCh <- ss.Scene
					err = replyOK(req.ID, nil)
				}
			case addonapi.OpRadioPlay:
				var p addonapi.RadioPlay
				if uerr := addonapi.Unmarshal(req.Args, &p); uerr != nil {
					err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeBadRequest, "%v", uerr)})
				} else {
					playCh <- p.Station
					err = replyOK(req.ID, nil)
				}
			case addonapi.OpRadioStop:
				stopCh <- struct{}{}
				err = replyOK(req.ID, nil)
			default:
				err = sendFrame(conn, addonapi.Response{ID: req.ID, OK: false, Error: addonapi.Errorf(addonapi.CodeUnknownOp, "unknown op %s", req.Op)})
			}
			if err != nil {
				serverErr <- err
				return
			}
		}
	}()

	t.Setenv(addonapi.EnvSocket, sockPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	runErr := make(chan error, 1)
	go func() {
		runErr <- run(ctx)
	}()

	waitScene := func(label string) addonapi.Block {
		t.Helper()
		select {
		case sc := <-sceneCh:
			return sc
		case <-ctx.Done():
			t.Fatalf("timed out waiting for scene (%s)", label)
			return addonapi.Block{}
		}
	}

	select {
	case srvConn = <-connCh:
	case <-ctx.Done():
		t.Fatal("timed out waiting for add-on to connect")
	}

	// Initial scene lists the two stations on the default Retro Dial canvas.
	sc := waitScene("initial")
	if sc.Type != addonapi.BlockCanvas || sc.Image != "bg_dial" {
		t.Fatalf("initial scene = (%q, %q), want canvas with bg_dial", sc.Type, sc.Image)
	}
	if btn := mustFind(t, sc, tileID(0)); btn.Label != "KEXP 90.3" {
		t.Fatalf("initial st_0 = %q, want KEXP 90.3", btn.Label)
	}

	// Simulate tapping st_0 -> radio.play + updated scene.
	sendEvent(srvConn, addonapi.EventTouch, addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage})
	select {
	case got := <-playCh:
		if got != "KEXP 90.3" {
			t.Fatalf("radio.play station = %q, want KEXP 90.3", got)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for radio.play")
	}
	sc = waitScene("after tap play")
	if btn := mustFind(t, sc, tileID(0)); btn.Icon != "mdi:stop" {
		t.Fatalf("st_0 icon after play = %q, want mdi:stop", btn.Icon)
	}

	// Push radio.state with artist and title -> scene updates track text.
	sendEvent(srvConn, addonapi.EventRadioState, addonapi.RadioState{
		Playing: true,
		Station: "KEXP 90.3",
		Artist:  "Khruangbin",
		Title:   "Time (You and I)",
		Live:    true,
	})
	sc = waitScene("after radio.state")
	if tr := mustFind(t, sc, blockNPTrack); tr.Text != "Khruangbin — Time (You and I)" {
		t.Fatalf("np_track = %q, want Khruangbin — Time (You and I)", tr.Text)
	}

	// Tap st_0 again -> radio.stop + idle scene.
	sendEvent(srvConn, addonapi.EventTouch, addonapi.TouchEvent{ID: tileID(0), On: addonapi.OnPage})
	select {
	case <-stopCh:
	case <-ctx.Done():
		t.Fatal("timed out waiting for radio.stop")
	}
	sc = waitScene("after tap stop")
	if np := mustFind(t, sc, blockNPStation); np.Text != "Radio" {
		t.Fatalf("np_station after stop = %q, want Radio", np.Text)
	}

	// Shutdown exits cleanly.
	sendEvent(srvConn, addonapi.EventShutdown, addonapi.Shutdown{Why: addonapi.ShutdownStop, InMs: 1000})
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for run to exit on shutdown")
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("fake daemon error: %v", err)
	}
}
