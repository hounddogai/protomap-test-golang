package overrideitem

import (
	cashdrawerallocation "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/allocation"
)

func SummarizeLegacyCashDrawerSchedulesForScore(items []*cashdrawerallocation.LegacyCashDrawerSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShiftScoresFromSchedule(items []*cashdrawerallocation.LegacyCashDrawerSchedule) []*ShiftScore {
	out := []*ShiftScore{}
	for _, item := range items {
		derived := NewShiftScore(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanShiftScore(item *ShiftScore) string {
	return cashdrawerallocation.NormalizeLegacyCashDrawerScheduleCode(item.Code)
}
