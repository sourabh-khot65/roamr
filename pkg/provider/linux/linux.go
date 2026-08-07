// Package linux implements the NetworkProvider for Linux via NetworkManager's
// nmcli. Every OS call goes through a sys.Runner, so the orchestration is tested
// against fixtures (see *_test.go) without NetworkManager or a radio.
//
//	Scan          -> nmcli -t -f ACTIVE,SSID,BSSID,SIGNAL,FREQ,CHAN,SECURITY dev wifi list
//	KnownNetworks -> nmcli -t -f NAME,TYPE con show
//	Current       -> the ACTIVE row from Scan + ping to the default-route gateway
//
// nmcli reports SIGNAL as a 0–100 quality percentage; we map it to dBm as the
// inverse of model.SignalPct. PHY mode is not exposed, so Capabilities reports
// PHYMode false and the scorer skips it.
//
// Fallback for non-NetworkManager systems: `iw` / wpa_supplicant
// (see github.com/theojulienne/go-wireless).
package linux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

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
	out, err := p.run.Run(ctx, "nmcli", "-t", "-f", "ACTIVE,SSID,BSSID,SIGNAL,FREQ,CHAN,SECURITY", "dev", "wifi", "list")
	if err != nil {
		return nil, networkManagerError(err)
	}
	return parseWifiList(string(out)), nil
}

func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	out, err := p.run.Run(ctx, "nmcli", "-t", "-f", "NAME,TYPE", "con", "show")
	if err != nil {
		return nil, networkManagerError(err)
	}
	return parseConnections(string(out)), nil
}

func networkManagerError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("roamr needs NetworkManager to read WiFi on Linux; it doesn't appear to be installed. Want to try roamr without any hardware? Run `roamr --demo`: %w", err)
	}
	return err
}

func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	nets, err := p.Scan(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nets {
		if !n.Current {
			continue
		}
		cur := n
		if gw := p.gateway(ctx); gw != "" {
			if avg, jitter, err := p.pingStats(ctx, gw); err == nil {
				cur.LatencyMS, cur.JitterMS = avg, jitter
			}
		}
		return &cur, nil
	}
	return nil, nil // not connected
}

// gateway returns the default-route gateway IP to ping for link quality.
func (p *Provider) gateway(ctx context.Context) string {
	out, err := p.run.Run(ctx, "ip", "route", "show", "default")
	if err != nil {
		return ""
	}
	return parseDefaultRoute(string(out))
}

// pingStats sends 5 echoes and returns avg latency and mdev jitter. ping's exit
// status is ignored: it is non-zero on any packet loss, but the summary line is
// still printed and usable.
func (p *Provider) pingStats(ctx context.Context, host string) (avg, jitter float64, err error) {
	out, _ := p.run.Run(ctx, "ping", "-c", "5", "-w", "5", host)
	return parsePing(string(out))
}

func (p *Provider) Capabilities() model.Capabilities {
	return model.Capabilities{
		Scan:          true,
		KnownNetworks: true,
		CurrentLink:   true,
		ChannelUtil:   true,
		PHYMode:       false, // nmcli does not expose PHY mode directly
		Notes:         "uses nmcli (NetworkManager); iw fallback planned.",
	}
}
