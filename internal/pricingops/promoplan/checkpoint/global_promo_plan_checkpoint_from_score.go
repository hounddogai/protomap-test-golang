package checkpoint

import (
	promoplanscore "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/score"
)

func SummarizePromoPlanScoresForCheckpoint(items []*promoplanscore.PromoPlanScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveGlobalPromoPlanCheckpointsFromScore(items []*promoplanscore.PromoPlanScore) []*GlobalPromoPlanCheckpoint {
	out := []*GlobalPromoPlanCheckpoint{}
	for _, item := range items {
		derived := NewGlobalPromoPlanCheckpoint(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateGlobalPromoPlanCheckpoint(item *GlobalPromoPlanCheckpoint) string {
	return promoplanscore.ClassifyManualPromoPlanScore(item.AdjustedValue())
}
