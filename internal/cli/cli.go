// Package cli wires command-line input to the engine. It deliberately uses the
// standard library only (no framework) for the v1 scaffold; swapping in Cobra
// later is a localized change. See docs/adr/0003-cli-framework.md.
package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/sourabh-khot65/roamr/internal/render"
	"github.com/sourabh-khot65/roamr/pkg/engine"
	"github.com/sourabh-khot65/roamr/pkg/provider"
	"github.com/sourabh-khot65/roamr/pkg/provider/mock"
)

// cmdTimeout bounds every command so a wedged OS WiFi call cannot hang roamr.
const cmdTimeout = 15 * time.Second

const usage = `roamr — find the best WiFi network for where you are

Usage:
  roamr [flags]            recommend the best known network here (default)
  roamr current            diagnose the network you're on now
  roamr list               list known networks and their scores
  roamr watch              sample continuously; suggest switches only when durable
  roamr speedtest          measure real download speed of the current network
  roamr connect <ssid>     switch to a network

Flags:
  --why         explain the reasons behind each score
  --json        machine-readable output
  --demo        use built-in demo data (no WiFi hardware needed)
  --interval D  (watch) sample period, e.g. 10s (default 5s)
  --version     print the roamr version
`

// Run executes the CLI and returns a process exit code. version is the
// build-stamped release string, surfaced by `roamr --version`.
func Run(args []string, version string) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			fmt.Print(usage)
			return 0
		case "-v", "--version", "version":
			fmt.Printf("roamr %s\n", version)
			return 0
		case "current":
			return cmdCurrent(args[1:])
		case "list":
			return cmdList(args[1:])
		case "watch":
			return cmdWatch(args[1:])
		case "speedtest", "speed":
			return cmdSpeedtest(args[1:])
		case "connect":
			return cmdConnect(args[1:])
		}
	}
	return cmdRecommend(args)
}

type commonFlags struct {
	why, json, demo bool
}

func parseCommon(name string, args []string) (commonFlags, []string) {
	var f commonFlags
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.BoolVar(&f.why, "why", false, "explain each score")
	fs.BoolVar(&f.json, "json", false, "machine-readable output")
	fs.BoolVar(&f.demo, "demo", false, "use built-in demo data")
	_ = fs.Parse(args)
	return f, fs.Args()
}

func pick(demo bool) provider.NetworkProvider {
	if demo {
		return mock.New()
	}
	return provider.Default()
}

func cmdRecommend(args []string) int {
	f, _ := parseCommon("roamr", args)
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	rec, err := engine.Recommend(ctx, pick(f.demo))
	if err != nil {
		return fail(err)
	}
	if f.json {
		_ = render.JSON(os.Stdout, rec)
		return 0
	}
	render.Table(os.Stdout, rec, f.why)
	return 0
}

func cmdList(args []string) int {
	// Same data as recommend for now; reserved for richer saved-network detail.
	return cmdRecommend(args)
}

func cmdCurrent(args []string) int {
	f, _ := parseCommon("roamr current", args)
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	cur, err := pick(f.demo).Current(ctx)
	if err != nil {
		return fail(err)
	}
	if f.json {
		_ = render.CurrentJSON(os.Stdout, cur)
		return 0
	}
	if cur == nil {
		fmt.Println("Not connected to any WiFi network.")
		return 0
	}
	fmt.Printf("%s  %d%%  %s  %s  latency %.0fms jitter %.1fms\n",
		cur.SSID, cur.SignalPct(), cur.Band, cur.PHYMode, cur.LatencyMS, cur.JitterMS)
	return 0
}

func cmdConnect(args []string) int {
	f, rest := parseCommon("roamr connect", args)
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "usage: roamr connect <ssid>")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if err := pick(f.demo).Connect(ctx, rest[0]); err != nil {
		return fail(err)
	}
	fmt.Printf("Connecting to %s…\n", rest[0])
	return 0
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "roamr:", err)
	return 1
}
