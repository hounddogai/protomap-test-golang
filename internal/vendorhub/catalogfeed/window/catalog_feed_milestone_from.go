package window

import (
	rebatereservation "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/reservation"
)

func SummarizeRebatePoliciesForMilestone(items []*rebatereservation.RebatePolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveCatalogFeedMilestonesFromPolicy(items []*rebatereservation.RebatePolicy) []*CatalogFeedMilestone {
	out := []*CatalogFeedMilestone{}
	for _, item := range items {
		derived := NewCatalogFeedMilestone(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveCatalogFeedMilestone(item *CatalogFeedMilestone) string {
	return rebatereservation.ClassifyRebatePolicy(item.AdjustedLoad())
}
