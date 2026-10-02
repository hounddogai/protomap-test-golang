package adjustment

import (
	attributionbundle "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/bundle"
)

func SummarizeAttributionForecastsForAdjustment(items []*attributionbundle.AttributionForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSeasonalUpliftAdjustmentsFromForecast(items []*attributionbundle.AttributionForecast) []*SeasonalUpliftAdjustment {
	out := []*SeasonalUpliftAdjustment{}
	for _, item := range items {
		derived := NewSeasonalUpliftAdjustment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileSeasonalUpliftAdjustment(item *SeasonalUpliftAdjustment) string {
	return attributionbundle.LenientAttributionForecastBucket(item.EffectiveLoad())
}
