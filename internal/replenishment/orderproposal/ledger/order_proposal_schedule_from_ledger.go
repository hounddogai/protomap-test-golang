package ledger

import (
	safetystockledger "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/ledger"
)

func SummarizeSafetyStockLedgersForSchedule(items []*safetystockledger.SafetyStockLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveOrderProposalSchedulesFromLedger(items []*safetystockledger.SafetyStockLedger) []*OrderProposalSchedule {
	out := []*OrderProposalSchedule{}
	for _, item := range items {
		derived := NewOrderProposalSchedule(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeOrderProposalSchedule(item *OrderProposalSchedule) float64 {
	return safetystockledger.SafetyStockLedgerWeight(8, true)
}
