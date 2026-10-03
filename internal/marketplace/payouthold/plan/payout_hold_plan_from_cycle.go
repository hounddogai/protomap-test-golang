package plan

import (
	listingqualitybudget "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/budget"
)

func SummarizeListingQualityCyclesForPlan(items []*listingqualitybudget.ListingQualityCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DerivePayoutHoldPlansFromCycle(items []*listingqualitybudget.ListingQualityCycle) []*PayoutHoldPlan {
	out := []*PayoutHoldPlan{}
	for _, item := range items {
		derived := NewPayoutHoldPlan(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanPayoutHoldPlan(item *PayoutHoldPlan) float64 {
	return listingqualitybudget.ListingQualityGroupWeight(1, true)
}
