//go:build darwin

package darwin

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// fakeRunner answers commands from a routing function, so a test can script what
// each OS call returns and exercise the provider's orchestration without a radio.
type fakeRunner struct {
	fn func(name string, args []string) ([]byte, error)
}

func (f fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	return f.fn(name, args)
}

// hardwarePorts is the networksetup -listallhardwareports output device() parses.
const hardwarePorts = "Hardware Port: Wi-Fi\nDevice: en0\nEthernet Address: ...\n"

// gateway prefers the Wi-Fi interface's own DHCP router (ipconfig getoption),
// since a VPN often owns the default route.
func TestGatewayUsesInterfaceRouter(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		case name == "ipconfig":
			return []byte("192.168.1.1\n"), nil
		default:
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	if gw := p.gateway(context.Background()); gw != "192.168.1.1" {
		t.Fatalf("gateway = %q, want 192.168.1.1", gw)
	}
}

// When the Wi-Fi interface has no DHCP router (e.g. a VPN owns it), gateway
// falls back to parsing the system default route.
func TestGatewayFallsBackToDefaultRoute(t *testing.T) {
	const routeOut = "   route to: default\n    gateway: 10.0.0.1\n  interface: en0"
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		case name == "ipconfig":
			return []byte("\n"), nil // interface reports no router
		case name == "route":
			return []byte(routeOut), nil
		default:
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	if gw := p.gateway(context.Background()); gw != "10.0.0.1" {
		t.Fatalf("gateway = %q, want 10.0.0.1 (default-route fallback)", gw)
	}
}

// With no interface router and no default route, gateway reports empty rather
// than guessing — the caller then skips latency measurement.
func TestGatewayEmptyWhenBothFail(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		default:
			return nil, fmt.Errorf("command failed: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	if gw := p.gateway(context.Background()); gw != "" {
		t.Fatalf("gateway = %q, want empty when both sources fail", gw)
	}
}

// KnownNetworks resolves the Wi-Fi device, then lists that device's preferred
// networks and parses the SSIDs out.
func TestKnownNetworksParsesPreferredList(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		case name == "networksetup" && len(args) > 0 && args[0] == "-listpreferredwirelessnetworks":
			if len(args) < 2 || args[1] != "en0" {
				return nil, fmt.Errorf("expected parsed device en0, got args %v", args)
			}
			return []byte("Preferred networks on en0:\n\tHomeWiFi\n\tOffice-Guest\n"), nil
		default:
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	saved, err := p.KnownNetworks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range saved {
		got = append(got, s.SSID)
	}
	if strings.Join(got, ",") != "HomeWiFi,Office-Guest" {
		t.Fatalf("got %v, want [HomeWiFi Office-Guest]", got)
	}
}

// An SSID that could be read as a networksetup flag is rejected before any
// command runs — argv injection guard.
func TestConnectRejectsFlagLikeSSID(t *testing.T) {
	called := false
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		called = true
		return nil, nil
	}}
	p := newWithRunner(r)
	if err := p.Connect(context.Background(), "-evil"); err == nil {
		t.Fatal("expected rejection of SSID starting with '-'")
	}
	if called {
		t.Fatal("runner must not run for a rejected SSID")
	}
}

// Connect resolves the device, then issues setairportnetwork with that device
// and the SSID.
func TestConnectIssuesSetAirport(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		case name == "networksetup" && len(args) > 0 && args[0] == "-setairportnetwork":
			if len(args) != 3 || args[1] != "en0" || args[2] != "HomeWiFi" {
				return nil, fmt.Errorf("bad setairportnetwork args %v", args)
			}
			return []byte(""), nil
		default:
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	if err := p.Connect(context.Background(), "HomeWiFi"); err != nil {
		t.Fatalf("Connect: %v", err)
	}
}

// A failed connection surfaces the command's diagnostic to the caller.
func TestConnectWrapsCommandError(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		default:
			return nil, fmt.Errorf("Could not find network HomeWiFi")
		}
	}}
	p := newWithRunner(r)
	err := p.Connect(context.Background(), "HomeWiFi")
	if err == nil || !strings.Contains(err.Error(), "Could not find network") {
		t.Fatalf("expected wrapped command error, got %v", err)
	}
}

// networksetup exits 0 even when the join fails, printing the reason on stdout
// (e.g. "Could not find network X."). Connect must treat non-empty output as a
// failure, not silent success.
func TestConnectDetectsStdoutFailure(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "networksetup" && len(args) > 0 && args[0] == "-listallhardwareports":
			return []byte(hardwarePorts), nil
		case name == "networksetup" && len(args) > 0 && args[0] == "-setairportnetwork":
			return []byte("Could not find network HomeWiFi.\n"), nil
		default:
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	err := p.Connect(context.Background(), "HomeWiFi")
	if err == nil || !strings.Contains(err.Error(), "Could not find network") {
		t.Fatalf("expected failure from non-empty stdout, got %v", err)
	}
}

// pingStats runs ping and returns the parsed avg latency and stddev jitter.
func TestPingStatsParsesSummary(t *testing.T) {
	const pingOut = "PING 10.0.0.1 (10.0.0.1): 56 data bytes\n" +
		"round-trip min/avg/max/stddev = 8.0/12.5/20.0/3.0 ms"
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		if name != "ping" {
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
		return []byte(pingOut), nil
	}}
	p := newWithRunner(r)
	avg, jitter, err := p.pingStats(context.Background(), "10.0.0.1")
	if err != nil || avg != 12.5 || jitter != 3.0 {
		t.Fatalf("got avg=%v jitter=%v err=%v; want 12.5 / 3.0 / nil", avg, jitter, err)
	}
}
