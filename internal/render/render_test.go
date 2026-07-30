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
