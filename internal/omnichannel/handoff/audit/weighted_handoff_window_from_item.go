package audit

import (
	pickupslotclaim "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/claim"
)

func SummarizePickupSlotItemsForWindow(items []*pickupslotclaim.PickupSlotItem) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveWeightedHandoffWindowsFromItem(items []*pickupslotclaim.PickupSlotItem) []*WeightedHandoffWindow {
	out := []*WeightedHandoffWindow{}
	for _, item := range items {
		derived := NewWeightedHandoffWindow(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreWeightedHandoffWindow(item *WeightedHandoffWindow) float64 {
	return pickupslotclaim.PickupSlotItemWeight(7, true)
}
