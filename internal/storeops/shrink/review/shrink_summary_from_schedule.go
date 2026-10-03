package review

import (
	cashdrawerallocation "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/allocation"
)

func SummarizeLegacyCashDrawerSchedulesForSummary(items []*cashdrawerallocation.LegacyCashDrawerSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShrinkSummariesFromSchedule(items []*cashdrawerallocation.LegacyCashDrawerSchedule) []*ShrinkSummary {
	out := []*ShrinkSummary{}
	for _, item := range items {
		derived := NewShrinkSummary(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignShrinkSummary(item *ShrinkSummary) string {
	return cashdrawerallocation.NormalizeLegacyCashDrawerScheduleCode(item.Code)
}
