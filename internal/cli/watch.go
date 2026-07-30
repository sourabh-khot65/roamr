package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/sourabh-khot65/roamr/internal/render"
	"github.com/sourabh-khot65/roamr/pkg/engine"
)

// cmdWatch samples continuously and only suggests switching when a network is
// durably better. The smoothing, ranking and durable-switch logic all live in
// engine.Sampler; this command owns only the loop and how a tick is printed.
func cmdWatch(args []string) int {
	fs := flag.NewFlagSet("roamr watch", flag.ContinueOnError)
	interval := fs.Duration("interval", 5*time.Second, "time between samples")
	samples := fs.Int("samples", 0, "stop after N samples (0 = run until Ctrl-C)")
	demo := fs.Bool("demo", false, "use built-in demo data")
	asJSON := fs.Bool("json", false, "emit newline-delimited JSON events")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *interval < time.Second {
		*interval = time.Second
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// The JSON stream is machine-readable: no human header, and stopping on
	// Ctrl-C is silent (the consumer sees the pipe close).
	if !*asJSON {
		fmt.Printf("roamr watch — sampling every %s (Ctrl-C to stop)\n", *interval)
	}

	// One Sampler, one provider, across every tick — so a provider's scan cache
	// works tick-to-tick instead of being discarded each sample.
	s := engine.NewSampler(pick(*demo), engine.SamplerOpts{})
	w := &watcher{json: *asJSON}

	n := 1
	w.tick(ctx, s, n)
	if *samples > 0 && n >= *samples {
		return 0
	}
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if !*asJSON {
				fmt.Println("\nstopped.")
			}
			return 0
		case <-ticker.C:
			n++
			w.tick(ctx, s, n)
			if *samples > 0 && n >= *samples {
				return 0
			}
		}
	}
}

// watcher holds only presentation state: which SSID we last alerted on, so the
// switch suggestion prints once per durable change rather than every tick.
type watcher struct {
	json    bool   // emit JSON events instead of the human line
	alerted string // SSID we last raised a switch alert for ("" = none)
}

func (w *watcher) tick(ctx context.Context, s *engine.Sampler, seq int) {
	cctx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()

	sample, err := s.Next(cctx)
	if w.json {
		if err != nil {
			_ = render.WriteEvent(os.Stdout, render.ScanErrorEvent(seq, err))
			return
		}
		// An empty scan is a valid tick (no known networks in range); the
		// consumer sees best/current null and an empty networks list.
		_ = render.WriteEvent(os.Stdout, render.TickEvent(seq, sample))
		return
	}
	if err != nil {
		fmt.Printf("%s  scan error: %v\n", clock(), err)
		return
	}
	if len(sample.Networks) == 0 {
		fmt.Printf("%s  no known networks in range\n", clock())
		return
	}

	best := sample.Best
	sw := sample.Switch

	curLabel := "—"
	if sample.Current != nil {
		curLabel = fmt.Sprintf("%s (%.0f)", sample.Current.Network.SSID, sample.Current.Smoothed)
	}
	// Hint while a challenger is building toward, but has not yet reached, the
	// durability threshold.
	note := ""
	if sample.Current != nil && best.Network.SSID != sample.Current.Network.SSID && sw.Streak > 0 && !sw.Durable {
		note = fmt.Sprintf("  (candidate %d/%d)", sw.Streak, sw.NeedTicks)
	}
	fmt.Printf("%s  on %-22s  best %s (%.0f)%s\n", clock(), curLabel, best.Network.SSID, best.Smoothed, note)

	// Raise an alert once per durable change; clear it when we settle back.
	if sw.Durable && w.alerted != best.Network.SSID {
		fmt.Printf("   ⚠ SWITCH suggested: %s has been clearly better for %d samples\n", best.Network.SSID, sw.Streak)
		w.alerted = best.Network.SSID
	} else if !sw.Durable && w.alerted != "" {
		fmt.Printf("   ✓ settled — %s is fine again\n", curLabel)
		w.alerted = ""
	}
}

func clock() string { return time.Now().Format("15:04:05") }
