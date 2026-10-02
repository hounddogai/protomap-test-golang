package notice

import (
	facingagreement "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/agreement"
)

func SummarizeFacingCyclesForBudget(items []*facingagreement.FacingCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveListingBudgetsFromCycle(items []*facingagreement.FacingCycle) []*ListingBudget {
	out := []*ListingBudget{}
	for _, item := range items {
		derived := NewListingBudget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchListingBudgetExtra(item *ListingBudget) string {
	return facingagreement.NormalizeFacingClaimCode(item.Code)
}
