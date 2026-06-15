// Package render turns a Recommendation into user-facing output. Keeping
// presentation separate from the engine means we can add formats (json, plain,
// a future GUI) without touching scoring logic.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/nonstopio/roamr/pkg/model"
)

// Table prints a human-friendly ranked list with a headline recommendation.
func Table(w io.Writer, rec *model.Recommendation, showWhy bool) {
	if rec == nil || len(rec.Networks) == 0 {
		fmt.Fprintln(w, "No known networks are visible here.")
		return
	}

	best := rec.Best
	if rec.Current != nil && rec.Current == best {
		fmt.Fprintf(w, "✓ You're on %s — already the best here.\n\n", best.Network.SSID)
	} else {
		fmt.Fprintf(w, "→ %s is your best bet here.\n\n", best.Network.SSID)
	}

	for _, r := range rec.Networks {
		marker := "  "
		if r.Network.Current {
			marker = "* "
		}
		fmt.Fprintf(w, "%s%-14s %s %3d%%  %-6s %-9s  score %d\n",
			marker, r.Network.SSID, bars(r.Network.SignalPct()), r.Network.SignalPct(),
			bandLabel(r.Network.Band), phyLabel(r.Network.PHYMode), r.Score.Value)
		if showWhy {
			for _, reason := range r.Score.Reasons {
				fmt.Fprintf(w, "      - %s\n", reason.Text)
			}
		}
	}
}

// JSON prints the recommendation as machine-readable output.
func JSON(w io.Writer, rec *model.Recommendation) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rec)
}

func bars(pct int) string {
	const n = 5
	filled := (pct*n + 50) / 100
	return strings.Repeat("▀", filled) + strings.Repeat("▁", n-filled)
}

func bandLabel(b model.Band) string {
	if b == model.BandUnknown {
		return "?"
	}
	return string(b)
}

func phyLabel(phy string) string {
	if phy == "" {
		return "?"
	}
	return strings.TrimPrefix(phy, "802.11")
}
