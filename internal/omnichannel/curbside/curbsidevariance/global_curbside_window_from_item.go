package curbsidevariance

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

func DeriveGlobalCurbsideWindowsFromItem(items []*pickupslotclaim.PickupSlotItem) []*GlobalCurbsideWindow {
	out := []*GlobalCurbsideWindow{}
	for _, item := range items {
		derived := NewGlobalCurbsideWindow(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankGlobalCurbsideWindow(item *GlobalCurbsideWindow) float64 {
	return pickupslotclaim.PendingPickupSlotClaimWeight(5, true)
}
