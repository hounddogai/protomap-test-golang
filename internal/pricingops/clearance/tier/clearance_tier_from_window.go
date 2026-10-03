package tier

import (
	elasticitywindow "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/window"
)

func SummarizeElasticityWindowsForTier(items []*elasticitywindow.ElasticityWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveClearanceTiersFromWindow(items []*elasticitywindow.ElasticityWindow) []*ClearanceTier {
	out := []*ClearanceTier{}
	for _, item := range items {
		derived := NewClearanceTier(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignClearanceTier(item *ClearanceTier) string {
	return elasticitywindow.ElasticityWindowBucket(item.AdjustedValue())
}
