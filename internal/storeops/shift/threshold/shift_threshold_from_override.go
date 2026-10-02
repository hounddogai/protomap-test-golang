package threshold

import (
	cashdraweroverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/overrideitem"
)

func SummarizePendingCashDrawerOverridesForThreshold(items []*cashdraweroverrideitem.PendingCashDrawerOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveShiftThresholdsFromOverride(items []*cashdraweroverrideitem.PendingCashDrawerOverride) []*ShiftThreshold {
	out := []*ShiftThreshold{}
	for _, item := range items {
		derived := NewShiftThreshold(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankShiftThreshold(item *ShiftThreshold) string {
	return cashdraweroverrideitem.NormalizePendingCashDrawerOverrideCode(item.Code)
}
