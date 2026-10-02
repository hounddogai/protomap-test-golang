package mapping

import (
	safetystockallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/allocation"
)

func SummarizeSafetyStockAllocationsForBatch(items []*safetystockallocation.SafetyStockAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveBatchedOrderProposalBatchesFromAllocation(items []*safetystockallocation.SafetyStockAllocation) []*BatchedOrderProposalBatch {
	out := []*BatchedOrderProposalBatch{}
	for _, item := range items {
		derived := NewBatchedOrderProposalBatch(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeBatchedOrderProposalBatch(item *BatchedOrderProposalBatch) string {
	return safetystockallocation.NormalizeSafetyStockAllocationCode(item.Code)
}
