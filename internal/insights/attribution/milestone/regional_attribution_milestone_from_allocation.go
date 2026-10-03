package milestone

import (
	churnchurncheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/churn/churncheckpoint"
)

func SummarizeChurnAllocationsForMilestone(items []*churnchurncheckpoint.ChurnAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRegionalAttributionMilestonesFromAllocation(items []*churnchurncheckpoint.ChurnAllocation) []*RegionalAttributionMilestone {
	out := []*RegionalAttributionMilestone{}
	for _, item := range items {
		derived := NewRegionalAttributionMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateRegionalAttributionMilestone(item *RegionalAttributionMilestone) string {
	return churnchurncheckpoint.NormalizeChurnEstimateCode(item.Code)
}
