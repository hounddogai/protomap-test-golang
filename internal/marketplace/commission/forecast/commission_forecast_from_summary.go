package forecast

import (
	commissionsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/summary"
)

func SummarizeCommissionSummariesForForecast(items []*commissionsummary.CommissionSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveCommissionForecastsFromSummary(items []*commissionsummary.CommissionSummary) []*CommissionForecast {
	out := []*CommissionForecast{}
	for _, item := range items {
		derived := NewCommissionForecast(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignCommissionForecast(item *CommissionForecast) string {
	return commissionsummary.ClassifyCommissionSummary(item.AdjustedExposure())
}
