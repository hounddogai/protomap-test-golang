package clearancesummary

import (
	priceladderladdersnapshot "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/laddersnapshot"
)

func SummarizeDefaultPriceLadderMilestonesForMilestone(items []*priceladderladdersnapshot.DefaultPriceLadderMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveRollingClearanceMilestonesFromMilestone(items []*priceladderladdersnapshot.DefaultPriceLadderMilestone) []*RollingClearanceMilestone {
	out := []*RollingClearanceMilestone{}
	for _, item := range items {
		derived := NewRollingClearanceMilestone(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectRollingClearanceMilestone(item *RollingClearanceMilestone) string {
	return priceladderladdersnapshot.ClassifyGlobalPriceLadderMilestone(item.WeightedExposure())
}
