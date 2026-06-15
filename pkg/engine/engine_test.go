package engine

import (
	"context"
	"testing"

	"github.com/nonstopio/roamr/pkg/provider/mock"
)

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
