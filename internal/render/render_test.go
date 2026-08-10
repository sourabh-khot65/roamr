package render

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// `roamr current --json` must emit parseable JSON, not the human line. This is
// the regression fix for current ignoring --json.
func TestCurrentJSONIsParseable(t *testing.T) {
	cur := &model.Network{SSID: "Office-6E", Band: model.Band6, LatencyMS: 12.5, JitterMS: 1.2}
	var buf bytes.Buffer
	if err := CurrentJSON(&buf, cur); err != nil {
		t.Fatal(err)
	}
	var got model.Network
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if got.SSID != "Office-6E" {
		t.Fatalf("SSID = %q, want Office-6E", got.SSID)
	}
	if got.LatencyMS != 12.5 {
		t.Fatalf("LatencyMS = %v, want 12.5", got.LatencyMS)
	}
}

// Quiet mode prints only the recommended SSID on a single line (with a trailing
// newline) and no headline/explanation, so `roamr -q` is script-safe. The SSID
// it emits agrees with the network Table would headline: current when staying
// put (hysteresis), best when switching or disconnected, nothing when empty.
func TestQuietPrintsOnlyRecommendedSSID(t *testing.T) {
	best := model.Ranked{Network: model.Network{SSID: "Office-6E"}, Score: model.Score{Value: 90}}
	current := model.Ranked{Network: model.Network{SSID: "Office-2G", Current: true}, Score: model.Score{Value: 70}}

	cases := []struct {
		name string
		rec  *model.Recommendation
		want string
	}{
		{"switch prints best", &model.Recommendation{Networks: []model.Ranked{best, current}, Best: &best, Current: &current, ShouldSwitch: true}, "Office-6E\n"},
		{"stay prints current", &model.Recommendation{Networks: []model.Ranked{best, current}, Best: &best, Current: &current, ShouldSwitch: false}, "Office-2G\n"},
		{"disconnected prints best", &model.Recommendation{Networks: []model.Ranked{best}, Best: &best, ShouldSwitch: true}, "Office-6E\n"},
		{"no networks prints nothing", &model.Recommendation{}, ""},
		{"nil recommendation prints nothing", nil, ""},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		Quiet(&buf, c.rec)
		if got := buf.String(); got != c.want {
			t.Errorf("%s: Quiet output = %q, want %q", c.name, got, c.want)
		}
	}
}

// Not connected: --json should still be valid JSON (null), not a human string.
func TestCurrentJSONNilIsNull(t *testing.T) {
	var buf bytes.Buffer
	if err := CurrentJSON(&buf, nil); err != nil {
		t.Fatal(err)
	}
	var got *model.Network
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if got != nil {
		t.Fatalf("expected null, got %+v", got)
	}
}
