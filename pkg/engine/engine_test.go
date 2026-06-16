package engine

import (
	"context"
	"testing"

	"github.com/nonstopio/roamr/pkg/model"
	"github.com/nonstopio/roamr/pkg/provider/mock"
)

func ranked(ssid string, score int) *model.Ranked {
	return &model.Ranked{Network: model.Network{SSID: ssid}, Score: model.Score{Value: score}}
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
	// Office-5G (WiFi6, clean 5GHz) should beat Office-2G (WiFi4, congested).
	if rec.Best.Network.SSID != "Office-5G" {
		t.Fatalf("expected Office-5G best, got %q", rec.Best.Network.SSID)
	}
}
