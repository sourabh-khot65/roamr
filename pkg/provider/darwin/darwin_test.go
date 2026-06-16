//go:build darwin

package darwin

import "testing"

func TestParsePing(t *testing.T) {
	const out = `PING 192.168.1.1 (192.168.1.1): 56 data bytes
64 bytes from 192.168.1.1: icmp_seq=0 ttl=64 time=11.0 ms
--- 192.168.1.1 ping statistics ---
5 packets transmitted, 5 packets received, 0.0% packet loss
round-trip min/avg/max/stddev = 11.1/12.4/14.2/1.0 ms`
	avg, jitter, err := parsePing(out)
	if err != nil {
		t.Fatal(err)
	}
	if avg != 12.4 || jitter != 1.0 {
		t.Fatalf("got avg=%v jitter=%v, want 12.4 / 1.0", avg, jitter)
	}
}

func TestParsePingNoSummary(t *testing.T) {
	if _, _, err := parsePing("request timeout for icmp_seq 0\n"); err == nil {
		t.Fatal("expected error when no summary line present")
	}
}

// Even with packet loss, ping still prints a usable summary line; we must parse
// it (pingStats deliberately ignores ping's non-zero exit on loss).
func TestParsePingWithPacketLoss(t *testing.T) {
	const out = `--- 192.168.0.1 ping statistics ---
5 packets transmitted, 3 packets received, 40.0% packet loss
round-trip min/avg/max/stddev = 8.0/10.5/15.0/2.4 ms`
	avg, jitter, err := parsePing(out)
	if err != nil || avg != 10.5 || jitter != 2.4 {
		t.Fatalf("got avg=%v jitter=%v err=%v; want 10.5 / 2.4 / nil", avg, jitter, err)
	}
}

func TestParseGateway(t *testing.T) {
	const out = `   route to: default
destination: default
       mask: default
    gateway: 192.168.1.1
  interface: en0`
	gw, err := parseGateway(out)
	if err != nil || gw != "192.168.1.1" {
		t.Fatalf("got %q, %v; want 192.168.1.1", gw, err)
	}
}

func TestParsePreferredNetworks(t *testing.T) {
	const out = "Preferred networks on en0:\n\tHomeWiFi\n\tOffice-Guest\n\tCafe WiFi\n"
	got := parsePreferredNetworks(out)
	want := []string{"HomeWiFi", "Office-Guest", "Cafe WiFi"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestParseWifiDevice(t *testing.T) {
	const out = `Hardware Port: Ethernet
Device: en1
Ethernet Address: ...

Hardware Port: Wi-Fi
Device: en0
Ethernet Address: ...`
	dev, err := parseWifiDevice(out)
	if err != nil || dev != "en0" {
		t.Fatalf("got %q, %v; want en0", dev, err)
	}
}
