// Package speedtest measures real download throughput of the active internet
// connection. It is platform-independent (just an HTTP download), so it lives
// outside the OS-specific provider layer and is usable everywhere.
//
// It can only measure the network you are currently connected to — you cannot
// throughput-test a network you are not associated with.
package speedtest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// chunkURL is Cloudflare's public speed-test endpoint, requesting a 25 MB chunk
// of zero bytes from a nearby edge (no API key, no data sent). The endpoint
// rejects requests much larger than ~100 MB, so we loop fixed chunks instead of
// asking for one huge file.
const chunkURL = "https://speed.cloudflare.com/__down?bytes=25000000"

const (
	targetWindow = 8 * time.Second // stop sampling once we've measured this long
	maxBytes     = 250_000_000     // hard cap on data used, for very fast links
	serverName   = "speed.cloudflare.com"
)

// Result is a single download measurement.
type Result struct {
	DownloadMbps float64       `json:"download_mbps"`
	Bytes        int64         `json:"bytes"`
	Duration     time.Duration `json:"duration"`
	Server       string        `json:"server"`
}

// Download streams 25 MB chunks back-to-back (reusing the connection) until the
// target window elapses, the byte cap is hit, or ctx expires, then reports
// throughput from the total transferred. Fast links measure a lot of data in the
// window; slow links measure whatever they managed.
func Download(ctx context.Context) (Result, error) {
	start := time.Now()
	var total int64
	var lastErr error
	for time.Since(start) < targetWindow && total < maxBytes {
		if ctx.Err() != nil {
			break
		}
		n, err := streamChunk(ctx)
		total += n
		if err != nil {
			lastErr = err
			break
		}
	}
	dur := time.Since(start)

	if total == 0 {
		if lastErr != nil {
			return Result{}, lastErr
		}
		return Result{}, fmt.Errorf("no data transferred (no connectivity?)")
	}
	return Result{
		DownloadMbps: mbps(total, dur),
		Bytes:        total,
		Duration:     dur,
		Server:       serverName,
	}, nil
}

// streamChunk downloads one chunk and returns the bytes transferred.
func streamChunk(ctx context.Context) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, chunkURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("speed test request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("speed test server returned %s", resp.Status)
	}
	return io.Copy(io.Discard, resp.Body) // partial on ctx cancel; counted anyway
}

// mbps converts bytes over a duration into megabits per second.
func mbps(bytes int64, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(bytes) * 8 / d.Seconds() / 1e6
}
