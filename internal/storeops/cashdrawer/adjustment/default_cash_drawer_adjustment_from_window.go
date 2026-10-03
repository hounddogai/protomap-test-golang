package adjustment

import (
	taskdigest "github.com/hounddogai/protomap-test-golang/internal/storeops/task/digest"
)

func SummarizeLegacyTaskWindowsForAdjustment(items []*taskdigest.LegacyTaskWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveDefaultCashDrawerAdjustmentsFromWindow(items []*taskdigest.LegacyTaskWindow) []*DefaultCashDrawerAdjustment {
	out := []*DefaultCashDrawerAdjustment{}
	for _, item := range items {
		derived := NewDefaultCashDrawerAdjustment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleDefaultCashDrawerAdjustment(item *DefaultCashDrawerAdjustment) float64 {
	return taskdigest.LegacyTaskWindowWeight(6, true)
}
