package overrideitem

import (
	taskpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/task/preference"
)

func SummarizeTaskPoliciesForAssignment(items []*taskpreference.TaskPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveTaskAssignmentsFromPolicy(items []*taskpreference.TaskPolicy) []*TaskAssignment {
	out := []*TaskAssignment{}
	for _, item := range items {
		derived := NewTaskAssignment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreTaskAssignment(item *TaskAssignment) string {
	return taskpreference.ClassifyTaskAudit(item.AdjustedExposure())
}
