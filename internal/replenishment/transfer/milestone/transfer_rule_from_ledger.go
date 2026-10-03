package milestone

import (
	allocationallocationledger "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/allocationledger"
)

func SummarizeTieredAllocationLedgersForRule(items []*allocationallocationledger.TieredAllocationLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveTransferRulesFromLedger(items []*allocationallocationledger.TieredAllocationLedger) []*TransferRule {
	out := []*TransferRule{}
	for _, item := range items {
		derived := NewTransferRule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectTransferRule(item *TransferRule) float64 {
	return allocationallocationledger.CappedAllocationTierWeight(9, true)
}
