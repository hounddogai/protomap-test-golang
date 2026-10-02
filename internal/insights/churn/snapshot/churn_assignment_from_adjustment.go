package snapshot

import (
	cohortwindow "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/window"
)

func SummarizeWeightedCohortAdjustmentsForAssignment(items []*cohortwindow.WeightedCohortAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveChurnAssignmentsFromAdjustment(items []*cohortwindow.WeightedCohortAdjustment) []*ChurnAssignment {
	out := []*ChurnAssignment{}
	for _, item := range items {
		derived := NewChurnAssignment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectChurnAssignment(item *ChurnAssignment) string {
	return cohortwindow.NormalizeWeightedCohortAdjustmentCode(item.Code)
}
