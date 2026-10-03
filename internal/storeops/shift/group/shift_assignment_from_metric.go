package group

import (
	cashdrawercheckpoint "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/checkpoint"
)

func SummarizeCashDrawerMetricsForAssignment(items []*cashdrawercheckpoint.CashDrawerMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveShiftAssignmentsFromMetric(items []*cashdrawercheckpoint.CashDrawerMetric) []*ShiftAssignment {
	out := []*ShiftAssignment{}
	for _, item := range items {
		derived := NewShiftAssignment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreShiftAssignment(item *ShiftAssignment) float64 {
	return cashdrawercheckpoint.CashDrawerBaselineWeight(2, true)
}
