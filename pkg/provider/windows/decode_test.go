package windows

import (
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

func TestPhyTypeToString(t *testing.T) {
	cases := map[uint32]string{
		dot11PhyTypeEHT:     "802.11be",
		dot11PhyTypeHE:      "802.11ax",
		dot11PhyTypeVHT:     "802.11ac",
		dot11PhyTypeHT:      "802.11n",
		dot11PhyTypeERP:     "802.11g",
		dot11PhyTypeOFDM:    "802.11a",
		dot11PhyTypeHRDSSS:  "802.11b",
		dot11PhyTypeUnknown: "",
		99:                  "",
	}
	for in, want := range cases {
		if got := phyTypeToString(in); got != want {
			t.Errorf("phyTypeToString(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSignalQualityToRSSI(t *testing.T) {
	cases := map[uint32]int{
		0:   -100,
		50:  -75,
		99:  -51,
		100: -50,
		150: -50, // clamped
	}
	for q, want := range cases {
		if got := signalQualityToRSSI(q); got != want {
			t.Errorf("signalQualityToRSSI(%d) = %d, want %d", q, got, want)
		}
	}
}

func TestFreqToBandChannel(t *testing.T) {
	cases := []struct {
		khz  uint32
		band model.Band
		ch   int
	}{
		{2412000, model.Band24, 1},
		{2437000, model.Band24, 6},
		{2462000, model.Band24, 11},
		{2484000, model.Band24, 14}, // Japan ch14 special case
		{5180000, model.Band5, 36},
		{5745000, model.Band5, 149},
		{5955000, model.Band6, 1},
		{5935000, model.Band6, 2}, // 6GHz ch2 special case
		{5975000, model.Band6, 5},
		{900000, model.BandUnknown, 0},  // out of range
		{2400000, model.BandUnknown, 0}, // below ch1 centre — not a real channel
	}
	for _, c := range cases {
		band, ch := freqToBandChannel(c.khz)
		if band != c.band || ch != c.ch {
			t.Errorf("freqToBandChannel(%d) = %q/%d, want %q/%d", c.khz, band, ch, c.band, c.ch)
		}
	}
}

func TestAuthAlgToSecurity(t *testing.T) {
	cases := map[uint32]string{
		dot11AuthAlgo80211Open: "Open",
		dot11AuthAlgoWPAPSK:    "WPA",
		dot11AuthAlgoRSNAPSK:   "WPA2",
		dot11AuthAlgoWPA3SAE:   "WPA3",
		42:                     "secured",
	}
	for a, want := range cases {
		if got := authAlgToSecurity(a); got != want {
			t.Errorf("authAlgToSecurity(%d) = %q, want %q", a, got, want)
		}
	}
}

func TestBSSSecurity(t *testing.T) {
	if got := bssSecurity(0x0011); got != "secured" { // privacy bit set
		t.Errorf("bssSecurity(privacy set) = %q, want secured", got)
	}
	if got := bssSecurity(0x0001); got != "Open" { // privacy bit clear
		t.Errorf("bssSecurity(privacy clear) = %q, want Open", got)
	}
}

func TestMacString(t *testing.T) {
	if got := macString([6]byte{0xaa, 0xbb, 0xcc, 0x0d, 0xee, 0x01}); got != "aa:bb:cc:0d:ee:01" {
		t.Errorf("macString = %q, want aa:bb:cc:0d:ee:01", got)
	}
}

func TestParseDefaultRoute(t *testing.T) {
	const out = `===========================================================================
Active Routes:
Network Destination        Netmask          Gateway       Interface  Metric
          0.0.0.0          0.0.0.0      192.168.1.1     192.168.1.50     25
        127.0.0.0        255.0.0.0         On-link         127.0.0.1    331
===========================================================================`
	if gw := parseDefaultRoute(out); gw != "192.168.1.1" {
		t.Fatalf("gateway = %q, want 192.168.1.1", gw)
	}
	if gw := parseDefaultRoute("no default route here\n"); gw != "" {
		t.Fatalf("gateway = %q, want empty when no default route", gw)
	}
}

func TestParsePing(t *testing.T) {
	const out = `Pinging 192.168.1.1 with 32 bytes of data:
Reply from 192.168.1.1: bytes=32 time=10ms TTL=64
Reply from 192.168.1.1: bytes=32 time=20ms TTL=64
Reply from 192.168.1.1: bytes=32 time<1ms TTL=64

Approximate round trip times in milli-seconds:
    Minimum = 1ms, Maximum = 20ms, Average = 10ms`
	avg, jitter, err := parsePing(out) // samples 10, 20, 1 -> avg 10.33, stddev ~7.76
	if err != nil {
		t.Fatal(err)
	}
	if avg < 10.3 || avg > 10.4 {
		t.Errorf("avg = %v, want ~10.33", avg)
	}
	if jitter < 7.7 || jitter > 7.8 {
		t.Errorf("jitter = %v, want ~7.76", jitter)
	}
	if _, _, err := parsePing("no replies\n"); err == nil {
		t.Fatal("expected error when no replies present")
	}
}

func TestCapsReportsAllSignals(t *testing.T) {
	c := caps()
	if !c.Scan || !c.KnownNetworks || !c.CurrentLink || !c.ChannelUtil || !c.PHYMode {
		t.Errorf("caps() = %+v, want all signals supported", c)
	}
}
