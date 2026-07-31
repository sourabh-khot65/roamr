// Package provider defines the single seam between roamr's OS-agnostic core
// and platform-specific WiFi access. Adding support for a new OS means adding
// one implementation of NetworkProvider plus a build-tagged Default() — the
// engine, scorer, CLI and renderers never change. See docs/adding-a-platform.md.
package provider

import (
	"context"
	"errors"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// ErrUnsupported is returned by methods a platform cannot perform.
var ErrUnsupported = errors.New("not supported on this platform")

// NetworkProvider is everything the core needs from an operating system. roamr
// is purely advisory: it reads what the OS knows and never changes the active
// connection, so there is no Connect — every method is read-only and passive.
type NetworkProvider interface {
	// Scan returns the networks currently visible to the radio. Passive — it
	// must not change the active connection.
	Scan(ctx context.Context) ([]model.Network, error)

	// KnownNetworks returns the SSIDs the OS has saved profiles for.
	KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error)

	// Current returns the network we are connected to now, with live link
	// metrics filled in where the platform supports it. nil if disconnected.
	Current(ctx context.Context) (*model.Network, error)

	// Capabilities reports which data this provider can supply.
	Capabilities() model.Capabilities
}

// Default returns the provider for the OS this binary was built for. The
// concrete implementation is selected by build tags in provider_<os>.go.
// (declared there, one per platform)
