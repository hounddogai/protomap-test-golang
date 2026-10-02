package funnelrecord

import (
	cohortcohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortadjustment"
)

func SummarizeDefaultCohortAdjustmentsForRollup(items []*cohortcohortadjustment.DefaultCohortAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCappedFunnelRollupsFromAdjustment(items []*cohortcohortadjustment.DefaultCohortAdjustment) []*CappedFunnelRollup {
	out := []*CappedFunnelRollup{}
	for _, item := range items {
		derived := NewCappedFunnelRollup(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeCappedFunnelRollup(item *CappedFunnelRollup) string {
	return cohortcohortadjustment.DefaultCohortAdjustmentBucket(item.MeasuredValue())
}
