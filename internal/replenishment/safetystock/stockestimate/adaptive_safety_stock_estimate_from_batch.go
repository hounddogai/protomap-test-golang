package stockestimate

import (
	orderproposalmapping "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/mapping"
)

func SummarizeBatchedOrderProposalBatchesForEstimate(items []*orderproposalmapping.BatchedOrderProposalBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAdaptiveSafetyStockEstimatesFromBatch(items []*orderproposalmapping.BatchedOrderProposalBatch) []*AdaptiveSafetyStockEstimate {
	out := []*AdaptiveSafetyStockEstimate{}
	for _, item := range items {
		derived := NewAdaptiveSafetyStockEstimate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveAdaptiveSafetyStockEstimate(item *AdaptiveSafetyStockEstimate) string {
	return orderproposalmapping.NormalizeBatchedOrderProposalBatchCode(item.Code)
}
