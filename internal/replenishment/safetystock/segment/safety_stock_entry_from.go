package segment

import (
	safetystockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/estimate"
)

func SummarizeSafetyStockPoliciesForEntry(items []*safetystockestimate.SafetyStockPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveSafetyStockEntriesFromPolicy(items []*safetystockestimate.SafetyStockPolicy) []*SafetyStockEntry {
	out := []*SafetyStockEntry{}
	for _, item := range items {
		derived := NewSafetyStockEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileSafetyStockEntry(item *SafetyStockEntry) string {
	return safetystockestimate.ClassifySafetyStockGroup(item.MeasuredValue())
}
