package claim

import (
	listinglistingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/listingschedule"
)

func SummarizeScheduledListingBudgetsForClaim(items []*listinglistingschedule.ScheduledListingBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveManualLocalizationClaimsFromBudget(items []*listinglistingschedule.ScheduledListingBudget) []*ManualLocalizationClaim {
	out := []*ManualLocalizationClaim{}
	for _, item := range items {
		derived := NewManualLocalizationClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankManualLocalizationClaim(item *ManualLocalizationClaim) string {
	return listinglistingschedule.ClassifyScheduledListingBudget(item.WeightedTotal())
}
