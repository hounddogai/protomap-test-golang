package group

import (
	settlementmapping "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/mapping"
)

func SummarizeSettlementMappingsForAllocation(items []*settlementmapping.SettlementMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveRegionalReconciliationAllocationsFromMapping(items []*settlementmapping.SettlementMapping) []*RegionalReconciliationAllocation {
	out := []*RegionalReconciliationAllocation{}
	for _, item := range items {
		derived := NewRegionalReconciliationAllocation(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveRegionalReconciliationAllocation(item *RegionalReconciliationAllocation) float64 {
	return settlementmapping.SettlementBudgetWeight(4, true)
}
