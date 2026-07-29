// Package mock is a deterministic, no-hardware provider used for tests, CI
// (which has no wireless card) and `roamr --demo`. It models a realistic
// office: several saved networks including the classic "strong bars but slow
// 2.4GHz" trap that roamr is meant to catch.
package mock

import (
	"context"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

type Provider struct{}

func New() *Provider { return &Provider{} }

func (p *Provider) Scan(ctx context.Context) ([]model.Network, error) {
	// A realistic office scan. The device is stuck on Office-2G: full signal
	// bars, but 2.4 GHz on WiFi 4, sharing a crowded channel 6 with neighbours —
	// the classic trap. Meanwhile Office-6E (WiFi 6E on a clean 6 GHz channel) is
	// there for the taking. Saved/Current aside, the engine derives Saved from
	// KnownNetworks, mirroring real providers.
	return []model.Network{
		{SSID: "Office-6E", BSSID: "a0:11:22:33:44:00", RSSI: -57, Band: model.Band6, Channel: 37, PHYMode: "802.11ax", Security: "WPA3"},
		{SSID: "Office-5G", BSSID: "a0:11:22:33:44:01", RSSI: -54, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2"},
		{SSID: "Office-Guest", BSSID: "a0:11:22:33:44:02", RSSI: -66, Band: model.Band5, Channel: 149, PHYMode: "802.11ac", Security: "WPA2"},
		{SSID: "Office-2G", BSSID: "a0:11:22:33:44:03", RSSI: -47, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2", Current: true},
		// Unsaved neighbours crowding 2.4 GHz channel 6 — they don't get ranked,
		// but they drag Office-2G's score down via channel congestion.
		{SSID: "Neighbor-2G", BSSID: "b0:55:66:77:88:01", RSSI: -71, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2"},
		{SSID: "Cafe-Public", BSSID: "b0:55:66:77:88:02", RSSI: -76, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "Open"},
	}, nil
}

func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	return []model.SavedNetwork{
		{SSID: "Office-6E"}, {SSID: "Office-5G"}, {SSID: "Office-Guest"}, {SSID: "Office-2G"},
	}, nil
}

func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	// Connected to the 2.4 GHz trap, with the mediocre latency to match.
	return &model.Network{
		SSID: "Office-2G", BSSID: "a0:11:22:33:44:03", RSSI: -47, Band: model.Band24,
		Channel: 6, PHYMode: "802.11n", Security: "WPA2", Saved: true, Current: true,
		LatencyMS: 34.0, JitterMS: 9.2,
	}, nil
}

func (p *Provider) Connect(ctx context.Context, ssid string) error { return nil }

func (p *Provider) Capabilities() model.Capabilities {
	return model.Capabilities{
		Scan: true, KnownNetworks: true, CurrentLink: true, Connect: true,
		ChannelUtil: true, PHYMode: true, Notes: "mock/demo data — no real hardware.",
	}
}
