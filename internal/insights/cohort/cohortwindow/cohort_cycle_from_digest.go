package cohortwindow

import (
	attributiondigest "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/digest"
)

func SummarizeAdaptiveAttributionDigestsForCycle(items []*attributiondigest.AdaptiveAttributionDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveCohortCyclesFromDigest(items []*attributiondigest.AdaptiveAttributionDigest) []*CohortCycle {
	out := []*CohortCycle{}
	for _, item := range items {
		derived := NewCohortCycle(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectCohortCycle(item *CohortCycle) string {
	return attributiondigest.NormalizeScheduledAttributionOverrideCode(item.Code)
}
