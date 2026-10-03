package claim

import (
	variancemanualvariancebaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/manualvariancebaseline"
)

func SummarizeFallbackVarianceMilestonesForClaim(items []*variancemanualvariancebaseline.FallbackVarianceMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveScheduledAccrualClaimsFromMilestone(items []*variancemanualvariancebaseline.FallbackVarianceMilestone) []*ScheduledAccrualClaim {
	out := []*ScheduledAccrualClaim{}
	for _, item := range items {
		derived := NewScheduledAccrualClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitScheduledAccrualClaim(item *ScheduledAccrualClaim) float64 {
	return variancemanualvariancebaseline.FallbackVarianceMilestoneWeight(7, true)
}
