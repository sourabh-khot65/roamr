package render

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/engine"
	"github.com/sourabh-khot65/roamr/pkg/model"
)

func testSample(durable bool, streak int) *engine.Sample {
	best := engine.SmoothedRank{
		Network:  model.Network{SSID: "Office-6E", Band: model.Band6, RSSI: -57, Saved: true},
		Raw:      model.Score{Value: 95, Reasons: []model.Reason{{Signal: "band", Text: "6 GHz — fast, uncongested"}}},
		Smoothed: 94.2,
	}
	cur := engine.SmoothedRank{
		Network:  model.Network{SSID: "Office-2G", Band: model.Band24, RSSI: -47, Saved: true, Current: true},
		Raw:      model.Score{Value: 69},
		Smoothed: 70.1,
	}
	return &engine.Sample{
		Networks: []engine.SmoothedRank{best, cur},
		Best:     &best,
		Current:  &cur,
		Switch:   engine.SwitchAdvice{Durable: durable, Streak: streak, NeedTicks: 3},
	}
}

// A tick event is versioned NDJSON with snake_case fields decoupled from the
// engine's internal struct names. This is the Go<->Swift contract.
func TestTickEventJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteEvent(&buf, TickEvent(7, testSample(true, 3))); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, buf.String())
	}
	if got["schema"] != float64(WatchSchemaVersion) {
		t.Fatalf("schema = %v, want %d", got["schema"], WatchSchemaVersion)
	}
	if got["event"] != "tick" {
		t.Fatalf("event = %v, want tick", got["event"])
	}
	if got["seq"] != float64(7) {
		t.Fatalf("seq = %v, want 7", got["seq"])
	}
	best, ok := got["best"].(map[string]any)
	if !ok {
		t.Fatalf("best missing or wrong type: %v", got["best"])
	}
	if best["ssid"] != "Office-6E" {
		t.Fatalf("best.ssid = %v, want Office-6E", best["ssid"])
	}
	if best["band"] != "6GHz" {
		t.Fatalf("best.band = %v, want 6GHz", best["band"])
	}
	if best["score"] != float64(95) {
		t.Fatalf("best.score = %v, want 95", best["score"])
	}
}

// suggested is true only when the switch verdict is durable AND the best network
// isn't the one we're already on — that's exactly when the app should nudge.
func TestSuggestedFlag(t *testing.T) {
	if !TickEvent(1, testSample(true, 3)).Suggested {
		t.Error("durable win over a different current: want suggested=true")
	}
	if TickEvent(1, testSample(false, 1)).Suggested {
		t.Error("not durable yet: want suggested=false")
	}

	// Durable, but best == current (already on the best): no nudge.
	s := testSample(true, 3)
	s.Best = s.Current
	if TickEvent(1, s).Suggested {
		t.Error("already on best: want suggested=false")
	}
}

// Each network carries its "why" reasons so a consumer can explain the score
// without re-deriving it.
func TestTickEventIncludesReasons(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteEvent(&buf, TickEvent(1, testSample(true, 3))); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	best := got["best"].(map[string]any)
	reasons, ok := best["reasons"].([]any)
	if !ok || len(reasons) == 0 {
		t.Fatalf("best.reasons missing: %v", best["reasons"])
	}
	if reasons[0].(string) != "6 GHz — fast, uncongested" {
		t.Fatalf("reasons[0] = %v, want the band reason", reasons[0])
	}
}

// A scan error keeps the stream alive with a parseable error line.
func TestScanErrorEvent(t *testing.T) {
	ev := ScanErrorEvent(4, errTest{})
	if ev.Event != EventScanError || ev.Seq != 4 {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if ev.Message != "boom" {
		t.Fatalf("message = %q, want boom", ev.Message)
	}
}

type errTest struct{}

func (errTest) Error() string { return "boom" }
