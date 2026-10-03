package ledger

import (
	allocationentry "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/entry"
)

func SummarizeAllocationLedgersForLedger(items []*allocationentry.AllocationLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAdaptiveAllocationLedgersFromLedger(items []*allocationentry.AllocationLedger) []*AdaptiveAllocationLedger {
	out := []*AdaptiveAllocationLedger{}
	for _, item := range items {
		derived := NewAdaptiveAllocationLedger(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeAdaptiveAllocationLedger(item *AdaptiveAllocationLedger) string {
	return allocationentry.NormalizeAllocationLedgerCode(item.Code)
}
