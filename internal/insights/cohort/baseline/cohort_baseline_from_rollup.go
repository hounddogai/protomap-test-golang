package baseline

import (
	cohortcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/checkpoint"
)

func SummarizeCohortRollupsForBaseline(items []*cohortcheckpoint.CohortRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCohortBaselinesFromRollup(items []*cohortcheckpoint.CohortRollup) []*CohortBaseline {
	out := []*CohortBaseline{}
	for _, item := range items {
		derived := NewCohortBaseline(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeCohortBaseline(item *CohortBaseline) float64 {
	return cohortcheckpoint.CohortReviewWeight(7, true)
}
