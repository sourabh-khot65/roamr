//go:build windows

package provider

import "github.com/nonstopio/roamr/pkg/provider/windows"

// Default returns the Windows provider.
func Default() NetworkProvider { return windows.New() }
