package rollup

import (
	churnsnapshot "github.com/hounddogai/protomap-test-golang/internal/insights/churn/snapshot"
)

func SummarizeChurnTargetsForMilestone(items []*churnsnapshot.ChurnTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveCohortMilestonesFromTarget(items []*churnsnapshot.ChurnTarget) []*CohortMilestone {
	out := []*CohortMilestone{}
	for _, item := range items {
		derived := NewCohortMilestone(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignCohortMilestone(item *CohortMilestone) string {
	return churnsnapshot.ClassifyRollingChurnSnapshot(item.AdjustedExposure())
}
