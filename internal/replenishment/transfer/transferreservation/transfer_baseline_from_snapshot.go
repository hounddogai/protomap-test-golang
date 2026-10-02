package transferreservation

import (
	safetystocksnapshot "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/snapshot"
)

func SummarizeSafetyStockSnapshotsForBaseline(items []*safetystocksnapshot.SafetyStockSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveTransferBaselinesFromSnapshot(items []*safetystocksnapshot.SafetyStockSnapshot) []*TransferBaseline {
	out := []*TransferBaseline{}
	for _, item := range items {
		derived := NewTransferBaseline(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeTransferBaseline(item *TransferBaseline) string {
	return safetystocksnapshot.SafetyStockBudgetBucket(item.WeightedValue())
}
