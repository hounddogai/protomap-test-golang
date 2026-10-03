package snapshot

import (
	cohortmapping "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/mapping"
)

func SummarizeCohortVariancesForMilestone(items []*cohortmapping.CohortVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveAttributionMilestonesFromVariance(items []*cohortmapping.CohortVariance) []*AttributionMilestone {
	out := []*AttributionMilestone{}
	for _, item := range items {
		derived := NewAttributionMilestone(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleAttributionMilestone(item *AttributionMilestone) string {
	return cohortmapping.NormalizeCohortVarianceCode(item.Code)
}
