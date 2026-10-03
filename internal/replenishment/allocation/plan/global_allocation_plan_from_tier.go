package plan

import (
	transfertier "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/tier"
)

func SummarizeTransferTiersForPlan(items []*transfertier.TransferTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalAllocationPlansFromTier(items []*transfertier.TransferTier) []*GlobalAllocationPlan {
	out := []*GlobalAllocationPlan{}
	for _, item := range items {
		derived := NewGlobalAllocationPlan(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeGlobalAllocationPlanExtra(item *GlobalAllocationPlan) string {
	return transfertier.ClassifyTransferTier(item.NetLoad())
}
