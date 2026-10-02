package allocation

import (
	pickupslotexception "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/exception"
)

func SummarizePickupSlotCyclesForMilestone(items []*pickupslotexception.PickupSlotCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFallbackShipFromStoreMilestonesFromCycle(items []*pickupslotexception.PickupSlotCycle) []*FallbackShipFromStoreMilestone {
	out := []*FallbackShipFromStoreMilestone{}
	for _, item := range items {
		derived := NewFallbackShipFromStoreMilestone(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveFallbackShipFromStoreMilestone(item *FallbackShipFromStoreMilestone) string {
	return pickupslotexception.NormalizePickupSlotEstimateCode(item.Code)
}
