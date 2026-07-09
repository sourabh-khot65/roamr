// Package engine is roamr's OS-agnostic orchestrator. It pulls data from a
// NetworkProvider, enriches it (congestion, current-link metrics), scores every
// known+visible network, and returns a ranked Recommendation. It is the single
// entry point any frontend (CLI today, GUI/daemon later) calls.
package engine

import (
	"context"
	"sort"

	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider"
	"github.com/sourabh-khot65/roamr/pkg/score"
)

// SwitchMargin is how many score points a challenger must beat the current
// network by before roamr advises switching. Below this, the two are treated as
// equivalent and we stay put — this is the hysteresis that stops the
// recommendation flapping on per-scan signal noise.
const SwitchMargin = 8

// Recommend scans, filters to saved networks, scores them and ranks best-first.
func Recommend(ctx context.Context, p provider.NetworkProvider) (*model.Recommendation, error) {
	caps := p.Capabilities()

	scan, err := p.Scan(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := p.KnownNetworks(ctx)
	if err != nil {
		return nil, err
	}
	current, _ := p.Current(ctx) // best-effort; nil if disconnected

	congestion := channelCounts(scan)
	savedSet := make(map[string]bool, len(saved))
	for _, s := range saved {
		savedSet[s.SSID] = true
	}

	// A band-steering AP can broadcast one SSID on two radios, so the scan may
	// hold several entries per SSID. You connect to an SSID, not a BSSID, so we
	// rank each SSID once — keeping its best-scoring radio. First-seen scan order
	// is preserved (idx tracks each SSID's slot) so equal scores sort stably.
	idx := make(map[string]int)
	var ranked []model.Ranked
	for _, n := range scan {
		if !savedSet[n.SSID] {
			continue // only rank networks we can actually join
		}
		n.Saved = true // it's in savedSet; make the ranked entry self-describing
		// other APs on the same channel = congestion proxy
		n.CoChannelAPs = congestion[n.Channel] - 1
		// fold live metrics into the entry for the network we are on
		if current != nil && n.SSID == current.SSID {
			n.Current = true
			n.LatencyMS, n.JitterMS = current.LatencyMS, current.JitterMS
		}
		r := model.Ranked{Network: n, Score: score.Score(n, caps)}
		if pos, seen := idx[n.SSID]; seen {
			if r.Score.Value > ranked[pos].Score.Value {
				ranked[pos] = r // a better radio for an SSID we already have
			}
			continue
		}
		idx[n.SSID] = len(ranked)
		ranked = append(ranked, r)
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].Score.Value > ranked[j].Score.Value
	})

	rec := &model.Recommendation{Networks: ranked}
	if len(ranked) > 0 {
		rec.Best = &ranked[0]
	}
	for i := range ranked {
		if ranked[i].Network.Current {
			rec.Current = &ranked[i]
			break
		}
	}

	rec.ShouldSwitch = shouldSwitch(rec.Best, rec.Current)
	return rec, nil
}

// shouldSwitch applies hysteresis: advise switching only when there is a clear
// winner — a challenger that beats the current network by at least SwitchMargin.
func shouldSwitch(best, current *model.Ranked) bool {
	switch {
	case best == nil:
		return false
	case current == nil:
		return true // disconnected — any reachable network is better
	case best.Network.SSID == current.Network.SSID:
		return false // already on the best
	default:
		return best.Score.Value-current.Score.Value >= SwitchMargin
	}
}

func channelCounts(scan []model.Network) map[int]int {
	m := make(map[int]int)
	for _, n := range scan {
		m[n.Channel]++
	}
	return m
}
