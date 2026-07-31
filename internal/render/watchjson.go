package render

import (
	"encoding/json"
	"io"

	"github.com/sourabh-khot65/roamr/pkg/engine"
)

// WatchSchemaVersion is the version of the `roamr watch --json` event contract.
// It is the interface the menubar app (and any other consumer) depends on: bump
// it on any breaking change to field names or semantics so consumers can guard
// on the value they were built against.
const WatchSchemaVersion = 1

// Event names for the watch stream. Consumers switch on WatchEvent.Event.
const (
	EventTick      = "tick"       // one sample: the smoothed, ranked view
	EventScanError = "scan_error" // a sample failed; the stream continues
)

// wireNetwork is one network as it crosses the wire — deliberately snake_case
// and decoupled from model.Network's internal field names, so refactoring the
// engine does not silently change the contract.
type wireNetwork struct {
	SSID      string   `json:"ssid"`
	Band      string   `json:"band"`
	SignalPct int      `json:"signal_pct"`
	Score     int      `json:"score"`
	Smoothed  float64  `json:"smoothed"`
	Current   bool     `json:"current"`
	Reasons   []string `json:"reasons,omitempty"` // the "why" behind the score
}

// wireSwitch is the temporal switch verdict for a tick.
type wireSwitch struct {
	Durable   bool `json:"durable"`
	Streak    int  `json:"streak"`
	NeedTicks int  `json:"need_ticks"`
}

// WatchEvent is one line of the watch stream. Fields not relevant to a given
// event type are omitted, so consumers switch on Event first.
type WatchEvent struct {
	Schema int    `json:"schema"`
	Event  string `json:"event"`
	Seq    int    `json:"seq"`

	// tick fields
	Current   *wireNetwork  `json:"current,omitempty"`
	Best      *wireNetwork  `json:"best,omitempty"`
	Networks  []wireNetwork `json:"networks,omitempty"`
	Switch    *wireSwitch   `json:"switch,omitempty"`
	Suggested bool          `json:"suggested"`

	// scan_error fields
	Message string `json:"message,omitempty"`
}

func toWire(r *engine.SmoothedRank) *wireNetwork {
	if r == nil {
		return nil
	}
	reasons := make([]string, len(r.Raw.Reasons))
	for i, rs := range r.Raw.Reasons {
		reasons[i] = rs.Text
	}
	return &wireNetwork{
		SSID:      r.Network.SSID,
		Band:      string(r.Network.Band),
		SignalPct: r.Network.SignalPct(),
		Score:     r.Raw.Value,
		Smoothed:  r.Smoothed,
		Current:   r.Network.Current,
		Reasons:   reasons,
	}
}

// TickEvent maps one engine.Sample to a wire tick event. seq is the 1-based
// sample number since the stream started.
func TickEvent(seq int, s *engine.Sample) WatchEvent {
	nets := make([]wireNetwork, len(s.Networks))
	for i := range s.Networks {
		nets[i] = *toWire(&s.Networks[i])
	}
	ev := WatchEvent{
		Schema:   WatchSchemaVersion,
		Event:    EventTick,
		Seq:      seq,
		Current:  toWire(s.Current),
		Best:     toWire(s.Best),
		Networks: nets,
		Switch:   &wireSwitch{Durable: s.Switch.Durable, Streak: s.Switch.Streak, NeedTicks: s.Switch.NeedTicks},
	}
	// suggested is the single flag the app watches to nudge: a durable verdict
	// for a network that isn't the one we're already on.
	if s.Switch.Durable && s.Best != nil && (s.Current == nil || s.Best.Network.SSID != s.Current.Network.SSID) {
		ev.Suggested = true
	}
	return ev
}

// ScanErrorEvent reports a failed sample. The stream continues; the app should
// surface a transient error state, not exit.
func ScanErrorEvent(seq int, err error) WatchEvent {
	return WatchEvent{Schema: WatchSchemaVersion, Event: EventScanError, Seq: seq, Message: err.Error()}
}

// WriteEvent emits ev as one newline-delimited JSON line (NDJSON), the stream's
// line format. json.Encoder appends the newline.
func WriteEvent(w io.Writer, ev WatchEvent) error {
	return json.NewEncoder(w).Encode(ev)
}
