package allocationledger

import (
	allocationledger "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/ledger"
)

func SummarizeAllocationWindowsForLedger(items []*allocationledger.AllocationWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveTieredAllocationLedgersFromWindow(items []*allocationledger.AllocationWindow) []*TieredAllocationLedger {
	out := []*TieredAllocationLedger{}
	for _, item := range items {
		derived := NewTieredAllocationLedger(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceTieredAllocationLedger(item *TieredAllocationLedger) float64 {
	return allocationledger.AllocationWindowWeight(5, true)
}
