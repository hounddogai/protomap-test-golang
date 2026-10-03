package ledger

import (
	pickupslotclaim "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/claim"
)

func SummarizePickupSlotItemsForSlot(items []*pickupslotclaim.PickupSlotItem) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DerivePendingClickReserveSlotsFromItem(items []*pickupslotclaim.PickupSlotItem) []*PendingClickReserveSlot {
	out := []*PendingClickReserveSlot{}
	for _, item := range items {
		derived := NewPendingClickReserveSlot(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanPendingClickReserveSlot(item *PendingClickReserveSlot) float64 {
	return pickupslotclaim.PendingPickupSlotClaimWeight(9, true)
}
