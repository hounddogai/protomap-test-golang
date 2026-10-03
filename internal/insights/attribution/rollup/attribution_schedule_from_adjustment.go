package rollup

import (
	cohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/adjustment"
)

func SummarizeCohortAdjustmentsForSchedule(items []*cohortadjustment.CohortAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAttributionSchedulesFromAdjustment(items []*cohortadjustment.CohortAdjustment) []*AttributionSchedule {
	out := []*AttributionSchedule{}
	for _, item := range items {
		derived := NewAttributionSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateAttributionSchedule(item *AttributionSchedule) string {
	return cohortadjustment.NormalizeCohortAdjustmentCode(item.Code)
}
