// Package windows implements the NetworkProvider for Windows via the native
// WLAN API (wlanapi.dll), reached through the standard-library syscall package
// (no cgo). See docs/adr/0004-windows-native-wifi-api.md for why this is used
// instead of shelling out to netsh.
//
// This file holds the platform-neutral decoding logic — turning the raw
// integers the WLAN API reports (signal quality, PHY-type enum, channel centre
// frequency, auth algorithm) into roamr's model types. It carries no build tag
// and no syscall, so it compiles and is unit-tested on every platform; only the
// syscall marshalling in windows.go is Windows-only.
package windows

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// DOT11_PHY_TYPE enum values (from the Native Wifi headers). The WLAN API
// reports a PHY as one of these; phyTypeToString maps it to the "802.11xx"
// label the scorer understands (see pkg/score).
const (
	dot11PhyTypeUnknown = 0
	dot11PhyTypeFHSS    = 1
	dot11PhyTypeDSSS    = 2
	dot11PhyTypeIR      = 3
	dot11PhyTypeOFDM    = 4  // 802.11a
	dot11PhyTypeHRDSSS  = 5  // 802.11b
	dot11PhyTypeERP     = 6  // 802.11g
	dot11PhyTypeHT      = 7  // 802.11n  (WiFi 4)
	dot11PhyTypeVHT     = 8  // 802.11ac (WiFi 5)
	dot11PhyTypeDMG     = 9  // 802.11ad
	dot11PhyTypeHE      = 10 // 802.11ax (WiFi 6/6E)
	dot11PhyTypeEHT     = 11 // 802.11be (WiFi 7)
)

// phyTypeToString maps a DOT11_PHY_TYPE to roamr's PHYMode label. The strings
// match what pkg/score.phyScore recognises ("802.11ax", "802.11ac", "802.11n");
// older PHYs fall through to score's default (slow) bucket. Unknown/unmappable
// values yield "" so the scorer skips PHY entirely for that network.
func phyTypeToString(t uint32) string {
	switch t {
	case dot11PhyTypeEHT:
		return "802.11be"
	case dot11PhyTypeHE:
		return "802.11ax"
	case dot11PhyTypeVHT:
		return "802.11ac"
	case dot11PhyTypeHT:
		return "802.11n"
	case dot11PhyTypeERP:
		return "802.11g"
	case dot11PhyTypeOFDM:
		return "802.11a"
	case dot11PhyTypeHRDSSS:
		return "802.11b"
	case dot11PhyTypeDMG:
		return "802.11ad"
	default:
		return ""
	}
}

// signalQualityToRSSI converts a WLAN_SIGNAL_QUALITY (0–100) to dBm, per
// Microsoft's definition: 0 → -100 dBm, 100 → -50 dBm, linear. Used for the
// current connection, which reports quality rather than raw RSSI. (Scanned BSS
// entries carry a real dBm value and skip this.)
func signalQualityToRSSI(quality uint32) int {
	if quality > 100 {
		quality = 100
	}
	return int(quality)/2 - 100
}

// freqToBandChannel maps a channel centre frequency in kHz (WLAN_BSS_ENTRY's
// ulChCenterFrequency) to a Band and the WiFi channel number. Unknown ranges
// yield BandUnknown and channel 0.
func freqToBandChannel(khz uint32) (model.Band, int) {
	mhz := int(khz / 1000)
	switch {
	case mhz >= 2412 && mhz <= 2500: // real 2.4GHz centres start at 2412 (ch1)
		if mhz == 2484 {
			return model.Band24, 14
		}
		return model.Band24, (mhz - 2407) / 5
	case mhz >= 5150 && mhz < 5925:
		return model.Band5, (mhz - 5000) / 5
	case mhz >= 5925 && mhz <= 7125:
		if mhz == 5935 {
			return model.Band6, 2
		}
		return model.Band6, (mhz - 5950) / 5
	default:
		return model.BandUnknown, 0
	}
}

// DOT11_AUTH_ALGORITHM values we care to label. The WLAN API reports the
// current connection's auth algorithm as one of these; anything else is shown
// generically as "secured".
const (
	dot11AuthAlgo80211Open      = 1
	dot11AuthAlgo80211SharedKey = 2
	dot11AuthAlgoWPA            = 3
	dot11AuthAlgoWPAPSK         = 4
	dot11AuthAlgoRSNA           = 6 // WPA2 Enterprise
	dot11AuthAlgoRSNAPSK        = 7 // WPA2 Personal
	dot11AuthAlgoWPA3           = 8
	dot11AuthAlgoWPA3SAE        = 9
)

// authAlgToSecurity maps a DOT11_AUTH_ALGORITHM to a short human label for the
// Security field (display-only; the scorer ignores it).
func authAlgToSecurity(a uint32) string {
	switch a {
	case dot11AuthAlgo80211Open, dot11AuthAlgo80211SharedKey:
		return "Open"
	case dot11AuthAlgoWPA, dot11AuthAlgoWPAPSK:
		return "WPA"
	case dot11AuthAlgoRSNA, dot11AuthAlgoRSNAPSK:
		return "WPA2"
	case dot11AuthAlgoWPA3, dot11AuthAlgoWPA3SAE:
		return "WPA3"
	default:
		return "secured"
	}
}

// bssPrivacy reports whether a BSS advertises encryption, from bit 4 (0x10) of
// the 802.11 Capability Information field (WLAN_BSS_ENTRY.usCapabilityInformation).
// We cannot name the exact suite from the BSS entry without parsing IEs, so this
// yields only the coarse "Open"/"secured" distinction for scanned networks.
func bssSecurity(capabilityInfo uint16) string {
	if capabilityInfo&0x0010 != 0 {
		return "secured"
	}
	return "Open"
}

// macString formats a 6-byte BSSID as lower-case colon-separated hex.
func macString(mac [6]byte) string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x",
		mac[0], mac[1], mac[2], mac[3], mac[4], mac[5])
}

// parseDefaultRoute reads the gateway from `route print -4`. The default route
// is the row whose destination and mask are both 0.0.0.0; its third column is
// the gateway. Matching the numeric addresses (not the localised header) keeps
// this locale-independent. Empty if there is no default route.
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
// and compute the average latency and the standard deviation as jitter. The
// "time" token is localised on non-English Windows; on those systems parsing
// yields no samples and the caller simply omits the latency signal.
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
	return avg, math.Sqrt(sq / float64(len(samples))), nil
}

// caps is the Windows provider's capability self-report. Declared here (neutral)
// so it is testable off-Windows and shared by the real and stub providers.
func caps() model.Capabilities {
	return model.Capabilities{
		Scan:          true,
		KnownNetworks: true,
		CurrentLink:   true,
		ChannelUtil:   true,
		PHYMode:       true,
		Notes:         "native WLAN API (wlanapi.dll); forces a fresh scan via WlanScan.",
	}
}
