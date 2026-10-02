package target

import (
	pickupslotallocation "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/allocation"
)

func SummarizePickupSlotSummariesForRollup(items []*pickupslotallocation.PickupSlotSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveClickReserveRollupsFromSummary(items []*pickupslotallocation.PickupSlotSummary) []*ClickReserveRollup {
	out := []*ClickReserveRollup{}
	for _, item := range items {
		derived := NewClickReserveRollup(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveClickReserveRollup(item *ClickReserveRollup) string {
	return pickupslotallocation.NormalizePickupSlotSummaryCode(item.Code)
}
