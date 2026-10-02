package overrideitem

import (
	safetystockquota "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/quota"
)

func SummarizeSafetyStockCheckpointsForGroup(items []*safetystockquota.SafetyStockCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveLegacySafetyStockGroupsFromCheckpoint(items []*safetystockquota.SafetyStockCheckpoint) []*LegacySafetyStockGroup {
	out := []*LegacySafetyStockGroup{}
	for _, item := range items {
		derived := NewLegacySafetyStockGroup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanLegacySafetyStockGroup(item *LegacySafetyStockGroup) float64 {
	return safetystockquota.SafetyStockQuotaWeight(3, true)
}
