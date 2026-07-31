// Package darwin implements the NetworkProvider for macOS.
//
// macOS 14.4+ removed the `airport` tool and redacts BSSIDs from `wdutil`, so
// real scan data requires a Developer-ID-signed, notarized CoreWLAN helper with
// Location Services permission. We get this via github.com/jaisonerick/macwifi,
// which embeds its own signed helper — so roamr needs no Apple Developer account
// of its own to function. See docs/adr/0002-macos-scanning-via-macwifi.md.
//
// Live latency/jitter for the current network come from pinging the default
// gateway (`route` + `ping`), which is non-disruptive.

//go:build darwin

package darwin

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/jaisonerick/macwifi"
	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider/internal/sys"
)

type Provider struct {
	run     sys.Runner
	mu      sync.Mutex
	scan    []macwifi.Network
	scanned bool
	dev     string
	devErr  error
	devDone bool
}

func New() *Provider { return &Provider{run: sys.Exec{}} }

// newWithRunner builds a Provider over an injected Runner, so tests can drive the
// orchestration with scripted command output instead of a real radio.
func newWithRunner(r sys.Runner) *Provider { return &Provider{run: r} }

// device returns the Wi-Fi BSD device name (e.g. en0), cached for the lifetime
// of this provider so a single command does not re-run networksetup repeatedly.
func (p *Provider) device(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.devDone {
		return p.dev, p.devErr
	}
	out, err := p.run.Run(ctx, "networksetup", "-listallhardwareports")
	if err != nil {
		p.devErr = err
	} else {
		p.dev, p.devErr = parseWifiDevice(string(out))
	}
	p.devDone = true
	return p.dev, p.devErr
}

// scanLocked performs a live scan and updates the cache. Caller holds p.mu.
func (p *Provider) scanLocked(ctx context.Context) ([]macwifi.Network, error) {
	nets, err := macwifi.Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("scan failed (is Location permission granted?): %w", err)
	}
	p.scan, p.scanned = nets, true
	return nets, nil
}

// scanFresh always takes a live scan. Scan calls it, so each watch tick (which
// calls Scan once) reflects the current radio rather than a frozen snapshot —
// the Sampler reuses one provider across ticks.
func (p *Provider) scanFresh(ctx context.Context) ([]macwifi.Network, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.scanLocked(ctx)
}

// scanCached reuses the most recent scan when one exists, else takes a fresh
// one. Current uses it so that within a single Recommend (Scan then Current) we
// do not spawn the signed helper — or trigger the Location prompt — twice.
func (p *Provider) scanCached(ctx context.Context) ([]macwifi.Network, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.scanned {
		return p.scan, nil
	}
	return p.scanLocked(ctx)
}

func (p *Provider) Scan(ctx context.Context) ([]model.Network, error) {
	nets, err := p.scanFresh(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.Network, 0, len(nets))
	for _, n := range nets {
		// macwifi includes saved-but-out-of-range networks (preferred list)
		// with no BSSID and zero signal. Those are not physically reachable
		// here, so they must not enter the ranking.
		if n.BSSID == "" {
			continue
		}
		out = append(out, toModel(n))
	}
	return out, nil
}

// KnownNetworks reads the authoritative preferred-networks list from
// networksetup. macwifi's per-network Saved flag proved unreliable (it marked
// transient hotspots as saved), so we do not trust it.
func (p *Provider) KnownNetworks(ctx context.Context) ([]model.SavedNetwork, error) {
	dev, err := p.device(ctx)
	if err != nil {
		return nil, err
	}
	out, err := p.run.Run(ctx, "networksetup", "-listpreferredwirelessnetworks", dev)
	if err != nil {
		return nil, err
	}
	var res []model.SavedNetwork
	for _, ssid := range parsePreferredNetworks(string(out)) {
		res = append(res, model.SavedNetwork{SSID: ssid})
	}
	return res, nil
}

// Current returns the connected network (from macwifi's Current flag — the only
// Location-permitted source on modern macOS), enriched with live gateway
// latency/jitter.
func (p *Provider) Current(ctx context.Context) (*model.Network, error) {
	nets, err := p.scanCached(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nets {
		if !n.Current {
			continue
		}
		cur := toModel(n)
		if gw := p.gateway(ctx); gw != "" {
			if avg, jitter, err := p.pingStats(ctx, gw); err == nil {
				cur.LatencyMS, cur.JitterMS = avg, jitter
			}
		}
		return &cur, nil
	}
	return nil, nil // not connected
}

func (p *Provider) Connect(ctx context.Context, ssid string) error {
	// Reject an SSID that could be misread as a networksetup flag.
	if strings.HasPrefix(ssid, "-") {
		return fmt.Errorf("refusing SSID that starts with '-': %q", ssid)
	}
	dev, err := p.device(ctx)
	if err != nil {
		return err
	}
	// Deliberately do NOT pass the password on the command line — argv is
	// readable by other local processes (ps). For a network already in the
	// preferred list, macOS connects using the stored Keychain credential.
	out, err := p.run.Run(ctx, "networksetup", "-setairportnetwork", dev, ssid)
	if err != nil {
		return fmt.Errorf("networksetup -setairportnetwork %q: %w", ssid, err)
	}
	// networksetup exits 0 even when the join fails, printing the reason on
	// stdout (e.g. "Could not find network X."). A successful join prints
	// nothing, so any output is an error.
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("could not join %q: %s", ssid, msg)
	}
	return nil
}

func (p *Provider) Capabilities() model.Capabilities {
	return model.Capabilities{
		Scan: true, KnownNetworks: true, CurrentLink: true, Connect: true,
		ChannelUtil:     true,
		PHYMode:         false, // macwifi v1.0.0 does not report PHY mode
		NeedsPermission: true,
		Notes:           "macOS needs Location permission; BSSIDs read via signed helper (macwifi).",
	}
}

// toModel maps a macwifi network to roamr's model. Saved is left unset — it
// comes from networksetup (KnownNetworks), which is authoritative. Current uses
// macwifi's flag, the only Location-permitted source on modern macOS (the
// networksetup/ipconfig equivalents are broken or redacted on Sonoma+).
func toModel(n macwifi.Network) model.Network {
	return model.Network{
		SSID: n.SSID, BSSID: n.BSSID, RSSI: n.RSSI,
		Band: toBand(n.ChannelBand), Channel: n.Channel,
		PHYMode: n.PHYMode, Security: n.Security.String(),
		Current: n.Current,
	}
}

func toBand(b macwifi.Band) model.Band {
	switch b {
	case macwifi.Band24GHz:
		return model.Band24
	case macwifi.Band5GHz:
		return model.Band5
	case macwifi.Band6GHz:
		return model.Band6
	default:
		return model.BandUnknown
	}
}

// gateway returns the IP to ping for link-quality: the Wi-Fi interface's own
// DHCP router. We query that interface directly (`ipconfig getoption <dev>
// router`) rather than the system default route, because a VPN (utun*) often
// owns the default route and has no pingable gateway IP — and because the local
// router hop is what actually reflects WiFi quality. Falls back to the default
// route's gateway if the interface has none.
func (p *Provider) gateway(ctx context.Context) string {
	if dev, err := p.device(ctx); err == nil {
		if out, err := p.run.Run(ctx, "ipconfig", "getoption", dev, "router"); err == nil {
			if gw := strings.TrimSpace(string(out)); gw != "" {
				return gw
			}
		}
	}
	if out, err := p.run.Run(ctx, "route", "-n", "get", "default"); err == nil {
		if gw, err := parseGateway(string(out)); err == nil {
			return gw
		}
	}
	return ""
}

// parsePreferredNetworks extracts SSIDs from `networksetup
// -listpreferredwirelessnetworks`, whose output is a header line followed by
// one tab-indented SSID per line.
func parsePreferredNetworks(out string) []string {
	var names []string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "\t") {
			continue // skip the "Preferred networks on enX:" header
		}
		// Strip only the single leading tab indent; preserve any spaces that
		// are genuinely part of the SSID.
		if ssid := strings.TrimRight(strings.TrimPrefix(line, "\t"), "\r"); ssid != "" {
			names = append(names, ssid)
		}
	}
	return names
}

func parseGateway(out string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "gateway:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "gateway:")), nil
		}
	}
	return "", fmt.Errorf("no default gateway found")
}

// pingStats sends 5 ICMP echoes and parses the round-trip summary line:
//
//	round-trip min/avg/max/stddev = 11.1/12.4/14.2/1.0 ms
//
// returning avg (latency) and stddev (jitter) in milliseconds.
func (p *Provider) pingStats(ctx context.Context, host string) (avg, jitter float64, err error) {
	// Ignore ping's exit status: it returns non-zero when ANY packet is lost,
	// but the round-trip summary line is still printed and usable. Occasional
	// loss on real Wi-Fi should not throw away a valid latency reading.
	out, _ := p.run.Run(ctx, "ping", "-c", "5", "-t", "5", host)
	return parsePing(string(out))
}

func parsePing(out string) (avg, jitter float64, err error) {
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "min/avg/max") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			break
		}
		fields := strings.Fields(strings.TrimSpace(line[eq+1:])) // "11.1/12.4/14.2/1.0 ms"
		if len(fields) == 0 {
			break
		}
		parts := strings.Split(fields[0], "/")
		if len(parts) < 4 {
			break
		}
		avg, _ = strconv.ParseFloat(parts[1], 64)
		jitter, _ = strconv.ParseFloat(parts[3], 64)
		return avg, jitter, nil
	}
	return 0, 0, fmt.Errorf("could not parse ping output")
}

func parseWifiDevice(out string) (string, error) {
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if strings.Contains(line, "Hardware Port: Wi-Fi") && i+1 < len(lines) {
			dev := strings.TrimSpace(strings.TrimPrefix(lines[i+1], "Device:"))
			if dev != "" {
				return dev, nil
			}
		}
	}
	return "", fmt.Errorf("no Wi-Fi device found")
}
