//go:build !windows

package windows

import (
	"context"

	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider"
)

// Provider is the non-Windows placeholder. The real implementation lives in
// windows.go behind a //go:build windows tag; this stub exists only so the
// package compiles (and its neutral decoders stay testable) on the Linux and
// macOS CI runners, where the wlanapi.dll syscalls do not exist. It is never
// selected as a provider off Windows — provider.Default() wires this package in
// only via provider_windows.go.
type Provider struct{}

func New() *Provider { return &Provider{} }

func (*Provider) Scan(context.Context) ([]model.Network, error) {
	return nil, provider.ErrUnsupported
}

func (*Provider) KnownNetworks(context.Context) ([]model.SavedNetwork, error) {
	return nil, provider.ErrUnsupported
}

func (*Provider) Current(context.Context) (*model.Network, error) {
	return nil, provider.ErrUnsupported
}

func (*Provider) Capabilities() model.Capabilities { return caps() }
