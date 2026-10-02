package audit

import (
	safetystocksnapshot "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/snapshot"
)

func SummarizeSafetyStockBudgetsForBatch(items []*safetystocksnapshot.SafetyStockBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveWeightedAllocationBatchesFromBudget(items []*safetystocksnapshot.SafetyStockBudget) []*WeightedAllocationBatch {
	out := []*WeightedAllocationBatch{}
	for _, item := range items {
		derived := NewWeightedAllocationBatch(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreWeightedAllocationBatch(item *WeightedAllocationBatch) string {
	return safetystocksnapshot.SafetyStockSnapshotBucket(item.WeightedExposure())
}
