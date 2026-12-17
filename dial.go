package main

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	dialMinMHz        = 88.0
	dialMaxMHz        = 108.0
	dialSpanMHz       = dialMaxMHz - dialMinMHz
	dialGapMarginMHz  = 0.6
	dialMinSepMHz     = 0.4
	dialLeftFraction  = 0.08
	dialRightFraction = 0.92
	dialEps           = 1e-9
)

// parseDialSetting parses a station_N_dial setting value as an FM frequency in [88.0, 108.0].
// Only plain unsigned decimal numbers (e.g. "90.3", "101.1", "88") are accepted.
func parseDialSetting(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	dots := 0
	digitsBefore := 0
	digitsAfter := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isASCIIDigit(c) {
			if dots == 0 {
				digitsBefore++
			} else {
				digitsAfter++
			}
		} else if c == '.' {
			dots++
			if dots > 1 {
				return 0, false
			}
		} else {
			return 0, false
		}
	}
	if digitsBefore == 0 || (dots == 1 && digitsAfter == 0) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v < dialMinMHz || v > dialMaxMHz {
		return 0, false
	}
	return v, true
}

// parseDialFromName extracts the first FM frequency token from a station name: 2-3 digits,
// a dot, and 1 digit (e.g. "90.3", "89.9", "101.1", "88.5") within [88.0, 108.0].
// Plain integers such as "6 Music" or "Jazz 24", out-of-range numbers, multi-dot strings,
// and tokens with more than one decimal digit are ignored.
func parseDialFromName(name string) (float64, bool) {
	for i := 0; i < len(name); i++ {
		if !isASCIIDigit(name[i]) {
			continue
		}
		if i > 0 {
			prev := name[i-1]
			if isASCIIDigit(prev) || isASCIIAlpha(prev) || prev == '.' {
				continue
			}
		}
		j := i
		for j < len(name) && isASCIIDigit(name[j]) {
			j++
		}
		intLen := j - i
		if (intLen != 2 && intLen != 3) || name[i] == '0' {
			continue
		}
		if j >= len(name) || name[j] != '.' {
			continue
		}
		k := j + 1
		for k < len(name) && isASCIIDigit(name[k]) {
			k++
		}
		if k-(j+1) != 1 {
			continue
		}
		if k < len(name) {
			next := name[k]
			if next == '.' {
				continue
			}
			if isASCIIAlpha(next) {
				u := k
				for u < len(name) && isASCIIAlpha(name[u]) {
					u++
				}
				unit := strings.ToLower(name[k:u])
				if (unit != "fm" && unit != "mhz") || (u < len(name) && isASCIIDigit(name[u])) {
					continue
				}
			}
		}
		v, err := strconv.ParseFloat(name[i:k], 64)
		if err != nil {
			continue
		}
		if v >= dialMinMHz && v <= dialMaxMHz {
			return v, true
		}
	}
	return 0, false
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// stationExplicitDial returns the station's explicit FM frequency from its dial setting first,
// falling back to a frequency token in its name.
func stationExplicitDial(st Station) (float64, bool) {
	if freq, ok := parseDialSetting(st.Dial); ok {
		return freq, true
	}
	return parseDialFromName(st.Name)
}

type dialMark struct {
	freq   float64
	placed bool
}

// placeDialStations assigns every station an FM frequency in [88.0, 108.0]:
//  1. Explicit dial setting (if valid in [88.0, 108.0]), else a frequency token in the station name.
//  2. Unplaced stations fill the largest gaps between placed stations in list order (or spread
//     evenly if no station is explicitly placed), staying at least 0.6 MHz away from placed
//     stations whenever space allows.
//  3. Stations within 0.4 MHz of each other are nudged apart symmetrically inside [88.0, 108.0].
func placeDialStations(stations []Station) []float64 {
	n := len(stations)
	if n == 0 {
		return nil
	}

	positions := make([]float64, n)
	explicit := make([]bool, n)
	placedIdx := make([]int, 0, n)
	for i, st := range stations {
		if freq, ok := stationExplicitDial(st); ok {
			positions[i] = freq
			explicit[i] = true
			placedIdx = append(placedIdx, i)
		}
	}

	if len(placedIdx) == 0 {
		for i := 0; i < n; i++ {
			positions[i] = dialMinMHz + dialSpanMHz*float64(i+1)/float64(n+1)
		}
		nudgeDialPositions(positions)
		return positions
	}

	// Nudge colliding explicit positions first so gap-filling sees their separated spots.
	placedFreqs := make([]float64, len(placedIdx))
	for k, idx := range placedIdx {
		placedFreqs[k] = positions[idx]
	}
	nudgeDialPositions(placedFreqs)
	occupied := make([]dialMark, len(placedIdx), n)
	for k, idx := range placedIdx {
		positions[idx] = placedFreqs[k]
		occupied[k] = dialMark{freq: placedFreqs[k], placed: true}
	}
	slices.SortFunc(occupied, func(a, b dialMark) int {
		return cmp.Compare(a.freq, b.freq)
	})

	// Fill unplaced stations in list order into the largest available gaps.
	for i := 0; i < n; i++ {
		if explicit[i] {
			continue
		}
		freq := pickBestGapFreq(occupied)
		positions[i] = freq
		occupied = insertDialMark(occupied, dialMark{freq: freq, placed: false})
	}

	nudgeDialPositions(positions)
	return positions
}

func insertDialMark(occupied []dialMark, m dialMark) []dialMark {
	pos := len(occupied)
	for i, cur := range occupied {
		if m.freq < cur.freq {
			pos = i
			break
		}
	}
	occupied = append(occupied, dialMark{})
	copy(occupied[pos+1:], occupied[pos:])
	occupied[pos] = m
	return occupied
}

// pickBestGapFreq chooses a frequency in the largest open gap of occupied:
//   - First preference: at least 0.6 MHz from every placed mark and 0.4 MHz from auto marks.
//   - Second preference: at least 0.6 MHz from every placed mark.
//   - Fallback (when no spot has 0.6 MHz clearance): midpoint of the largest gap overall.
func pickBestGapFreq(occupied []dialMark) float64 {
	if freq, ok := bestGapWithMargins(occupied, dialGapMarginMHz, dialMinSepMHz); ok {
		return freq
	}
	if freq, ok := bestGapWithMargins(occupied, dialGapMarginMHz, 0); ok {
		return freq
	}
	freq, _ := bestGapWithMargins(occupied, 0, 0)
	return freq
}

func bestGapWithMargins(occupied []dialMark, placedMargin, autoMargin float64) (float64, bool) {
	m := len(occupied)
	bestWidth := -1.0
	bestFreq := dialMinMHz
	found := false

	for g := 0; g <= m; g++ {
		lo := dialMinMHz
		safeLo := dialMinMHz
		if g > 0 {
			lo = occupied[g-1].freq
			if occupied[g-1].placed {
				safeLo = lo + placedMargin
			} else {
				safeLo = lo + autoMargin
			}
		}
		hi := dialMaxMHz
		safeHi := dialMaxMHz
		if g < m {
			hi = occupied[g].freq
			if occupied[g].placed {
				safeHi = hi - placedMargin
			} else {
				safeHi = hi - autoMargin
			}
		}

		// Ensure clearance from the nearest placed station on each side even across auto marks.
		if placedMargin > 0 {
			for k := g - 1; k >= 0; k-- {
				if occupied[k].placed {
					if bound := occupied[k].freq + placedMargin; bound > safeLo {
						safeLo = bound
					}
					break
				}
			}
			for k := g; k < m; k++ {
				if occupied[k].placed {
					if bound := occupied[k].freq - placedMargin; bound < safeHi {
						safeHi = bound
					}
					break
				}
			}
		}

		if safeLo > safeHi+dialEps {
			continue
		}
		width := hi - lo
		if !found || width > bestWidth+dialEps {
			pos := (lo + hi) / 2
			if safeLo >= safeHi {
				pos = (safeLo + safeHi) / 2
			} else if pos < safeLo {
				pos = safeLo
			} else if pos > safeHi {
				pos = safeHi
			}
			bestFreq = clampDialMHz(pos)
			bestWidth = width
			found = true
		}
	}
	return bestFreq, found
}

type dialCluster struct {
	start int
	end   int
	sum   float64
	left  float64
	right float64
}

// nudgeDialPositions separates any stations closer than 0.4 MHz symmetrically around their
// cluster mean while keeping every mark within [88.0, 108.0]. Ties preserve slice order.
func nudgeDialPositions(positions []float64) {
	n := len(positions)
	if n == 0 {
		return
	}
	for i := range positions {
		positions[i] = clampDialMHz(positions[i])
	}
	if n == 1 {
		return
	}

	sep := dialMinSepMHz
	if maxSep := dialSpanMHz / float64(n-1); maxSep < sep {
		sep = maxSep
	}

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if c := cmp.Compare(positions[a], positions[b]); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})

	computeBounds := func(c *dialCluster) {
		m := c.end - c.start + 1
		span := sep * float64(m-1)
		mean := c.sum / float64(m)
		left := mean - span/2
		right := left + span
		if left < dialMinMHz {
			left = dialMinMHz
			right = left + span
		}
		if right > dialMaxMHz {
			right = dialMaxMHz
			left = right - span
		}
		if left < dialMinMHz {
			left = dialMinMHz
		}
		c.left = left
		c.right = right
	}

	clusters := make([]dialCluster, 0, n)
	for k := 0; k < n; k++ {
		c := dialCluster{
			start: k,
			end:   k,
			sum:   positions[order[k]],
		}
		computeBounds(&c)
		clusters = append(clusters, c)

		for len(clusters) >= 2 {
			prev := &clusters[len(clusters)-2]
			curr := &clusters[len(clusters)-1]
			if curr.left < prev.right+sep-dialEps {
				prev.end = curr.end
				prev.sum += curr.sum
				computeBounds(prev)
				clusters = clusters[:len(clusters)-1]
			} else {
				break
			}
		}
	}

	for _, c := range clusters {
		for k := c.start; k <= c.end; k++ {
			positions[order[k]] = clampDialMHz(c.left + float64(k-c.start)*sep)
		}
	}
}

func clampDialMHz(mhz float64) float64 {
	if mhz < dialMinMHz {
		return dialMinMHz
	}
	if mhz > dialMaxMHz {
		return dialMaxMHz
	}
	return mhz
}

// dialNeedleMHz returns the FM frequency in [88.0, 108.0] for the tuning needle: the active
// station's placed frequency when playing or buffering and activeIndex is in range, or 88.0
// (the left end of the scale) when idle.
func dialNeedleMHz(stations []Station, np nowPlayingView) float64 {
	if (!np.playing && !np.buffering) || np.activeIndex < 0 || np.activeIndex >= len(stations) {
		return dialMinMHz
	}
	positions := placeDialStations(stations)
	return clampDialMHz(positions[np.activeIndex])
}

// dialFreqFraction maps an FM frequency in [88.0, 108.0] linearly onto the dial scale's
// normalized horizontal range [0.08, 0.92].
func dialFreqFraction(mhz float64) float64 {
	mhz = clampDialMHz(mhz)
	return dialLeftFraction + (dialRightFraction-dialLeftFraction)*(mhz-dialMinMHz)/dialSpanMHz
}

// dialNeedleFraction returns the normalized horizontal position [0.08, 0.92] of a radio tuning
// needle for the active station's placed FM frequency. When idle (activeIndex < 0 or out of
// range), it parks at the left end of the dial (0.08).
func dialNeedleFraction(stations []Station, activeIndex int) float64 {
	if activeIndex < 0 || activeIndex >= len(stations) {
		return dialLeftFraction
	}
	positions := placeDialStations(stations)
	return dialFreqFraction(positions[activeIndex])
}
