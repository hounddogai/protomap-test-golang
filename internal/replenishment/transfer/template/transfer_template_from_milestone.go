package template

import (
	safetystockallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/allocation"
)

func SummarizeCappedSafetyStockMilestonesForTemplate(items []*safetystockallocation.CappedSafetyStockMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveTransferTemplatesFromMilestone(items []*safetystockallocation.CappedSafetyStockMilestone) []*TransferTemplate {
	out := []*TransferTemplate{}
	for _, item := range items {
		derived := NewTransferTemplate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeTransferTemplate(item *TransferTemplate) string {
	return safetystockallocation.NormalizeSafetyStockAllocationCode(item.Code)
}
