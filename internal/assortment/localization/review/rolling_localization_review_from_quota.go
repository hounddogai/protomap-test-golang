package review

import (
	planogramcycle "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/cycle"
)

func SummarizePlanogramQuotasForReview(items []*planogramcycle.PlanogramQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveRollingLocalizationReviewsFromQuota(items []*planogramcycle.PlanogramQuota) []*RollingLocalizationReview {
	out := []*RollingLocalizationReview{}
	for _, item := range items {
		derived := NewRollingLocalizationReview(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchRollingLocalizationReview(item *RollingLocalizationReview) float64 {
	return planogramcycle.PlanogramGroupWeight(5, true)
}
