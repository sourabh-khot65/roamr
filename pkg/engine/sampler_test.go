package engine

import (
	"context"
	"math"
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// The smoothed score must follow the EMA recurrence across ticks — lagging the
// instantaneous score, not snapping to it. Asserted against whatever the scorer
// produces, so the test is about smoothing, not exact score values.
func TestSamplerSmoothsScoreTowardNewValue(t *testing.T) {
	mk := func(rssi int) []model.Network {
		return []model.Network{{SSID: "Office-5G", BSSID: "aa:01", RSSI: rssi, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2", Current: true}}
	}
	f := &fakeProvider{
		scans:   [][]model.Network{mk(-52), mk(-85)}, // strong, then weak → score drops
		saved:   []string{"Office-5G"},
		current: &model.Network{SSID: "Office-5G"},
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{Alpha: 0.5})

	t1, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw1 := float64(t1.Networks[0].Raw.Value)

	t2, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw2 := float64(t2.Networks[0].Raw.Value)
	got := t2.Networks[0].Smoothed
	want := 0.5*raw2 + 0.5*raw1
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("tick2 EMA: got %.4f, want %.4f (raw1=%.0f raw2=%.0f)", got, want, raw1, raw2)
	}
	if raw1 == raw2 {
		t.Fatal("scenario is degenerate: scores did not change between ticks")
	}
	if got == raw2 {
		t.Fatalf("smoothed snapped to raw2 (%.0f); EMA not applied", raw2)
	}
}

// A challenger that clearly and persistently beats the current network must not
// trigger a switch immediately — only once it has led for DurableTicks ticks.
// This is the temporal hysteresis that stops watch flapping.
func TestSamplerDurableSwitchAfterStreak(t *testing.T) {
	scan := []model.Network{
		{SSID: "Office-5G", BSSID: "aa:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2"},
		{SSID: "Office-2G", BSSID: "aa:03", RSSI: -60, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2", Current: true},
	}
	f := &fakeProvider{
		scans:   [][]model.Network{scan}, // repeats — challenger leads every tick
		saved:   []string{"Office-5G", "Office-2G"},
		current: &model.Network{SSID: "Office-2G"},
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{}) // DurableTicks default 3

	s1, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s1.Switch.Durable {
		t.Fatal("tick1: a single leading tick must not be durable")
	}
	if s1.Switch.Streak != 1 {
		t.Fatalf("tick1 streak = %d, want 1", s1.Switch.Streak)
	}
	if s1.Switch.NeedTicks != 3 {
		t.Fatalf("NeedTicks = %d, want 3", s1.Switch.NeedTicks)
	}

	if _, err := s.Next(context.Background()); err != nil { // tick 2
		t.Fatal(err)
	}
	s3, err := s.Next(context.Background()) // tick 3 → durable
	if err != nil {
		t.Fatal(err)
	}
	if !s3.Switch.Durable {
		t.Fatalf("tick3: challenger led 3 ticks, want durable; streak=%d", s3.Switch.Streak)
	}
	if s3.Switch.Streak != 3 {
		t.Fatalf("tick3 streak = %d, want 3", s3.Switch.Streak)
	}
}

// A challenger that was pulling ahead but then drops back (here: out of range)
// must reset the streak — a later run at switching starts from zero, not mid-count.
func TestSamplerStreakResetsWhenChallengerFallsBack(t *testing.T) {
	leading := []model.Network{
		{SSID: "Office-5G", BSSID: "aa:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2"},
		{SSID: "Office-2G", BSSID: "aa:03", RSSI: -60, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2", Current: true},
	}
	challengerGone := []model.Network{
		{SSID: "Office-2G", BSSID: "aa:03", RSSI: -60, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2", Current: true},
	}
	f := &fakeProvider{
		scans:   [][]model.Network{leading, challengerGone},
		saved:   []string{"Office-5G", "Office-2G"},
		current: &model.Network{SSID: "Office-2G"},
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{})

	s1, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s1.Switch.Streak != 1 {
		t.Fatalf("tick1 streak = %d, want 1", s1.Switch.Streak)
	}
	s2, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s2.Switch.Streak != 0 {
		t.Fatalf("tick2 streak = %d, want 0 after challenger fell back", s2.Switch.Streak)
	}
	if s2.Switch.Durable {
		t.Fatal("tick2 must not advise a switch once the challenger is gone")
	}
}

// A network that leaves range loses its smoothing state, so when it returns its
// smoothed score re-seeds from the fresh reading instead of blending with a
// stale (possibly much higher) value from before it vanished.
func TestSamplerEvictsAbsentNetwork(t *testing.T) {
	strong := model.Network{SSID: "Office-5G", BSSID: "aa:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2"}
	weak := model.Network{SSID: "Office-5G", BSSID: "aa:01", RSSI: -88, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2"}
	cur := model.Network{SSID: "Office-2G", BSSID: "aa:03", RSSI: -60, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2", Current: true}
	f := &fakeProvider{
		scans: [][]model.Network{
			{strong, cur}, // tick1: 5G strong
			{cur},         // tick2: 5G out of range
			{weak, cur},   // tick3: 5G back, but weak
		},
		saved:   []string{"Office-5G", "Office-2G"},
		current: &model.Network{SSID: "Office-2G"},
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{}) // default alpha 0.4 → stale blend would be visibly higher

	for i := 0; i < 2; i++ {
		if _, err := s.Next(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	s3, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got *SmoothedRank
	for i := range s3.Networks {
		if s3.Networks[i].Network.SSID == "Office-5G" {
			got = &s3.Networks[i]
			break
		}
	}
	if got == nil {
		t.Fatal("Office-5G missing from tick3")
	}
	if got.Smoothed != float64(got.Raw.Value) {
		t.Fatalf("stale EMA: smoothed %.2f != fresh raw %d — absent network was not evicted", got.Smoothed, got.Raw.Value)
	}
}

// When disconnected, there is nothing to be loyal to — any reachable saved
// network should be advised immediately, with no streak to build first.
func TestSamplerDisconnectedAdvisesSwitchImmediately(t *testing.T) {
	f := &fakeProvider{
		scans: [][]model.Network{{
			{SSID: "Office-5G", BSSID: "aa:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2"},
		}},
		saved:   []string{"Office-5G"},
		current: nil, // disconnected
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{})
	s1, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s1.Current != nil {
		t.Fatalf("expected no current network, got %+v", s1.Current)
	}
	if !s1.Switch.Durable {
		t.Fatal("disconnected: a reachable network should be advised on the first tick")
	}
}

// Sitting on the best network is the steady state: no switch advised, no streak.
func TestSamplerAlreadyOnBestIsNotDurable(t *testing.T) {
	f := &fakeProvider{
		scans: [][]model.Network{{
			{SSID: "Office-5G", BSSID: "aa:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2", Current: true},
			{SSID: "Office-2G", BSSID: "aa:03", RSSI: -60, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2"},
		}},
		saved:   []string{"Office-5G", "Office-2G"},
		current: &model.Network{SSID: "Office-5G"},
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{})
	for i := 0; i < 4; i++ {
		sample, err := s.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if sample.Switch.Durable {
			t.Fatalf("tick %d: already on best, no switch should be advised", i+1)
		}
		if sample.Switch.Streak != 0 {
			t.Fatalf("tick %d: streak = %d, want 0 while on best", i+1, sample.Switch.Streak)
		}
	}
}

// On the very first tick there is no history, so each network's smoothed score
// must equal its instantaneous (raw) score, and the list ranks best-first.
func TestSamplerFirstTickSeedsSmoothedFromRaw(t *testing.T) {
	f := &fakeProvider{
		scans: [][]model.Network{{
			{SSID: "Office-5G", BSSID: "aa:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2", Current: true},
			{SSID: "Office-2G", BSSID: "aa:03", RSSI: -48, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2"},
		}},
		saved:   []string{"Office-5G", "Office-2G"},
		current: &model.Network{SSID: "Office-5G", BSSID: "aa:01", LatencyMS: 12, JitterMS: 2},
		caps:    fullCaps(),
	}
	s := NewSampler(f, SamplerOpts{})
	sample, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(sample.Networks) != 2 {
		t.Fatalf("want 2 networks, got %d", len(sample.Networks))
	}
	for _, r := range sample.Networks {
		if r.Smoothed != float64(r.Raw.Value) {
			t.Errorf("%s: first-tick smoothed %.2f != raw %d", r.Network.SSID, r.Smoothed, r.Raw.Value)
		}
	}
	if sample.Networks[0].Smoothed < sample.Networks[1].Smoothed {
		t.Fatal("networks not sorted best-first by smoothed score")
	}
	if sample.Best == nil || sample.Best.Network.SSID != "Office-5G" {
		t.Fatalf("expected Office-5G best, got %+v", sample.Best)
	}
	if sample.Current == nil || sample.Current.Network.SSID != "Office-5G" {
		t.Fatalf("expected Office-5G current, got %+v", sample.Current)
	}
}
