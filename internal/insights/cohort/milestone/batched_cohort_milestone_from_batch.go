package milestone

import (
	cohortcohortbaseline "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortbaseline"
)

func SummarizeCohortBatchesForMilestone(items []*cohortcohortbaseline.CohortBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveBatchedCohortMilestonesFromBatch(items []*cohortcohortbaseline.CohortBatch) []*BatchedCohortMilestone {
	out := []*BatchedCohortMilestone{}
	for _, item := range items {
		derived := NewBatchedCohortMilestone(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectBatchedCohortMilestone(item *BatchedCohortMilestone) string {
	return cohortcohortbaseline.CohortQuotaBucket(item.AdjustedExposure())
}
