package cohortwindow

import (
	cohortcohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortadjustment"
)

func SummarizeRegionalCohortVariancesForAdjustment(items []*cohortcohortadjustment.RegionalCohortVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveScheduledCohortAdjustmentsFromVariance(items []*cohortcohortadjustment.RegionalCohortVariance) []*ScheduledCohortAdjustment {
	out := []*ScheduledCohortAdjustment{}
	for _, item := range items {
		derived := NewScheduledCohortAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateScheduledCohortAdjustment(item *ScheduledCohortAdjustment) string {
	return cohortcohortadjustment.NormalizeRegionalCohortVarianceCode(item.Code)
}
