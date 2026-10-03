package mapping

import (
	allocationbudget "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/budget"
)

func SummarizeAllocationBudgetsForTier(items []*allocationbudget.AllocationBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveLegacyDemandTiersFromBudget(items []*allocationbudget.AllocationBudget) []*LegacyDemandTier {
	out := []*LegacyDemandTier{}
	for _, item := range items {
		derived := NewLegacyDemandTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeLegacyDemandTier(item *LegacyDemandTier) string {
	return allocationbudget.NormalizeAllocationOverrideCode(item.Code)
}
