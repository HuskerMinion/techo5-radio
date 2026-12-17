package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

const (
	blockNowPlaying = "now_playing"
	blockNPStation  = "np_station"
	blockNPTrack    = "np_track"
	btnRefresh      = "refresh"
	tilePrefix      = "st_"

	// maxDisplayStations caps the number of station tiles so a large nearby list stays well below
	// MaxBlocks (500) and comfortable to scroll.
	maxDisplayStations = 60
)

type nowPlayingView struct {
	playing     bool
	buffering   bool
	station     string
	subtitle    string
	activeIndex int
}

func tileID(index int) string {
	return fmt.Sprintf("%s%d", tilePrefix, index)
}

func parseTileID(id string) (int, bool) {
	if !strings.HasPrefix(id, tilePrefix) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, tilePrefix))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// sanitizeText removes hidden and control characters that ValidScene refuses, caps combining marks
// per base character to addonapi.MaxMarks, and truncates to maxRunes (ending with an ellipsis).
func sanitizeText(s string, maxRunes int, allowNewlines bool) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	if !allowNewlines {
		s = strings.ReplaceAll(s, "\r\n", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\t", " ")
	} else {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
		s = strings.ReplaceAll(s, "\t", " ")
	}
	// Strip hidden characters while preserving newlines when allowed.
	if allowNewlines {
		lines := strings.Split(s, "\n")
		for i, line := range lines {
			lines[i] = addonapi.StripHidden(line)
		}
		s = strings.Join(lines, "\n")
	} else {
		s = addonapi.StripHidden(s)
	}
	// Cap combining marks per character to addonapi.MaxMarks.
	var b strings.Builder
	b.Grow(len(s))
	marks := 0
	for _, r := range s {
		if unicode.Is(unicode.M, r) {
			if marks >= addonapi.MaxMarks {
				continue
			}
			marks++
		} else {
			marks = 0
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if maxRunes <= 0 {
		return out
	}
	rs := []rune(out)
	if len(rs) <= maxRunes {
		return out
	}
	if maxRunes == 1 {
		return "…"
	}
	cut := strings.TrimSpace(string(rs[:maxRunes-1]))
	if !allowNewlines {
		cut = addonapi.StripHidden(cut)
	}
	return cut + "…"
}

func formatTrackLine(artist, title string) string {
	artist = sanitizeText(artist, 120, false)
	title = sanitizeText(title, 120, false)
	switch {
	case artist != "" && title != "":
		return artist + " — " + title
	case title != "":
		return title
	case artist != "":
		return artist
	default:
		return ""
	}
}

func tileButton(index int, st Station, active bool) addonapi.Block {
	label := sanitizeText(st.Name, addonapi.MaxBlockLabel, false)
	if label == "" {
		label = fmt.Sprintf("Station %d", index+1)
	}
	icon := "mdi:radio"
	if active {
		icon = "mdi:stop"
	}
	btn := addonapi.Button(tileID(index), label, icon)
	btn.Weight = 1
	return btn
}

// buildPage constructs the home face / add-on page scene: a Now Playing card at the top followed
// by large tappable station tiles (two per row on rectangular Shows, one per row on the round Spot).
func buildPage(family string, stations []Station, np nowPlayingView) addonapi.Block {
	accent := "rules"
	if np.playing || np.buffering {
		accent = "accent"
	}

	stationHeading := sanitizeText(np.station, addonapi.MaxText, false)
	if stationHeading == "" {
		stationHeading = "Radio"
	}
	titleBlock := addonapi.Title(stationHeading)
	titleBlock.ID = blockNPStation
	titleBlock.Bold = true
	titleBlock.Align = "center"
	titleBlock.MaxLines = 1

	subText := sanitizeText(np.subtitle, addonapi.MaxText, false)
	if subText == "" {
		subText = "Tap a station to play"
	}
	trackBlock := addonapi.Text(subText)
	trackBlock.ID = blockNPTrack
	trackBlock.Size = addonapi.SizeBody
	trackBlock.Align = "center"
	trackBlock.MaxLines = 2

	npCard := addonapi.Card(accent, titleBlock, trackBlock)
	npCard.ID = blockNowPlaying
	npCard.Spacing = "small"

	children := []addonapi.Block{npCard}

	visible := stations
	if len(visible) > maxDisplayStations {
		visible = visible[:maxDisplayStations]
	}

	if len(visible) == 0 {
		empty := addonapi.Text("No stations listed yet. Save stations on the Radio page or add stream URLs in settings.")
		empty.Align = "center"
		empty.MaxLines = 3
		left := addonapi.Spacer()
		left.Weight = 1
		right := addonapi.Spacer()
		right.Weight = 1
		refreshRow := addonapi.Row(
			left,
			addonapi.Button(btnRefresh, "Refresh", "mdi:refresh"),
			right,
		)
		children = append(children, empty, refreshRow)
	} else {
		cols := 2
		if family == "spot" || len(visible) == 1 {
			cols = 1
		}
		rows := make([]addonapi.Block, 0, (len(visible)+cols-1)/cols)
		for i := 0; i < len(visible); i += cols {
			if cols == 1 {
				row := addonapi.Row(tileButton(i, visible[i], i == np.activeIndex))
				row.Spacing = "small"
				rows = append(rows, row)
				continue
			}
			first := tileButton(i, visible[i], i == np.activeIndex)
			var second addonapi.Block
			if i+1 < len(visible) {
				second = tileButton(i+1, visible[i+1], i+1 == np.activeIndex)
			} else {
				second = addonapi.Spacer()
				second.Weight = 1
			}
			row := addonapi.Row(first, second)
			row.Spacing = "small"
			rows = append(rows, row)
		}
		stationList := addonapi.List(addonapi.Section{Items: rows})
		stationList.Spacing = "small"
		stationList.Weight = 1
		children = append(children, stationList)
	}

	root := addonapi.Column(children...)
	root.Spacing = "small"
	return root
}
