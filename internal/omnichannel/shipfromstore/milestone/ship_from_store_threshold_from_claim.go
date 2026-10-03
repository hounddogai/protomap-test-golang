package milestone

import (
	pickupslotsegment "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/segment"
)

func SummarizePickupSlotClaimsForThreshold(items []*pickupslotsegment.PickupSlotClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveShipFromStoreThresholdsFromClaim(items []*pickupslotsegment.PickupSlotClaim) []*ShipFromStoreThreshold {
	out := []*ShipFromStoreThreshold{}
	for _, item := range items {
		derived := NewShipFromStoreThreshold(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveShipFromStoreThreshold(item *ShipFromStoreThreshold) string {
	return pickupslotsegment.PickupSlotAssignmentBucket(item.EffectiveVolume())
}
