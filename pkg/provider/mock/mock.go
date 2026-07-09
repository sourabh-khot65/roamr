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
	// Saved/Current are intentionally NOT set here — the engine derives Saved
	// from KnownNetworks, mirroring real providers, so the test exercises that
	// path rather than trusting hardcoded flags.
	return []model.Network{
		{SSID: "Office-5G", BSSID: "a0:11:22:33:44:01", RSSI: -52, Band: model.Band5, Channel: 44, PHYMode: "802.11ax", Security: "WPA2", Current: true},
		{SSID: "Office-Guest", BSSID: "a0:11:22:33:44:02", RSSI: -63, Band: model.Band5, Channel: 149, PHYMode: "802.11ac", Security: "WPA2"},
		{SSID: "Office-2G", BSSID: "a0:11:22:33:44:03", RSSI: -48, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2"},
		{SSID: "Neighbor-2G", BSSID: "b0:55:66:77:88:01", RSSI: -70, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "WPA2"},
		{SSID: "Cafe-2G", BSSID: "b0:55:66:77:88:02", RSSI: -75, Band: model.Band24, Channel: 6, PHYMode: "802.11n", Security: "Open"},
		{SSID: "Office-Backup", BSSID: "a0:11:22:33:44:04", RSSI: -82, Band: model.Band5, Channel: 36, PHYMode: "802.11ac", Security: "WPA2"},
	}, nil
}

func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	return []model.SavedNetwork{
		{SSID: "Office-5G"}, {SSID: "Office-Guest"}, {SSID: "Office-2G"}, {SSID: "Office-Backup"},
	}, nil
}

func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	return &model.Network{
		SSID: "Office-5G", BSSID: "a0:11:22:33:44:01", RSSI: -52, Band: model.Band5,
		Channel: 44, PHYMode: "802.11ax", Security: "WPA2", Saved: true, Current: true,
		LatencyMS: 12.4, JitterMS: 1.8,
	}, nil
}

func (p *Provider) Connect(ctx context.Context, ssid string) error { return nil }

func (p *Provider) Capabilities() model.Capabilities {
	return model.Capabilities{
		Scan: true, KnownNetworks: true, CurrentLink: true, Connect: true,
		ChannelUtil: true, PHYMode: true, Notes: "mock/demo data — no real hardware.",
	}
}
