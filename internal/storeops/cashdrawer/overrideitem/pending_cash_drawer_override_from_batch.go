package overrideitem

import (
	taskdraft "github.com/hounddogai/protomap-test-golang/internal/storeops/task/draft"
)

func SummarizeTaskBatchesForOverride(items []*taskdraft.TaskBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DerivePendingCashDrawerOverridesFromBatch(items []*taskdraft.TaskBatch) []*PendingCashDrawerOverride {
	out := []*PendingCashDrawerOverride{}
	for _, item := range items {
		derived := NewPendingCashDrawerOverride(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizePendingCashDrawerOverride(item *PendingCashDrawerOverride) string {
	return taskdraft.NormalizeRollingTaskAgreementCode(item.Code)
}
