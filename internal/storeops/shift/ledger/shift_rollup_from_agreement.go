package ledger

import (
	shrinkshrinkpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/shrinkpreference"
)

func SummarizeShrinkAgreementsForRollup(items []*shrinkshrinkpreference.ShrinkAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveShiftRollupsFromAgreement(items []*shrinkshrinkpreference.ShrinkAgreement) []*ShiftRollup {
	out := []*ShiftRollup{}
	for _, item := range items {
		derived := NewShiftRollup(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleShiftRollup(item *ShiftRollup) string {
	return shrinkshrinkpreference.ShrinkBatchBucket(item.NetTotal())
}
