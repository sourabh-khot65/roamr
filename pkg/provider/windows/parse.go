package windows

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// netsh presents data as indented "Label : value" lines. labelValue splits one
// such line on its first colon, returning the trimmed label and value. ok is
// false for lines with no colon (headers, blank lines, rules). Splitting on the
// first colon keeps colons inside a value intact — BSSIDs and SSIDs both need
// this.
func labelValue(line string) (label, value string, ok bool) {
	i := strings.Index(line, ":")
	if i < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:]), true
}

// signalToRSSI converts netsh's 0–100 signal *quality* percentage to dBm, the
// inverse of model.SignalPct (Windows defines 0% as -100 dBm and 100% as -50
// dBm, linearly). "90%" -> -55.
func signalToRSSI(pct string) int {
	q, _ := strconv.Atoi(strings.TrimSuffix(pct, "%"))
	return q/2 - 100
}

// parseNetworks parses `netsh wlan show networks mode=bssid`. The output nests
// one or more BSSIDs under each SSID; roamr models each BSSID as its own
// Network (the engine ranks per SSID, keeping the best radio). Authentication
// is declared once per SSID and inherited by its BSSIDs.
//
//	SSID 1 : HomeWiFi
//	    Authentication          : WPA2-Personal
//	    BSSID 1                 : aa:bb:cc:dd:ee:01
//	         Signal             : 90%
//	         Radio type         : 802.11ac
//	         Band               : 5 GHz
//	         Channel            : 36
func parseNetworks(out string) []model.Network {
	var nets []model.Network
	var ssid, auth string
	var cur *model.Network

	flush := func() {
		if cur != nil {
			finalizeBand(cur)
			nets = append(nets, *cur)
			cur = nil
		}
	}

	for _, line := range strings.Split(out, "\n") {
		label, value, ok := labelValue(line)
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(label, "BSSID"):
			flush()
			cur = &model.Network{SSID: ssid, BSSID: value, Security: normSecurity(auth)}
		case strings.HasPrefix(label, "SSID"):
			flush()
			ssid, auth = value, ""
		case label == "Authentication":
			auth = value
			if cur != nil { // rare: auth after the first BSSID
				cur.Security = normSecurity(value)
			}
		case cur == nil:
			// a sub-field before any BSSID line — nothing to attach it to
		case label == "Signal":
			cur.RSSI = signalToRSSI(value)
		case label == "Radio type":
			cur.PHYMode = value
		case label == "Band":
			cur.Band = bandFromLabel(value)
		case label == "Channel":
			cur.Channel, _ = strconv.Atoi(value)
		}
	}
	flush()
	return nets
}

// parseProfiles parses `netsh wlan show profiles`. Saved SSIDs appear as
// "All User Profile" / "User Profile" lines; the value is the SSID. Duplicates
// (a profile visible to several scopes) are collapsed.
func parseProfiles(out string) []model.SavedNetwork {
	var saved []model.SavedNetwork
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		label, value, ok := labelValue(line)
		if !ok || !strings.Contains(label, "User Profile") || value == "" || seen[value] {
			continue
		}
		seen[value] = true
		saved = append(saved, model.SavedNetwork{SSID: value})
	}
	return saved
}

// parseInterface parses `netsh wlan show interfaces` for the connected Wi-Fi
// interface and returns it as the current Network. An empty SSID (or no SSID
// line at all) means disconnected, reported as nil. Only the first interface's
// values are used; a machine with one Wi-Fi radio is the norm.
func parseInterface(out string) *model.Network {
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		label, value, ok := labelValue(line)
		if !ok {
			continue
		}
		if _, dup := m[label]; !dup { // first interface wins
			m[label] = value
		}
	}
	if m["SSID"] == "" {
		return nil
	}
	n := &model.Network{
		SSID:     m["SSID"],
		BSSID:    m["BSSID"],
		RSSI:     signalToRSSI(m["Signal"]),
		Band:     bandFromLabel(m["Band"]),
		PHYMode:  m["Radio type"],
		Security: normSecurity(m["Authentication"]),
		Current:  true,
	}
	n.Channel, _ = strconv.Atoi(m["Channel"])
	finalizeBand(n)
	return n
}

// parseDefaultRoute reads the gateway from `route print -4`. The default route
// is the row whose destination and mask are both 0.0.0.0; its third column is
// the gateway. Matching on the numeric addresses (not the localised header)
// keeps this locale-independent. Empty if there is no default route.
func parseDefaultRoute(out string) string {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[0] == "0.0.0.0" && f[1] == "0.0.0.0" && f[2] != "On-link" {
			return f[2]
		}
	}
	return ""
}

// parsePing reads Windows `ping -n N` output. Windows summarises only integer
// min/avg/max and no jitter, so we read each reply's "time=Nms" (or "time<Nms")
// instead and compute the average latency and the standard deviation as jitter.
func parsePing(out string) (avg, jitter float64, err error) {
	var samples []float64
	for _, line := range strings.Split(out, "\n") {
		i := strings.Index(line, "time")
		if i < 0 || i+4 >= len(line) {
			continue
		}
		rest := line[i+4:]
		if rest[0] != '=' && rest[0] != '<' { // skip "times in milli-seconds"
			continue
		}
		ms := strings.Index(rest, "ms")
		if ms < 1 {
			continue
		}
		if v, e := strconv.ParseFloat(strings.TrimSpace(rest[1:ms]), 64); e == nil {
			samples = append(samples, v)
		}
	}
	if len(samples) == 0 {
		return 0, 0, fmt.Errorf("no ping replies in output")
	}
	var sum float64
	for _, v := range samples {
		sum += v
	}
	avg = sum / float64(len(samples))
	var sq float64
	for _, v := range samples {
		sq += (v - avg) * (v - avg)
	}
	jitter = math.Sqrt(sq / float64(len(samples)))
	return avg, jitter, nil
}

// normSecurity maps netsh's Authentication value to roamr's Security field,
// treating an empty value as an open network.
func normSecurity(auth string) string {
	if auth == "" {
		return "Open"
	}
	return auth
}

// bandFromLabel maps netsh's "Band" value ("2.4 GHz", "5 GHz", "6 GHz") to a
// Band. Unknown/absent (older netsh omits the line) yields BandUnknown, which
// finalizeBand then infers from the channel.
func bandFromLabel(v string) model.Band {
	switch {
	case strings.HasPrefix(v, "2.4"):
		return model.Band24
	case strings.HasPrefix(v, "5"):
		return model.Band5
	case strings.HasPrefix(v, "6"):
		return model.Band6
	default:
		return model.BandUnknown
	}
}

// finalizeBand infers a missing band from the channel number. Older netsh omits
// the Band line; 6 GHz channel numbers overlap 2.4 GHz, so only the explicit
// Band line can name 6 GHz — but those builds always print it, leaving just the
// 2.4-vs-5 split to infer here.
func finalizeBand(n *model.Network) {
	if n.Band != model.BandUnknown || n.Channel == 0 {
		return
	}
	switch {
	case n.Channel <= 14:
		n.Band = model.Band24
	case n.Channel >= 32 && n.Channel <= 177:
		n.Band = model.Band5
	}
}
