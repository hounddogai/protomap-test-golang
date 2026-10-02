package basketdigest

import (
	funnelwindow "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/window"
)

func SummarizeFunnelWindowsForDigest(items []*funnelwindow.FunnelWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveWeightedBasketDigestsFromWindow(items []*funnelwindow.FunnelWindow) []*WeightedBasketDigest {
	out := []*WeightedBasketDigest{}
	for _, item := range items {
		derived := NewWeightedBasketDigest(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankWeightedBasketDigest(item *WeightedBasketDigest) float64 {
	return funnelwindow.FunnelWindowWeight(3, true)
}
