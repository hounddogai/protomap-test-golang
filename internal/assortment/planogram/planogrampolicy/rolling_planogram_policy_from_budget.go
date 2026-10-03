package planogrampolicy

import (
	listinglistingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/listingschedule"
)

func SummarizeScheduledListingBudgetsForPolicy(items []*listinglistingschedule.ScheduledListingBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveRollingPlanogramPoliciesFromBudget(items []*listinglistingschedule.ScheduledListingBudget) []*RollingPlanogramPolicy {
	out := []*RollingPlanogramPolicy{}
	for _, item := range items {
		derived := NewRollingPlanogramPolicy(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreRollingPlanogramPolicy(item *RollingPlanogramPolicy) string {
	return listinglistingschedule.ClassifyScheduledListingBudget(item.NetTotal())
}
