package audit

import (
	safetystockstockallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/stockallocation"
)

func SummarizeCappedSafetyStockAllocationsForBaseline(items []*safetystockstockallocation.CappedSafetyStockAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveWeightedTransferBaselinesFromAllocation(items []*safetystockstockallocation.CappedSafetyStockAllocation) []*WeightedTransferBaseline {
	out := []*WeightedTransferBaseline{}
	for _, item := range items {
		derived := NewWeightedTransferBaseline(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateWeightedTransferBaseline(item *WeightedTransferBaseline) string {
	return safetystockstockallocation.ClassifyDefaultSafetyStockDraft(item.NetTotal())
}
