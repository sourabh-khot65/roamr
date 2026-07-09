//go:build darwin

package provider

import "github.com/sourabh-khot65/roamr/pkg/provider/darwin"

// Default returns the macOS provider.
func Default() NetworkProvider { return darwin.New() }
