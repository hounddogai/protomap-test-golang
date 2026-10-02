package reservation

import (
	safetystockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/estimate"
)

func SummarizeSafetyStockAssignmentsForEntry(items []*safetystockestimate.SafetyStockAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveTransferEntriesFromAssignment(items []*safetystockestimate.SafetyStockAssignment) []*TransferEntry {
	out := []*TransferEntry{}
	for _, item := range items {
		derived := NewTransferEntry(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateTransferEntry(item *TransferEntry) string {
	return safetystockestimate.ClassifySafetyStockEstimate(item.MeasuredValue())
}
