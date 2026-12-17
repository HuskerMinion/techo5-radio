// Command techo5-radio is a TECHO5 add-on that turns an Echo Show (or Echo Spot) into a dedicated
// themed radio player using a home face (face1, look1), the device's built-in radio (radio1), and
// optional user-supplied themes from a library folder (library1).
//
// By default it renders the Retro Dial Radio theme, displays the stations from the device's own
// Radio list (favorites, saved, or nearby) as tappable tiles, and plays them through radio.play /
// radio.stop. When custom stations (name + http/https stream URL) are configured in settings, that
// list replaces the device list and plays through the device's audio player (media.play / media.stop).
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

const opTimeout = 5 * time.Second

// deviceAPI is the subset of *addonapi.Client used by controller, extracted for unit testing.
type deviceAPI interface {
	Welcome() addonapi.Welcome
	RadioList(ctx context.Context) ([]addonapi.RadioStation, error)
	RadioPlay(ctx context.Context, station string) error
	RadioStop(ctx context.Context) error
	RadioStatus(ctx context.Context) (addonapi.RadioState, error)
	StartMedia(ctx context.Context, kind, url, title string) (string, error)
	StopMedia(ctx context.Context) error
	MediaStatus(ctx context.Context) (addonapi.MediaState, error)
	FaceStatus(ctx context.Context) (addonapi.FaceStatus, error)
	SetScene(ctx context.Context, on string, root addonapi.Block) error
	PutImage(ctx context.Context, name string, b []byte) (addonapi.ImageBudget, error)
	DropImage(ctx context.Context, name string) (addonapi.ImageBudget, error)
	LibraryStatus(ctx context.Context) ([]addonapi.LibraryStatus, error)
	LibraryList(ctx context.Context, use, path, cursor string) (addonapi.LibraryList, error)
	LibraryOpen(ctx context.Context, use, path string, keep bool) (addonapi.LibraryHandle, error)
	LibraryClose(ctx context.Context, handle uint32) error
	CloseScreen(ctx context.Context) error
	ReplyCommand(ctx context.Context, call uint64, ok bool, text string) error
	ReplyTest(ctx context.Context, call uint64, ok bool, text string) error
}

var _ deviceAPI = (*addonapi.Client)(nil)

type controller struct {
	api       deviceAPI
	libReader libraryFileReader
	family    string
	spec      ScreenSpec

	deviceStations []Station
	customStations []Station
	hasCustom      bool

	radioState addonapi.RadioState

	mediaState       addonapi.MediaState
	activeCustomID   string
	activeCustomName string
	activeCustomURL  string

	faceStatus addonapi.FaceStatus
	pageShown  bool
	statusMsg  string

	themeSetting     string
	activeBuiltin    builtinTheme
	activeUser       *loadedUserTheme
	themeStatus      string
	discoveredThemes []string

	uploadedContent map[string]string
	lastThemeKey    string

	lastSceneJSON []byte
	sceneDirty    bool
}

func newController(api deviceAPI) *controller {
	return newControllerWithLibrary(api, newDaemonLibraryReader(api, ""))
}

func newControllerWithLibrary(api deviceAPI, reader libraryFileReader) *controller {
	welcome := api.Welcome()
	return &controller{
		api:             api,
		libReader:       reader,
		family:          welcome.Device.Family,
		spec:            screenSpecForDevice(welcome.Device),
		activeBuiltin:   builtinThemes[0],
		uploadedContent: map[string]string{},
	}
}

func (c *controller) close() {
	if c.libReader != nil {
		_ = c.libReader.Close()
	}
}

// init loads initial settings, device radio stations, playback status, theme assets, and face
// state, then pushes the initial page scene so the home face is ready right away.
func (c *controller) init(ctx context.Context) error {
	welcome := c.api.Welcome()
	c.family = welcome.Device.Family
	c.spec = screenSpecForDevice(welcome.Device)
	c.loadSettings(ctx, welcome.Settings)

	c.refreshRadioList(ctx)

	if st, err := c.api.RadioStatus(ctx); err != nil {
		if addonapi.CodeOf(err) != addonapi.CodeUnavailable && addonapi.CodeOf(err) != addonapi.CodeDenied {
			log.Printf("radio.status: %v", err)
		}
	} else {
		c.radioState = st
	}

	if ms, err := c.api.MediaStatus(ctx); err != nil {
		if addonapi.CodeOf(err) != addonapi.CodeUnavailable && addonapi.CodeOf(err) != addonapi.CodeDenied {
			log.Printf("media.status: %v", err)
		}
	} else if ms.State == addonapi.MediaPlaying || ms.State == addonapi.MediaBuffering {
		c.mediaState = ms
		c.activeCustomID = ms.Media
	}

	if fs, err := c.api.FaceStatus(ctx); err != nil {
		if addonapi.CodeOf(err) != addonapi.CodeUnavailable && addonapi.CodeOf(err) != addonapi.CodeDenied {
			log.Printf("face.status: %v", err)
		}
	} else {
		c.faceStatus = fs
	}

	return c.syncScene(ctx, true)
}

func (c *controller) loadSettings(ctx context.Context, values map[string]any) {
	stations, errs := parseCustomStations(values)
	for _, err := range errs {
		log.Printf("settings: %v", err)
	}
	c.customStations = stations
	c.hasCustom = len(stations) > 0
	if len(errs) > 0 {
		c.statusMsg = errs[0].Error()
	} else {
		c.statusMsg = ""
	}

	c.themeSetting = strings.TrimSpace(stringSetting(values, "theme"))
	c.resolveTheme(ctx, c.themeSetting)
}

func (c *controller) refreshDiscoveredThemes(ctx context.Context) {
	folders, _, err := listLibraryThemes(ctx, c.api)
	if err != nil {
		if addonapi.CodeOf(err) != addonapi.CodeUnavailable && addonapi.CodeOf(err) != addonapi.CodeDenied {
			log.Printf("library.list themes: %v", err)
		}
		return
	}
	c.discoveredThemes = folders
}

func (c *controller) matchDiscoveredFolder(want string) string {
	for _, f := range c.discoveredThemes {
		if strings.EqualFold(f, want) {
			return f
		}
	}
	return want
}

func (c *controller) resolveTheme(ctx context.Context, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		c.activeBuiltin = builtinThemes[0]
		c.activeUser = nil
		c.themeStatus = ""
		return
	}
	if th, ok := lookupBuiltinTheme(raw); ok {
		c.activeBuiltin = th
		c.activeUser = nil
		c.themeStatus = ""
		return
	}

	c.refreshDiscoveredThemes(ctx)
	folder := c.matchDiscoveredFolder(raw)
	loaded, err := loadUserTheme(ctx, c.api, c.libReader, folder, c.spec)
	if err != nil {
		log.Printf("theme %q: %v; falling back to %s", raw, err, builtinThemes[0].Name)
		c.activeUser = nil
		c.activeBuiltin = builtinThemes[0]
		c.themeStatus = fmt.Sprintf("Theme %q invalid (%v); using %s", raw, err, builtinThemes[0].Name)
		return
	}
	c.activeUser = loaded
	c.activeBuiltin = builtinThemes[0]
	c.themeStatus = ""
}

func (c *controller) activeThemeName() string {
	if c.activeUser != nil {
		return c.activeUser.displayName()
	}
	return c.activeBuiltin.Name
}

func (c *controller) refreshRadioList(ctx context.Context) {
	list, err := c.api.RadioList(ctx)
	if err != nil {
		if addonapi.CodeOf(err) != addonapi.CodeUnavailable && addonapi.CodeOf(err) != addonapi.CodeDenied {
			log.Printf("radio.list: %v", err)
		}
		return
	}
	c.deviceStations = stationsFromRadioList(list)
}

func (c *controller) activeStations() []Station {
	if c.hasCustom {
		return c.customStations
	}
	return c.deviceStations
}

func (c *controller) customActive() bool {
	return c.activeCustomID != "" &&
		(c.mediaState.State == addonapi.MediaPlaying || c.mediaState.State == addonapi.MediaBuffering)
}

func (c *controller) isStationPlaying(st Station) bool {
	if st.Custom {
		return c.customActive() && c.activeCustomURL == st.URL && c.activeCustomName == st.Name
	}
	return c.radioState.Playing && c.radioState.Station == st.Name
}

func (c *controller) nowPlaying() nowPlayingView {
	stations := c.activeStations()
	np := nowPlayingView{activeIndex: -1}

	for i, st := range stations {
		if c.isStationPlaying(st) {
			np.activeIndex = i
			break
		}
	}

	switch {
	case c.customActive():
		np.station = c.activeCustomName
		if np.station == "" {
			np.station = "Radio"
		}
		if c.mediaState.State == addonapi.MediaBuffering {
			np.buffering = true
			np.subtitle = "Connecting…"
		} else {
			np.playing = true
			np.subtitle = "Playing stream — tap active tile to stop"
		}
	case c.radioState.Playing:
		np.playing = true
		np.station = c.radioState.Station
		track := formatTrackLine(c.radioState.Artist, c.radioState.Title)
		if track != "" {
			np.subtitle = track
		} else if c.radioState.Live {
			np.subtitle = "Live radio — tap active tile to stop"
		} else {
			np.subtitle = "Playing — tap active tile to stop"
		}
	default:
		np.station = "Radio"
		if c.statusMsg != "" {
			np.subtitle = c.statusMsg
		} else if c.themeStatus != "" {
			np.subtitle = c.themeStatus
		} else {
			np.subtitle = "Tap a station to play"
		}
	}

	if c.statusMsg != "" && (np.playing || np.buffering) {
		np.subtitle = c.statusMsg
	}
	return np
}

func (c *controller) scenePaused() bool {
	return len(c.lastSceneJSON) > 0 &&
		c.faceStatus.Chosen &&
		!c.faceStatus.Shown &&
		!c.pageShown &&
		(c.faceStatus.Reason == addonapi.FaceReasonNight || c.faceStatus.Reason == addonapi.FaceReasonOff)
}

func (c *controller) dropAllImages(ctx context.Context) {
	if len(c.uploadedContent) == 0 {
		return
	}
	names := make([]string, 0, len(c.uploadedContent))
	for name := range c.uploadedContent {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if _, err := c.api.DropImage(ctx, name); err != nil {
			if addonapi.CodeOf(err) != addonapi.CodeNotFound && addonapi.CodeOf(err) != addonapi.CodeUnavailable {
				log.Printf("image.drop %s: %v", name, err)
			}
		}
		delete(c.uploadedContent, name)
	}
}

// syncThemeImages uploads only the images that changed since the last draw and drops images from
// the previous theme or inactive overlays (such as a pressed preset key or lit jukebox card)
// before uploading replacements so decoded image memory stays within the look1 8 MB budget.
func (c *controller) syncThemeImages(ctx context.Context, np nowPlayingView) (changed bool, err error) {
	if c.activeUser != nil {
		u := c.activeUser
		themeKey := "user:" + u.Folder + ":" + u.ContentKey + ":" + c.spec.cacheTag()
		if c.lastThemeKey == themeKey {
			return false, nil
		}
		c.dropAllImages(ctx)
		names := make([]string, 0, len(u.Images))
		for name := range u.Images {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			if _, perr := c.api.PutImage(ctx, name, u.Images[name]); perr != nil {
				log.Printf("user theme %q image.put %s: %v; falling back to %s", u.Folder, name, perr, builtinThemes[0].Name)
				c.dropAllImages(ctx)
				c.activeUser = nil
				c.activeBuiltin = builtinThemes[0]
				c.themeStatus = fmt.Sprintf("Theme %q upload failed (%v); using %s", u.Folder, perr, builtinThemes[0].Name)
				c.lastThemeKey = ""
				return c.syncBuiltinImages(ctx, np)
			}
			c.uploadedContent[name] = themeKey + ":" + name
		}
		c.lastThemeKey = themeKey
		debug.FreeOSMemory() // the encoded copies image.put made of up to five images
		return true, nil
	}
	return c.syncBuiltinImages(ctx, np)
}

func (c *controller) syncBuiltinImages(ctx context.Context, np nowPlayingView) (changed bool, err error) {
	th := c.activeBuiltin
	themeKey := "builtin:" + th.ID + ":" + c.spec.cacheTag()
	plan, err := th.imagePlan(c.spec, np)
	if err != nil {
		return false, err
	}

	if c.lastThemeKey != themeKey {
		c.dropAllImages(ctx)
		changed = true
	}

	var stale []string
	for name := range c.uploadedContent {
		if _, keep := plan[name]; !keep {
			stale = append(stale, name)
		}
	}
	slices.Sort(stale)
	for _, name := range stale {
		if _, derr := c.api.DropImage(ctx, name); derr != nil {
			if addonapi.CodeOf(derr) != addonapi.CodeNotFound && addonapi.CodeOf(derr) != addonapi.CodeUnavailable {
				log.Printf("image.drop %s: %v", name, derr)
			}
		}
		delete(c.uploadedContent, name)
		changed = true
	}

	names := make([]string, 0, len(plan))
	for name := range plan {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		assetPath := plan[name]
		if c.uploadedContent[name] == assetPath {
			continue
		}
		data, rerr := themeAssets.ReadFile(assetPath)
		if rerr != nil {
			return changed, fmt.Errorf("read %s: %w", assetPath, rerr)
		}
		if _, perr := c.api.PutImage(ctx, name, data); perr != nil {
			return changed, fmt.Errorf("image.put %s: %w", name, perr)
		}
		c.uploadedContent[name] = assetPath
		changed = true
	}

	c.lastThemeKey = themeKey
	return changed, nil
}

func (c *controller) buildThemedScene(stations []Station, np nowPlayingView) addonapi.Block {
	if c.activeUser != nil {
		return c.activeUser.buildScene(c.spec, stations, np)
	}
	return c.activeBuiltin.buildScene(c.spec, stations, np)
}

func (c *controller) syncScene(ctx context.Context, force bool) error {
	if !force && c.scenePaused() {
		c.sceneDirty = true
		return nil
	}
	stations := c.activeStations()
	np := c.nowPlaying()

	imagesChanged, imgErr := c.syncThemeImages(ctx, np)
	var scene addonapi.Block
	if imgErr != nil {
		log.Printf("theme render: %v; falling back to plain layout", imgErr)
		scene = buildPage(c.family, stations, np)
	} else {
		// Recompute np in case syncThemeImages fell back from a user theme and updated themeStatus.
		np = c.nowPlaying()
		scene = c.buildThemedScene(stations, np)
	}

	raw, err := addonapi.Marshal(scene)
	if err != nil {
		return fmt.Errorf("marshal scene: %w", err)
	}
	if !force && !imagesChanged && bytes.Equal(raw, c.lastSceneJSON) {
		c.sceneDirty = false
		return nil
	}
	if err := c.api.SetScene(ctx, addonapi.OnPage, scene); err != nil {
		return fmt.Errorf("scene.set: %w", err)
	}
	c.lastSceneJSON = raw
	c.sceneDirty = false
	return nil
}

func (c *controller) updateScene(ctx context.Context) {
	if err := c.syncScene(ctx, false); err != nil {
		log.Printf("%v", err)
	}
}

func (c *controller) clearCustomPlayback() {
	c.activeCustomID = ""
	c.activeCustomName = ""
	c.activeCustomURL = ""
	c.mediaState = addonapi.MediaState{State: addonapi.MediaIdle}
}

func (c *controller) playStation(ctx context.Context, st Station) error {
	c.statusMsg = ""
	if st.Custom {
		if c.radioState.Playing {
			if err := c.api.RadioStop(ctx); err != nil && addonapi.CodeOf(err) != addonapi.CodeBadRequest {
				log.Printf("radio.stop before custom play: %v", err)
			}
			c.radioState = addonapi.RadioState{}
		}
		mediaID, err := c.api.StartMedia(ctx, addonapi.MediaAudio, st.URL, st.Name)
		if err != nil {
			c.statusMsg = friendlyPlayError(err)
			return err
		}
		c.activeCustomID = mediaID
		c.activeCustomName = st.Name
		c.activeCustomURL = st.URL
		c.mediaState = addonapi.MediaState{
			Media: mediaID,
			Kind:  addonapi.MediaAudio,
			State: addonapi.MediaBuffering,
		}
		return nil
	}

	if c.customActive() {
		if err := c.api.StopMedia(ctx); err != nil && addonapi.CodeOf(err) != addonapi.CodeBadRequest {
			log.Printf("media.stop before radio play: %v", err)
		}
		c.clearCustomPlayback()
	}
	if err := c.api.RadioPlay(ctx, st.Name); err != nil {
		if addonapi.CodeOf(err) == addonapi.CodeNotFound {
			c.refreshRadioList(ctx)
			c.statusMsg = "Station list updated"
		} else {
			c.statusMsg = friendlyPlayError(err)
		}
		return err
	}
	c.radioState = addonapi.RadioState{
		Playing: true,
		Station: st.Name,
		Live:    true,
	}
	return nil
}

func (c *controller) stopPlayback(ctx context.Context) (bool, error) {
	c.statusMsg = ""
	if c.customActive() {
		err := c.api.StopMedia(ctx)
		c.clearCustomPlayback()
		if err != nil && addonapi.CodeOf(err) != addonapi.CodeBadRequest {
			c.statusMsg = "Could not stop stream"
			return false, err
		}
		return true, nil
	}
	if c.radioState.Playing {
		err := c.api.RadioStop(ctx)
		c.radioState = addonapi.RadioState{}
		if err != nil && addonapi.CodeOf(err) != addonapi.CodeBadRequest {
			c.statusMsg = "Could not stop radio"
			return false, err
		}
		return true, nil
	}
	return false, nil
}

func friendlyPlayError(err error) string {
	switch addonapi.CodeOf(err) {
	case addonapi.CodeBusy:
		return "Quiet hours — tap a station to play"
	case addonapi.CodeRateLimited:
		return "Please wait a moment"
	case addonapi.CodeNotFound:
		return "Station not found"
	default:
		return "Could not start station"
	}
}

func (c *controller) handleTouch(ctx context.Context, id string) {
	if id == btnRefresh {
		c.statusMsg = ""
		c.refreshRadioList(ctx)
		c.updateScene(ctx)
		return
	}
	idx, ok := parseTileID(id)
	if !ok {
		return
	}
	stations := c.activeStations()
	if idx < 0 || idx >= len(stations) {
		return
	}
	st := stations[idx]
	if c.isStationPlaying(st) {
		if _, err := c.stopPlayback(ctx); err != nil {
			log.Printf("stop %q: %v", st.Name, err)
		}
	} else {
		if err := c.playStation(ctx, st); err != nil {
			log.Printf("play %q: %v", st.Name, err)
		}
	}
	c.updateScene(ctx)
}

func (c *controller) handleScreen(ctx context.Context, ev addonapi.ScreenEvent) {
	switch ev.Event {
	case addonapi.EventTouch:
		if ev.Touch.On == addonapi.OnPage {
			c.handleTouch(ctx, ev.Touch.ID)
		}
	case addonapi.EventScreenState:
		if ev.State.On != addonapi.OnPage {
			return
		}
		wasShown := c.pageShown
		c.pageShown = ev.State.Shown
		if c.pageShown && !wasShown {
			if !c.hasCustom {
				c.refreshRadioList(ctx)
			}
			c.updateScene(ctx)
		}
	case addonapi.EventBack:
		if err := c.api.CloseScreen(ctx); err != nil && addonapi.CodeOf(err) != addonapi.CodeUnavailable {
			log.Printf("screen.close: %v", err)
		}
	}
}

func (c *controller) handleMedia(ctx context.Context, st addonapi.MediaState) {
	if c.activeCustomID != "" && st.Media != "" && st.Media != c.activeCustomID {
		// Ignore a late stopped/replaced event from a previous stream.
		return
	}
	c.mediaState = st
	switch st.State {
	case addonapi.MediaPlaying:
		if st.Media != "" {
			c.activeCustomID = st.Media
		}
		c.statusMsg = ""
	case addonapi.MediaBuffering:
		if st.Media != "" {
			c.activeCustomID = st.Media
		}
	case addonapi.MediaStopped:
		if st.Reason == addonapi.MediaError {
			c.statusMsg = "Stream unavailable"
		}
		c.clearCustomPlayback()
	}
	c.updateScene(ctx)
}

func (c *controller) handleCommand(ctx context.Context, cmd addonapi.CommandEvent) {
	reply := func(ok bool, text string) {
		if cmd.Call == 0 {
			return
		}
		text = sanitizeText(text, addonapi.MaxAnswer, false)
		if err := c.api.ReplyCommand(ctx, cmd.Call, ok, text); err != nil {
			log.Printf("command.reply: %v", err)
		}
	}

	switch cmd.Command {
	case "play":
		query, _ := cmd.Args["station"].(string)
		query = strings.TrimSpace(query)
		stations := c.activeStations()
		_, st, ok := findStation(stations, query)
		if !ok && !c.hasCustom {
			c.refreshRadioList(ctx)
			_, st, ok = findStation(c.activeStations(), query)
		}
		if !ok {
			reply(false, fmt.Sprintf("No station matching %q.", query))
			return
		}
		if err := c.playStation(ctx, st); err != nil {
			c.updateScene(ctx)
			reply(false, friendlyPlayError(err))
			return
		}
		c.updateScene(ctx)
		reply(true, fmt.Sprintf("Playing %s.", st.Name))
	case "stop":
		stopped, err := c.stopPlayback(ctx)
		c.updateScene(ctx)
		if err != nil {
			reply(false, "Could not stop the radio.")
			return
		}
		if !stopped {
			reply(true, "Radio is not playing.")
			return
		}
		reply(true, "Stopped the radio.")
	default:
		reply(false, fmt.Sprintf("Unknown command %q.", cmd.Command))
	}
}

func (c *controller) handleSettingsTest(ctx context.Context, test addonapi.SettingsTest) {
	reply := func(ok bool, text string) {
		if err := c.api.ReplyTest(ctx, test.Call, ok, sanitizeText(text, addonapi.MaxTestAnswer, false)); err != nil {
			log.Printf("settings.reply: %v", err)
		}
	}

	stations, errs := parseCustomStations(test.Values)
	if len(errs) > 0 {
		reply(false, errs[0].Error())
		return
	}

	themeRaw := strings.TrimSpace(stringSetting(test.Values, "theme"))
	themeDesc := builtinThemes[0].Name
	if themeRaw != "" {
		if th, ok := lookupBuiltinTheme(themeRaw); ok {
			themeDesc = th.Name
		} else {
			c.refreshDiscoveredThemes(ctx)
			folder := c.matchDiscoveredFolder(themeRaw)
			loaded, err := loadUserTheme(ctx, c.api, c.libReader, folder, c.spec)
			if err != nil {
				extra := ""
				if len(c.discoveredThemes) > 0 {
					extra = fmt.Sprintf(" (found user themes: %s)", strings.Join(c.discoveredThemes, ", "))
				}
				reply(false, fmt.Sprintf("Theme %q: %v%s", themeRaw, err, extra))
				return
			}
			themeDesc = fmt.Sprintf("user theme %q%s", loaded.displayName(), loaded.needleNote())
		}
	}

	var stationDesc string
	if len(stations) == 0 {
		stationDesc = fmt.Sprintf("device Radio list (%d stations)", len(c.deviceStations))
	} else if len(stations) == 1 {
		stationDesc = fmt.Sprintf("1 custom station (%s)", stations[0].Name)
	} else {
		stationDesc = fmt.Sprintf("%d custom stations", len(stations))
	}
	reply(true, fmt.Sprintf("Theme: %s; using %s.", themeDesc, stationDesc))
}

func (c *controller) handleEvent(ctx context.Context, ev addonapi.Event) (stop bool) {
	switch ev.Event {
	case addonapi.EventRadioState:
		var st addonapi.RadioState
		if err := ev.Decode(&st); err != nil {
			log.Printf("radio.state decode: %v", err)
			return false
		}
		c.radioState = st
		if st.Playing {
			c.clearCustomPlayback()
			c.statusMsg = ""
		}
		c.updateScene(ctx)
	case addonapi.EventFaceState:
		var st addonapi.FaceStatus
		if err := ev.Decode(&st); err != nil {
			log.Printf("face.state decode: %v", err)
			return false
		}
		wasShown := c.faceStatus.Shown
		c.faceStatus = st
		if st.Shown && (!wasShown || c.sceneDirty) {
			if !c.hasCustom {
				c.refreshRadioList(ctx)
			}
			c.updateScene(ctx)
		}
	case addonapi.EventLibraryState:
		st, ok := addonapi.LibraryStateOf(ev)
		if !ok || st.Use != themeLibraryUse {
			return false
		}
		if c.themeSetting != "" {
			if _, isBuiltin := lookupBuiltinTheme(c.themeSetting); !isBuiltin {
				c.lastThemeKey = ""
				c.resolveTheme(ctx, c.themeSetting)
				c.updateScene(ctx)
			}
		}
	case addonapi.EventSettings:
		var vals addonapi.Values
		if err := ev.Decode(&vals); err != nil {
			log.Printf("settings decode: %v", err)
			return false
		}
		c.loadSettings(ctx, vals.Values)
		if !c.hasCustom {
			c.refreshRadioList(ctx)
		}
		c.updateScene(ctx)
	case addonapi.EventSettingsTest:
		var test addonapi.SettingsTest
		if err := ev.Decode(&test); err != nil {
			log.Printf("settings.test decode: %v", err)
			return false
		}
		c.handleSettingsTest(ctx, test)
	case addonapi.EventCommand:
		var cmd addonapi.CommandEvent
		if err := ev.Decode(&cmd); err != nil {
			log.Printf("command decode: %v", err)
			return false
		}
		c.handleCommand(ctx, cmd)
	case addonapi.EventShutdown:
		return true
	}
	return false
}

func main() {
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	sock := os.Getenv(addonapi.EnvSocket)
	if sock == "" {
		return fmt.Errorf("%s is not set: start it from the device, or from techo5-addon-fake", addonapi.EnvSocket)
	}

	dialCtx, dialCancel := context.WithTimeout(ctx, 30*time.Second)
	client, err := addonapi.Dial(dialCtx, sock)
	if err != nil {
		dialCancel()
		return err
	}
	defer client.Close()

	// Subscribe to screen and media channels before sending the initial scene so no early event
	// lands on Events.
	screenCh := client.WatchScreen()
	mediaCh := client.WatchMedia()

	ctrl := newController(client)
	defer ctrl.close()
	if err := ctrl.init(dialCtx); err != nil {
		dialCancel()
		return err
	}
	dialCancel()

	log.Printf("TECHO5 Radio ready: theme=%q, %d stations (custom=%t, screen=%dx%d family=%s)",
		ctrl.activeThemeName(), len(ctrl.activeStations()), ctrl.hasCustom, ctrl.spec.Width, ctrl.spec.Height, ctrl.family)

	eventsCh := client.Events()
	for {
		select {
		case ev, ok := <-eventsCh:
			if !ok {
				return nil
			}
			opCtx, cancel := context.WithTimeout(ctx, opTimeout)
			stop := ctrl.handleEvent(opCtx, ev)
			cancel()
			if stop {
				return nil
			}
		case ev, ok := <-screenCh:
			if !ok {
				screenCh = nil
				continue
			}
			opCtx, cancel := context.WithTimeout(ctx, opTimeout)
			ctrl.handleScreen(opCtx, ev)
			cancel()
		case st, ok := <-mediaCh:
			if !ok {
				mediaCh = nil
				continue
			}
			opCtx, cancel := context.WithTimeout(ctx, opTimeout)
			ctrl.handleMedia(opCtx, st)
			cancel()
		case <-client.Done():
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}
