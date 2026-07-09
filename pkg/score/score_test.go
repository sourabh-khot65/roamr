package score

import (
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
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

// Congestion must only count when the channel is known. Two networks differing
// only in CoChannelAPs but with an unknown channel (0) must score identically.
func TestCongestionIgnoredWhenChannelUnknown(t *testing.T) {
	a := model.Network{RSSI: -55, Band: model.Band5, Channel: 0, CoChannelAPs: 9}
	b := model.Network{RSSI: -55, Band: model.Band5, Channel: 0, CoChannelAPs: 0}
	if Score(a, fullCaps).Value != Score(b, fullCaps).Value {
		t.Fatal("congestion should be ignored when channel is unknown")
	}
	// With a known channel, congestion must matter.
	c := model.Network{RSSI: -55, Band: model.Band5, Channel: 36, CoChannelAPs: 9}
	d := model.Network{RSSI: -55, Band: model.Band5, Channel: 36, CoChannelAPs: 0}
	if Score(c, fullCaps).Value >= Score(d, fullCaps).Value {
		t.Fatal("a congested known channel should score lower than a clear one")
	}
}

// A provider that cannot supply a signal must not crash or skew the score.
func TestDegradesWhenCapabilityMissing(t *testing.T) {
	n := model.Network{RSSI: -55, Band: model.Band5, PHYMode: "802.11ax", CoChannelAPs: 3}
	if Score(n, model.Capabilities{}).Value <= 0 {
		t.Fatal("expected a usable score even with no optional capabilities")
	}
}
