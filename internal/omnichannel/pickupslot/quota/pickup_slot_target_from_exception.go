package quota

import (
	clickreserveledger "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/ledger"
)

func SummarizeClickReserveExceptionsForTarget(items []*clickreserveledger.ClickReserveException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DerivePickupSlotTargetsFromException(items []*clickreserveledger.ClickReserveException) []*PickupSlotTarget {
	out := []*PickupSlotTarget{}
	for _, item := range items {
		derived := NewPickupSlotTarget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScorePickupSlotTarget(item *PickupSlotTarget) string {
	return clickreserveledger.ClassifyPendingClickReserveSlot(item.MeasuredValue())
}
