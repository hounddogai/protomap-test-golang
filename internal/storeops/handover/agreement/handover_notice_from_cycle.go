package agreement

import (
	taskassignment "github.com/hounddogai/protomap-test-golang/internal/storeops/task/assignment"
)

func SummarizeTaskCyclesForNotice(items []*taskassignment.TaskCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveHandoverNoticesFromCycle(items []*taskassignment.TaskCycle) []*HandoverNotice {
	out := []*HandoverNotice{}
	for _, item := range items {
		derived := NewHandoverNotice(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveHandoverNotice(item *HandoverNotice) string {
	return taskassignment.ClassifyLegacyTaskAssignment(item.ProjectedExposure())
}
