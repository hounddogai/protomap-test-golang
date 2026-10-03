package forecast

import (
	shipfromstoreallocation "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/allocation"
)

func SummarizeShipFromStoreMilestonesForForecast(items []*shipfromstoreallocation.ShipFromStoreMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePickupSlotForecastsFromMilestone(items []*shipfromstoreallocation.ShipFromStoreMilestone) []*PickupSlotForecast {
	out := []*PickupSlotForecast{}
	for _, item := range items {
		derived := NewPickupSlotForecast(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanPickupSlotForecast(item *PickupSlotForecast) string {
	return shipfromstoreallocation.ShipFromStoreAllocationBucket(item.EffectiveLoad())
}
