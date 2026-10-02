package elasticitywindow

import (
	promoplanscore "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/score"
)

func SummarizeManualPromoPlanScoresForWindow(items []*promoplanscore.ManualPromoPlanScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveLenientElasticityWindowsFromScore(items []*promoplanscore.ManualPromoPlanScore) []*LenientElasticityWindow {
	out := []*LenientElasticityWindow{}
	for _, item := range items {
		derived := NewLenientElasticityWindow(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceLenientElasticityWindow(item *LenientElasticityWindow) string {
	return promoplanscore.ManualPromoPlanScoreBucket(item.AdjustedValue())
}
