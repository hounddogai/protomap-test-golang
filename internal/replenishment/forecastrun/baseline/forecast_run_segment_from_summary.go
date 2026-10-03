package baseline

import (
	demandpreference "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/preference"
)

func SummarizeDemandSummariesForSegment(items []*demandpreference.DemandSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveForecastRunSegmentsFromSummary(items []*demandpreference.DemandSummary) []*ForecastRunSegment {
	out := []*ForecastRunSegment{}
	for _, item := range items {
		derived := NewForecastRunSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyForecastRunSegment(item *ForecastRunSegment) string {
	return demandpreference.NormalizeDemandTierCode(item.Code)
}
