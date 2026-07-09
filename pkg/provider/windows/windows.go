// Package windows implements the NetworkProvider for Windows.
//
// Planned approach (compiling stub for now):
//
//	Scan          -> `netsh wlan show networks mode=bssid`
//	KnownNetworks -> `netsh wlan show profiles`
//	Current       -> `netsh wlan show interfaces` + ping to the gateway
//	Connect       -> `netsh wlan connect name=<ssid>`
//
// Parsing is locale-sensitive; tests should run against fixtures in testdata/.
package windows

import (
	"context"
	"errors"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

var errTODO = errors.New("windows provider not yet implemented")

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
		PHYMode:       true,
		Notes:         "uses netsh; output parsing is locale-sensitive.",
	}
}
