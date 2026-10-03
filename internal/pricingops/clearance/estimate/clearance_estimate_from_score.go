package estimate

import (
	promoplanscore "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/score"
)

func SummarizePromoPlanScoresForEstimate(items []*promoplanscore.PromoPlanScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveClearanceEstimatesFromScore(items []*promoplanscore.PromoPlanScore) []*ClearanceEstimate {
	out := []*ClearanceEstimate{}
	for _, item := range items {
		derived := NewClearanceEstimate(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateClearanceEstimate(item *ClearanceEstimate) string {
	return promoplanscore.ManualPromoPlanScoreBucket(item.NetVolume())
}
