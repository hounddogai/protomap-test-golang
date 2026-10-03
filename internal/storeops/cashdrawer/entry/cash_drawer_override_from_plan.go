package entry

import (
	shiftgroup "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/group"
)

func SummarizeShiftPlansForOverride(items []*shiftgroup.ShiftPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveCashDrawerOverridesFromPlan(items []*shiftgroup.ShiftPlan) []*CashDrawerOverride {
	out := []*CashDrawerOverride{}
	for _, item := range items {
		derived := NewCashDrawerOverride(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveCashDrawerOverride(item *CashDrawerOverride) string {
	return shiftgroup.GlobalShiftQuotaBucket(item.NetExposure())
}
