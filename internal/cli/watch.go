package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"time"

	"github.com/nonstopio/roamr/pkg/engine"
)

// watchDurableTicks is how many consecutive samples a challenger must lead by
// the switch margin before watch suggests moving — temporal hysteresis on top
// of the score-margin hysteresis, so a brief blip never raises an alert.
const watchDurableTicks = 3

// emaAlpha weights the newest sample when smoothing each network's score over
// time. Lower = smoother/slower; 0.4 reacts in a few samples while damping the
// per-scan noise and 2.4/5GHz band-steering jitter.
const emaAlpha = 0.4

// cmdWatch samples continuously, smooths scores, and only suggests switching
// when a network is durably better. Runs until Ctrl-C.
func cmdWatch(args []string) int {
	fs := flag.NewFlagSet("roamr watch", flag.ContinueOnError)
	interval := fs.Duration("interval", 5*time.Second, "time between samples")
	samples := fs.Int("samples", 0, "stop after N samples (0 = run until Ctrl-C)")
	demo := fs.Bool("demo", false, "use built-in demo data")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *interval < time.Second {
		*interval = time.Second
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Printf("roamr watch — sampling every %s (Ctrl-C to stop)\n", *interval)

	w := &watcher{ema: map[string]float64{}}
	n := 1
	w.sample(ctx, *demo) // first sample immediately
	if *samples > 0 && n >= *samples {
		return 0
	}
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nstopped.")
			return 0
		case <-ticker.C:
			w.sample(ctx, *demo)
			n++
			if *samples > 0 && n >= *samples {
				return 0
			}
		}
	}
}

type watcher struct {
	ema     map[string]float64 // smoothed score per SSID
	streak  int                // consecutive ticks a challenger has led durably
	alerted string             // SSID we last raised a switch alert for ("" = none)
}

func (w *watcher) sample(ctx context.Context, demo bool) {
	cctx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()

	rec, err := engine.Recommend(cctx, pick(demo))
	if err != nil {
		fmt.Printf("%s  scan error: %v\n", clock(), err)
		return
	}
	if len(rec.Networks) == 0 {
		fmt.Printf("%s  no known networks in range\n", clock())
		return
	}

	// Smooth each network's score, then rank on the smoothed value.
	type row struct {
		ssid    string
		val     float64
		current bool
	}
	var rows []row
	for _, r := range rec.Networks {
		s := float64(r.Score.Value)
		if prev, ok := w.ema[r.Network.SSID]; ok {
			w.ema[r.Network.SSID] = emaAlpha*s + (1-emaAlpha)*prev
		} else {
			w.ema[r.Network.SSID] = s
		}
		rows = append(rows, row{r.Network.SSID, w.ema[r.Network.SSID], r.Network.Current})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].val > rows[j].val })

	best := rows[0]
	var cur *row
	for i := range rows {
		if rows[i].current {
			cur = &rows[i]
			break
		}
	}

	// Durable-switch detection on smoothed scores.
	durable := false
	switch {
	case cur == nil:
		durable = true // disconnected
	case best.ssid == cur.ssid:
		w.streak = 0
	case best.val-cur.val >= engine.SwitchMargin:
		w.streak++
		durable = w.streak >= watchDurableTicks
	default:
		w.streak = 0
	}

	// One status line per sample, with a hint while a challenger is building
	// toward (but has not yet reached) the durability threshold.
	curLabel := "—"
	if cur != nil {
		curLabel = fmt.Sprintf("%s (%.0f)", cur.ssid, cur.val)
	}
	note := ""
	if cur != nil && best.ssid != cur.ssid && w.streak > 0 && !durable {
		note = fmt.Sprintf("  (candidate %d/%d)", w.streak, watchDurableTicks)
	}
	fmt.Printf("%s  on %-22s  best %s (%.0f)%s\n", clock(), curLabel, best.ssid, best.val, note)

	// Raise an alert once per durable change; clear it when we settle back.
	if durable && w.alerted != best.ssid {
		fmt.Printf("   ⚠ SWITCH suggested: %s has been clearly better for %d samples\n", best.ssid, w.streak)
		w.alerted = best.ssid
	} else if !durable && w.alerted != "" {
		fmt.Printf("   ✓ settled — %s is fine again\n", curLabel)
		w.alerted = ""
	}
}

func clock() string { return time.Now().Format("15:04:05") }
