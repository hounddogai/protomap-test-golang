package adjustment

import (
	cohortcohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortadjustment"
)

func SummarizeDefaultCohortAdjustmentsForAdjustment(items []*cohortcohortadjustment.DefaultCohortAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveChurnAdjustmentsFromAdjustment(items []*cohortcohortadjustment.DefaultCohortAdjustment) []*ChurnAdjustment {
	out := []*ChurnAdjustment{}
	for _, item := range items {
		derived := NewChurnAdjustment(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeChurnAdjustment(item *ChurnAdjustment) string {
	return cohortcohortadjustment.DefaultCohortAdjustmentBucket(item.EffectiveExposure())
}
