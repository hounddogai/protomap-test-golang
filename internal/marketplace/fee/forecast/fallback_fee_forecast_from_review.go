package forecast

import (
	buyboxadjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/adjustment"
)

func SummarizePrimaryBuyBoxReviewsForForecast(items []*buyboxadjustment.PrimaryBuyBoxReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveFallbackFeeForecastsFromReview(items []*buyboxadjustment.PrimaryBuyBoxReview) []*FallbackFeeForecast {
	out := []*FallbackFeeForecast{}
	for _, item := range items {
		derived := NewFallbackFeeForecast(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignFallbackFeeForecast(item *FallbackFeeForecast) string {
	return buyboxadjustment.ClassifyPrimaryBuyBoxReview(item.AdjustedTotal())
}
