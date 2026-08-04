package windows

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// A single SSID with two BSSIDs (a band-steering AP) becomes two Networks that
// inherit the SSID's Authentication. Signal is converted from percent to dBm and
// the band is read from the explicit "Band" line.
func TestParseNetworksBandSteeredSSID(t *testing.T) {
	const out = `SSID 1 : HomeWiFi
    Authentication          : WPA2-Personal
    BSSID 1                 : aa:bb:cc:dd:ee:01
         Signal             : 90%
         Radio type         : 802.11ac
         Band               : 5 GHz
         Channel            : 36
    BSSID 2                 : aa:bb:cc:dd:ee:02
         Signal             : 55%
         Radio type         : 802.11n
         Band               : 2.4 GHz
         Channel            : 6`
	nets := parseNetworks(out)
	if len(nets) != 2 {
		t.Fatalf("got %d networks, want 2", len(nets))
	}
	a := nets[0]
	if a.SSID != "HomeWiFi" || a.BSSID != "aa:bb:cc:dd:ee:01" {
		t.Errorf("bssid0 identity = %q/%q", a.SSID, a.BSSID)
	}
	if a.RSSI != -55 { // 90/2 - 100
		t.Errorf("bssid0 RSSI = %d, want -55 (90%%)", a.RSSI)
	}
	if a.Band != model.Band5 || a.Channel != 36 || a.PHYMode != "802.11ac" {
		t.Errorf("bssid0 = %+v, want 5GHz/ch36/802.11ac", a)
	}
	if a.Security != "WPA2-Personal" {
		t.Errorf("bssid0 Security = %q, want WPA2-Personal (inherited)", a.Security)
	}
	if nets[1].Band != model.Band24 || nets[1].Security != "WPA2-Personal" {
		t.Errorf("bssid1 = %+v, want 2.4GHz / inherited auth", nets[1])
	}
}

// Open networks (empty/Open Authentication) map to Security "Open", and when the
// Band line is absent the band is inferred from the channel number.
func TestParseNetworksOpenAndInferredBand(t *testing.T) {
	const out = `SSID 1 : Cafe-Guest
    Authentication          : Open
    BSSID 1                 : aa:bb:cc:dd:ee:03
         Signal             : 40%
         Radio type         : 802.11n
         Channel            : 11`
	nets := parseNetworks(out)
	if len(nets) != 1 {
		t.Fatalf("got %d networks, want 1", len(nets))
	}
	if nets[0].Security != "Open" {
		t.Errorf("Security = %q, want Open", nets[0].Security)
	}
	if nets[0].Band != model.Band24 { // inferred from channel 11
		t.Errorf("Band = %q, want 2.4GHz inferred from channel 11", nets[0].Band)
	}
}

// Saved profiles come from the "All User Profile" / "User Profile" lines; the
// group-policy header and <None> placeholder must be ignored, and a profile
// listed twice is collapsed.
func TestParseProfiles(t *testing.T) {
	const out = `Profiles on interface Wi-Fi:

Group policy profiles (read only)
---------------------------------
    <None>

User profiles
-------------
    All User Profile     : HomeWiFi
    All User Profile     : Cafe-Guest
    All User Profile     : HomeWiFi`
	saved := parseProfiles(out)
	var got []string
	for _, s := range saved {
		got = append(got, s.SSID)
	}
	if strings.Join(got, ",") != "HomeWiFi,Cafe-Guest" {
		t.Fatalf("got %v, want [HomeWiFi Cafe-Guest] (deduped, no <None>)", got)
	}
}

// A connected interface parses into the current Network; a disconnected one
// (empty SSID) yields nil.
func TestParseInterface(t *testing.T) {
	const connected = `    State                  : connected
    SSID                   : HomeWiFi
    BSSID                  : aa:bb:cc:dd:ee:01
    Radio type             : 802.11ac
    Authentication         : WPA2-Personal
    Band                   : 5 GHz
    Channel                : 36
    Signal                 : 99%`
	n := parseInterface(connected)
	if n == nil {
		t.Fatal("parseInterface returned nil for a connected interface")
	}
	if !n.Current || n.SSID != "HomeWiFi" || n.RSSI != -51 || n.Band != model.Band5 {
		t.Errorf("current = %+v, want Current HomeWiFi / -51 dBm / 5GHz", n)
	}

	const disconnected = `    State                  : disconnected
    Radio type             : 802.11ac`
	if n := parseInterface(disconnected); n != nil {
		t.Fatalf("parseInterface = %+v, want nil when disconnected", n)
	}
}

// The gateway is the third column of the 0.0.0.0/0.0.0.0 default-route row of
// `route print -4`; on-link and other rows are skipped.
func TestParseDefaultRoute(t *testing.T) {
	const out = `===========================================================================
Active Routes:
Network Destination        Netmask          Gateway       Interface  Metric
          0.0.0.0          0.0.0.0      192.168.1.1     192.168.1.50     25
        127.0.0.0        255.0.0.0         On-link         127.0.0.1    331
===========================================================================`
	if gw := parseDefaultRoute(out); gw != "192.168.1.1" {
		t.Fatalf("gateway = %q, want 192.168.1.1", gw)
	}
	if gw := parseDefaultRoute("no default route here\n"); gw != "" {
		t.Fatalf("gateway = %q, want empty when no default route", gw)
	}
}

// Windows ping reports per-reply "time=Nms" (and "time<1ms" for sub-millisecond
// replies) but no jitter summary, so we average the replies and take their
// standard deviation as jitter.
func TestParsePing(t *testing.T) {
	const out = `Pinging 192.168.1.1 with 32 bytes of data:
Reply from 192.168.1.1: bytes=32 time=10ms TTL=64
Reply from 192.168.1.1: bytes=32 time=20ms TTL=64
Reply from 192.168.1.1: bytes=32 time<1ms TTL=64

Ping statistics for 192.168.1.1:
    Packets: Sent = 3, Received = 3, Lost = 0 (0% loss),
Approximate round trip times in milli-seconds:
    Minimum = 1ms, Maximum = 20ms, Average = 10ms`
	avg, jitter, err := parsePing(out)
	if err != nil {
		t.Fatal(err)
	}
	// samples: 10, 20, 1 -> avg 10.333..., stddev ~7.76
	if avg < 10.3 || avg > 10.4 {
		t.Errorf("avg = %v, want ~10.33 (10,20,1 averaged)", avg)
	}
	if jitter < 7.7 || jitter > 7.8 {
		t.Errorf("jitter = %v, want ~7.76 (stddev)", jitter)
	}
	if _, _, err := parsePing("no replies here\n"); err == nil {
		t.Fatal("expected error when there are no ping replies")
	}
}

// --- orchestration tests: drive the provider through a scripted sys.Runner ---

type fakeRunner struct {
	fn func(name string, args []string) ([]byte, error)
}

func (f fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	return f.fn(name, args)
}

func TestScanRunsNetshAndParses(t *testing.T) {
	const out = `SSID 1 : HomeWiFi
    Authentication          : WPA2-Personal
    BSSID 1                 : aa:bb:cc:dd:ee:01
         Signal             : 90%
         Radio type         : 802.11ac
         Band               : 5 GHz
         Channel            : 36`
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		if name != "netsh" || len(args) < 4 || args[3] != "mode=bssid" {
			return nil, fmt.Errorf("unexpected command: %s %v", name, args)
		}
		return []byte(out), nil
	}}
	nets, err := newWithRunner(r).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(nets) != 1 || nets[0].SSID != "HomeWiFi" {
		t.Fatalf("Scan returned %+v, want one HomeWiFi network", nets)
	}
}

// Current reads the connected interface and enriches it with latency/jitter from
// a ping to the default-route gateway discovered via route print.
func TestCurrentPingsGateway(t *testing.T) {
	const iface = `    State  : connected
    SSID   : HomeWiFi
    Signal : 80%
    Channel: 36
    Band   : 5 GHz`
	const route = "          0.0.0.0          0.0.0.0      192.168.1.1     192.168.1.50     25\n"
	const ping = `Reply from 192.168.1.1: bytes=32 time=10ms TTL=64
Reply from 192.168.1.1: bytes=32 time=10ms TTL=64`
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		switch name {
		case "netsh":
			return []byte(iface), nil
		case "route":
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
	cur, err := newWithRunner(r).Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cur == nil || cur.SSID != "HomeWiFi" {
		t.Fatalf("Current = %+v, want HomeWiFi", cur)
	}
	if cur.LatencyMS != 10 || cur.JitterMS != 0 {
		t.Fatalf("latency=%v jitter=%v, want 10 / 0", cur.LatencyMS, cur.JitterMS)
	}
}

// With no SSID in the interfaces output, Current reports not-connected (nil) and
// never reaches the gateway/ping steps.
func TestCurrentNilWhenDisconnected(t *testing.T) {
	const iface = `    State : disconnected`
	r := fakeRunner{fn: func(name string, args []string) ([]byte, error) {
		if name != "netsh" {
			t.Fatalf("disconnected path ran %s; should stop after interfaces", name)
		}
		return []byte(iface), nil
	}}
	cur, err := newWithRunner(r).Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cur != nil {
		t.Fatalf("Current = %+v, want nil when not connected", cur)
	}
}

// The parsers handle real captured netsh output in testdata/, not just the
// trimmed snippets the other tests use.
func TestParsesFixtures(t *testing.T) {
	networks := readFixture(t, "netsh-show-networks.txt")
	nets := parseNetworks(networks)
	if len(nets) != 3 { // HomeWiFi x2 BSSIDs + Cafe-Guest
		t.Fatalf("parseNetworks(fixture) = %d networks, want 3", len(nets))
	}
	if nets[0].SSID != "HomeWiFi" || nets[0].Band != model.Band5 || nets[0].PHYMode != "802.11ac" {
		t.Errorf("fixture net0 = %+v, want HomeWiFi/5GHz/802.11ac", nets[0])
	}
	if nets[2].SSID != "Cafe-Guest" || nets[2].Security != "Open" {
		t.Errorf("fixture net2 = %+v, want Cafe-Guest/Open", nets[2])
	}

	saved := parseProfiles(readFixture(t, "netsh-show-profiles.txt"))
	if len(saved) != 3 {
		t.Fatalf("parseProfiles(fixture) = %d profiles, want 3", len(saved))
	}

	cur := parseInterface(readFixture(t, "netsh-show-interfaces.txt"))
	if cur == nil || cur.SSID != "HomeWiFi" || cur.Channel != 36 {
		t.Fatalf("parseInterface(fixture) = %+v, want HomeWiFi on channel 36", cur)
	}
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(b)
}
