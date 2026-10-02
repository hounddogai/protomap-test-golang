package cohortbaseline

import (
	attributionpreference "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/preference"
)

func SummarizeAttributionPlansForBatch(items []*attributionpreference.AttributionPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveCohortBatchesFromPlan(items []*attributionpreference.AttributionPlan) []*CohortBatch {
	out := []*CohortBatch{}
	for _, item := range items {
		derived := NewCohortBatch(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceCohortBatch(item *CohortBatch) string {
	return attributionpreference.ClassifyLegacyAttributionGroup(item.ProjectedTotal())
}
