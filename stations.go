package main

import (
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

const customSlotCount = 5

// Station is one radio tile shown on the home face, either from the device's built-in Radio list
// (Custom == false) or from the add-on's own custom station settings (Custom == true).
type Station struct {
	Name   string
	Source string
	URL    string
	Dial   string
	Custom bool
}

// validateStreamURL checks that raw is a valid http or https stream URL suitable for media.play:
// within MaxURL bytes, free of control or whitespace characters, with a non-empty host that is not
// loopback, link-local, multicast, or unspecified.
func validateStreamURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("stream URL is empty")
	}
	if len(s) > addonapi.MaxURL {
		return "", fmt.Errorf("stream URL is longer than %d characters", addonapi.MaxURL)
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r <= 0x20 || r == 0x7f }) || addonapi.HasHidden(s) {
		return "", fmt.Errorf("stream URL contains spaces or control characters")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("stream URL is not a valid address")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("stream URL must use http:// or https://")
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("stream URL needs a host")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", fmt.Errorf("stream URL has an invalid port")
		}
	}
	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") {
		return "", fmt.Errorf("stream URL cannot point to localhost")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return "", fmt.Errorf("stream URL cannot point to %s", ip)
		}
	}
	if !strings.HasPrefix(s, scheme+":") {
		s = scheme + s[len(scheme):]
	}
	return s, nil
}

// parseCustomStations reads the add-on's custom station slots (station_1_name / station_1_url /
// station_1_dial through station_5_name / station_5_url / station_5_dial) from settings values.
// Invalid URL entries are refused and reported in errs; invalid dial settings are reported in errs
// while still keeping the station (which falls back to its name or an open dial spot). Valid
// entries are returned in slot order.
func parseCustomStations(values map[string]any) (stations []Station, errs []error) {
	if len(values) == 0 {
		return nil, nil
	}
	for i := 1; i <= customSlotCount; i++ {
		nameKey := fmt.Sprintf("station_%d_name", i)
		urlKey := fmt.Sprintf("station_%d_url", i)
		dialKey := fmt.Sprintf("station_%d_dial", i)
		rawName := strings.TrimSpace(stringSetting(values, nameKey))
		rawURL := strings.TrimSpace(stringSetting(values, urlKey))
		rawDial := strings.TrimSpace(stringSetting(values, dialKey))
		if rawName == "" && rawURL == "" && rawDial == "" {
			continue
		}
		if rawURL == "" {
			if rawName != "" {
				errs = append(errs, fmt.Errorf("station %d (%s) has no stream URL", i, sanitizeText(rawName, addonapi.MaxBlockLabel, false)))
			} else {
				errs = append(errs, fmt.Errorf("station %d has no stream URL", i))
			}
			continue
		}
		validURL, err := validateStreamURL(rawURL)
		if err != nil {
			errs = append(errs, fmt.Errorf("station %d: %w", i, err))
			continue
		}
		if rawDial != "" {
			if _, ok := parseDialSetting(rawDial); !ok {
				errs = append(errs, fmt.Errorf("station %d dial position %q must be an FM frequency from 88.0 to 108.0", i, sanitizeText(rawDial, 24, false)))
			}
		}
		name := sanitizeText(rawName, addonapi.MaxBlockLabel, false)
		if name == "" {
			if u, err := url.Parse(validURL); err == nil {
				name = sanitizeText(u.Hostname(), addonapi.MaxBlockLabel, false)
			}
			if name == "" {
				name = fmt.Sprintf("Station %d", i)
			}
		}
		stations = append(stations, Station{
			Name:   name,
			URL:    validURL,
			Dial:   rawDial,
			Custom: true,
		})
	}
	return stations, errs
}

func stringSetting(values map[string]any, key string) string {
	v, ok := values[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func stationsFromRadioList(list []addonapi.RadioStation) []Station {
	if len(list) == 0 {
		return nil
	}
	out := make([]Station, 0, len(list))
	for _, st := range list {
		if strings.TrimSpace(st.Name) == "" {
			continue
		}
		out = append(out, Station{
			Name:   st.Name,
			Source: st.Source,
		})
	}
	return out
}

// findStation matches query against stations: first by case-insensitive exact match, then by a
// unique case-insensitive prefix match, then by a unique case-insensitive substring match.
func findStation(stations []Station, query string) (int, Station, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return -1, Station{}, false
	}
	for i, st := range stations {
		if strings.ToLower(strings.TrimSpace(st.Name)) == q {
			return i, st, true
		}
	}
	prefixIdx := -1
	prefixCount := 0
	for i, st := range stations {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(st.Name)), q) {
			prefixIdx = i
			prefixCount++
		}
	}
	if prefixCount == 1 {
		return prefixIdx, stations[prefixIdx], true
	}
	subIdx := -1
	subCount := 0
	for i, st := range stations {
		if strings.Contains(strings.ToLower(st.Name), q) {
			subIdx = i
			subCount++
		}
	}
	if subCount == 1 {
		return subIdx, stations[subIdx], true
	}
	return -1, Station{}, false
}
