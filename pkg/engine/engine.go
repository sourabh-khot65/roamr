// Package engine is roamr's OS-agnostic orchestrator. It pulls data from a
// NetworkProvider, enriches it (congestion, current-link metrics), scores every
// known+visible network, and returns a ranked Recommendation. It is the single
// entry point any frontend (CLI today, GUI/daemon later) calls.
package engine

import (
	"context"
	"sort"

	"github.com/nonstopio/roamr/pkg/model"
	"github.com/nonstopio/roamr/pkg/provider"
	"github.com/nonstopio/roamr/pkg/score"
)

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
		ranked = append(ranked, model.Ranked{Network: n, Score: score.Score(n, caps)})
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
	return rec, nil
}

func channelCounts(scan []model.Network) map[int]int {
	m := make(map[int]int)
	for _, n := range scan {
		m[n.Channel]++
	}
	return m
}
