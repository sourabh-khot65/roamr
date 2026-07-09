//go:build linux

package provider

import "github.com/sourabh-khot65/roamr/pkg/provider/linux"

// Default returns the Linux provider.
func Default() NetworkProvider { return linux.New() }
