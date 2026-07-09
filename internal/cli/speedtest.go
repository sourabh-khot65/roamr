package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/sourabh-khot65/roamr/pkg/speedtest"
)

// speedtestTimeout bounds the download window; fast links finish early.
const speedtestTimeout = 18 * time.Second

// cmdSpeedtest measures real download throughput of the current connection.
func cmdSpeedtest(args []string) int {
	fs := flag.NewFlagSet("roamr speedtest", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "machine-readable output")
	demo := fs.Bool("demo", false, "use built-in demo data")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	// Label the result with the network we're on (best-effort; non-fatal).
	ssid := currentSSID(*demo)

	var res speedtest.Result
	var err error
	if *demo {
		res = speedtest.Result{DownloadMbps: 92.4, Bytes: 36_700_000, Duration: 3100 * time.Millisecond, Server: "demo"}
	} else {
		if ssid != "" {
			fmt.Printf("Testing download speed on %s…\n", ssid)
		} else {
			fmt.Println("Testing download speed…")
		}
		ctx, cancel := context.WithTimeout(context.Background(), speedtestTimeout)
		defer cancel()
		res, err = speedtest.Download(ctx)
	}
	if err != nil {
		return fail(err)
	}

	if *asJSON {
		out := struct {
			SSID string `json:"ssid"`
			speedtest.Result
		}{SSID: ssid, Result: res}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return 0
	}

	label := ssid
	if label == "" {
		label = "current network"
	}
	fmt.Printf("%s: %.1f Mbps down  (%.0f MB in %.1fs, via %s)\n",
		label, res.DownloadMbps, float64(res.Bytes)/1e6, res.Duration.Seconds(), res.Server)
	return 0
}

// currentSSID returns the name of the connected network, or "" if unknown.
func currentSSID(demo bool) string {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if cur, err := pick(demo).Current(ctx); err == nil && cur != nil {
		return cur.SSID
	}
	return ""
}
