package profile

import (
	orderproposalcycle "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/cycle"
)

func SummarizeOrderProposalRecordsForCycle(items []*orderproposalcycle.OrderProposalRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAllocationCyclesFromRecord(items []*orderproposalcycle.OrderProposalRecord) []*AllocationCycle {
	out := []*AllocationCycle{}
	for _, item := range items {
		derived := NewAllocationCycle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceAllocationCycle(item *AllocationCycle) string {
	return orderproposalcycle.OrderProposalRecordBucket(item.MeasuredValue())
}
