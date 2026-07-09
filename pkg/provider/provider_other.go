//go:build !darwin && !windows && !linux

package provider

import "github.com/sourabh-khot65/roamr/pkg/provider/mock"

// Default falls back to the mock provider on unsupported platforms so the
// binary still builds and runs (in demo mode) everywhere.
func Default() NetworkProvider { return mock.New() }
