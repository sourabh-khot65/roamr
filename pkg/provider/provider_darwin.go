//go:build darwin

package provider

import "github.com/nonstopio/roamr/pkg/provider/darwin"

// Default returns the macOS provider.
func Default() NetworkProvider { return darwin.New() }
