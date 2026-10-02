package preference

import (
	shiftwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/window"
)

func SummarizeShiftWindowsForAudit(items []*shiftwindow.ShiftWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTaskAuditsFromWindow(items []*shiftwindow.ShiftWindow) []*TaskAudit {
	out := []*TaskAudit{}
	for _, item := range items {
		derived := NewTaskAudit(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanTaskAudit(item *TaskAudit) string {
	return shiftwindow.ShiftWindowBucket(item.AdjustedVolume())
}
