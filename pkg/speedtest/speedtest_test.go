package speedtest

import (
	"testing"
	"time"
)

func TestMbps(t *testing.T) {
	cases := []struct {
		bytes int64
		dur   time.Duration
		want  float64
	}{
		{12_500_000, time.Second, 100},  // 12.5 MB/s = 100 Mbps
		{1_000_000, 2 * time.Second, 4}, // 1 MB over 2s = 4 Mbps
		{0, time.Second, 0},
		{1000, 0, 0}, // guard against divide-by-zero
	}
	for _, c := range cases {
		if got := mbps(c.bytes, c.dur); got != c.want {
			t.Errorf("mbps(%d, %s) = %v, want %v", c.bytes, c.dur, got, c.want)
		}
	}
}
