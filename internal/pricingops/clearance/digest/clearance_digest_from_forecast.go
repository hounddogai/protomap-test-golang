package digest

import (
	promoplandigest "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/digest"
)

func SummarizePromoPlanForecastsForDigest(items []*promoplandigest.PromoPlanForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveClearanceDigestsFromForecast(items []*promoplandigest.PromoPlanForecast) []*ClearanceDigest {
	out := []*ClearanceDigest{}
	for _, item := range items {
		derived := NewClearanceDigest(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectClearanceDigest(item *ClearanceDigest) float64 {
	return promoplandigest.PromoPlanForecastWeight(5, true)
}
