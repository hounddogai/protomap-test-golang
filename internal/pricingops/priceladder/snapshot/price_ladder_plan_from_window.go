package snapshot

import (
	elasticityelasticitywindow "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/elasticitywindow"
)

func SummarizeScheduledElasticityWindowsForPlan(items []*elasticityelasticitywindow.ScheduledElasticityWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePriceLadderPlansFromWindow(items []*elasticityelasticitywindow.ScheduledElasticityWindow) []*PriceLadderPlan {
	out := []*PriceLadderPlan{}
	for _, item := range items {
		derived := NewPriceLadderPlan(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPriceLadderPlan(item *PriceLadderPlan) float64 {
	return elasticityelasticitywindow.ScheduledElasticityWindowWeight(8, true)
}
