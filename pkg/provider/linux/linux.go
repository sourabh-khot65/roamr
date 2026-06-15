// Package linux implements the NetworkProvider for Linux.
//
// Planned approach (compiling stub for now):
//   Scan          -> `nmcli -t -f SSID,BSSID,SIGNAL,FREQ,SECURITY dev wifi list`
//   KnownNetworks -> `nmcli -t -f NAME con show`
//   Current       -> `nmcli -t -f ACTIVE,SSID dev wifi` + ping to the gateway
//   Connect       -> `nmcli con up id <ssid>`
// Fallback for non-NetworkManager systems: `iw` / wpa_supplicant
// (see github.com/theojulienne/go-wireless).
package linux

import (
	"context"
	"errors"

	"github.com/nonstopio/roamr/pkg/model"
)

var errTODO = errors.New("linux provider not yet implemented")

type Provider struct{}

func New() *Provider { return &Provider{} }

func (p *Provider) Scan(ctx context.Context) ([]model.Network, error) {
	return nil, errTODO
}

func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	return nil, errTODO
}

func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	return nil, errTODO
}

func (p *Provider) Connect(ctx context.Context, ssid string) error {
	return errTODO
}

func (p *Provider) Capabilities() model.Capabilities {
	return model.Capabilities{
		Scan:          true,
		KnownNetworks: true,
		CurrentLink:   true,
		Connect:       true,
		ChannelUtil:   true,
		PHYMode:       false, // nmcli does not expose PHY mode directly
		Notes:         "uses nmcli (NetworkManager); iw fallback planned.",
	}
}
