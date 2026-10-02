package schedule

import (
	cashdrawerschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/schedule"
)

func SummarizeCashDrawerSchedulesForSchedule(items []*cashdrawerschedule.CashDrawerSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveShiftSchedulesFromSchedule(items []*cashdrawerschedule.CashDrawerSchedule) []*ShiftSchedule {
	out := []*ShiftSchedule{}
	for _, item := range items {
		derived := NewShiftSchedule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeShiftSchedule(item *ShiftSchedule) string {
	return cashdrawerschedule.ClassifyCashDrawerAssignment(item.AdjustedTotal())
}
