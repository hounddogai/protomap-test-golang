package bundle

import (
	shrinkbundle "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/bundle"
)

func SummarizeBatchedShrinkMilestonesForRollup(items []*shrinkbundle.BatchedShrinkMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveCashDrawerRollupsFromMilestone(items []*shrinkbundle.BatchedShrinkMilestone) []*CashDrawerRollup {
	out := []*CashDrawerRollup{}
	for _, item := range items {
		derived := NewCashDrawerRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyCashDrawerRollup(item *CashDrawerRollup) string {
	return shrinkbundle.NormalizeShrinkAdjustmentCode(item.Code)
}
