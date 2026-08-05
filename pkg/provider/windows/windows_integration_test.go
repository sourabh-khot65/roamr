//go:build windows

package windows

import (
	"context"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests run only on Windows (see the build tag) and execute the real
// wlanapi.dll calls — the layer that cannot be exercised on the Linux/macOS CI
// runners or reasoned about with certainty off-hardware. They are written to
// pass on a headless CI runner with no wireless adapter (where the WLAN service
// or interface is absent) *and* to do real work on a developer machine with
// WiFi. The contract they enforce is: the syscall marshalling never panics, and
// every method honours "(result, nil) or (nil/zero, error)" — never garbage.
//
// A panic (e.g. from a mis-sized struct read) fails the test automatically, so
// these catch calling-convention, proc-name, and struct-layout bugs that only
// surface when the code actually runs on Windows. They cannot verify that scan
// *values* are correct without a real radio.

// openOrSkip opens a WLAN handle, skipping the test if the WLAN AutoConfig
// service is unavailable (common on headless runners) rather than failing.
func openOrSkip(t *testing.T) syscall.Handle {
	t.Helper()
	h, err := open()
	if err != nil {
		t.Skipf("WLAN service unavailable on this host (%v); syscall path not exercised", err)
	}
	return h
}

func TestOpenEnumerateClose(t *testing.T) {
	h := openOrSkip(t)
	defer closeHandle(h)

	// Enumerating exercises WlanEnumInterfaces and the WLAN_INTERFACE_INFO_LIST
	// struct read. No adapter -> a clean error; an adapter -> a usable GUID.
	// Neither may panic.
	if _, err := firstInterface(h); err != nil {
		t.Logf("no WLAN interface on this host: %v", err)
	}
}

func TestProviderMethodsDoNotPanic(t *testing.T) {
	// Guard the whole run so a machine that *does* have WiFi cannot hang the
	// suite on Scan's post-WlanScan wait.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	p := New()

	// Capabilities is pure and must always report the native-API signals.
	if c := p.Capabilities(); !c.Scan || !c.KnownNetworks || !c.CurrentLink || !c.ChannelUtil || !c.PHYMode {
		t.Fatalf("Capabilities() = %+v, want all signals supported", c)
	}

	// KnownNetworks exercises WlanGetProfileList + WLAN_PROFILE_INFO reads.
	if saved, err := p.KnownNetworks(ctx); err != nil {
		t.Logf("KnownNetworks: %v", err)
	} else {
		for _, s := range saved {
			if s.SSID == "" {
				t.Error("KnownNetworks returned an empty SSID")
			}
		}
	}

	// Current exercises WlanQueryInterface + the connection/association struct
	// reads. Disconnected -> (nil, nil); connected -> a well-formed Network.
	if cur, err := p.Current(ctx); err != nil {
		t.Logf("Current: %v", err)
	} else if cur != nil {
		if !cur.Current {
			t.Error("Current() network is not marked Current")
		}
		assertMAC(t, "Current", cur.BSSID)
	}
}

// TestBSSListReadsAreWellFormed drives WlanGetNetworkBssList directly (skipping
// WlanScan and its wait) so the riskiest struct read — WLAN_BSS_ENTRY — is
// exercised whenever an interface exists, without the 4s scan delay.
func TestBSSListReadsAreWellFormed(t *testing.T) {
	h := openOrSkip(t)
	defer closeHandle(h)

	iface, err := firstInterface(h)
	if err != nil {
		t.Skipf("no WLAN interface: %v", err)
	}
	nets, err := bssList(h, iface)
	if err != nil {
		t.Logf("bssList: %v", err) // e.g. no cached scan yet
		return
	}
	for _, n := range nets {
		assertMAC(t, "bssList", n.BSSID)
		if n.RSSI > 0 || n.RSSI < -120 {
			t.Errorf("bssList RSSI %d dBm out of plausible range", n.RSSI)
		}
		if n.Channel < 0 {
			t.Errorf("bssList negative channel %d", n.Channel)
		}
	}
}

func assertMAC(t *testing.T, ctx, mac string) {
	t.Helper()
	if mac == "" {
		return
	}
	if n := strings.Count(mac, ":"); n != 5 || len(mac) != 17 {
		t.Errorf("%s: malformed BSSID %q", ctx, mac)
	}
}
