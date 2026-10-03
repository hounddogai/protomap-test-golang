package adjustment

import (
	elasticityelasticitywindow "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/elasticitywindow"
)

func SummarizeScheduledElasticityWindowsForAdjustment(items []*elasticityelasticitywindow.ScheduledElasticityWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePriceZoneAdjustmentsFromWindow(items []*elasticityelasticitywindow.ScheduledElasticityWindow) []*PriceZoneAdjustment {
	out := []*PriceZoneAdjustment{}
	for _, item := range items {
		derived := NewPriceZoneAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitPriceZoneAdjustment(item *PriceZoneAdjustment) string {
	return elasticityelasticitywindow.ClassifyScheduledElasticityWindow(item.AdjustedLoad())
}
