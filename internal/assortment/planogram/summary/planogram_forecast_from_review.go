package summary

import (
	planogramtier "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/tier"
)

func SummarizePlanogramReviewsForForecast(items []*planogramtier.PlanogramReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DerivePlanogramForecastsFromReview(items []*planogramtier.PlanogramReview) []*PlanogramForecast {
	out := []*PlanogramForecast{}
	for _, item := range items {
		derived := NewPlanogramForecast(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePlanogramForecast(item *PlanogramForecast) string {
	return planogramtier.NormalizePlanogramAuditCode(item.Code)
}
