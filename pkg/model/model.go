// Package model holds the cross-platform data types that flow through roamr.
// It has no dependencies on any OS or on other roamr packages, so providers,
// the scorer, the engine and the renderers can all share these shapes freely.
package model

// Band identifies the radio band a network operates on.
type Band string

const (
	Band24      Band = "2.4GHz"
	Band5       Band = "5GHz"
	Band6       Band = "6GHz"
	BandUnknown Band = ""
)

// Network is a single WiFi network as observed by a provider. Fields that a
// given platform cannot supply are left at their zero value; the scorer
// consults Capabilities to know which ones to trust.
type Network struct {
	SSID     string
	BSSID    string
	RSSI     int // signal in dBm (e.g. -55); 0 if unknown
	Band     Band
	Channel  int
	PHYMode  string // e.g. "802.11ax"; "" if unknown
	Security string // e.g. "WPA2", "WPA3", "Open"
	Saved    bool   // the OS has a stored profile for this SSID
	Current  bool   // we are connected to it right now

	// CoChannelAPs is how many *other* visible APs share this channel.
	// Computed by the engine from a full scan as a congestion proxy.
	CoChannelAPs int

	// Live link metrics — only meaningful for the Current network, since we
	// cannot ping a network we are not connected to.
	LatencyMS float64
	JitterMS  float64
}

// SignalPct maps RSSI (dBm) onto a rough 0–100 scale for display.
func (n Network) SignalPct() int {
	switch {
	case n.RSSI == 0:
		return 0
	case n.RSSI >= -50:
		return 100
	case n.RSSI <= -100:
		return 0
	default:
		return 2 * (n.RSSI + 100) // -100..-50 dBm -> 0..100
	}
}

// SavedNetwork is a stored OS profile (we only need the name to match a scan).
type SavedNetwork struct {
	SSID string
}

// Capabilities is a provider's self-report of which data it can supply and
// what it requires. It lets the scorer degrade honestly instead of inventing
// numbers for fields a platform cannot read.
type Capabilities struct {
	Scan            bool
	KnownNetworks   bool
	CurrentLink     bool // can report latency/jitter for the current network
	Connect         bool
	ChannelUtil     bool // can supply CoChannelAPs / congestion
	PHYMode         bool
	NeedsPermission bool   // e.g. macOS Location Services
	Notes           string // human-readable platform caveat
}

// Reason is one human-readable factor behind a score — the "why".
type Reason struct {
	Signal string // which scoring signal produced it, e.g. "band"
	Text   string // explanation shown to the user
}

// Score is the computed quality of a network plus its explanation.
type Score struct {
	Value   int // 0–100, higher is better
	Reasons []Reason
}

// Ranked pairs a network with its score.
type Ranked struct {
	Network Network
	Score   Score
}

// Recommendation is the engine's full answer for a location.
type Recommendation struct {
	Networks []Ranked // known + visible, sorted best-first
	Best     *Ranked  // top of Networks, or nil if none
	Current  *Ranked  // the network we are on now, or nil

	// ShouldSwitch is true only when Best is a *meaningfully* better choice
	// than Current (or we are disconnected). Hysteresis: it stays false when
	// Best merely edges Current within the noise band, so the recommendation
	// does not flap between near-equal networks while you stand still.
	ShouldSwitch bool
}
