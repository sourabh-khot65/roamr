package engine

import (
	"context"
	"sort"

	"github.com/sourabh-khot65/roamr/pkg/model"
	"github.com/sourabh-khot65/roamr/pkg/provider"
)

// Default temporal-smoothing knobs, applied when a SamplerOpts field is zero.
const (
	defaultAlpha        = 0.4 // EMA weight on the newest sample
	defaultDurableTicks = 3   // consecutive leading ticks before a switch is durable
)

// SamplerOpts tunes the temporal behaviour. The zero value reproduces roamr's
// defaults, so NewSampler(p, SamplerOpts{}) is the normal call.
type SamplerOpts struct {
	Alpha        float64 // EMA weight on the newest sample (0 → defaultAlpha)
	DurableTicks int     // leading ticks before a switch is durable (0 → defaultDurableTicks)
	Margin       int     // score lead a challenger needs (0 → SwitchMargin)
}

// SmoothedRank is one network in a Sample: its instantaneous score plus the
// score smoothed over time.
type SmoothedRank struct {
	Network  model.Network
	Raw      model.Score // this tick's instantaneous score and reasons
	Smoothed float64     // EMA of the score across ticks
}

// SwitchAdvice is the temporal switch verdict for a Sample: whether moving is
// advised yet, and how close the leading challenger is to the threshold.
type SwitchAdvice struct {
	Durable   bool // the challenger has led long enough to advise switching
	Streak    int  // consecutive ticks the challenger has led by the margin
	NeedTicks int  // streak length required for Durable (the threshold)
}

// Sample is one tick of the Sampler's smoothed view — the temporal counterpart
// to a Recommendation, ranked by smoothed score.
type Sample struct {
	Networks []SmoothedRank // best-first by smoothed score
	Best     *SmoothedRank  // top of Networks, or nil if none
	Current  *SmoothedRank  // the network we are on now, or nil
	Switch   SwitchAdvice   // whether to advise switching to Best yet
}

// Sampler turns a stream of scans into a smoothed, flap-resistant view. It owns
// one provider across ticks and is stateful; Next advances it by one tick.
type Sampler struct {
	p      provider.NetworkProvider
	opts   SamplerOpts
	ema    map[string]float64 // smoothed score per SSID
	streak int                // consecutive ticks the current best has led by the margin
}

// NewSampler builds a Sampler over p, filling zero options with defaults.
func NewSampler(p provider.NetworkProvider, opts SamplerOpts) *Sampler {
	if opts.Alpha == 0 {
		opts.Alpha = defaultAlpha
	}
	if opts.DurableTicks == 0 {
		opts.DurableTicks = defaultDurableTicks
	}
	if opts.Margin == 0 {
		opts.Margin = SwitchMargin
	}
	return &Sampler{p: p, opts: opts, ema: map[string]float64{}}
}

// Next does one tick: scan, score and rank via Recommend, then fold each
// network's score into its EMA and rank on the smoothed value. Clock-free — the
// caller decides how often to call it.
func (s *Sampler) Next(ctx context.Context) (*Sample, error) {
	rec, err := Recommend(ctx, s.p)
	if err != nil {
		return nil, err
	}

	ranks := make([]SmoothedRank, 0, len(rec.Networks))
	seen := make(map[string]bool, len(rec.Networks))
	for _, r := range rec.Networks {
		seen[r.Network.SSID] = true
		raw := float64(r.Score.Value)
		if prev, ok := s.ema[r.Network.SSID]; ok {
			s.ema[r.Network.SSID] = s.opts.Alpha*raw + (1-s.opts.Alpha)*prev
		} else {
			s.ema[r.Network.SSID] = raw // seed on first sight
		}
		ranks = append(ranks, SmoothedRank{Network: r.Network, Raw: r.Score, Smoothed: s.ema[r.Network.SSID]})
	}
	// Evict networks that left range so a return re-seeds fresh and state stays
	// bounded over a long watch.
	for ssid := range s.ema {
		if !seen[ssid] {
			delete(s.ema, ssid)
		}
	}
	sort.SliceStable(ranks, func(i, j int) bool { return ranks[i].Smoothed > ranks[j].Smoothed })

	sample := &Sample{Networks: ranks}
	if len(ranks) > 0 {
		sample.Best = &sample.Networks[0]
	}
	for i := range sample.Networks {
		if sample.Networks[i].Network.Current {
			sample.Current = &sample.Networks[i]
			break
		}
	}

	// Temporal hysteresis: advise a switch only once the best has led the
	// current network by the margin for DurableTicks consecutive ticks.
	adv := SwitchAdvice{NeedTicks: s.opts.DurableTicks}
	switch {
	case sample.Best == nil:
		s.streak = 0
	case sample.Current == nil:
		s.streak = 0
		adv.Durable = true // disconnected — any reachable network beats nothing
	case sample.Best.Network.SSID == sample.Current.Network.SSID:
		s.streak = 0
	case sample.Best.Smoothed-sample.Current.Smoothed >= float64(s.opts.Margin):
		s.streak++
		adv.Durable = s.streak >= s.opts.DurableTicks
	default:
		s.streak = 0
	}
	adv.Streak = s.streak
	sample.Switch = adv
	return sample, nil
}
