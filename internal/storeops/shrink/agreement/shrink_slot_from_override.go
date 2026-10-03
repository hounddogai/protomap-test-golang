package agreement

import (
	cashdraweroverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/overrideitem"
)

func SummarizePendingCashDrawerOverridesForSlot(items []*cashdraweroverrideitem.PendingCashDrawerOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveShrinkSlotsFromOverride(items []*cashdraweroverrideitem.PendingCashDrawerOverride) []*ShrinkSlot {
	out := []*ShrinkSlot{}
	for _, item := range items {
		derived := NewShrinkSlot(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveShrinkSlot(item *ShrinkSlot) string {
	return cashdraweroverrideitem.CashDrawerThresholdBucket(item.AdjustedLoad())
}
