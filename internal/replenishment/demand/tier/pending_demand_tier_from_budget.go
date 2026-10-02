package tier

import (
	safetystocksnapshot "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/snapshot"
)

func SummarizeSafetyStockBudgetsForTier(items []*safetystocksnapshot.SafetyStockBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DerivePendingDemandTiersFromBudget(items []*safetystocksnapshot.SafetyStockBudget) []*PendingDemandTier {
	out := []*PendingDemandTier{}
	for _, item := range items {
		derived := NewPendingDemandTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimatePendingDemandTier(item *PendingDemandTier) string {
	return safetystocksnapshot.NormalizeSafetyStockSnapshotCode(item.Code)
}
