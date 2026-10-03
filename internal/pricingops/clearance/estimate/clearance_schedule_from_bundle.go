package estimate

import (
	competitorquotetier "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/tier"
)

func SummarizeCompetitorQuoteBundlesForSchedule(items []*competitorquotetier.CompetitorQuoteBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveClearanceSchedulesFromBundle(items []*competitorquotetier.CompetitorQuoteBundle) []*ClearanceSchedule {
	out := []*ClearanceSchedule{}
	for _, item := range items {
		derived := NewClearanceSchedule(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyClearanceScheduleExtra(item *ClearanceSchedule) string {
	return competitorquotetier.CompetitorQuoteForecastBucket(item.MeasuredValue())
}
