package linux

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// parsePing reads the round-trip summary from Linux `ping` output:
//
//	rtt min/avg/max/mdev = 8.1/12.4/20.0/3.0 ms
//
// returning avg (latency) and mdev (jitter) in milliseconds.
func parsePing(out string) (avg, jitter float64, err error) {
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "min/avg/max") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			break
		}
		fields := strings.Fields(strings.TrimSpace(line[eq+1:])) // "8.1/12.4/20.0/3.0 ms"
		if len(fields) == 0 {
			break
		}
		parts := strings.Split(fields[0], "/")
		if len(parts) < 4 {
			break
		}
		avg, err = strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return 0, 0, err
		}
		jitter, err = strconv.ParseFloat(parts[3], 64)
		return avg, jitter, err
	}
	return 0, 0, fmt.Errorf("no round-trip summary in ping output")
}

// splitTerse splits one line of `nmcli -t` output into fields. nmcli separates
// fields with unescaped colons and backslash-escapes any colon (or backslash)
// inside a value — BSSIDs are the usual case. The returned fields are unescaped.
func splitTerse(line string) []string {
	var fields []string
	var b strings.Builder
	esc := false
	for _, r := range line {
		switch {
		case esc:
			b.WriteRune(r)
			esc = false
		case r == '\\':
			esc = true
		case r == ':':
			fields = append(fields, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	fields = append(fields, b.String())
	return fields
}

// parseWifiList parses `nmcli -t -f ACTIVE,SSID,BSSID,SIGNAL,FREQ,CHAN,SECURITY
// dev wifi list` into Networks. SIGNAL is a 0–100 quality percentage, which we
// map to dBm as the inverse of model.SignalPct; the band comes from FREQ (MHz).
func parseWifiList(out string) []model.Network {
	var nets []model.Network
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := splitTerse(line)
		if len(f) < 7 {
			continue // not the expected 7-field shape
		}
		signal, _ := strconv.Atoi(f[3])
		freq, _ := strconv.Atoi(f[4])
		channel, _ := strconv.Atoi(f[5])
		sec := f[6]
		if sec == "" {
			sec = "Open"
		}
		nets = append(nets, model.Network{
			SSID:     f[1],
			BSSID:    f[2],
			RSSI:     signal/2 - 100, // inverse of SignalPct: 100% -> -50, 0% -> -100
			Band:     bandForFreq(freq),
			Channel:  channel,
			Security: sec,
			Current:  f[0] == "yes",
		})
	}
	return nets
}

// parseDefaultRoute extracts the gateway IP from `ip route show default`, i.e.
// the token after "via". Empty if there is no default route.
func parseDefaultRoute(out string) string {
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == "via" && i+1 < len(fields) {
				return fields[i+1]
			}
		}
	}
	return ""
}

// parseConnections parses `nmcli -t -f NAME,TYPE con show`, keeping only Wi-Fi
// profiles. For a Wi-Fi connection the profile NAME is the SSID.
func parseConnections(out string) []model.SavedNetwork {
	var saved []model.SavedNetwork
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := splitTerse(line)
		if len(f) < 2 || f[1] != "802-11-wireless" || f[0] == "" {
			continue
		}
		saved = append(saved, model.SavedNetwork{SSID: f[0]})
	}
	return saved
}

// bandForFreq maps a centre frequency in MHz to a Band.
func bandForFreq(mhz int) model.Band {
	switch {
	case mhz >= 5925:
		return model.Band6
	case mhz >= 4900:
		return model.Band5
	case mhz >= 2400:
		return model.Band24
	default:
		return model.BandUnknown
	}
}
