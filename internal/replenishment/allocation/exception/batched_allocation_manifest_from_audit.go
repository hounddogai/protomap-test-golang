package exception

import (
	safetystockstockallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/stockallocation"
)

func SummarizeSafetyStockAuditsForManifest(items []*safetystockstockallocation.SafetyStockAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveBatchedAllocationManifestsFromAudit(items []*safetystockstockallocation.SafetyStockAudit) []*BatchedAllocationManifest {
	out := []*BatchedAllocationManifest{}
	for _, item := range items {
		derived := NewBatchedAllocationManifest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeBatchedAllocationManifest(item *BatchedAllocationManifest) string {
	return safetystockstockallocation.NormalizeSafetyStockAuditCode(item.Code)
}
