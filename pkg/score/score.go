// Package score turns a Network's observable properties into a 0–100 quality
// estimate plus human-readable reasons (the "why"). It is a pure function of
// its inputs — no I/O — so it is trivial to test and tune. Signals the current
// platform cannot supply (per Capabilities) are skipped and their weight is
// redistributed, so the score stays honest instead of inventing data.
package score

import (
	"fmt"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// weights for each signal; they need not sum to 1 — the score normalises by
// the total weight of the signals that were actually available.
var weights = struct {
	signal, band, congestion, phy, latency float64
}{signal: 0.30, band: 0.20, congestion: 0.20, phy: 0.15, latency: 0.15}

// Score computes the quality of n given what the provider can supply.
func Score(n model.Network, caps model.Capabilities) model.Score {
	var weighted, total float64
	var reasons []model.Reason

	add := func(w, v float64) { weighted += w * v; total += w }

	// 1. Signal strength (always available).
	sig := clamp01(float64(n.SignalPct()) / 100.0)
	add(weights.signal, sig)
	switch {
	case n.RSSI == 0:
		reasons = append(reasons, model.Reason{Signal: "signal", Text: "signal strength unknown"})
	case n.RSSI <= -75:
		reasons = append(reasons, model.Reason{Signal: "signal", Text: fmt.Sprintf("weak signal (%d dBm)", n.RSSI)})
	case n.RSSI >= -55:
		reasons = append(reasons, model.Reason{Signal: "signal", Text: fmt.Sprintf("strong signal (%d dBm)", n.RSSI)})
	}

	// 2. Band: 6GHz > 5GHz > 2.4GHz.
	switch n.Band {
	case model.Band6:
		add(weights.band, 1.0)
		reasons = append(reasons, model.Reason{Signal: "band", Text: "6 GHz — fast, uncongested"})
	case model.Band5:
		add(weights.band, 0.85)
	case model.Band24:
		add(weights.band, 0.35)
		reasons = append(reasons, model.Reason{Signal: "band", Text: "2.4 GHz — slower, more interference"})
	}

	// 3. Channel congestion (only if the platform can measure it AND we know
	// the channel — an unknown channel (0) yields a meaningless co-channel count).
	if caps.ChannelUtil && n.Channel > 0 {
		switch {
		case n.CoChannelAPs >= 4:
			add(weights.congestion, 0.2)
			reasons = append(reasons, model.Reason{Signal: "congestion", Text: fmt.Sprintf("%d other APs share this channel", n.CoChannelAPs)})
		case n.CoChannelAPs >= 1:
			add(weights.congestion, 0.6)
		default:
			add(weights.congestion, 1.0)
			reasons = append(reasons, model.Reason{Signal: "congestion", Text: "channel is clear"})
		}
	}

	// 4. PHY / WiFi standard.
	if caps.PHYMode && n.PHYMode != "" {
		v, label := phyScore(n.PHYMode)
		add(weights.phy, v)
		if v <= 0.5 {
			reasons = append(reasons, model.Reason{Signal: "phy", Text: label + " — older, slower standard"})
		}
	}

	// 5. Live latency/jitter — only the current network can be pinged.
	if caps.CurrentLink && n.Current && n.LatencyMS > 0 {
		v := latencyScore(n.LatencyMS)
		add(weights.latency, v)
		if n.LatencyMS <= 30 && n.JitterMS <= 5 {
			reasons = append(reasons, model.Reason{Signal: "latency", Text: fmt.Sprintf("%.0f ms to gateway, stable", n.LatencyMS)})
		} else if n.LatencyMS > 80 {
			reasons = append(reasons, model.Reason{Signal: "latency", Text: fmt.Sprintf("high latency (%.0f ms)", n.LatencyMS)})
		}
	}

	value := 0
	if total > 0 {
		value = int(100 * weighted / total)
	}
	return model.Score{Value: value, Reasons: reasons}
}

func phyScore(phy string) (float64, string) {
	switch phy {
	case "802.11ax", "802.11be": // WiFi 6 / 7
		return 1.0, "WiFi 6"
	case "802.11ac": // WiFi 5
		return 0.8, "WiFi 5"
	case "802.11n": // WiFi 4
		return 0.45, "WiFi 4"
	default:
		return 0.3, phy
	}
}

func latencyScore(ms float64) float64 {
	switch {
	case ms <= 20:
		return 1.0
	case ms >= 150:
		return 0.0
	default:
		return clamp01(1 - (ms-20)/130)
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
