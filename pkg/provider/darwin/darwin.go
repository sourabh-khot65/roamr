// Package darwin implements the NetworkProvider for macOS.
//
// IMPLEMENTATION NOTE (see docs/adr/0002-macos-scanning-via-macwifi.md):
// macOS 14.4+ removed the `airport` tool and redacts BSSIDs from `wdutil`.
// Real scan data requires a Developer-ID-signed, notarized helper with
// Location Services permission. The plan for v1 is to depend on the
// github.com/jaisonerick/macwifi library, which embeds its own signed helper,
// so we need no Apple Developer account of our own to *function*.
//
// This file is a compiling stub: methods return ErrUnsupported until the
// macwifi wiring lands. That keeps the tree buildable before the dependency
// is added.
package darwin

import (
	"context"
	"errors"

	"github.com/nonstopio/roamr/pkg/model"
)

var errTODO = errors.New("macOS provider not yet implemented (see ADR-0002)")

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
		Scan:            true,
		KnownNetworks:   true,
		CurrentLink:     true,
		Connect:         true,
		ChannelUtil:     true,
		PHYMode:         true,
		NeedsPermission: true, // Location Services
		Notes:           "macOS needs Location permission; uses a signed helper (macwifi) to read BSSIDs.",
	}
}
