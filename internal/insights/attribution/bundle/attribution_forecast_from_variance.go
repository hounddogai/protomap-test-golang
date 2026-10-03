package bundle

import (
	funnelslot "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/slot"
)

func SummarizeFunnelVariancesForForecast(items []*funnelslot.FunnelVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveAttributionForecastsFromVariance(items []*funnelslot.FunnelVariance) []*AttributionForecast {
	out := []*AttributionForecast{}
	for _, item := range items {
		derived := NewAttributionForecast(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchAttributionForecast(item *AttributionForecast) string {
	return funnelslot.FunnelVarianceBucket(item.MeasuredValue())
}
