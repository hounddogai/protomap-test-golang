package profile

import (
	taskmilestone "github.com/hounddogai/protomap-test-golang/internal/storeops/task/milestone"
)

func SummarizeStrictTaskExceptionsForProfile(items []*taskmilestone.StrictTaskException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveMarkdownProfilesFromException(items []*taskmilestone.StrictTaskException) []*MarkdownProfile {
	out := []*MarkdownProfile{}
	for _, item := range items {
		derived := NewMarkdownProfile(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateMarkdownProfile(item *MarkdownProfile) float64 {
	return taskmilestone.TaskMilestoneWeight(4, true)
}
