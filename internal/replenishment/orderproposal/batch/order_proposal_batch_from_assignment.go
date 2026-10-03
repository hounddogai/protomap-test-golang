package batch

import (
	safetystockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/estimate"
)

func SummarizeSafetyStockAssignmentsForBatch(items []*safetystockestimate.SafetyStockAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveOrderProposalBatchesFromAssignment(items []*safetystockestimate.SafetyStockAssignment) []*OrderProposalBatch {
	out := []*OrderProposalBatch{}
	for _, item := range items {
		derived := NewOrderProposalBatch(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateOrderProposalBatch(item *OrderProposalBatch) string {
	return safetystockestimate.SafetyStockAdjustmentBucket(item.MeasuredValue())
}
