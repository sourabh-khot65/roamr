// Package render turns a Recommendation into user-facing output. Keeping
// presentation separate from the engine means we can add formats (json, plain,
// a future GUI) without touching scoring logic.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/sourabh-khot65/roamr/pkg/model"
)

// Table prints a human-friendly ranked list with a headline recommendation.
func Table(w io.Writer, rec *model.Recommendation, showWhy bool) {
	if rec == nil || len(rec.Networks) == 0 {
		fmt.Fprintln(w, "No known networks are visible here.")
		return
	}

	switch {
	case rec.Current != nil && !rec.ShouldSwitch:
		// On a network that's the best, or close enough that switching isn't
		// worth it (hysteresis) — stay put.
		if rec.Best != nil && rec.Best.Network.SSID != rec.Current.Network.SSID {
			fmt.Fprintf(w, "✓ Stay on %s — nothing meaningfully better here.\n\n", rec.Current.Network.SSID)
		} else {
			fmt.Fprintf(w, "✓ You're on %s — the best here.\n\n", rec.Current.Network.SSID)
		}
	case rec.Best != nil:
		fmt.Fprintf(w, "→ Switch to %s — clearly better here.\n\n", rec.Best.Network.SSID)
	}

	const ssidW = 20
	for _, r := range rec.Networks {
		marker := "  "
		if r.Network.Current {
			marker = "▸ "
		}
		fmt.Fprintf(w, "%s%-*s  %s %3d%%  %-6s %-4s  score %3d\n",
			marker, ssidW, truncate(r.Network.SSID, ssidW),
			bars(r.Network.SignalPct()), r.Network.SignalPct(),
			bandLabel(r.Network.Band), phyLabel(r.Network.PHYMode), r.Score.Value)
		if showWhy {
			for _, reason := range r.Score.Reasons {
				fmt.Fprintf(w, "      - %s\n", reason.Text)
			}
		}
	}
}

// truncate shortens s to at most n runes, using a trailing ellipsis. Width is
// counted in runes so multibyte SSIDs do not break column alignment.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

// JSON prints the recommendation as machine-readable output.
func JSON(w io.Writer, rec *model.Recommendation) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rec)
}

// CurrentJSON prints the network you're on as machine-readable output. A nil
// network (not connected) encodes as JSON null so `roamr current --json` is
// always parseable.
func CurrentJSON(w io.Writer, cur *model.Network) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(cur)
}

func bars(pct int) string {
	const n = 5
	filled := (pct*n + 50) / 100
	if filled < 0 {
		filled = 0
	}
	if filled > n {
		filled = n
	}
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
