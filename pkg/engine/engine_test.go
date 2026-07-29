package engine

import (
	"context"
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider/mock"
)

func ranked(ssid string, score int) *model.Ranked {
	return &model.Ranked{Network: model.Network{SSID: ssid}, Score: model.Score{Value: score}}
}

// fakeProvider returns scripted scans — one per Scan call, repeating the last
// once the script is exhausted — plus a fixed saved set and current network. It
// lets engine tests drive time-varying conditions the demo mock cannot.
type fakeProvider struct {
	scans   [][]model.Network
	i       int
	saved   []string
	current *model.Network
	caps    model.Capabilities
}

func (f *fakeProvider) Scan(context.Context) ([]model.Network, error) {
	s := f.scans[min(f.i, len(f.scans)-1)]
	f.i++
	return s, nil
}

func (f *fakeProvider) KnownNetworks(context.Context) ([]model.SavedNetwork, error) {
	out := make([]model.SavedNetwork, len(f.saved))
	for i, s := range f.saved {
		out[i] = model.SavedNetwork{SSID: s}
	}
	return out, nil
}

func (f *fakeProvider) Current(context.Context) (*model.Network, error) { return f.current, nil }
func (f *fakeProvider) Connect(context.Context, string) error           { return nil }
func (f *fakeProvider) Capabilities() model.Capabilities                { return f.caps }

func fullCaps() model.Capabilities {
	return model.Capabilities{Scan: true, KnownNetworks: true, ChannelUtil: true, PHYMode: true, CurrentLink: true, Connect: true}
}

// A band-steering AP that broadcasts one SSID on both bands shows up as two scan
// entries; Recommend must rank it once, keeping the better-scoring radio.
func TestRecommendDedupesBySSID(t *testing.T) {
	f := &fakeProvider{
		scans: [][]model.Network{{
			{SSID: "Office", BSSID: "aa:01", RSSI: -50, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2", Current: true},
			{SSID: "Office", BSSID: "aa:02", RSSI: -50, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2"},
		}},
		saved:   []string{"Office"},
		current: &model.Network{SSID: "Office", BSSID: "aa:01"},
		caps:    fullCaps(),
	}
	rec, err := Recommend(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range rec.Networks {
		if r.Network.SSID == "Office" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("expected 1 entry for Office after dedupe, got %d", n)
	}
	if rec.Networks[0].Network.Band != model.Band5 {
		t.Fatalf("dedupe kept the worse AP: band %q, want %q", rec.Networks[0].Network.Band, model.Band5)
	}
}

// Hysteresis: a challenger within the noise band must NOT trigger a switch;
// only a clear margin does. This is the fix for the observed flapping.
func TestShouldSwitchHysteresis(t *testing.T) {
	cur := ranked("A", 75)
	cases := []struct {
		name string
		best *model.Ranked
		cur  *model.Ranked
		want bool
	}{
		{"near tie stays", ranked("B", 75+SwitchMargin-1), cur, false},
		{"clear winner switches", ranked("B", 75+SwitchMargin), cur, true},
		{"already on best", cur, cur, false},
		{"disconnected switches", ranked("B", 40), nil, true},
		{"nothing visible", nil, cur, false},
	}
	for _, c := range cases {
		if got := shouldSwitch(c.best, c.cur); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRecommendRanksKnownNetworks(t *testing.T) {
	rec, err := Recommend(context.Background(), mock.New())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Best == nil {
		t.Fatal("expected a best recommendation")
	}
	// mock only saves Office-* networks; Neighbor/Cafe must be excluded.
	for _, r := range rec.Networks {
		if !r.Network.Saved {
			t.Fatalf("unsaved network %q leaked into ranking", r.Network.SSID)
		}
	}
	// Office-6E (WiFi 6E, clean 6 GHz) should win over the 2.4 GHz/WiFi 4 trap
	// the device is currently on.
	if rec.Best.Network.SSID != "Office-6E" {
		t.Fatalf("expected Office-6E best, got %q", rec.Best.Network.SSID)
	}
}
