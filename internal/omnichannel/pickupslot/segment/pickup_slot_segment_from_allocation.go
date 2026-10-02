package segment

import (
	shipfromstorestoreallocation "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/storeallocation"
)

func SummarizeAdaptiveShipFromStoreAllocationsForSegment(items []*shipfromstorestoreallocation.AdaptiveShipFromStoreAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DerivePickupSlotSegmentsFromAllocation(items []*shipfromstorestoreallocation.AdaptiveShipFromStoreAllocation) []*PickupSlotSegment {
	out := []*PickupSlotSegment{}
	for _, item := range items {
		derived := NewPickupSlotSegment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPickupSlotSegment(item *PickupSlotSegment) string {
	return shipfromstorestoreallocation.ClassifyShipFromStorePolicy(item.AdjustedExposure())
}
