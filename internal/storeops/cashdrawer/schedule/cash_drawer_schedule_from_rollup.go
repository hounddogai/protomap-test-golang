package schedule

import (
	handoverrollup "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/rollup"
)

func SummarizeHandoverRollupsForSchedule(items []*handoverrollup.HandoverRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveCashDrawerSchedulesFromRollup(items []*handoverrollup.HandoverRollup) []*CashDrawerSchedule {
	out := []*CashDrawerSchedule{}
	for _, item := range items {
		derived := NewCashDrawerSchedule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCashDrawerSchedule(item *CashDrawerSchedule) string {
	return handoverrollup.ClassifyHandoverRequest(item.NetLoad())
}
