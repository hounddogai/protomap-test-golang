package milestone

import (
	cohortcohortbaseline "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortbaseline"
)

func SummarizeCohortQuotasForMilestone(items []*cohortcohortbaseline.CohortQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveRegionalAttributionMilestonesFromQuota(items []*cohortcohortbaseline.CohortQuota) []*RegionalAttributionMilestone {
	out := []*RegionalAttributionMilestone{}
	for _, item := range items {
		derived := NewRegionalAttributionMilestone(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanRegionalAttributionMilestone(item *RegionalAttributionMilestone) string {
	return cohortcohortbaseline.CohortQuotaBucket(item.MeasuredValue())
}
