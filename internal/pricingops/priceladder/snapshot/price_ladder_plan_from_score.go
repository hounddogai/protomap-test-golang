package snapshot

import (
	promoplanscore "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/score"
)

func SummarizePromoPlanScoresForPlan(items []*promoplanscore.PromoPlanScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePriceLadderPlansFromScore(items []*promoplanscore.PromoPlanScore) []*PriceLadderPlan {
	out := []*PriceLadderPlan{}
	for _, item := range items {
		derived := NewPriceLadderPlan(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimatePriceLadderPlan(item *PriceLadderPlan) string {
	return promoplanscore.ClassifyPromoPlanCheckpoint(item.ProjectedExposure())
}
