package rollup

import (
	cohortwindow "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/window"
)

func SummarizeGlobalCohortSegmentsForRollup(items []*cohortwindow.GlobalCohortSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveWeightedCohortRollupsFromSegment(items []*cohortwindow.GlobalCohortSegment) []*WeightedCohortRollup {
	out := []*WeightedCohortRollup{}
	for _, item := range items {
		derived := NewWeightedCohortRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveWeightedCohortRollup(item *WeightedCohortRollup) float64 {
	return cohortwindow.CohortWindowWeight(6, true)
}
