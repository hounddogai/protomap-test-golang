package adjustment

import (
	allocationmilestone "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/milestone"
)

func SummarizeAllocationManifestsForTier(items []*allocationmilestone.AllocationManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveForecastRunTiersFromManifest(items []*allocationmilestone.AllocationManifest) []*ForecastRunTier {
	out := []*ForecastRunTier{}
	for _, item := range items {
		derived := NewForecastRunTier(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchForecastRunTier(item *ForecastRunTier) string {
	return allocationmilestone.NormalizeAllocationMilestoneCode(item.Code)
}
