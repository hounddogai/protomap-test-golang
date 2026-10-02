package notice

import (
	planogrampolicy "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/policy"
)

func SummarizeWeightedPlanogramQuotasForBudget(items []*planogrampolicy.WeightedPlanogramQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveListingBudgetsFromQuota(items []*planogrampolicy.WeightedPlanogramQuota) []*ListingBudget {
	out := []*ListingBudget{}
	for _, item := range items {
		derived := NewListingBudget(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchListingBudget(item *ListingBudget) string {
	return planogrampolicy.NormalizeWeightedPlanogramQuotaCode(item.Code)
}
