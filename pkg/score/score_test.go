package score

import (
	"testing"

	"github.com/nonstopio/roamr/pkg/model"
)

var fullCaps = model.Capabilities{ChannelUtil: true, PHYMode: true, CurrentLink: true}

// The core promise: a strong-signal 2.4GHz WiFi-4 network must score LOWER than
// a slightly weaker 5GHz WiFi-6 network. This is the "strong bars but slow" trap.
func TestStrongButSlowLosesToWeakerButFaster(t *testing.T) {
	slow := model.Network{SSID: "Office-2G", RSSI: -48, Band: model.Band24, PHYMode: "802.11n", CoChannelAPs: 5}
	fast := model.Network{SSID: "Office-5G", RSSI: -58, Band: model.Band5, PHYMode: "802.11ax", CoChannelAPs: 0}

	s1 := Score(slow, fullCaps)
	s2 := Score(fast, fullCaps)
	if s2.Value <= s1.Value {
		t.Fatalf("expected fast(%d) > slow(%d)", s2.Value, s1.Value)
	}
}

func TestScoreInRange(t *testing.T) {
	for _, n := range []model.Network{
		{RSSI: -40, Band: model.Band6, PHYMode: "802.11ax"},
		{RSSI: -95, Band: model.Band24, PHYMode: "802.11n", CoChannelAPs: 9},
		{}, // empty network
	} {
		if v := Score(n, fullCaps).Value; v < 0 || v > 100 {
			t.Fatalf("score out of range: %d", v)
		}
	}
}

// A provider that cannot supply a signal must not crash or skew the score.
func TestDegradesWhenCapabilityMissing(t *testing.T) {
	n := model.Network{RSSI: -55, Band: model.Band5, PHYMode: "802.11ax", CoChannelAPs: 3}
	if Score(n, model.Capabilities{}).Value <= 0 {
		t.Fatal("expected a usable score even with no optional capabilities")
	}
}
