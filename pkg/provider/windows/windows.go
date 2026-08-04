// Package windows implements the NetworkProvider for Windows via netsh. Every
// OS call goes through a sys.Runner, so the orchestration is tested against
// fixtures (see *_test.go and testdata/) without a WLAN radio.
//
//	Scan          -> netsh wlan show networks mode=bssid
//	KnownNetworks -> netsh wlan show profiles
//	Current       -> netsh wlan show interfaces + ping to the default-route gateway
//
// netsh reports Signal as a 0–100 quality percentage; we map it to dBm as the
// inverse of model.SignalPct. Radio type gives the PHY mode; the Band line is
// used when present and inferred from the channel otherwise.
//
// Caveat: netsh labels ("SSID", "Signal", "Radio type", …) and Windows ping's
// "time=" tokens are localised on non-English installs, so parsing currently
// assumes an English locale. The default-route gateway is read from numeric
// `route print` rows, which are locale-independent.
package windows

import (
	"context"

	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider/internal/sys"
)

type Provider struct {
	run sys.Runner
}

func New() *Provider { return &Provider{run: sys.Exec{}} }

// newWithRunner builds a Provider over an injected Runner for tests.
func newWithRunner(r sys.Runner) *Provider { return &Provider{run: r} }

func (p *Provider) Scan(ctx context.Context) ([]model.Network, error) {
	out, err := p.run.Run(ctx, "netsh", "wlan", "show", "networks", "mode=bssid")
	if err != nil {
		return nil, err
	}
	return parseNetworks(string(out)), nil
}

func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	out, err := p.run.Run(ctx, "netsh", "wlan", "show", "profiles")
	if err != nil {
		return nil, err
	}
	return parseProfiles(string(out)), nil
}

func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	out, err := p.run.Run(ctx, "netsh", "wlan", "show", "interfaces")
	if err != nil {
		return nil, err
	}
	cur := parseInterface(string(out))
	if cur == nil {
		return nil, nil // not connected
	}
	if gw := p.gateway(ctx); gw != "" {
		if avg, jitter, err := p.pingStats(ctx, gw); err == nil {
			cur.LatencyMS, cur.JitterMS = avg, jitter
		}
	}
	return cur, nil
}

// gateway returns the default-route gateway IP to ping for link quality.
func (p *Provider) gateway(ctx context.Context) string {
	out, err := p.run.Run(ctx, "route", "print", "-4")
	if err != nil {
		return ""
	}
	return parseDefaultRoute(string(out))
}

// pingStats sends 5 echoes and returns average latency and jitter. ping's exit
// status is ignored: it is non-zero on any packet loss, but the per-reply lines
// are still printed and usable.
func (p *Provider) pingStats(ctx context.Context, host string) (avg, jitter float64, err error) {
	out, _ := p.run.Run(ctx, "ping", "-n", "5", "-w", "1000", host)
	return parsePing(string(out))
}

func (p *Provider) Capabilities() model.Capabilities {
	return model.Capabilities{
		Scan:          true,
		KnownNetworks: true,
		CurrentLink:   true,
		ChannelUtil:   true,
		PHYMode:       true,
		Notes:         "uses netsh; label parsing assumes an English locale.",
	}
}
