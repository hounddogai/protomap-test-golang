package digest

import (
	taskdraft "github.com/hounddogai/protomap-test-golang/internal/storeops/task/draft"
)

func SummarizeTaskBatchesForWindow(items []*taskdraft.TaskBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveLegacyTaskWindowsFromBatch(items []*taskdraft.TaskBatch) []*LegacyTaskWindow {
	out := []*LegacyTaskWindow{}
	for _, item := range items {
		derived := NewLegacyTaskWindow(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileLegacyTaskWindow(item *LegacyTaskWindow) string {
	return taskdraft.TaskDraftBucket(item.ProjectedVolume())
}
