package linux

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// nmcli -t escapes colons inside fields (notably BSSID) with a backslash and
// separates fields with unescaped colons. One ordinary 5 GHz row parses into a
// Network with signal converted from percent to dBm and the band from FREQ.
func TestParseWifiListSingleRow(t *testing.T) {
	// fields: ACTIVE:SSID:BSSID:SIGNAL:FREQ:CHAN:SECURITY
	const out = `yes:HomeWiFi:AA\:BB\:CC\:DD\:EE\:01:78:5180:36:WPA2`
	nets := parseWifiList(out)
	if len(nets) != 1 {
		t.Fatalf("got %d networks, want 1", len(nets))
	}
	n := nets[0]
	if n.SSID != "HomeWiFi" {
		t.Errorf("SSID = %q, want HomeWiFi", n.SSID)
	}
	if n.BSSID != "AA:BB:CC:DD:EE:01" {
		t.Errorf("BSSID = %q, want AA:BB:CC:DD:EE:01 (colons unescaped)", n.BSSID)
	}
	if !n.Current {
		t.Error("ACTIVE=yes should set Current")
	}
	if n.RSSI != -61 { // 78/2 - 100
		t.Errorf("RSSI = %d, want -61 (78%% -> dBm)", n.RSSI)
	}
	if n.Band != model.Band5 {
		t.Errorf("Band = %q, want 5GHz (freq 5180)", n.Band)
	}
	if n.Channel != 36 {
		t.Errorf("Channel = %d, want 36", n.Channel)
	}
	if n.Security != "WPA2" {
		t.Errorf("Security = %q, want WPA2", n.Security)
	}
}

// Multiple rows: a 2.4 GHz network, a hidden SSID (empty), and open security
// (empty SECURITY field becomes "Open").
func TestParseWifiListMultipleRows(t *testing.T) {
	const out = `no:Neighbor:AA\:BB\:CC\:DD\:EE\:02:45:2412:1:WPA1 WPA2
no::AA\:BB\:CC\:DD\:EE\:03:30:2437:6:
yes:HomeWiFi:AA\:BB\:CC\:DD\:EE\:01:90:2462:11:WPA2`
	nets := parseWifiList(out)
	if len(nets) != 3 {
		t.Fatalf("got %d networks, want 3", len(nets))
	}
	if nets[0].Band != model.Band24 || nets[0].Security != "WPA1 WPA2" {
		t.Errorf("row0 = %+v, want 2.4GHz / WPA1 WPA2", nets[0])
	}
	if nets[1].SSID != "" || nets[1].Security != "Open" {
		t.Errorf("row1 = %+v, want empty SSID / Open security", nets[1])
	}
	if !nets[2].Current || nets[2].Channel != 11 {
		t.Errorf("row2 = %+v, want Current / channel 11", nets[2])
	}
}

// --- orchestration tests: drive the provider through a scripted sys.Runner ---

type fakeRunner struct {
	fn func(name string, args []string) ([]byte, error)
}

func (f fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	return f.fn(name, args)
}

func TestScanRunsNmcliAndParses(t *testing.T) {
	const out = `yes:HomeWiFi:AA\:BB\:CC\:DD\:EE\:01:78:5180:36:WPA2`
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		if name != "nmcli" || len(args) == 0 || args[len(args)-1] != "list" {
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
		return []byte(out), nil
	}}
	p := newWithRunner(r)
	nets, err := p.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(nets) != 1 || nets[0].SSID != "HomeWiFi" {
		t.Fatalf("Scan returned %+v, want one HomeWiFi network", nets)
	}
}

// KnownNetworks lists saved connection profiles but keeps only Wi-Fi ones; a
// wired profile must not be offered as a network to join.
func TestKnownNetworksFiltersWifiProfiles(t *testing.T) {
	const out = "HomeWiFi:802-11-wireless\nWired connection 1:802-3-ethernet\nOffice-Guest:802-11-wireless\n"
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		if name != "nmcli" {
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
		return []byte(out), nil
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

// gateway IP is the token after "via" in `ip route show default`.
func TestParseDefaultRoute(t *testing.T) {
	const out = "default via 192.168.1.1 dev wlan0 proto dhcp src 192.168.1.50 metric 600\n"
	if gw := parseDefaultRoute(out); gw != "192.168.1.1" {
		t.Fatalf("gateway = %q, want 192.168.1.1", gw)
	}
	if gw := parseDefaultRoute("unreachable default\n"); gw != "" {
		t.Fatalf("gateway = %q, want empty when no via", gw)
	}
}

// Linux ping prints "rtt min/avg/max/mdev = .../... ms"; we read avg as latency
// and mdev as jitter.
func TestParsePing(t *testing.T) {
	const out = `PING 192.168.1.1 (192.168.1.1) 56(84) bytes of data.
--- 192.168.1.1 ping statistics ---
5 packets transmitted, 5 received, 0% packet loss, time 4006ms
rtt min/avg/max/mdev = 8.123/12.400/20.050/3.000 ms`
	avg, jitter, err := parsePing(out)
	if err != nil || avg != 12.400 || jitter != 3.000 {
		t.Fatalf("got avg=%v jitter=%v err=%v; want 12.4 / 3.0 / nil", avg, jitter, err)
	}
	if _, _, err := parsePing("no summary here\n"); err == nil {
		t.Fatal("expected error when no summary line present")
	}
}

// Current finds the ACTIVE network from a scan and enriches it with latency and
// jitter measured by pinging the default-route gateway.
func TestCurrentPingsGateway(t *testing.T) {
	const scan = `no:Neighbor:AA\:BB\:CC\:DD\:EE\:02:40:2412:1:WPA2
yes:HomeWiFi:AA\:BB\:CC\:DD\:EE\:01:78:5180:36:WPA2`
	const route = "default via 192.168.1.1 dev wlan0 proto dhcp metric 600\n"
	const ping = "rtt min/avg/max/mdev = 8.0/12.4/20.0/3.0 ms\n"
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch name {
		case "nmcli":
			return []byte(scan), nil
		case "ip":
			return []byte(route), nil
		case "ping":
			if args[len(args)-1] != "192.168.1.1" {
				return nil, fmt.Errorf("ping host = %v, want 192.168.1.1", args)
			}
			return []byte(ping), nil
		default:
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
	}}
	p := newWithRunner(r)
	cur, err := p.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cur == nil || cur.SSID != "HomeWiFi" {
		t.Fatalf("Current = %+v, want HomeWiFi", cur)
	}
	if cur.LatencyMS != 12.4 || cur.JitterMS != 3.0 {
		t.Fatalf("latency=%v jitter=%v, want 12.4 / 3.0", cur.LatencyMS, cur.JitterMS)
	}
}

// With no ACTIVE network in the scan, Current reports not-connected (nil).
func TestCurrentNilWhenDisconnected(t *testing.T) {
	const scan = `no:Neighbor:AA\:BB\:CC\:DD\:EE\:02:40:2412:1:WPA2`
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		return []byte(scan), nil
	}}
	p := newWithRunner(r)
	cur, err := p.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cur != nil {
		t.Fatalf("Current = %+v, want nil when not connected", cur)
	}
}

// Connect brings up the named saved connection.
func TestConnectRunsNmcliConUp(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		want := []string{"con", "up", "id", "HomeWiFi"}
		if name != "nmcli" || strings.Join(args, " ") != strings.Join(want, " ") {
			return nil, fmt.Errorf("got %s %v, want nmcli %v", name, args, want)
		}
		return []byte("Connection successfully activated\n"), nil
	}}
	if err := newWithRunner(r).Connect(context.Background(), "HomeWiFi"); err != nil {
		t.Fatalf("Connect: %v", err)
	}
}

// A flag-like SSID is rejected before any command runs.
func TestConnectRejectsFlagLikeSSID(t *testing.T) {
	called := false
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		called = true
		return nil, nil
	}}
	if err := newWithRunner(r).Connect(context.Background(), "-x"); err == nil {
		t.Fatal("expected rejection of SSID starting with '-'")
	}
	if called {
		t.Fatal("runner must not run for a rejected SSID")
	}
}

// A failed activation surfaces the command's error.
func TestConnectWrapsError(t *testing.T) {
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		return nil, fmt.Errorf("Error: unknown connection 'HomeWiFi'")
	}}
	err := newWithRunner(r).Connect(context.Background(), "HomeWiFi")
	if err == nil || !strings.Contains(err.Error(), "unknown connection") {
		t.Fatalf("got %v, want wrapped activation error", err)
	}
}
